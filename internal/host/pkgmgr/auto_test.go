package pkgmgr

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

func TestOnCalendar(t *testing.T) {
	for name, tc := range map[string]struct {
		days  []string
		start int
		zone  string
		want  string
	}{
		"every day, local":    {[]string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}, 3 * 60, "local", "*-*-* 03:00:00"},
		"some days in order":  {[]string{"sat", "mon"}, 4*60 + 30, "", "Mon,Sat *-*-* 04:30:00"},
		"zone ends the value": {[]string{"wed"}, 2 * 60, "Europe/Berlin", "Wed *-*-* 02:00:00 Europe/Berlin"},
	} {
		got, err := OnCalendar(tc.days, tc.start, tc.zone)
		if err != nil || got != tc.want {
			t.Errorf("%s: %q, %v; want %q", name, got, err, tc.want)
		}
	}
	for name, tc := range map[string]struct {
		days  []string
		start int
		zone  string
	}{
		"no day":      {nil, 0, ""},
		"unknown day": {[]string{"funday"}, 0, ""},
		"repeated":    {[]string{"mon", "mon"}, 0, ""},
		"bad time":    {[]string{"mon"}, 24 * 60, ""},
		"zone text":   {[]string{"mon"}, 0, "UTC\nExecStart=/bin/sh"},
	} {
		if got, err := OnCalendar(tc.days, tc.start, tc.zone); err == nil {
			t.Errorf("%s: accepted as %q", name, got)
		}
	}
}

func TestSameCalendarReadsRangesLikeSystemd(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		same bool
	}{
		{"Mon,Tue,Wed,Thu,Fri *-*-* 03:00:00", "Mon..Fri *-*-* 03:00:00", true},
		{"Sat,Sun,Mon *-*-* 03:00:00 UTC", "Sat..Mon *-*-* 03:00:00 UTC", true},
		{"Mon,Tue,Wed,Thu,Fri,Sat,Sun *-*-* 03:00:00", "*-*-* 03:00:00", true},
		{"Mon *-*-* 03:00:00", "Tue *-*-* 03:00:00", false},
		{"Mon *-*-* 03:00:00", "Mon *-*-* 03:01:00", false},
		{"Mon *-*-* 03:00:00 UTC", "Mon *-*-* 03:00:00", false},
	} {
		if got := SameCalendar(tc.a, tc.b); got != tc.same {
			t.Errorf("%q vs %q = %v", tc.a, tc.b, got)
		}
	}
	out := "TimersCalendar={ OnCalendar=Mon..Fri *-*-* 03:00:00 ; next_elapse=Tue 2030-01-01 03:00:00 UTC }\n"
	if got := TimersCalendar(out); len(got) != 1 || got[0] != "Mon..Fri *-*-* 03:00:00" {
		t.Errorf("TimersCalendar = %q", got)
	}
}

func TestAptAutoFilesPerSelection(t *testing.T) {
	spec := apt{}.AutoSpec()
	for name, tc := range map[string]struct {
		set                  AutoSettings
		wantRegular, wantRbt bool
	}{
		"security":        {AutoSettings{SelectSecurity, false}, false, false},
		"all":             {AutoSettings{SelectAll, false}, true, false},
		"security reboot": {AutoSettings{SelectSecurity, true}, false, true},
		"all reboot":      {AutoSettings{SelectAll, true}, true, true},
	} {
		files := spec.Files(tc.set, "Mon *-*-* 03:00:00")
		if len(files) != 3 {
			t.Fatalf("%s: %d files", name, len(files))
		}
		conf := files[0].Content
		if files[0].Path != "/etc/apt/apt.conf.d/52qhost-unattended-upgrades" ||
			!strings.Contains(conf, `APT::Periodic::Unattended-Upgrade "1";`) ||
			!strings.Contains(conf, "-security\";") ||
			strings.Contains(conf, "-updates") != tc.wantRegular ||
			strings.Contains(conf, `Automatic-Reboot "true"`) != tc.wantRbt ||
			strings.Contains(conf, `Automatic-Reboot-Time "now"`) != tc.wantRbt ||
			strings.Contains(conf, `Automatic-Reboot "false"`) == tc.wantRbt {
			t.Errorf("%s: apt file\n%s", name, conf)
		}
		if got := files[1]; got.Path != "/etc/systemd/system/apt-daily-upgrade.timer.d/50-qhost.conf" ||
			!strings.Contains(got.Content, "[Timer]\nOnCalendar=\nOnCalendar=Mon *-*-* 03:00:00\nRandomizedDelaySec=0\nPersistent=false\n") {
			t.Errorf("%s: timer drop-in %+v", name, got)
		}
		if got := files[2]; got.Path != "/etc/systemd/system/apt-daily-upgrade.service.d/50-qhost.conf" ||
			!strings.Contains(got.Content, "Wants=qhost-heavy-turn@host-update.service\nAfter=qhost-heavy-turn@host-update.service\n") {
			t.Errorf("%s: service drop-in %+v", name, got)
		}
	}
}

