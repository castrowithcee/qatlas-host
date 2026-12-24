package hostchange

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// portWorld is an invented host below a temporary root. It runs the file steps for real and records every command;
// sshd -T and systemctl show answer from the drop-ins, as sshd and systemd would after the reload.
type portWorld struct {
	root   string
	calls  []string
	socket bool
	// ufw turns ufw on; its rules are in etc/ufw/user.rules.
	ufw bool
	// firewalld runs with the default zone public, which lets in the ports and the service ssh named here.
	firewalld bool
	fwdPorts  string
	// rhel is a host of the RHEL family: sshd.service runs SSH and SELinux enforces. labels are the local SELinux types.
	rhel      bool
	labels    []string
	loginPort int
	// failCall makes the command with this beginning fail.
	failCall string
}

// onRHEL makes the host one of the RHEL family, with semanage or without its package.
func (w *portWorld) onRHEL(t *testing.T, semanage bool) {
	t.Helper()
	w.rhel = true
	w.write(t, "/sys/fs/selinux/enforce", "1\n")
	w.write(t, "/etc/os-release", "ID=rocky\nID_LIKE=\"rhel centos fedora\"\nVERSION_ID=9.9\n")
	w.write(t, "/usr/bin/dnf", "")
	if semanage {
		w.write(t, "/usr/sbin/semanage", "")
	}
}

func (w *portWorld) path(p string) string { return filepath.Join(w.root, p) }

