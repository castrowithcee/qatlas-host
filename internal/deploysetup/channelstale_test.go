package deploysetup

import (
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// staleChannel builds a channel directory below a temporary root with a socket and a lock. The files belong to
// the test user, so each test says through Foreign whether that user counts as another one.
func staleChannel(t *testing.T, foreign bool) (Host, string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "run", "qhost-deploy")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", filepath.Join(dir, "control.sock"))
	if err != nil {
		t.Fatal(err)
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	_ = ln.Close()
	if err := os.WriteFile(filepath.Join(dir, "control.sock.lock"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return Host{Root: root, Foreign: func(uint32) bool { return foreign }}, dir
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func TestRemoveStaleChannelDeletesTheForeignSocketAndLock(t *testing.T) {
	h, dir := staleChannel(t, true)
	names, err := h.StaleChannelFiles()
	if err != nil || !slices.Equal(names, []string{"control.sock", "control.sock.lock"}) {
		t.Fatalf("names %v, err %v", names, err)
	}
	if exists(filepath.Join(dir, "control.sock")) == false {
		t.Fatal("the read removed the socket")
	}
	if err := h.RemoveStaleChannel(); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(dir, "control.sock")) || exists(filepath.Join(dir, "control.sock.lock")) {
		t.Fatal("the files stay")
	}
	if err := h.RemoveStaleChannel(); err != nil {
		t.Fatalf("a second run: %v", err)
	}
}

func TestRemoveStaleChannelKeepsFilesOfTheService(t *testing.T) {
	h, dir := staleChannel(t, false)
	if err := h.RemoveStaleChannel(); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(dir, "control.sock")) || !exists(filepath.Join(dir, "control.sock.lock")) {
		t.Fatal("files of the service were removed")
	}
}

func TestRemoveStaleChannelKeepsAHeldLock(t *testing.T) {
	h, dir := staleChannel(t, true)
	f, err := os.Open(filepath.Join(dir, "control.sock.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if err := h.RemoveStaleChannel(); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(dir, "control.sock")) || !exists(filepath.Join(dir, "control.sock.lock")) {
		t.Fatal("a held lock or its socket was removed")
	}
	if names, _ := h.StaleChannelFiles(); len(names) != 0 {
		t.Fatalf("names %v", names)
	}
}

func TestRemoveStaleChannelFollowsNoLink(t *testing.T) {
	h, dir := staleChannel(t, true)
	outside := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(dir, "control.sock.lock")
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, lock); err != nil {
		t.Fatal(err)
	}
	if err := h.RemoveStaleChannel(); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(outside); string(got) != "keep" || !exists(lock) {
		t.Fatalf("link target %q, link present %v", got, exists(lock))
	}

	// A link in place of the channel directory is not entered either.
	root := t.TempDir()
	real := t.TempDir()
	if err := os.WriteFile(filepath.Join(real, "control.sock.lock"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "run"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(root, "run", "qhost-deploy")); err != nil {
		t.Fatal(err)
	}
	h2 := Host{Root: root, Foreign: func(uint32) bool { return true }}
	_ = h2.RemoveStaleChannel()
	if !exists(filepath.Join(real, "control.sock.lock")) {
		t.Fatal("the linked directory was entered")
	}
}

func TestPlanRemovesTheStaleChannelFilesAsAStep(t *testing.T) {
	f := setUpHost(t)
	dir := filepath.Join(f.host.Root, "run", "qhost-deploy")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(dir, "control.sock.lock")
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f.channel.uid = os.Geteuid()
	f.host.Foreign = func(uint32) bool { return true }
	got := planCommands(t, f)
	if len(got) == 0 || !strings.HasPrefix(got[len(got)-1], "rm /run/qhost-deploy/control.sock.lock") {
		t.Fatalf("plan %v", got)
	}
}
