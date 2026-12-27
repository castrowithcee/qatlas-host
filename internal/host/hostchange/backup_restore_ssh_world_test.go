package hostchange

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// restoreSSHWorld is a hardened server with keys of its own and a snapshot of an old one.
type restoreSSHWorld struct {
	*restoreWorld
	r *Runner
	// links are entries of the snapshot that are no plain file.
	links []string
	// calls are the programs that ran, options every value that sshd got on its command line.
	calls, options []string
	// failTest makes sshd -t fail, refuseKeys the test of a single key, and ignore keeps a setting from counting.
	failTest, refuseKeys bool
	ignore               string
	unit                 string
	afterStep            func(Command)
}

// demoRSAKeys are more keys than one test uses; making one takes long.
var demoRSAKeys = sync.OnceValues(func() ([]*rsa.PrivateKey, error) {
	keys := make([]*rsa.PrivateKey, 4)
	for i := range keys {
		var err error
		if keys[i], err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
			return nil, err
		}
	}
	return keys, nil
})

var demoRSANext int

// demoHostKey makes a key pair of the type as ssh-keygen writes it.
func demoHostKey(t *testing.T, typ string) (private, public string) {
	t.Helper()
	var key any
	var err error
	switch typ {
	case "rsa":
		var keys []*rsa.PrivateKey
		if keys, err = demoRSAKeys(); err == nil {
			key = keys[demoRSANext%len(keys)]
			demoRSANext++
		}
	case "ecdsa":
		key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	default:
		_, key, err = ed25519.GenerateKey(rand.Reader)
	}
	if err != nil {
		t.Fatal(err)
	}
	return hostKeyFiles(t, key)
}

func hostKeyFiles(t *testing.T, key any) (private, public string) {
	t.Helper()
	block, err := ssh.MarshalPrivateKey(key, "root@demo-old")
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(block)), strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))) + " root@demo-old\n"
}

