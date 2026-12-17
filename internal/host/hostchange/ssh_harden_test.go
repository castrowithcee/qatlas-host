package hostchange

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// sshWorld is an invented host below a temporary root. It runs the file steps for real, records the other
// commands and answers sshd -T from the drop-in; stuck keeps a setting from being overridden.
type sshWorld struct {
	root  string
	calls []string
	// stuck makes sshd -T report password login on whatever the drop-in says.
	stuck bool
	// loaded lists the services systemctl show reports as loaded; nil means ssh.service, as on Debian.
	loaded []string
	// socket makes ssh.socket active, as on Ubuntu from 22.10.
	socket bool
}

func (w *sshWorld) path(p string) string { return filepath.Join(w.root, p) }

func (w *sshWorld) Run(_ context.Context, c Command) ([]byte, error) {
	w.calls = append(w.calls, c.Display())
	if c.Builtin {
		return nil, runFileStep(c, fileOps{
			chown:     func(int, int, int) error { return nil },
			chownLink: func(int, string, int, int) error { return nil },
		})
	}
	return nil, nil
}

func (w *sshWorld) sshdT(_ context.Context, name string, args ...string) ([]byte, error) {
	switch call := name + " " + strings.Join(args, " "); {
	case call == "systemctl is-active ssh.socket":
		return []byte(map[bool]string{true: "active\n", false: "inactive\n"}[w.socket]), nil
	case strings.HasPrefix(call, "systemctl show -p LoadState --value "):
		loaded := w.loaded
		if loaded == nil {
			loaded = []string{"ssh.service"}
		}
		if slices.Contains(loaded, args[len(args)-1]) {
			return []byte("loaded\n"), nil
		}
		return []byte("not-found\n"), nil
	}
	out := "passwordauthentication yes\nkbdinteractiveauthentication yes\npermitrootlogin yes\npubkeyauthentication yes\n"
	if _, err := os.Stat(w.path(SSHDropIn)); err == nil && !w.stuck {
		out = "passwordauthentication no\nkbdinteractiveauthentication no\npermitrootlogin no\npubkeyauthentication yes\n"
	}
	return []byte(out), nil
}

type sshFixture struct {
	*sshWorld
	runner *Runner
}

