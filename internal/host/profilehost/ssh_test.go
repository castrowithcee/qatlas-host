package profilehost

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// sshHost is an invented host with ssh.service, on which demo-user, with a key, runs qhost. Every change of it is a failure:
// the comparison only reads.
type sshHost struct {
	root                   string
	hardened, broken, ufw  bool
	ports                  []string
	noKey, noPassword      bool
	actor, loginPort       int
	entries                []hostchange.Entry
	noInclude, unknownHost bool
}

func (w *sshHost) run(_ context.Context, name string, args ...string) ([]byte, error) {
	switch call := name + " " + strings.Join(args, " "); call {
	case "sshd -T":
		if w.broken {
			return nil, errors.New("exit status 1")
		}
		yes, no := "yes", "no"
		if w.hardened {
			yes = no
		}
		return []byte(fmt.Sprintf("passwordauthentication %s\nkbdinteractiveauthentication %s\npermitrootlogin %s\npubkeyauthentication yes\nport %s\n",
			yes, yes, yes, strings.Join(w.ports, "\nport "))), nil
	case "systemctl show -p LoadState --value ssh.service":
		return []byte("loaded\n"), nil
	case "systemctl is-active ufw":
		if w.ufw {
			return []byte("active\n"), nil
		}
	}
	return []byte("inactive\n"), nil
}

