package pkgmgr

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

const (
	rockyRelease  = "NAME=\"Rocky Linux\"\nID=\"rocky\"\nID_LIKE=\"rhel centos fedora\"\nVERSION_ID=\"9.4\"\n"
	almaRelease   = "ID=\"almalinux\"\nID_LIKE=\"rhel centos fedora\"\n"
	fedoraRelease = "ID=fedora\n"
)

type exitErr struct{ code int }

func (e exitErr) Error() string { return "dnf: exit status " + string(rune('0'+e.code)) }
func (e exitErr) ExitCode() int { return e.code }

// dnfEnv answers dnf and rpm from the testdata files with the given prefix ("rocky9" or "rocky10") and reads
// files from files. reboot is the answer of needs-restarting.
func dnfEnv(t *testing.T, prefix string, files fstest.MapFS, reboot error) Env {
	t.Helper()
	if files == nil {
		files = fstest.MapFS{}
	}
	files["etc/os-release"] = &fstest.MapFile{Data: []byte(rockyRelease)}
	return Env{
		FS:  files,
		Now: func() time.Time { return now },
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			joined := strings.Join(args, " ")
			switch {
			case name == "rpm":
				return testdata(t, prefix+"-installed.txt"), nil
			case name == "dnf" && strings.Contains(joined, "--cacheonly") && strings.Contains(joined, "repoquery --upgrades"):
				return testdata(t, prefix+"-upgrades.txt"), nil
			case name == "dnf" && strings.Contains(joined, "--cacheonly") && strings.Contains(joined, "updateinfo list --security"):
				return testdata(t, prefix+"-security.txt"), nil
			case name == "dnf" && joined == "needs-restarting -r":
				return nil, reboot
			}
			return nil, errors.New("unexpected command " + name + " " + joined)
		},
	}
}

func TestDetectDnfFamily(t *testing.T) {
	for osr, want := range map[string]string{rockyRelease: "dnf", almaRelease: "dnf", fedoraRelease: "dnf", ubuntuRelease: "apt", "ID=arch\n": ""} {
		be := Detect(fakeEnv(t, osr, "empty-list.txt", "empty-list.txt", nil))
		got := ""
		if be != nil {
			got = be.Name()
		}
		if got != want {
			t.Errorf("%q: backend %q, want %q", osr, got, want)
		}
	}
}

func TestReadDnf4And5(t *testing.T) {
	for _, c := range []struct {
		prefix string
		want   []Update
	}{
		{"rocky9", []Update{
			{Package: "openssl", Installed: "1:3.0.7-27.el9", Available: "1:3.0.7-28.el9_4", Security: true},
			{Package: "openssl-libs", Installed: "1:3.0.7-27.el9", Available: "1:3.0.7-28.el9_4", Security: true},
			{Package: "python3", Installed: "3.9.18-3.el9_4", Available: "3.9.18-3.el9_4.1", Security: true},
			{Package: "python3-libs", Installed: "3.9.18-3.el9_4", Available: "3.9.18-3.el9_4.1", Security: true},
			{Package: "Demo_Tool", Installed: "2.0-1.el9", Available: "2.1-1.el9"},
			{Package: "kernel-core", Installed: "5.14.0-427.13.1.el9_4", Available: "5.14.0-427.28.1.el9_4"},
		}},
		{"rocky10", []Update{
			{Package: "openssl", Installed: "1:3.2.2-5.el10", Available: "1:3.2.2-6.el10", Security: true},
			{Package: "openssl-libs", Installed: "1:3.2.2-5.el10", Available: "1:3.2.2-6.el10", Security: true},
			{Package: "Demo_Tool", Installed: "2.0-1.el10", Available: "2.1-1.el10"},
			{Package: "bash", Installed: "5.2.26-3.el10", Available: "5.2.26-4.el10"},
		}},
	} {
		env := dnfEnv(t, c.prefix, fstest.MapFS{
			"var/cache/dnf/baseos-1a2b3c/repodata/repomd.xml":    &fstest.MapFile{ModTime: now.Add(-48 * time.Hour)},
			"var/cache/dnf/appstream-4d5e6f/repodata/repomd.xml": &fstest.MapFile{ModTime: now.Add(-3 * time.Hour)},
		}, nil)
		o, err := Read(context.Background(), env)
		if err != nil {
			t.Fatal(c.prefix, err)
		}
		if !o.Supported || o.Backend != "dnf" || !reflect.DeepEqual(o.Updates, c.want) {
			t.Errorf("%s: %+v", c.prefix, o)
		}
		if o.ListAge != 3*time.Hour {
			t.Errorf("%s: age %v", c.prefix, o.ListAge)
		}
	}
}

func TestDnf5CacheDirAgeAndNoCache(t *testing.T) {
	env := dnfEnv(t, "rocky10", fstest.MapFS{"var/cache/libdnf5/baseos-aa11/repodata/repomd.xml": &fstest.MapFile{ModTime: now.Add(-time.Hour)}}, nil)
	if got := (dnf{}).ListUpdated(env); !got.Equal(now.Add(-time.Hour)) {
		t.Errorf("%v", got)
	}
	if got := (dnf{}).ListUpdated(dnfEnv(t, "rocky9", nil, nil)); !got.IsZero() {
		t.Errorf("%v", got)
	}
}

