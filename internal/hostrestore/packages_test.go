package hostrestore

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
)

func server(release string) pkgmgr.Env {
	return pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=debian\nVERSION_ID=\"" + release + "\"\n")}},
		Run: func(_ context.Context, _ string, args ...string) ([]byte, error) {
			if n := args[len(args)-1]; n != "curl" {
				return nil, errors.New("no packages found matching " + n)
			}
			return []byte("install ok installed\t1.0"), nil
		}}
}

func TestPackagesAndSelection(t *testing.T) {
	const file = "/etc/apt/sources.list.d/demo.list"
	old := hostdescription.Description{
		System: hostdescription.System{Distribution: &hostdescription.Distribution{ID: "debian", Version: "12"}},
		Software: hostdescription.Software{PackageManager: "apt", Sources: []pkgmgr.Source{{File: file}},
			Packages: []string{"curl", "htop", "cloud-init", "--reinstall", "bad\x1bname"}},
	}
	check := func(context.Context, []string) ([]hostchange.SourceCheck, error) {
		return []hostchange.SourceCheck{{File: file}}, nil
	}
	entries, err := Packages(context.Background(), old, server("13"), check)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"package:htop"}; !slices.Equal(Chosen(entries), want) {
		t.Errorf("chosen %q, want %q; the source of another release is left out", Chosen(entries), want)
	}
	for _, e := range entries {
		if e.State == Unusable && e.Reason == "" || e.Name == "bad\x1bname" {
			t.Errorf("%+v", e)
		}
	}
	chosen, err := Selection{Add: []string{"source:" + file}, Skip: []string{"package:htop"}}.Apply(entries)
	if err != nil || !slices.Equal(Chosen(chosen), []string{"source:" + file}) {
		t.Errorf("%q, %v", Chosen(chosen), err)
	}
	for _, s := range []Selection{{Add: []string{"package:cloud-init"}}, {Skip: []string{"package:none"}}} {
		if _, err := s.Apply(entries); err == nil {
			t.Errorf("%+v was taken", s)
		}
	}
	res := Results(chosen, []hostchange.RestoreOutcome{{ID: "source:" + file, Status: hostchange.RestoreApplied}})
	if res[0].Status != hostchange.RestoreApplied || res[1].Status != hostchange.RestorePresent || res[2].Reason != "left out by you" {
		t.Errorf("%+v", res)
	}

}

func TestPackagesOfAnotherPackageManager(t *testing.T) {
	old := hostdescription.Description{Software: hostdescription.Software{PackageManager: "dnf", Sources: []pkgmgr.Source{{File: "/etc/yum.repos.d/demo.repo"}},
		Packages: []string{"htop"}}}
	entries, err := Packages(context.Background(), old, server("13"), nil)
	if err != nil || len(entries) != 2 || len(Chosen(entries)) != 0 {
		t.Errorf("%+v, %v", entries, err)
	}
}
