package nofollow

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestStatAndReadlinkDescribeTheEntryItself(t *testing.T) {
	f := newFixture(t)
	if err := os.Chmod(filepath.Join(f.root, "stack"), 0o750|fs.ModeSetgid); err != nil {
		t.Fatal(err)
	}
	f.link(t, "../../outside/target", filepath.Join(f.root, "stack", "link"))
	d, err := Open(f.root, "stack")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	info, err := d.Stat()
	if err != nil || info.Sys().(*syscall.Stat_t).Mode&0o7777 != 0o2750 {
		t.Errorf("%v, %v", info, err)
	}
	if to, err := d.Readlink("link"); err != nil || to != "../../outside/target" {
		t.Errorf("%q, %v", to, err)
	}
	if _, err := d.Readlink("../stack/link"); err == nil {
		t.Error("a path in place of a name: accepted")
	}
}
