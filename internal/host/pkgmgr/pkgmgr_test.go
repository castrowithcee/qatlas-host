package pkgmgr

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"
	"testing/fstest"
	"time"
)

var now = time.Date(2025, 3, 10, 12, 0, 0, 0, time.UTC)

func testdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fakeEnv answers apt from the given outputs and reads files from a map instead of the host.
func fakeEnv(t *testing.T, osRelease, list, sim string, files fstest.MapFS) Env {
	t.Helper()
	if files == nil {
		files = fstest.MapFS{}
	}
	files["etc/os-release"] = &fstest.MapFile{Data: []byte(osRelease)}
	return Env{
		FS:  files,
		Now: func() time.Time { return now },
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			switch name {
			case "apt":
				return testdata(t, list), nil
			case "apt-get":
				return testdata(t, sim), nil
			}
			return nil, errors.New("unexpected command " + name)
		},
	}
}

const (
	ubuntuRelease = "NAME=\"Ubuntu\"\nID=ubuntu\nID_LIKE=debian\n"
	debianRelease = "PRETTY_NAME=\"Debian GNU/Linux 12\"\nID=debian\n"
)

func TestReadUbuntuOrdersSecurityFirstAndHeldLast(t *testing.T) {
	env := fakeEnv(t, ubuntuRelease, "ubuntu-list.txt", "ubuntu-sim.txt", fstest.MapFS{
		"var/lib/apt/periodic/update-success-stamp": &fstest.MapFile{ModTime: now.Add(-90 * time.Minute)},
	})
	o, err := Read(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	if !o.Supported || o.Backend != "apt" {
		t.Fatalf("overview = %+v", o)
	}
	want := []Update{
		{Package: "bash", Installed: "5.1-6ubuntu1", Available: "5.1-6ubuntu1.1", Security: true},
		{Package: "zlibexample", Installed: "1:1.2.11-1ubuntu2", Available: "1:1.2.11-1ubuntu3"},
		{Package: "libheld2", Installed: "3.0-1", Available: "3.0-2", Held: true, HeldReason: HeldKeptBack},
		{Package: "libphased1", Installed: "2.4-1ubuntu1", Available: "2.4-1ubuntu1.2", Held: true, HeldReason: HeldPhased},
	}
	if !reflect.DeepEqual(o.Updates, want) {
		t.Errorf("updates = %+v", o.Updates)
	}
	if o.ListAge != 90*time.Minute {
		t.Errorf("age = %v", o.ListAge)
	}
}

func TestReadDebianSecurityBeforeNormal(t *testing.T) {
	o, err := Read(context.Background(), fakeEnv(t, debianRelease, "debian-list.txt", "debian-sim.txt", nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Updates) != 2 || o.Updates[0].Package != "exampled" || !o.Updates[0].Security || o.Updates[1].Security || o.Updates[1].Held {
		t.Errorf("updates = %+v", o.Updates)
	}
}

func TestReadEmptyListAndMissingStamp(t *testing.T) {
	o, err := Read(context.Background(), fakeEnv(t, debianRelease, "empty-list.txt", "debian-sim.txt", nil))
	if err != nil {
		t.Fatal(err)
	}
	if !o.Supported || len(o.Updates) != 0 || o.Updates == nil {
		t.Errorf("updates = %#v", o.Updates)
	}
	if !o.ListUpdated.IsZero() || o.ListAge != 0 {
		t.Errorf("age should be unknown: %v %v", o.ListUpdated, o.ListAge)
	}
}

func TestListUpdatedFallsBackToListsDirectory(t *testing.T) {
	files := fstest.MapFS{"var/lib/apt/lists": &fstest.MapFile{Mode: 0o755 | 1<<31, ModTime: now.Add(-time.Hour)}}
	o, err := Read(context.Background(), fakeEnv(t, debianRelease, "empty-list.txt", "debian-sim.txt", files))
	if err != nil {
		t.Fatal(err)
	}
	if o.ListAge != time.Hour {
		t.Errorf("age = %v", o.ListAge)
	}
}

func TestReadWithoutBackendIsNotSupported(t *testing.T) {
	env := fakeEnv(t, "ID=arch\nID_LIKE=\"archlinux\"\n", "empty-list.txt", "debian-sim.txt", nil)
	env.Run = func(context.Context, string, ...string) ([]byte, error) {
		t.Fatal("no command expected")
		return nil, nil
	}
	o, err := Read(context.Background(), env)
	if err != nil || o.Supported || o.Backend != "" {
		t.Errorf("overview = %+v, err = %v", o, err)
	}
	if Detect(Env{FS: fstest.MapFS{}}) != nil {
		t.Error("a host without os-release has no backend")
	}
}

func TestDerivativeIsDetectedThroughIDLike(t *testing.T) {
	if Detect(fakeEnv(t, "ID=linuxmint\nID_LIKE=\"ubuntu debian\"\n", "empty-list.txt", "debian-sim.txt", nil)) == nil {
		t.Error("ID_LIKE ubuntu should select apt")
	}
}

func TestReadReportsCommandFailure(t *testing.T) {
	env := fakeEnv(t, debianRelease, "empty-list.txt", "debian-sim.txt", nil)
	env.Run = func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("boom") }
	if _, err := Read(context.Background(), env); err == nil {
		t.Error("want error")
	}
}

func TestRebootFileNamesPackages(t *testing.T) {
	files := fstest.MapFS{
		"run/reboot-required":      &fstest.MapFile{Data: []byte("*** System restart required ***\n")},
		"run/reboot-required.pkgs": &fstest.MapFile{Data: []byte("linux-image-example\nlinux-base-example\nlinux-image-example\n")},
	}
	o, err := Read(context.Background(), fakeEnv(t, ubuntuRelease, "empty-list.txt", "debian-sim.txt", files))
	if err != nil {
		t.Fatal(err)
	}
	want := Reboot{Required: true, Reason: "file", Packages: []string{"linux-base-example", "linux-image-example"}}
	if !reflect.DeepEqual(o.Reboot, want) {
		t.Errorf("reboot = %+v", o.Reboot)
	}
}

func TestRebootKernelComparison(t *testing.T) {
	kernels := func(running string, installed ...string) fstest.MapFS {
		files := fstest.MapFS{"proc/sys/kernel/osrelease": &fstest.MapFile{Data: []byte(running + "\n")}}
		for _, k := range installed {
			files["boot/vmlinuz-"+k] = &fstest.MapFile{}
		}
		return files
	}
	cases := []struct {
		name  string
		files fstest.MapFS
		want  bool
	}{
		{"newer installed", kernels("5.15.0-91-generic", "5.15.0-91-generic", "5.15.0-101-generic"), true},
		{"running is newest", kernels("5.15.0-101-generic", "5.15.0-91-generic", "5.15.0-101-generic"), false},
		{"other flavor is ignored", kernels("6.1.0-18-amd64", "6.1.0-18-amd64", "6.5.0-1-cloud-amd64x"), false},
		{"no boot directory", fstest.MapFS{"proc/sys/kernel/osrelease": &fstest.MapFile{Data: []byte("6.1.0-18-amd64")}}, false},
	}
	for _, c := range cases {
		o, err := Read(context.Background(), fakeEnv(t, debianRelease, "empty-list.txt", "debian-sim.txt", c.files))
		if err != nil {
			t.Fatal(err)
		}
		if o.Reboot.Required != c.want || (c.want && o.Reboot.Reason != "kernel") {
			t.Errorf("%s: reboot = %+v", c.name, o.Reboot)
		}
	}
}
