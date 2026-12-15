package sudolink

import (
	"os"
	"path/filepath"
	"testing"
)

func host(t *testing.T, osRelease string) string {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"etc", "usr/bin"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "etc/os-release"), []byte(osRelease), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestWantedOnlyOnTheRHELFamily(t *testing.T) {
	for release, want := range map[string]bool{
		"ID=\"rocky\"\nID_LIKE=\"rhel centos fedora\"\n": true, "ID=\"rhel\"\n": true,
		"ID=debian\n": false, "ID=ubuntu\nID_LIKE=debian\n": false, "": false,
	} {
		if got := Wanted(host(t, release)); got != want {
			t.Errorf("Wanted(%q) = %v, want %v", release, got, want)
		}
	}
	if Wanted(t.TempDir()) {
		t.Error("a host without os-release wants the link")
	}
}

func TestEnsureMakesTheLinkOnceAndRemoveTakesIt(t *testing.T) {
	root := host(t, "ID=rocky\n")
	for range 2 {
		if state, err := Ensure(root); err != nil || state != Present {
			t.Fatalf("Ensure = %v, %v", state, err)
		}
	}
	if got, err := os.Readlink(filepath.Join(root, Path)); err != nil || got != Target {
		t.Fatalf("link = %q, %v", got, err)
	}
	if err := Remove(root); err != nil {
		t.Fatal(err)
	}
	if state, err := Check(root); err != nil || state != Missing {
		t.Fatalf("after Remove: %v, %v", state, err)
	}
}

func TestAForeignFileOrLinkStays(t *testing.T) {
	for name, put := range map[string]func(p string) error{
		"file": func(p string) error { return os.WriteFile(p, []byte("other"), 0o755) },
		"link": func(p string) error { return os.Symlink("/opt/other/qhost", p) },
	} {
		t.Run(name, func(t *testing.T) {
			root := host(t, "ID=rocky\n")
			p := filepath.Join(root, Path)
			if err := put(p); err != nil {
				t.Fatal(err)
			}
			before, _ := os.Lstat(p)
			if state, err := Ensure(root); err != nil || state != Foreign {
				t.Fatalf("Ensure = %v, %v", state, err)
			}
			if err := Remove(root); err != nil {
				t.Fatal(err)
			}
			if after, err := os.Lstat(p); err != nil || !os.SameFile(before, after) {
				t.Fatalf("the foreign %s was changed: %v", name, err)
			}
		})
	}
}