func TestDnfReboot(t *testing.T) {
	kernels := func(running string, installed ...string) fstest.MapFS {
		f := fstest.MapFS{"proc/sys/kernel/osrelease": &fstest.MapFile{Data: []byte(running + "\n")}}
		for _, k := range installed {
			f["boot/vmlinuz-"+k] = &fstest.MapFile{}
		}
		return f
	}
	run, newer := "5.14.0-427.13.1.el9_4.x86_64", "5.14.0-427.28.1.el9_4.x86_64"
	for name, c := range map[string]struct {
		files fstest.MapFS
		err   error
		want  Reboot
		fail  bool
	}{
		"not needed":              {nil, nil, Reboot{}, false},
		"needed":                  {nil, exitErr{1}, Reboot{Required: true, Reason: "file"}, false},
		"plugin missing, dnf4":    {kernels(run, run, newer), errors.New("dnf: exit status 1: No such command: needs-restarting"), Reboot{Required: true, Reason: "kernel"}, false},
		"plugin missing, dnf5":    {kernels(run, run, newer), errors.New(`dnf: exit status 1: Unknown argument "needs-restarting" for command "dnf5"`), Reboot{Required: true, Reason: "kernel"}, false},
		"plugin missing, current": {kernels(newer, run, newer, "0-rescue-0123abcd"), errors.New("dnf: exit status 1: No such command: needs-restarting"), Reboot{}, false},
		"debug kernel ignored":    {kernels(run, run, newer+"+debug"), errors.New("No such command"), Reboot{}, false},
		"real failure":            {nil, errors.New("dnf: exit status 2: boom"), Reboot{}, true},
	} {
		got, err := (dnf{}).Reboot(dnfEnv(t, "rocky9", c.files, c.err))
		if (err != nil) != c.fail || (!c.fail && !reflect.DeepEqual(got, c.want)) {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

func TestDnfInstalledReadsRpm(t *testing.T) {
	env := dnfEnv(t, "rocky9", nil, nil)
	got, err := Installed(context.Background(), env, []string{"bash", "Demo_Tool", "zlib-ng-compat", "absent"})
	want := map[string]string{"bash": "5.1.8-9.el9", "Demo_Tool": "2.0-1.el9", "zlib-ng-compat": "2.1.6-2.el9"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, %v", got, err)
	}
	if _, err := Installed(context.Background(), env, []string{"--x"}); err == nil {
		t.Fatal("an option-like name was accepted")
	}
}

func TestDnfCommandLines(t *testing.T) {
	env := dnfEnv(t, "rocky9", nil, nil)
	pkgs := []string{"Demo_Tool", "openssl"}
	for op, want := range map[Operation][]string{
		OpRefresh:         {"dnf", "-y", "--refresh", "makecache"},
		OpUpgradeAll:      {"dnf", "-y", "upgrade"},
		OpUpgradeSecurity: {"dnf", "-y", "upgrade", "Demo_Tool", "openssl"},
		OpInstall:         {"dnf", "-y", "install", "Demo_Tool", "openssl"},
		OpRemove:          {"dnf", "-y", "--setopt=clean_requirements_on_remove=0", "remove", "Demo_Tool", "openssl"},
	} {
		p := pkgs
		if !op.needsPackages() {
			p = nil
		}
		backend, argv, err := Commands(env, op, p)
		if err != nil || backend != "dnf" || !reflect.DeepEqual(argv, [][]string{want}) {
			t.Errorf("%s: %q %v", op, argv, err)
		}
	}
	for _, bad := range []string{"-x", "--allowerasing", "a b", "a\nb", "@group", "a*", ""} {
		if _, _, err := Commands(env, OpInstall, []string{bad}); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, _, err := Commands(env, OpUpgradeAll, []string{"x"}); err == nil {
		t.Error("upgrade took packages")
	}
}

func TestDebianStillRefusesRpmNames(t *testing.T) {
	env := fakeEnv(t, debianRelease, "ubuntu-list.txt", "ubuntu-sim.txt", nil)
	if _, _, err := Commands(env, OpInstall, []string{"Demo_Tool"}); err == nil {
		t.Fatal("apt accepted an RPM name")
	}
	if ValidPackage("Demo_Tool") != nil || ValidPackage("-x") == nil {
		t.Fatal("ValidPackage must take the widest form and refuse a dash")
	}
}

func TestReadDnfWithoutACacheNamesTheSource(t *testing.T) {
	// The messages of dnf 4.14 (release 9) and 4.20 (release 10), and the form of dnf5.
	for msg, want := range map[string]string{
		"Error: Cache-only enabled but no cache for 'baseos'":                        "baseos",
		"Error: Cache-only enabled but no cache for 'qhost-epel'":                    "qhost-epel",
		`Cache-only enabled but no cache for repository "updates"`:                   "updates",
		"Error: Failed to download metadata for repo 'baseos': Cannot prepare cache": "",
	} {
		for _, failing := range []string{"repoquery --upgrades", "updateinfo list --security"} {
			env := dnfEnv(t, "rocky9", nil, exitErr{1})
			read := env.Run
			env.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
				if name == "dnf" && strings.Contains(strings.Join(args, " "), failing) {
					return nil, errors.New("dnf: exit status 1: " + msg)
				}
				return read(ctx, name, args...)
			}
			o, err := Read(context.Background(), env)
			var noList *NoListError
			switch {
			case want == "":
				if err == nil || errors.As(err, &noList) {
					t.Errorf("%s, %q: %v, want the error of dnf", failing, msg, err)
				}
			case !errors.As(err, &noList) || noList.Source != want:
				t.Errorf("%s, %q: %v, want the source %s", failing, msg, err, want)
			case !o.Supported || o.Backend != "dnf" || len(o.Updates) != 0 || !o.Reboot.Required:
				t.Errorf("%s: the overview beside the missing list is %+v", failing, o)
			}
		}
	}
}
