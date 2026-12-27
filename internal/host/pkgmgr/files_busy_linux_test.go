package pkgmgr

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestFileDatabaseSeesARunningPackageManager(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{"etc/os-release": "ID=debian\n", "var/lib/dpkg/status": "", "var/lib/dpkg/lock-frontend": ""} {
		p := filepath.Join(dir, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(content), 0o600), os.Chtimes(p, now, now)); err != nil {
			t.Fatal(err)
		}
	}
	env := Env{FS: os.DirFS(dir)}
	if busy, changed, err := FileDatabase(env); busy || err != nil || !changed.Equal(now) {
		t.Fatalf("busy %v, changed %v, %v", busy, changed, err)
	}
	f, err := os.OpenFile(filepath.Join(dir, "var/lib/dpkg/lock-frontend"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	// A lock of the open file counts as another holder also within this process.
	if err := unix.FcntlFlock(f.Fd(), unix.F_OFD_SETLK, &unix.Flock_t{Type: unix.F_WRLCK}); err != nil {
		t.Fatal(err)
	}
	if busy, _, err := FileDatabase(env); !busy || err != nil {
		t.Errorf("busy %v, %v while the lock is held", busy, err)
	}
}
