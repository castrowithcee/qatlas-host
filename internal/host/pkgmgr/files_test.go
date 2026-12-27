package pkgmgr

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"golang.org/x/sys/unix"
)

const (
	sumA = "0123456789abcdef0123456789abcdef"
	sumB = "fedcba9876543210fedcba9876543210"
)

func link(to string) *fstest.MapFile {
	return &fstest.MapFile{Mode: fs.ModeSymlink | 0o777, Data: []byte(to)}
}

func text(lines ...string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(strings.Join(lines, "\n") + "\n"), Mode: 0o644, ModTime: now}
}

// dpkgHost is an invented host with a merged /usr unless merged is false.
func dpkgHost(merged bool) fstest.MapFS {
	files := fstest.MapFS{
		"etc/os-release": text("ID=debian"),
		"var/lib/dpkg/info/demo-cron.list": text("/.", "/etc", "/etc/crontab", "/lib/systemd/system/cron.service",
			"/usr/lib/systemd/system/demo.service"),
		"var/lib/dpkg/info/demo-cron.md5sums":   text(sumA+"  lib/systemd/system/cron.service", "none  usr/lib/systemd/system/demo.service"),
		"var/lib/dpkg/info/demo-lib:amd64.list": text("/usr/lib/demo.so", "/usr/bin/tool"),
		"var/lib/dpkg/info/demo-other.list":     text("/usr/bin/tool"),
		"var/lib/dpkg/info/demo-cron.postinst": text("#!/bin/sh", "rm_conffile /etc/cron.daily/removed 1.0", "# writes /etc/cron.d/comment",
			"test -e /etc/cron.d/tested || true", "echo \"1 2 * * * root x\" > /etc/cron.d/random", "JOB=/etc/cron.d/variable",
			"install -m 644 /usr/share/demo /etc/systemd/system/made.service", "echo > /etc/cron.d/random-longer"),
		"var/lib/dpkg/info/evil name.list": text("/etc/evil"),
		"var/lib/dpkg/diversions":          text("/usr/bin/tool", "/usr/bin/tool.distrib", "demo-other", "/usr/lib/demo.so", "/usr/lib/demo.so.real", ":"),
		"var/lib/dpkg/status": text("Package: demo-cron", "Status: install ok installed", "Conffiles:", " /etc/crontab "+sumB,
			"Description: demo", " /etc/described "+sumA, "", "Package: demo-old", "Conffiles:", " /etc/crontab "+sumA+" obsolete",
			" /etc/cron.d/kept "+sumA+" obsolete", " /etc/cron.d/new newconffile"),
	}
	if merged {
		files["lib"] = link("usr/lib")
	}
	return files
}

func owners(t *testing.T, env Env, paths ...string) map[string]FileOwner {
	t.Helper()
	got, err := FileOwners(context.Background(), env, paths)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestDpkgFileOwners(t *testing.T) {
	want := map[string]FileOwner{
		"/etc/crontab":                         {Package: "demo-cron", MD5: sumB},
		"/usr/lib/systemd/system/cron.service": {Package: "demo-cron", MD5: sumA},
		"/lib/systemd/system/demo.service":     {Package: "demo-cron"},
		// A diversion moves the file of every package but the one that asked for it; that of the administrator every one.
		"/usr/bin/tool":                    {Package: "demo-other"},
		"/usr/bin/tool.distrib":            {Package: "demo-lib"},
		"/usr/lib/demo.so.real":            {Package: "demo-lib"},
		"/etc/cron.d/kept":                 {Package: "demo-old", MD5: sumA},
		"/etc/cron.d/new":                  {Package: "demo-old"},
		"/etc/cron.d/random":               {Package: "demo-cron", Generated: true},
		"/etc/cron.d/variable":             {Package: "demo-cron", Generated: true},
		"/etc/systemd/system/made.service": {Package: "demo-cron", Generated: true},
	}
	ask := []string{"/usr/lib/demo.so", "/etc/described", "/etc/evil", "/etc/cron.daily/removed", "/etc/cron.d/comment", "/etc/cron.d/tested",
		"/etc/cron.d/*", "/etc/cron.d/rand", "/etc/cron.d/x\n/etc/crontab", ""}
	for p := range want {
		ask = append(ask, p)
	}
	if got := owners(t, Env{FS: dpkgHost(true)}, ask...); !reflect.DeepEqual(got, want) {
		t.Errorf("owners = %+v\nwant %+v", got, want)
	}
}

func TestWithoutMergedUsrTheFoldersDiffer(t *testing.T) {
	got := owners(t, Env{FS: dpkgHost(false)}, "/usr/lib/systemd/system/cron.service", "/lib/systemd/system/cron.service", "/lib/systemd/system/demo.service")
	if len(got) != 1 || got["/lib/systemd/system/cron.service"].Package != "demo-cron" {
		t.Errorf("owners = %+v", got)
	}
}

func TestRpmFileOwners(t *testing.T) {
	sha := sumA + sumB
	var asked []string
	env := Env{FS: fstest.MapFS{"etc/os-release": text(`ID="rocky"`, `ID_LIKE="rhel centos fedora"`), "lib": link("usr/lib")},
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			asked = append([]string{name}, args...)
			return []byte("crontabs\t" + sha + "\t/etc/crontab\ndemo\t\t/etc/cron.d/link\ndemo\t" + sumA + "\t/lib/systemd/system/demo.service\n" +
				"other\t" + sha + "\t/lib/systemd/system/demo.service\n(none)\n-x\t\t/etc/odd\nthird\tabc\t/etc/third\n"), nil
		}}
	got := owners(t, env, "/etc/crontab", "/etc/cron.d/link", "/usr/lib/systemd/system/demo.service", "/etc/odd", "/etc/third", "/etc/none")
	want := map[string]FileOwner{"/etc/crontab": {Package: "crontabs", SHA256: sha}, "/etc/cron.d/link": {Package: "demo"},
		"/usr/lib/systemd/system/demo.service": {Package: "demo", MD5: sumA}, "/etc/third": {Package: "third"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("owners = %+v\nwant %+v", got, want)
	}
	if strings.Join(asked, " ") != "rpm -qa --queryformat "+rpmFiles {
		t.Errorf("ran %q", asked)
	}
	env.Run = func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("no database") }
	if _, err := FileOwners(context.Background(), env, []string{"/etc/crontab"}); err == nil {
		t.Error("a database that cannot be read must be an error, not a host without packages")
	}
}

func TestFileOwnersAreBounded(t *testing.T) {
	if _, err := FileOwners(context.Background(), Env{FS: dpkgHost(true)}, make([]string, maxOwnerPaths+1)); err == nil {
		t.Error("no limit")
	}
	if _, err := FileOwners(context.Background(), Env{FS: fstest.MapFS{}}, []string{"/etc/crontab"}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("without a package manager: %v", err)
	}
}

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
