package pkgmgr

import (
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

func TestAReaderOfTheDatabaseDoesNotCountAsAChange(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/lock", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(dir+"/lock", os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := unix.FcntlFlock(f.Fd(), unix.F_OFD_SETLK, &unix.Flock_t{Type: unix.F_RDLCK}); err != nil {
		t.Fatal(err)
	}
	if held, err := lockHeld(os.DirFS(dir), "lock"); held || err != nil {
		t.Errorf("held %v, %v", held, err)
	}
}