func autoEnv(files fstest.MapFS, timers map[string]string) Env {
	files["etc/os-release"] = &fstest.MapFile{Data: []byte(debianRelease)}
	return Env{FS: files, Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name != "systemctl" {
			return nil, errors.New("unexpected command " + name)
		}
		return []byte(timers[args[len(args)-1]]), nil
	}}
}

const (
	dpkgInstalled = "Package: other\nStatus: install ok installed\n\nPackage: unattended-upgrades\nStatus: install ok installed\n"
	dpkgRemoved   = "Package: unattended-upgrades\nStatus: deinstall ok config-files\n"
)

func TestReadAutoShowsWhatIsThere(t *testing.T) {
	env := autoEnv(fstest.MapFS{
		"var/lib/dpkg/status":                      {Data: []byte(dpkgInstalled)},
		"etc/apt/apt.conf.d/20auto-upgrades":       {Data: []byte("APT::Periodic::Update-Package-Lists \"1\";\n// APT::Periodic::Unattended-Upgrade \"0\";\nAPT::Periodic::Unattended-Upgrade \"1\";\n")},
		"etc/apt/apt.conf.d/50unattended-upgrades": {Data: []byte("// package file\n")},
	}, map[string]string{
		"apt-daily.timer":         "ActiveState=active\nUnitFileState=enabled\n",
		"apt-daily-upgrade.timer": "ActiveState=active\nUnitFileState=enabled\n",
	})
	a, err := ReadAuto(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	if !a.Supported || a.Backend != "apt" || !a.Installed || !a.PackageConfig || a.Own != nil || a.OwnTimer || !a.Active ||
		a.Periodic["Unattended-Upgrade"] != "1" || a.Periodic["Update-Package-Lists"] != "1" ||
		len(a.Timers) != 2 || a.Timers[1] != (TimerState{"apt-daily-upgrade.timer", "active", "enabled"}) {
		t.Fatalf("%+v", a)
	}
}

func TestReadAutoReadsTheOwnFile(t *testing.T) {
	spec := apt{}.AutoSpec()
	conf := spec.Files(AutoSettings{SelectAll, true}, "*-*-* 03:00:00")
	env := autoEnv(fstest.MapFS{
		"var/lib/dpkg/status":                                        {Data: []byte(dpkgInstalled)},
		"etc/apt/apt.conf.d/20auto-upgrades":                         {Data: []byte("APT::Periodic::Unattended-Upgrade \"0\";\n")},
		"etc/apt/apt.conf.d/52qhost-unattended-upgrades":             {Data: []byte(conf[0].Content)},
		"etc/systemd/system/apt-daily-upgrade.timer.d/50-qhost.conf": {Data: []byte(conf[1].Content)},
	}, map[string]string{"apt-daily-upgrade.timer": "ActiveState=inactive\nUnitFileState=disabled\n"})
	a, err := ReadAuto(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	if a.Own == nil || *a.Own != (AutoSettings{SelectAll, true}) || !a.OwnTimer || a.Periodic["Unattended-Upgrade"] != "1" || a.Active {
		t.Fatalf("%+v", a)
	}
}

func TestReadAutoWithoutPackageOrBackend(t *testing.T) {
	env := autoEnv(fstest.MapFS{"var/lib/dpkg/status": {Data: []byte(dpkgRemoved)}}, nil)
	if a, err := ReadAuto(context.Background(), env); err != nil || a.Installed || a.Active || !a.Supported {
		t.Fatalf("%+v, %v", a, err)
	}
	for _, osr := range []string{"ID=arch\n"} {
		env.FS = fstest.MapFS{"etc/os-release": {Data: []byte(osr)}}
		if a, err := ReadAuto(context.Background(), env); err != nil || a.Supported {
			t.Fatalf("%s: %+v, %v", osr, a, err)
		}
	}
}

func TestDnfAutoFilesPerSettings(t *testing.T) {
	spec := dnf{}.AutoSpec()
	for name, tc := range map[string]struct {
		set                  AutoSettings
		wantType, wantReboot string
	}{
		"security":        {AutoSettings{SelectSecurity, false}, "security", "never"},
		"all":             {AutoSettings{SelectAll, false}, "default", "never"},
		"security reboot": {AutoSettings{SelectSecurity, true}, "security", "when-needed"},
	} {
		files := spec.Files(tc.set, "Mon *-*-* 03:00:00")
		if len(files) != 3 {
			t.Fatalf("%s: %d files", name, len(files))
		}
		if files[0].Path != "/etc/dnf/qhost-automatic.conf" ||
			!strings.Contains(files[0].Content, "upgrade_type = "+tc.wantType+"\n") ||
			!strings.Contains(files[0].Content, "reboot = "+tc.wantReboot+"\n") ||
			!strings.Contains(files[0].Content, "apply_updates = yes\n") ||
			!strings.Contains(files[0].Content, "emit_via = stdio\n") ||
			strings.Contains(files[0].Content, "reboot_command = shutdown -r now \"") != tc.set.Reboot {
			t.Errorf("%s: settings file\n%s", name, files[0].Content)
		}
		if got := files[1]; got.Path != "/etc/systemd/system/dnf-automatic.timer.d/50-qhost.conf" ||
			!strings.Contains(got.Content, "[Timer]\nOnCalendar=\nOnCalendar=Mon *-*-* 03:00:00\nRandomizedDelaySec=0\nPersistent=false\n") {
			t.Errorf("%s: timer drop-in %+v", name, got)
		}
		if got := files[2]; got.Path != "/etc/systemd/system/dnf-automatic.service.d/50-qhost.conf" ||
			!strings.Contains(got.Content, "After="+aptHolder+"\n") ||
			!strings.Contains(got.Content, "ExecStart=\nExecStart=/usr/bin/dnf-automatic /etc/dnf/qhost-automatic.conf --timer\n") {
			t.Errorf("%s: service drop-in %+v", name, got)
		}
	}
}

func dnfAutoEnv(files fstest.MapFS, installed bool, timer string) Env {
	files["etc/os-release"] = &fstest.MapFile{Data: []byte(rockyRelease)}
	return Env{FS: files, Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
		switch name {
		case "rpm":
			if !installed {
				return nil, errors.New("package dnf-automatic is not installed")
			}
			return []byte("dnf-automatic\n"), nil
		case "systemctl":
			return []byte(timer), nil
		}
		return nil, errors.New("unexpected command " + name)
	}}
}

func TestReadAutoOnDnfShowsThePackageSettings(t *testing.T) {
	env := dnfAutoEnv(fstest.MapFS{
		"etc/dnf/automatic.conf": {Data: []byte("[commands]\n# apply_updates = no\napply_updates = yes\n")},
	}, true, "ActiveState=active\nUnitFileState=enabled\n")
	a, err := ReadAuto(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	if !a.Supported || a.Backend != "dnf" || !a.Installed || !a.PackageConfig || a.Own != nil || a.OwnTimer || !a.Active ||
		len(a.Timers) != 1 || a.Timers[0] != (TimerState{"dnf-automatic.timer", "active", "enabled"}) {
		t.Fatalf("%+v", a)
	}
	if on, known := a.RunSwitch(); !on || !known {
		t.Errorf("run switch = %v, %v", on, known)
	}
}

func TestReadAutoOnDnfReadsTheOwnFile(t *testing.T) {
	files := dnfAutoFiles(AutoSettings{SelectSecurity, true}, "*-*-* 03:00:00")
	env := dnfAutoEnv(fstest.MapFS{
		"etc/dnf/automatic.conf":                                 {Data: []byte("[commands]\napply_updates = no\n")},
		"etc/dnf/qhost-automatic.conf":                           {Data: []byte(files[0].Content)},
		"etc/systemd/system/dnf-automatic.timer.d/50-qhost.conf": {Data: []byte(files[1].Content)},
	}, true, "ActiveState=inactive\nUnitFileState=disabled\n")
	a, err := ReadAuto(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	if a.Own == nil || *a.Own != (AutoSettings{SelectSecurity, true}) || !a.OwnTimer || a.Active {
		t.Fatalf("%+v", a)
	}
	if on, _ := a.RunSwitch(); !on {
		t.Error("the file of qhost switches the run on, over the file of the package")
	}
}

func TestReadAutoOnDnfWithoutThePackage(t *testing.T) {
	a, err := ReadAuto(context.Background(), dnfAutoEnv(fstest.MapFS{}, false, ""))
	if err != nil || !a.Supported || a.Installed || a.Active || a.Package != "dnf-automatic" {
		t.Fatalf("%+v, %v", a, err)
	}
	if _, known := a.RunSwitch(); known {
		t.Error("a switch is known without any settings file")
	}
}

func TestAutoPathsOfEachBackend(t *testing.T) {
	if got := AutoPathsOf("dnf"); len(got) != 3 || got[0] != "/etc/dnf/qhost-automatic.conf" {
		t.Errorf("dnf paths %q", got)
	}
	if got := AutoPaths(); len(got) != 6 {
		t.Errorf("all paths %q", got)
	}
}

func TestReadAutoOnDnfSeesARunningVariantAsTheExistingSetup(t *testing.T) {
	env := dnfAutoEnv(fstest.MapFS{"etc/dnf/automatic.conf": {Data: []byte("[commands]\napply_updates = no\n")}}, true, "")
	base := env.Run
	env.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name == "systemctl" && args[len(args)-1] == "dnf-automatic-install.timer" {
			return []byte("ActiveState=active\nUnitFileState=enabled\n"), nil
		}
		return base(ctx, name, args...)
	}
	a, err := ReadAuto(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	if !a.Active || a.Own != nil || len(a.Variants) != 3 || a.Variants[0] != (TimerState{"dnf-automatic-install.timer", "active", "enabled"}) {
		t.Fatalf("%+v", a)
	}
}
