package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-kit/sysservice"
)

func TestUserInstallationIsToldFromAHost(t *testing.T) {
	prod := selfUpdate
	t.Cleanup(func() { selfUpdate = prod })
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(base, "home")
	t.Setenv("HOME", home)
	selfUpdate.root = filepath.Join(base, "root")
	touch := func(path string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	install := func(prefix string, documents bool) string {
		exe := filepath.Join(prefix, "bin", programName)
		touch(exe)
		if documents {
			touch(filepath.Join(prefix, "share", "doc", programName, "LICENSE"))
		}
		return exe
	}
	paths := sysservice.InstallPaths(programName)
	system := install(filepath.Join(selfUpdate.root, "usr", "local"), true)
	inHome := install(filepath.Join(home, ".local"), true)
	elsewhere := install(filepath.Join(base, "opt"), true)
	plain := install(filepath.Join(base, "plain"), false)

	check := func(exe string, want bool) {
		t.Helper()
		selfUpdate.executable = func() (string, error) { return exe, nil }
		if got := userInstallation(); got != want {
			t.Errorf("%s: user installation %v, want %v", exe, got, want)
		}
		root, _, _, err := newRoot()
		if err != nil {
			t.Fatal(err)
		}
		uninstall, _, err := root.Find([]string{"uninstall"})
		if err != nil {
			t.Fatal(err)
		}
		if got := uninstall.Flags().Lookup("delete-vault") != nil; got != want {
			t.Errorf("%s: commands of a user installation %v, want %v", exe, got, want)
		}
	}
	check(system, false)
	check(plain, false)
	check(inHome, true)
	check(elsewhere, true)
	touch(filepath.Join(selfUpdate.root, paths.Unit))
	check(inHome, true)
	check(elsewhere, false)
}
