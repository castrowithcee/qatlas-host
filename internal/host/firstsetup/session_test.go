package firstsetup

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const testBoot = 1900000000

// procTree is an invented proc tree. Each process has a stat with its parent and start in clock ticks, a status with
// its UID and a link exe.
type procTree struct {
	t    *testing.T
	root string
}

func newProcTree(t *testing.T) *procTree {
	t.Helper()
	p := &procTree{t: t, root: t.TempDir()}
	if err := os.WriteFile(filepath.Join(p.root, "stat"), []byte(fmt.Sprintf("cpu  1 2 3\nbtime %d\n", testBoot)), 0o644); err != nil {
		t.Fatal(err)
	}
	p.add(1, 0, 10, 0, "/usr/lib/systemd/systemd")
	return p
}

func (p *procTree) add(pid, ppid int, ticks int64, uid int, exe string) {
	p.t.Helper()
	dir := filepath.Join(p.root, strconv.Itoa(pid))
	if err := os.Mkdir(dir, 0o755); err != nil {
		p.t.Fatal(err)
	}
	stat := fmt.Sprintf("%d (demo) S %d %d 0 0 -1 4194560 1 0 0 0 0 0 0 0 20 0 1 0 %d 1000 100\n", pid, ppid, pid, ticks)
	status := fmt.Sprintf("Name:\tdemo\nUid:\t%d\t%d\t%d\t%d\n", uid, uid, uid, uid)
	for name, data := range map[string]string{"stat": stat, "status": status} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			p.t.Fatal(err)
		}
	}
	if err := os.Symlink(exe, filepath.Join(dir, "exe")); err != nil {
		p.t.Fatal(err)
	}
}

func TestNewSession(t *testing.T) {
	p := newProcTree(t)
	since := time.Unix(testBoot, 0).Add(100 * time.Second)
	ticks := func(sec int) int64 { return int64(sec) * 100 }

	// An old login of the admin, the privileged sshd of a new one (root) and a new login of another user.
	p.add(100, 1, ticks(50), 0, "/usr/sbin/sshd")
	p.add(101, 100, ticks(50), 1000, "/usr/lib/openssh/sshd-session")
	p.add(102, 101, ticks(51), 1000, "/bin/bash")
	p.add(200, 1, ticks(150), 0, "/usr/sbin/sshd")
	p.add(300, 1, ticks(160), 0, "/usr/sbin/sshd")
	p.add(301, 300, ticks(160), 1001, "/usr/lib/openssh/sshd-session")
	// A shell that outlives its login in tmux has no sshd above it.
	p.add(400, 1, ticks(170), 1000, "/usr/bin/tmux")

	got, err := NewSession(p.root, 1000, since)
	if err != nil || got {
		t.Fatalf("no new login of the admin yet: %v %v", got, err)
	}
	p.add(500, 1, ticks(180), 0, "/usr/sbin/sshd")
	p.add(501, 500, ticks(180), 1000, "/usr/lib/openssh/sshd-session")
	if got, err := NewSession(p.root, 1000, since); err != nil || !got {
		t.Fatalf("new login: %v %v", got, err)
	}
	if got, _ := NewSession(p.root, 1000, since.Add(100*time.Second)); got {
		t.Error("a login before the time counted")
	}
}

func TestNewSessionNeedsAProcTree(t *testing.T) {
	if _, err := NewSession(filepath.Join(t.TempDir(), "missing"), 1000, time.Now()); err == nil {
		t.Fatal("a missing proc tree is no answer")
	}
}

func TestRootKeys(t *testing.T) {
	dir := t.TempDir()
	if keys, skipped, err := RootKeys(dir); err != nil || keys != nil || skipped != 0 {
		t.Fatalf("missing file: %v %d %v", keys, skipped, err)
	}
	plain, withOptions := demoKey(t, "provider"), demoKey(t, "restricted")
	content := "# provider\n\n" + plain + "\ncommand=\"/bin/true\" " + withOptions + "\nnot a key\n"
	if err := os.MkdirAll(filepath.Join(dir, "root", ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "root", ".ssh", "authorized_keys")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	keys, skipped, err := RootKeys(dir)
	if err != nil || len(keys) != 1 || keys[0].Line != plain || skipped != 2 || !strings.HasPrefix(keys[0].Fingerprint, "SHA256:") {
		t.Fatalf("%+v %d %v", keys, skipped, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/passwd", path); err != nil {
		t.Fatal(err)
	}
	if _, _, err := RootKeys(dir); err == nil {
		t.Error("a link was followed")
	}
}