func newRestoreSSHWorld(t *testing.T) *restoreSSHWorld {
	t.Helper()
	w := &restoreSSHWorld{restoreWorld: newRestoreWorld(t), unit: "ssh.service"}
	oldStream := sourceStream
	t.Cleanup(func() { sourceStream = oldStream })
	sourceStream = w.stream
	restoreRun = w.sshdAlone
	w.write(t, sshConfig, includeLine+"\nPrintMotd no\nSubsystem sftp /usr/lib/openssh/sftp-server\n")
	w.write(t, SSHDropIn, sshDropInContent)
	w.write(t, SSHPortDropIn, "Port 2222\n")
	for _, typ := range []string{"ed25519", "rsa"} {
		private, public := demoHostKey(t, typ)
		w.write(t, "/etc/ssh/"+hostKeyName(typ), private)
		w.write(t, "/etc/ssh/"+hostKeyName(typ)+".pub", public)
		if err := os.Chmod(w.path("/etc/ssh/"+hostKeyName(typ)), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	w.addOldKey(t, "ed25519")
	w.snapshot[sshConfig] = includeLine + "\n"
	reg := NewRegistry()
	if err := RegisterSSHActions(reg, w.host()); err != nil {
		t.Fatal(err)
	}
	j, err := OpenJournal(filepath.Join(w.root, "var/lib/qhost-host/journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	w.r = &Runner{Registry: reg, Journal: j, Exec: w, SudoUID: 1000,
		Now:         func() time.Time { clock = clock.Add(time.Second); return clock },
		OrderRevert: func(context.Context, string, time.Time, bool) error { return nil }}
	return w
}

func (w *restoreSSHWorld) host() SSHHost {
	return SSHHost{Root: w.root, Env: pkgmgr.Env{Run: w.ask}}
}

func (w *restoreSSHWorld) path(p string) string { return path.Join(w.root, p) }

func (w *restoreSSHWorld) addOldKey(t *testing.T, typ string) {
	t.Helper()
	private, public := demoHostKey(t, typ)
	w.snapshot["/etc/ssh/"+hostKeyName(typ)], w.snapshot["/etc/ssh/"+hostKeyName(typ)+".pub"] = private, public
}

func (w *restoreSSHWorld) stream(_ context.Context, _ []string, line func([]byte) error) error {
	for f := range w.snapshot {
		kind := "file"
		if slices.Contains(w.links, f) {
			kind = "symlink"
		}
		out, _ := json.Marshal(map[string]any{"path": f, "type": kind, "size": 1})
		if err := line(out); err != nil {
			return err
		}
	}
	return nil
}

// Run carries the steps out and plays the programs.
func (w *restoreSSHWorld) Run(ctx context.Context, c Command) ([]byte, error) {
	if c.Builtin {
		out, err := runSystemBuiltin(ctx, c)
		if w.afterStep != nil {
			w.afterStep(c)
		}
		return out, err
	}
	w.calls = append(w.calls, c.Display())
	if w.failTest && c.Display() == "sshd -t" {
		return []byte("bad configuration"), errors.New("exit status 255")
	}
	return nil, nil
}

// sshdAlone plays sshd -t with a single key.
func (w *restoreSSHWorld) sshdAlone(_ context.Context, argv []string) ([]byte, error) {
	if !slices.Equal(argv[:5], []string{"sshd", "-t", "-f", "/dev/null", "-h"}) {
		return nil, fmt.Errorf("unexpected %v", argv)
	}
	data, err := os.ReadFile(argv[5])
	fi, serr := os.Stat(argv[5])
	if w.refuseKeys || err != nil || serr != nil || fi.Mode().Perm() != 0o640 || fingerprintIn(data) == "" {
		return []byte("no hostkeys available"), errors.New("exit status 1")
	}
	return nil, nil
}

// sshdValues are the settings in force; the first value of each wins.
type sshdValues map[string]string

func (v sshdValues) set(name, value, ignore string) error {
	name = strings.ToLower(name)
	if _, known := sshdDefaults[name]; !known {
		return fmt.Errorf("bad configuration option %s", name)
	}
	if _, ok := v[name]; !ok && name != ignore {
		v[name] = value
	}
	return nil
}

func (v sshdValues) read(file, ignore string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(data), "\n") {
		k, value, ok := strings.Cut(line, " ")
		if k == "Match" {
			return nil
		}
		if !ok || k == "Include" || k[0] == '#' {
			continue
		}
		if err := v.set(k, value, ignore); err != nil {
			return err
		}
	}
	return nil
}

// ask plays systemctl show and sshd -T: the options of the command line, then the files, then the defaults.
func (w *restoreSSHWorld) ask(_ context.Context, name string, args ...string) ([]byte, error) {
	if name == "systemctl" {
		return []byte(map[bool]string{true: "loaded\n", false: "not-found\n"}[args[len(args)-1] == w.unit]), nil
	}
	got := sshdValues{}
	for i := 2; i < len(args); i += 2 { // -T -o k=v -o k=v
		w.options = append(w.options, args[i])
		k, v, _ := strings.Cut(args[i], "=")
		if err := got.set(k, v, w.ignore); err != nil {
			return nil, err
		}
	}
	files, _ := filepath.Glob(w.path(sshDropInDir) + "/*.conf")
	for _, f := range append(files, w.path(sshConfig)) {
		if err := got.read(f, w.ignore); err != nil {
			return nil, err
		}
	}
	var out strings.Builder
	for _, k := range slices.Sorted(maps.Keys(sshdDefaults)) {
		v, ok := got[k]
		if !ok {
			v = sshdDefaults[k]
		}
		out.WriteString(k + " " + v + "\n")
	}
	for _, typ := range []string{"rsa", "ecdsa", "ed25519"} {
		out.WriteString("hostkey /etc/ssh/" + hostKeyName(typ) + "\n")
	}
	return []byte(out.String()), nil
}

var sshdDefaults = map[string]string{"port": "22", "passwordauthentication": "yes", "kbdinteractiveauthentication": "yes",
	"permitrootlogin": "prohibit-password", "pubkeyauthentication": "yes", "maxauthtries": "6", "x11forwarding": "no",
	"allowtcpforwarding": "yes", "clientaliveinterval": "0", "loglevel": "INFO", "printmotd": "yes", "usedns": "no",
	"logingracetime": "120", "gatewayports": "no", "subsystem": "", "maxsessions": "10", "usepam": "yes"}

// checksOf are the checks of the snapshot by ID.
func (w *restoreSSHWorld) checksOf(t *testing.T) map[string]RestoreCheck {
	t.Helper()
	target, err := listedTarget("disk")
	if err != nil {
		t.Fatal(err)
	}
	v, err := w.host().restoreView(t.Context(), "disk", target, "0123abcd")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]RestoreCheck{}
	for _, c := range v.checks {
		if _, twice := out[c.ID]; twice {
			t.Errorf("%s is there twice", c.ID)
		}
		out[c.ID] = c
	}
	return out
}

func (w *restoreSSHWorld) apply(t *testing.T, entries ...string) Entry {
	t.Helper()
	res, err := w.r.Apply(t.Context(), ActionBackupRestoreSSH, append([]string{"disk", "0123abcd"}, entries...), nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.RevertOpen() {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	return res.Entry
}

// sshTree is every file of SSH here with its rights and its content.
func (w *restoreSSHWorld) sshTree(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(w.path("/etc/ssh"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, meta, err := readKeyFile(p)
		if err == nil {
			out[strings.TrimPrefix(p, w.root)] = fmt.Sprintf("%d:%d %04o %s", meta.UID, meta.GID, meta.Mode, data)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (w *restoreSSHWorld) sameTree(t *testing.T, before map[string]string) {
	t.Helper()
	after := w.sshTree(t)
	for f := range after {
		if after[f] != before[f] {
			t.Errorf("%s is not as it was", f)
		}
	}
	for f := range before {
		if _, ok := after[f]; !ok {
			t.Errorf("%s is gone", f)
		}
	}
}

// kept are the folders of previous keys.
func (w *restoreSSHWorld) kept(t *testing.T) []string {
	t.Helper()
	dirs, _ := filepath.Glob(w.path(previousKeysDir) + "/*")
	return dirs
}