func (w *portWorld) write(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(w.path(p)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.path(p), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (w *portWorld) Run(_ context.Context, c Command) ([]byte, error) {
	if !c.Builtin {
		w.calls = append(w.calls, strings.Join(c.Argv, " "))
		if w.failCall != "" && strings.HasPrefix(w.calls[len(w.calls)-1], w.failCall) {
			return nil, errors.New("exit status 1")
		}
		if c.Argv[0] == "semanage" {
			port := c.Argv[len(c.Argv)-1]
			if w.labels = slices.DeleteFunc(w.labels, func(l string) bool { return l == port }); c.Argv[2] == "--add" {
				w.labels = append(w.labels, port)
			}
		}
		return nil, nil
	}
	w.calls = append(w.calls, c.Argv[0]+" "+strings.TrimPrefix(c.Argv[1], w.root))
	return nil, runFileStep(c, fileOps{chown: func(int, int, int) error { return nil }})
}

// lines are the values of key in the file p, from the last empty one on.
func (w *portWorld) lines(p, key string) []string {
	data, _ := os.ReadFile(w.path(p))
	var out []string
	for _, l := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(l, key); ok {
			if out = append(out, v); v == "" {
				out = nil
			}
		}
	}
	return out
}

func (w *portWorld) env(_ context.Context, name string, args ...string) ([]byte, error) {
	if name == "firewall-cmd" {
		return w.firewallCmd(args...)
	}
	switch call := name + " " + strings.Join(args, " "); call {
	case "sshd -T":
		ports := w.lines(SSHPortDropIn, "Port ")
		if len(ports) == 0 {
			ports = []string{"22"}
		}
		return []byte("passwordauthentication yes\nport " + strings.Join(ports, "\nport ") + "\n"), nil
	case "systemctl is-active ssh.socket":
		return []byte(map[bool]string{true: "active\n", false: "inactive\n"}[w.socket && !w.rhel]), nil
	case "systemctl is-active sshd.socket":
		return []byte(map[bool]string{true: "active\n", false: "inactive\n"}[w.socket]), nil
	case "semanage port --list --noheading":
		return []byte("mongod_port_t                  tcp      27017-27019, 28017-28019\nssh_port_t                     tcp      " +
			strings.Join(append(slices.Clone(w.labels), "22"), ", ") + "\nunreserved_port_t              tcp      61001-65535, 1024-32767\n" +
			"unreserved_port_t              udp      61000-65535\n"), nil
	case "systemctl show -p LoadState --value sshd.service":
		return []byte("loaded\n"), nil
	case "systemctl is-active ufw":
		return []byte(map[bool]string{true: "active\n", false: "inactive\n"}[w.ufw]), nil
	case "systemctl is-active firewalld":
		return []byte(map[bool]string{true: "active\n", false: "inactive\n"}[w.firewalld]), nil
	case "systemctl show -p LoadState --value ssh.service":
		return []byte(map[bool]string{true: "not-found\n", false: "loaded\n"}[w.rhel]), nil
	case "systemctl show -p Listen --value ssh.socket":
		listens := w.lines(SSHSocketDropIn, "ListenStream=")
		if len(listens) == 0 {
			listens = []string{"0.0.0.0:22", "[::]:22"}
		}
		return []byte(strings.Join(listens, " (Stream)\n") + " (Stream)\n"), nil
	default:
		return nil, fmt.Errorf("unexpected call %q", call)
	}
}

func (w *portWorld) firewallCmd(args ...string) ([]byte, error) {
	out, ok := map[string]string{
		"--get-default-zone": "public\n", "--zone=public --list-ports": w.fwdPorts + "\n",
		"--zone=public --list-services": "dhcpv6-client ssh\n", "--info-service=ssh": "ssh\n  ports: 22/tcp\n  includes: \n",
		"--info-service=dhcpv6-client": "dhcpv6-client\n  ports: 546/udp\n",
	}[strings.Join(args, " ")]
	if !ok {
		return nil, fmt.Errorf("unexpected call of firewall-cmd %q", args)
	}
	return []byte(out), nil
}

type portFixture struct {
	*portWorld
	runner *Runner
	clock  *time.Time
}

func newPortFixture(t *testing.T, socket bool) *portFixture {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := &portWorld{root: filepath.Join(dir, "host"), socket: socket, loginPort: 22}
	w.write(t, sshConfig, includeLine+"\n#Port 22\n#ListenAddress 0.0.0.0\n")
	w.write(t, "/etc/ssh/sshd_config.d/50-cloud-init.conf", "PasswordAuthentication yes\n")
	w.write(t, "/etc/systemd/system/multi-user.target.wants/.keep", "")
	// Something listens on 8080 (1F90).
	w.write(t, "/proc/net/tcp", "  sl  local_address rem_address   st\n   0: 00000000:0016 00000000:0000 0A\n   1: 00000000:1F90 00000000:0000 0A\n")
	w.write(t, "/etc/ufw/ufw.conf", "ENABLED=yes\n")
	w.write(t, "/etc/ufw/user.rules", "### tuple ### allow tcp 22 0.0.0.0/0 any 0.0.0.0/0 in\n")
	j, err := OpenJournal(filepath.Join(dir, "state", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	reg := NewRegistry()
	h := SSHHost{Root: w.root, Env: pkgmgr.Env{Run: w.env, FS: os.DirFS(w.root)},
		LoginPort: func() (int, error) { return w.loginPort, nil }, Changes: j.List}
	if err := RegisterSSHActions(reg, h); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	f := &portFixture{portWorld: w, clock: &clock}
	f.runner = &Runner{Registry: reg, Journal: j, Exec: w, SudoUID: 1000,
		Now:         func() time.Time { clock = clock.Add(time.Second); return clock },
		OrderRevert: func(context.Context, string, time.Time, bool) error { return nil },
		LoginPort:   func() (int, error) { return w.loginPort, nil }}
	return f
}

func (f *portFixture) apply(t *testing.T, action, port string) Result {
	t.Helper()
	f.calls = nil
	res, err := f.runner.Apply(t.Context(), action, []string{port}, nil)
	if err != nil {
		t.Fatalf("%s %s: %v", action, port, err)
	}
	if res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed {
		t.Fatalf("%s %s: %+v", action, port, res.Entry)
	}
	return res
}

func (f *portFixture) content(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(f.path(p))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func wantCalls(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("commands\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestSSHPortListensOnBothPortsUntilConfirmedAndFinished(t *testing.T) {
	f := newPortFixture(t, false)
	res := f.apply(t, ActionSSHPort, "23456")
	wantCalls(t, f.calls, "file-write "+SSHPortDropIn, "sshd -t", "systemctl reload ssh")
	if got := f.content(t, SSHPortDropIn); !strings.HasSuffix(got, "\nPort 22\nPort 23456\n") {
		t.Fatalf("drop-in:\n%s", got)
	}
	if !res.Entry.RevertOpen() || res.Entry.RevertAt.Sub(res.Entry.RevertOrderedAt) < SSHPortRevertAfter {
		t.Fatalf("the change has no deadline of its own: %+v", res.Entry)
	}

	if _, err := f.runner.Apply(t.Context(), ActionSSHPortFinish, []string{"23456"}, nil); !isRefused(err, "waits for its confirmation") {
		t.Fatalf("finish before the confirmation: %v", err)
	}
	later := loginAt(f.clock.Add(time.Minute))
	if _, err := f.runner.Confirm(res.Entry.ID, later); !errors.Is(err, ErrNoNewLogin) {
		t.Fatalf("a login on the old port confirmed the change: %v", err)
	}
	f.loginPort = 23456
	if _, err := f.runner.Confirm(res.Entry.ID, later); err != nil {
		t.Fatal(err)
	}

	f.loginPort = 22
	if _, err := f.runner.Apply(t.Context(), ActionSSHPortFinish, []string{"23456"}, nil); !isRefused(err, "came in on port 22") {
		t.Fatalf("finish from a login on the old port: %v", err)
	}
	f.loginPort = 23456
	fin := f.apply(t, ActionSSHPortFinish, "23456")
	wantCalls(t, f.calls, "file-write "+SSHPortDropIn, "sshd -t", "systemctl reload ssh")
	if got := f.content(t, SSHPortDropIn); !strings.HasSuffix(got, "\nPort 23456\n") || strings.Contains(got, "Port 22\n") {
		t.Fatalf("drop-in after finish:\n%s", got)
	}
	if fin.Entry.RevertOpen() {
		t.Fatalf("finish has a deadline: %+v", fin.Entry)
	}
	if _, err := f.runner.Undo(t.Context(), fin.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.content(t, SSHPortDropIn); !strings.HasSuffix(got, "\nPort 22\nPort 23456\n") {
		t.Fatalf("undo of finish:\n%s", got)
	}
}

func TestSSHPortOnASocketIsTakenBackAtItsDeadline(t *testing.T) {
	f := newPortFixture(t, true)
	res := f.apply(t, ActionSSHPort, "23456")
	wantCalls(t, f.calls, "file-write "+SSHPortDropIn, "folder-create "+sshSocketDir, "file-write "+SSHSocketDropIn,
		"sshd -t", "systemctl daemon-reload", "systemctl restart ssh.socket")
	want := "[Socket]\nListenStream=\nListenStream=0.0.0.0:22\nListenStream=[::]:22\nListenStream=0.0.0.0:23456\nListenStream=[::]:23456\n"
	if got := f.content(t, SSHSocketDropIn); !strings.HasSuffix(got, want) {
		t.Fatalf("socket drop-in:\n%s", got)
	}

	*f.clock = res.Entry.RevertAt.Add(time.Second)
	f.calls = nil
	back, err := f.runner.RevertDue(t.Context(), res.Entry.ID)
	if err != nil || back.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", back.Entry, err)
	}
	wantCalls(t, f.calls, "file-restore "+SSHPortDropIn, "file-restore "+SSHSocketDropIn, "systemctl daemon-reload",
		"systemctl restart ssh.socket", "folder-remove "+sshSocketDir)
	for _, p := range []string{SSHPortDropIn, sshSocketDir} {
		if _, err := os.Stat(f.path(p)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s is still there after the deadline: %v", p, err)
		}
	}
}

func TestSSHPortRefusesWhatCouldLockOutOrNotCount(t *testing.T) {
	for name, tc := range map[string]struct {
		port  string
		setup func(t *testing.T, w *portWorld)
		want  string
	}{
		"port in sshd_config": {"23456", func(t *testing.T, w *portWorld) { w.write(t, sshConfig, includeLine+"\nPort 22\n") }, "sets Port in line 2"},
		"address in a drop-in": {"23456", func(t *testing.T, w *portWorld) {
			w.write(t, "/etc/ssh/sshd_config.d/60-demo.conf", "ListenAddress=0.0.0.0\n")
		}, "sets ListenAddress"},
		"no include":                      {"23456", func(t *testing.T, w *portWorld) { w.write(t, sshConfig, "#Port 22\n") }, "does not include"},
		"port of a service under SELinux": {"27017", func(t *testing.T, w *portWorld) { w.onRHEL(t, true) }, "type mongod_port_t"},
		"sshd.socket":                     {"23456", func(t *testing.T, w *portWorld) { w.onRHEL(t, true); w.socket = true }, "sshd.socket starts SSH"},
		"port in use":                     {"8080", nil, "another program listens on port 8080"},
		"port of SSH":                     {"22", nil, "listens on port 22 already"},
		"closed in ufw":                   {"23456", func(_ *testing.T, w *portWorld) { w.ufw = true }, "firewall.open 23456 tcp"},
		"closed in firewalld":             {"23456", func(_ *testing.T, w *portWorld) { w.firewalld, w.fwdPorts = true, "8080/tcp 23000-23100/udp" }, "firewalld leads the firewall and does not let port 23456 (tcp) in yet"},
		"open change":                     {"24000", func(t *testing.T, w *portWorld) { w.write(t, SSHPortDropIn, "Port 22\nPort 23456\n") }, "from a single port"},
		"finish without a start":          {"23456", nil, "ends a move that ssh.port started"},
	} {
		f := newPortFixture(t, false)
		if tc.setup != nil {
			tc.setup(t, f.portWorld)
		}
		action := ActionSSHPort
		if strings.HasPrefix(name, "finish") {
			action = ActionSSHPortFinish
		}
		_, err := f.runner.Apply(t.Context(), action, []string{tc.port}, nil)
		if !isRefused(err, tc.want) || len(f.calls) != 0 {
			t.Errorf("%s: %v, commands %q", name, err, f.calls)
		}
	}
}

func TestSSHPortOpenInUFWIsAccepted(t *testing.T) {
	f := newPortFixture(t, false)
	f.ufw = true
	f.write(t, "/etc/ufw/user.rules", "### tuple ### allow tcp 22 0.0.0.0/0 any 0.0.0.0/0 in\n"+
		"### tuple ### allow tcp 23456 0.0.0.0/0 any 0.0.0.0/0 in comment=5353482073657276657220\n")
	f.apply(t, ActionSSHPort, "23456")
}

func TestSSHPortPreviewNamesBothKindsAndCannotRunWithoutACapture(t *testing.T) {
	reg := NewRegistry()
	if err := RegisterSSHActions(reg, SSHHost{Root: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	p, err := reg.Preview(ActionSSHPort, []string{"23456"})
	if err != nil {
		t.Fatal(err)
	}
	shown := strings.Join(displays(p.Commands), "\n")
	for _, want := range []string{"systemctl restart ssh.socket", "systemctl reload ssh", SSHSocketDropIn} {
		if !strings.Contains(shown, want) {
			t.Errorf("preview lacks %q:\n%s", want, shown)
		}
	}
	if p.RevertAfter != SSHPortRevertAfter || !strings.Contains(p.Sentence, SSHPortProviderNote.EN) {
		t.Errorf("plan %+v", p)
	}
	if err := runFileStep(p.Commands[0], fileOps{}); err == nil {
		t.Error("the first step of the preview ran without a capture")
	}
	if _, err := reg.Preview(ActionSSHPort, []string{"70000"}); err == nil {
		t.Error("a port above 65535 was accepted")
	}
}

func TestSuggestSSHPortSkipsKnownAndUsedPorts(t *testing.T) {
	// 12000 (2EE0) is in use.
	fsys := fstest.MapFS{"proc/net/tcp6": {Data: []byte("  sl  local_address\n   0: 00000000000000000000000000000000:2EE0 00000000000000000000000000000000:0000 0A\n")}}
	picks := []int{0, 2000, 20001, 17, 5000}
	pick := func(n int) int {
		if n != SSHPortHigh-SSHPortLow+1 {
			t.Fatalf("range of %d", n)
		}
		p := picks[0]
		picks = picks[1:]
		return p
	}
	// 10000 is Webmin, 12000 is used, 30001 is a NodePort of Kubernetes; 10017 is free.
	if got, err := SuggestSSHPort(fsys, pick); err != nil || got != 10017 {
		t.Fatalf("port %d, %v", got, err)
	}
	if _, err := SuggestSSHPort(fsys, func(int) int { return 2000 }); err == nil {
		t.Fatal("a used port was suggested")
	}
}

func isRefused(err error, text string) bool {
	_, ok := isRefusal(err)
	return ok && strings.Contains(err.Error(), text)
}

func TestSSHPortOpenInFirewalldIsAccepted(t *testing.T) {
	for _, ports := range []string{"23456/tcp", "23000-23999/tcp"} {
		f := newPortFixture(t, false)
		f.firewalld, f.fwdPorts = true, ports
		f.apply(t, ActionSSHPort, "23456")
	}
}

func TestSSHPortFirewalldServiceOpensItsPort(t *testing.T) {
	f := newPortFixture(t, false)
	f.firewalld = true
	h := SSHHost{Env: pkgmgr.Env{Run: f.env, FS: os.DirFS(f.root)}}
	if err := h.refuseClosedInFirewall(t.Context(), 22); err != nil {
		t.Errorf("service ssh: %v", err)
	}
}