func (w *sshHost) write(t *testing.T, path, content string) {
	t.Helper()
	path = filepath.Join(w.root, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// compare returns the comparison of the entry ssh with the host.
func (w *sshHost) compare(t *testing.T, entry string) profile.Drift {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w.root = dir
	if len(w.ports) == 0 {
		w.ports = []string{"22"}
	}
	key, _ := newKey(t)
	password, include := "$6$demo$demo", "Include /etc/ssh/sshd_config.d/*.conf\n"
	if w.noPassword {
		password = "!"
	}
	if w.noInclude {
		include = ""
	}
	w.write(t, "etc/ssh/sshd_config", include)
	w.write(t, "etc/ssh/sshd_config.d/50-demo.conf", "PasswordAuthentication yes\n")
	w.write(t, "etc/passwd", "demo-user:x:1000:1000:Demo:"+dir+"/home/demo-user:/bin/bash\n")
	w.write(t, "etc/group", "sudo:x:27:demo-user\nwheel:x:10:demo-user\ndemo-user:x:1000:\n")
	w.write(t, "etc/shadow", "demo-user:"+password+":20000:0:99999:7:::\n")
	w.write(t, "etc/ufw/ufw.conf", "ENABLED=yes\n")
	w.write(t, "etc/ufw/user.rules", "### tuple ### allow tcp 22 0.0.0.0/0 any 0.0.0.0/0 in\n")
	w.write(t, "proc/net/tcp", "  sl  local_address rem_address   st\n   1: 00000000:1F90 00000000:0000 0A\n")
	if !w.unknownHost {
		w.write(t, "etc/machine-id", strings.Repeat("d", 32)+"\n")
	}
	if !w.noKey {
		w.write(t, "home/demo-user/.ssh/authorized_keys", key+"\n")
	}
	return w.again(t, entry)
}

func (w *sshHost) again(t *testing.T, entry string) profile.Drift {
	t.Helper()
	etc := filepath.Join(w.root, "etc")
	h := hostchange.SSHHost{Root: w.root, Env: pkgmgr.Env{Run: w.run, FS: os.DirFS(w.root)},
		Accounts:  &hostadmin.Host{PasswdPath: etc + "/passwd", GroupPath: etc + "/group", ShadowPath: etc + "/shadow", Privileged: true, Now: time.Now},
		LoginPort: func() (int, error) { return w.loginPort, nil },
		Changes:   func() ([]hostchange.Entry, error) { return w.entries, nil }}
	eff, err := profile.Merge(map[profile.Layer][]byte{profile.LayerBase: []byte("format: 1\nssh: {" + entry + "}\n")})
	if err != nil {
		t.Fatal(err)
	}
	return profile.CompareWanted(t.Context(), eff, profile.Env{Root: true, SSH: func(ctx context.Context) (profile.SSHPlanner, error) {
		return readSSH(ctx, SSH{Host: func() hostchange.SSHHost { return h }, Actor: func() int { return w.actor }})
	}})[0]
}

func stepTexts(steps []profile.Step) []string {
	var out []string
	for _, s := range steps {
		out = append(out, strings.Join(append([]string{s.Action}, s.Args...), " "))
	}
	return out
}

func TestSSHIsHardenedAndMovedButNeverLoosened(t *testing.T) {
	waits := []hostchange.Entry{{ID: "demo", Action: hostchange.ActionSSHPort, Args: []string{"40222"}, Result: hostchange.ResultApplied, RevertAt: time.Now().Add(time.Hour)}}
	cut := slices.Clone(waits)
	cut[0].Result = hostchange.ResultPending
	notRestored := slices.Clone(waits)
	notRestored[0].Result, notRestored[0].NotRestored = hostchange.ResultFailed, true
	unfinished := profile.SSHPortUnfinished + waits[0].RevertAt.UTC().Format(time.RFC3339)
	for name, tt := range map[string]struct {
		host    sshHost
		entry   string
		status  profile.Status
		steps   []string
		message string
	}{
		"not hardened":           {sshHost{}, "harden: true", profile.StatusDiffers, []string{"ssh.harden"}, profile.SSHNotHardened},
		"hardened":               {sshHost{hardened: true}, "harden: true", profile.StatusFits, nil, "fits"},
		"loose profile":          {sshHost{hardened: true}, "harden: false", profile.StatusDiffers, nil, profile.SSHStaysHardened},
		"loose host":             {sshHost{}, "harden: false", profile.StatusFits, nil, "fits"},
		"no key":                 {sshHost{noKey: true}, "harden: true, port: 40222", profile.StatusDiffers, nil, profile.SSHNeedsAdmin},
		"no password":            {sshHost{noPassword: true}, "harden: true", profile.StatusDiffers, nil, profile.SSHNeedsAdmin},
		"root session":           {sshHost{actor: -1}, "harden: true, port: 40222", profile.StatusDiffers, nil, profile.SSHHardenByHand + "qhost cannot tell which administrator"},
		"foreign configuration":  {sshHost{noInclude: true}, "harden: true", profile.StatusDiffers, nil, "does not include"},
		"unreadable":             {sshHost{broken: true}, "harden: true", profile.StatusUnread, nil, "cannot be read"},
		"same port":              {sshHost{ports: []string{"40222"}}, "port: 40222", profile.StatusFits, nil, "fits"},
		"other port":             {sshHost{}, "port: 40222", profile.StatusDiffers, []string{"ssh.port 40222"}, profile.SSHPortDiffers + "22 -> 40222"},
		"order":                  {sshHost{}, "port: 40222, harden: true", profile.StatusDiffers, []string{"ssh.harden", "ssh.port 40222"}, "22 -> 40222"},
		"port in use":            {sshHost{}, "port: 8080", profile.StatusDiffers, nil, "another program listens on port 8080"},
		"closed in the firewall": {sshHost{ufw: true}, "port: 40222", profile.StatusDiffers, []string{"firewall.open 40222 tcp SSH server", "ssh.port 40222"}, "22 -> 40222"},
		"restricted in the firewall": {sshHost{ufw: true, ports: []string{"40333"}}, "port: 40222", profile.StatusDiffers, nil,
			"does not let everyone in"},
		"random moved":     {sshHost{ports: []string{"40222"}}, "port: random", profile.StatusFits, nil, "fits"},
		"random unknown":   {sshHost{unknownHost: true}, "port: random", profile.StatusDiffers, nil, "machine ID"},
		"waits":            {sshHost{ports: []string{"22", "40222"}, entries: waits}, "port: random, harden: true", profile.StatusDiffers, nil, profile.SSHPortWaits + "40222"},
		"cut off":          {sshHost{ports: []string{"22", "40222"}, entries: cut}, "port: random", profile.StatusDiffers, nil, unfinished},
		"not restored":     {sshHost{ports: []string{"22", "40222"}, entries: notRestored}, "port: random", profile.StatusDiffers, nil, unfinished},
		"confirmed":        {sshHost{ports: []string{"22", "40222"}, loginPort: 40222}, "port: random", profile.StatusDiffers, []string{"ssh.port-finish 40222"}, "22, 40222 -> 40222"},
		"confirmed, older": {sshHost{ports: []string{"22", "40222"}, loginPort: 22}, "port: 40222", profile.StatusDiffers, nil, "run this from a login on port 40222"},
		"nothing asked":    {sshHost{ports: []string{"22", "40222"}, entries: waits}, "", profile.StatusFits, nil, "fits"},
	} {
		if tt.host.actor == 0 {
			tt.host.actor = 1000
		}
		tt.host.actor = max(tt.host.actor, 0)
		d := tt.host.compare(t, tt.entry)
		if d.Status != tt.status || !slices.Equal(stepTexts(d.Steps), tt.steps) || !strings.Contains(d.Message, tt.message) {
			t.Errorf("%s: %s %q %q", name, d.Status, stepTexts(d.Steps), d.Message)
		}
	}
}

func TestARandomPortIsTheSameInTheNextCall(t *testing.T) {
	w := sshHost{actor: 1000}
	first := stepTexts(w.compare(t, "port: random").Steps)
	if len(first) != 1 || !strings.HasPrefix(first[0], "ssh.port ") {
		t.Fatalf("steps %q", first)
	}
	for range 3 {
		if again := stepTexts(w.again(t, "port: random").Steps); !slices.Equal(first, again) {
			t.Fatalf("%q, then %q", first, again)
		}
	}
	// Another program takes the port in between: no other port stands in for the one that was shown.
	var port int
	if _, err := fmt.Sscanf(first[0], "ssh.port %d", &port); err != nil || port < hostchange.SSHPortLow || port > hostchange.SSHPortHigh {
		t.Fatalf("port %d, %v", port, err)
	}
	w.write(t, "proc/net/tcp", fmt.Sprintf("  sl\n   1: 00000000:%04X 00000000:0000 0A\n", port))
	if d := w.again(t, "port: random"); len(d.Steps) != 0 || !strings.Contains(d.Message, "another program listens") {
		t.Fatalf("%q %q", stepTexts(d.Steps), d.Message)
	}
}
