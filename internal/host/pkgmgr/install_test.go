package pkgmgr

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestInstallAndRemoveCommandLines(t *testing.T) {
	env := fakeEnv(t, debianRelease, "ubuntu-list.txt", "ubuntu-sim.txt", nil)
	prefix := []string{"env", "DEBIAN_FRONTEND=noninteractive", "NEEDRESTART_MODE=a", "apt-get", "-o", "DPkg::Lock::Timeout=600",
		"-y", "-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold"}
	for op, tail := range map[Operation][]string{
		OpInstall: {"install", "--no-upgrade", "--", "demo-tool", "demo-extra"},
		OpRemove:  {"remove", "--", "demo-tool", "demo-extra"},
	} {
		_, argv, err := Commands(env, op, []string{"demo-tool", "demo-extra"})
		if err != nil {
			t.Fatal(err)
		}
		if want := [][]string{append(append([]string{}, prefix...), tail...)}; !reflect.DeepEqual(argv, want) {
			t.Errorf("%s: %q, want %q", op, argv, want)
		}
	}
}

func TestInstallRefusesNoPackagesAndOptionLikeNames(t *testing.T) {
	env := fakeEnv(t, debianRelease, "ubuntu-list.txt", "ubuntu-sim.txt", nil)
	for _, op := range []Operation{OpInstall, OpRemove} {
		if _, _, err := Commands(env, op, nil); err == nil {
			t.Errorf("%s without packages was accepted", op)
		}
		for _, bad := range []string{"-oAPT::Foo=1", "--purge", "a b", "Upper", ""} {
			if _, _, err := Commands(env, op, []string{bad}); err == nil {
				t.Errorf("%s accepted %q", op, bad)
			}
		}
	}
}

func TestInstalledReadsTheDpkgState(t *testing.T) {
	env := fakeEnv(t, debianRelease, "ubuntu-list.txt", "ubuntu-sim.txt", nil)
	env.Run = func(_ context.Context, name string, args ...string) ([]byte, error) {
		pkg := args[len(args)-1]
		switch pkg {
		case "present":
			return []byte("install ok installed\t1.2-3"), nil
		case "leftover":
			return []byte("deinstall ok config-files\t1.0"), nil
		case "broken":
			return nil, errors.New("dpkg-query: exit status 2: boom")
		}
		return nil, errors.New("dpkg-query: exit status 1: dpkg-query: no packages found matching " + pkg)
	}
	got, err := Installed(context.Background(), env, []string{"present", "leftover", "absent"})
	if err != nil || !reflect.DeepEqual(got, map[string]string{"present": "1.2-3"}) {
		t.Fatalf("%v, %v", got, err)
	}
	if _, err := Installed(context.Background(), env, []string{"broken"}); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("a real failure must surface: %v", err)
	}
	if _, err := Installed(context.Background(), env, []string{"--x"}); err == nil {
		t.Fatal("an option-like name was accepted")
	}
}