func newSSHFixture(t *testing.T, include string, withKey bool) *sshFixture {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := &sshWorld{root: filepath.Join(dir, "host")}
	home := filepath.Join(dir, "home")
	for _, d := range []string{w.path("/etc/ssh/sshd_config.d"), filepath.Join(home, ".ssh")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(w.path(sshConfig), []byte(include+"\nPort 22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if withKey {
		pub, _, _ := ed25519.GenerateKey(rand.Reader)
		sp, err := ssh.NewPublicKey(pub)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, ".ssh", "authorized_keys"), ssh.MarshalAuthorizedKey(sp), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	passwd, group := filepath.Join(dir, "passwd"), filepath.Join(dir, "group")
	if err := os.WriteFile(passwd, []byte("demo-user:x:1000:1000:Demo:"+home+":/bin/bash\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(group, []byte("demo-user:x:1000:\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	accounts := &hostadmin.Host{PasswdPath: passwd, GroupPath: group, ShadowPath: filepath.Join(dir, "shadow"),
		Privileged: true, Now: time.Now}
	reg := NewRegistry()
	if err := RegisterSSHActions(reg, SSHHost{Root: w.root, Env: pkgmgr.Env{Run: w.sshdT}, Accounts: accounts}); err != nil {
		t.Fatal(err)
	}
	j, err := OpenJournal(filepath.Join(dir, "state", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	return &sshFixture{w, &Runner{Registry: reg, Journal: j, Exec: w, SudoUID: 1000,
		Now: func() time.Time { clock = clock.Add(time.Second); return clock }}}
}

const includeLine = "Include /etc/ssh/sshd_config.d/*.conf"

func TestSSHHardenWritesTheDropIn(t *testing.T) {
	f := newSSHFixture(t, includeLine, true)
	res, err := f.runner.Apply(t.Context(), ActionSSHHarden, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.Reversible {
		t.Fatalf("%+v", res.Entry)
	}
	got, _ := os.ReadFile(f.path(SSHDropIn))
	for _, want := range []string{"PasswordAuthentication no\n", "KbdInteractiveAuthentication no\n", "PermitRootLogin no\n", "PubkeyAuthentication yes\n"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("drop-in lacks %q:\n%s", want, got)
		}
	}
	if !strings.HasSuffix(SSHDropIn, "/00-qhost-hardening.conf") {
		t.Errorf("the drop-in must sort first: %s", SSHDropIn)
	}
	calls := strings.Join(f.calls, "\n")
	if strings.Index(calls, "sshd -t") < 0 || strings.Index(calls, "sshd -t") > strings.Index(calls, "systemctl reload ssh") {
		t.Errorf("sshd -t must run before the reload:\n%s", calls)
	}
}

func TestSSHHardenUndoRemovesTheDropInAndReloads(t *testing.T) {
	f := newSSHFixture(t, includeLine, true)
	res, err := f.runner.Apply(t.Context(), ActionSSHHarden, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	u, err := f.runner.Undo(t.Context(), res.Entry.ID)
	if err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	if _, err := os.Stat(f.path(SSHDropIn)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the drop-in is still there: %v", err)
	}
	if len(f.calls) == 0 || !strings.Contains(f.calls[len(f.calls)-1], "systemctl reload ssh") {
		t.Errorf("no reload after the undo: %v", f.calls)
	}
}

func TestSSHHardenRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		include string
		key     bool
		mutate  func(*sshFixture)
		want    string
	}{
		"folder not included":  {"# Include /etc/ssh/sshd_config.d/*.conf", true, nil, "does not include"},
		"other folder":         {"Include /etc/ssh/other.d/*.conf", true, nil, "does not include"},
		"no key for the admin": {includeLine, false, nil, "no SSH key"},
		"unknown actor":        {includeLine, true, func(f *sshFixture) { f.runner.SudoUID = 0 }, "which administrator"},
		"folder missing": {includeLine, true, func(f *sshFixture) {
			_ = os.Remove(f.path(sshDropInDir))
		}, "does not exist"},
	} {
		f := newSSHFixture(t, tc.include, tc.key)
		if tc.mutate != nil {
			tc.mutate(f)
		}
		_, err := f.runner.Apply(t.Context(), ActionSSHHarden, nil, nil)
		var ref *RefusedError
		if !errors.As(err, &ref) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", name, err)
		}
		if len(f.calls) != 0 {
			t.Errorf("%s: ran %v", name, f.calls)
		}
	}
}

func TestSSHHardenTakenBackWhenAnotherSettingWins(t *testing.T) {
	f := newSSHFixture(t, includeLine, true)
	f.stuck = true
	res, err := f.runner.Apply(t.Context(), ActionSSHHarden, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Entry.Result == ResultApplied {
		t.Fatalf("applied: %+v", res.Entry)
	}
	if _, err := os.Stat(f.path(SSHDropIn)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the drop-in stayed: %v", err)
	}
}

func TestSSHHardenRefusesWhenAlreadyHardened(t *testing.T) {
	f := newSSHFixture(t, includeLine, true)
	if _, err := f.runner.Apply(t.Context(), ActionSSHHarden, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := f.runner.Apply(t.Context(), ActionSSHHarden, nil, nil); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("second run: %v", err)
	}
}

func TestSSHHardenTakesNoArguments(t *testing.T) {
	f := newSSHFixture(t, includeLine, true)
	if _, err := f.runner.Registry.Describe(ActionSSHHarden, []string{"x"}, nil); err == nil {
		t.Fatal("accepted")
	}
}

// TestSSHHardenReloadsTheUnitOfTheHost covers Debian, Ubuntu with ssh.socket and the RHEL family, both ways.
func TestSSHHardenReloadsTheUnitOfTheHost(t *testing.T) {
	for name, tc := range map[string]struct {
		loaded []string
		socket bool
		unit   string
	}{
		"debian":        {nil, false, "ssh"},
		"ubuntu socket": {[]string{"ssh.service", "sshd.service"}, true, "ssh"},
		"rhel":          {[]string{"sshd.service"}, false, "sshd"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newSSHFixture(t, includeLine, true)
			f.loaded, f.socket = tc.loaded, tc.socket
			res, err := f.runner.Apply(t.Context(), ActionSSHHarden, nil, nil)
			if err != nil || res.Entry.Result != ResultApplied {
				t.Fatalf("apply: %v %+v", err, res.Entry)
			}
			reload := "systemctl reload " + tc.unit
			if got := f.calls[len(f.calls)-1]; got != reload {
				t.Errorf("last call after harden = %q, want %q", got, reload)
			}
			f.calls = nil
			if u, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil || u.Entry.Result != ResultApplied {
				t.Fatalf("undo: %v %+v", err, u.Entry)
			}
			if got := f.calls[len(f.calls)-1]; got != reload {
				t.Errorf("last call after undo = %q, want %q", got, reload)
			}
		})
	}
}

func TestSSHHardenRefusesWithoutAnSSHUnit(t *testing.T) {
	f := newSSHFixture(t, includeLine, true)
	f.loaded = []string{"other.service"}
	if _, err := f.runner.Apply(t.Context(), ActionSSHHarden, nil, nil); err == nil || !strings.Contains(err.Error(), "neither ssh.service nor sshd.service") {
		t.Fatalf("err = %v", err)
	}
}
