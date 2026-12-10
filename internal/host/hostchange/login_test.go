package hostchange

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

const testBoot = 1900000000

// fakeProc is an invented proc tree: each process has a stat with its name, parent and start in clock ticks, and a
// link exe to its program.
type fakeProc struct {
	t    *testing.T
	root string
}

func newFakeProc(t *testing.T) *fakeProc {
	t.Helper()
	p := &fakeProc{t: t, root: t.TempDir()}
	if err := os.WriteFile(filepath.Join(p.root, "stat"), []byte(fmt.Sprintf("cpu  1 2 3\nbtime %d\nprocesses 9\n", testBoot)), 0o644); err != nil {
		t.Fatal(err)
	}
	p.add(1, 0, 10, "systemd", "/usr/lib/systemd/systemd")
	return p
}

func (p *fakeProc) add(pid, ppid int, ticks int64, name, exe string) {
	p.t.Helper()
	dir := filepath.Join(p.root, strconv.Itoa(pid))
	if err := os.Mkdir(dir, 0o755); err != nil {
		p.t.Fatal(err)
	}
	stat := fmt.Sprintf("%d (%s) S %d %d 0 0 -1 4194560 1 0 0 0 0 0 0 0 20 0 1 0 %d 1000 100\n", pid, name, ppid, pid, ticks)
	if err := os.WriteFile(filepath.Join(dir, "stat"), []byte(stat), 0o644); err != nil {
		p.t.Fatal(err)
	}
	if exe != "" {
		if err := os.Symlink(exe, filepath.Join(dir, "exe")); err != nil {
			p.t.Fatal(err)
		}
	}
}

func bootPlus(ticks int64) time.Time {
	return time.Unix(testBoot, 0).Add(time.Duration(ticks) * 10 * time.Millisecond)
}

func TestLoginStartIsTheStartOfTheSSHConnection(t *testing.T) {
	p := newFakeProc(t)
	p.add(400, 1, 500, "sshd", "/usr/sbin/sshd")
	// An older OpenSSH: the connection runs as sshd as well.
	p.add(900, 400, 70000, "sshd", "/usr/sbin/sshd")
	p.add(901, 900, 70050, "sshd", "/usr/sbin/sshd")
	p.add(902, 901, 70100, "bash", "/usr/bin/bash")
	p.add(903, 902, 90000, "sudo", "/usr/bin/sudo")
	p.add(904, 903, 90001, "sudo", "/usr/bin/sudo")
	p.add(905, 904, 90002, "qhost) S 1 (x", "/usr/local/bin/qhost")
	got, err := LoginStart(p.root, 905)
	if err != nil || !got.Equal(bootPlus(70050)) {
		t.Fatalf("login began %v, want %v: %v", got, bootPlus(70050), err)
	}

	// Since OpenSSH 9.8 the connection runs sshd-session, here after an update replaced its program.
	p.add(950, 400, 80000, "sshd-session", "/usr/lib/openssh/sshd-session (deleted)")
	p.add(951, 950, 80010, "su", "/usr/bin/su")
	p.add(952, 951, 80020, "qhost", "/usr/local/bin/qhost")
	if got, err := LoginStart(p.root, 952); err != nil || !got.Equal(bootPlus(80000)) {
		t.Fatalf("sshd-session: %v %v", got, err)
	}
}

func TestLoginStartFindsNoLoginInTmuxOrAtTheConsole(t *testing.T) {
	p := newFakeProc(t)
	p.add(400, 1, 500, "sshd", "/usr/sbin/sshd")
	p.add(900, 400, 90000, "sshd-session", "/usr/lib/openssh/sshd-session")
	p.add(901, 900, 90010, "tmux: client", "/usr/bin/tmux")
	// The tmux server runs on its own, so the shell of the new login that attached to it has no sshd above it.
	p.add(700, 1, 60000, "tmux: server", "/usr/bin/tmux")
	p.add(701, 700, 60001, "bash", "/usr/bin/bash")
	p.add(702, 701, 95000, "sudo", "/usr/bin/sudo")
	p.add(703, 702, 95001, "qhost", "/usr/local/bin/qhost")
	p.add(800, 1, 300, "login", "/usr/bin/login")
	p.add(801, 800, 400, "bash", "/usr/bin/bash")
	p.add(802, 801, 96000, "qhost", "/usr/local/bin/qhost")
	// A process that names itself sshd is no sshd.
	p.add(600, 1, 300, "bash", "/usr/bin/bash")
	p.add(601, 600, 97000, "sshd", "/usr/local/bin/qhost")
	for _, pid := range []int{703, 802, 601} {
		if got, err := LoginStart(p.root, pid); !errors.Is(err, ErrNoSSHLogin) {
			t.Errorf("process %d: login %v, %v", pid, got, err)
		}
	}
	if _, err := LoginStart(p.root, 999); err == nil || errors.Is(err, ErrNoSSHLogin) {
		t.Errorf("a missing process: %v", err)
	}
}

func TestLoginPortIsTheServerPortOfTheConnection(t *testing.T) {
	p := newFakeProc(t)
	p.add(400, 1, 500, "sshd", "/usr/sbin/sshd")
	p.add(950, 400, 80000, "sshd-session", "/usr/lib/openssh/sshd-session")
	p.add(951, 950, 80010, "bash", "/usr/bin/bash")
	p.add(952, 951, 80020, "sudo", "/usr/bin/sudo")
	p.add(953, 952, 80030, "qhost", "/usr/local/bin/qhost")
	env := "HOME=/home/demo-user\x00SSH_CONNECTION=192.0.2.7 50122 198.51.100.3 23456\x00TERM=xterm\x00"
	if err := os.WriteFile(filepath.Join(p.root, "951", "environ"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	// What a later shell puts in its own environment does not count: the program sshd started tells.
	if err := os.WriteFile(filepath.Join(p.root, "952", "environ"), []byte("SSH_CONNECTION=192.0.2.7 50122 198.51.100.3 22\x00"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := LoginPort(p.root, 953); err != nil || got != 23456 {
		t.Fatalf("port %d, %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(p.root, "951", "environ"), []byte("HOME=/home/demo-user\x00"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoginPort(p.root, 953); err == nil {
		t.Fatal("a login without SSH_CONNECTION has no port")
	}
	p.add(800, 1, 300, "login", "/usr/bin/login")
	p.add(801, 800, 400, "bash", "/usr/bin/bash")
	if _, err := LoginPort(p.root, 801); !errors.Is(err, ErrNoSSHLogin) {
		t.Fatalf("console: %v", err)
	}
}
