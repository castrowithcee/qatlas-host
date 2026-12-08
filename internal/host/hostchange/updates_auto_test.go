package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

const (
	aptConf    = "/etc/apt/apt.conf.d/52qhost-unattended-upgrades"
	timerConf  = "/etc/systemd/system/apt-daily-upgrade.timer.d/50-qhost.conf"
	svcConf    = "/etc/systemd/system/apt-daily-upgrade.service.d/50-qhost.conf"
	auto20     = "/etc/apt/apt.conf.d/20auto-upgrades"
	auto50     = "/etc/apt/apt.conf.d/50unattended-upgrades"
	statusFile = "/var/lib/dpkg/status"
	pkgStatus  = "Package: unattended-upgrades\nStatus: install ok installed\n"
)

// autoWorld is an invented host below a temporary root: files, a package list and two timers. It runs the file
// steps for real and the other commands on its model, and answers systemctl show from it.
type autoWorld struct {
	root   string
	timers map[string][2]string // unit -> active, enabled
	calls  []string
	// calendar overrides what systemctl reports for the run timer, to simulate a time that did not take.
	calendar string
}

func (w *autoWorld) path(p string) string { return filepath.Join(w.root, p) }

func (w *autoWorld) write(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(w.path(p)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.path(p), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (w *autoWorld) read(p string) (string, bool) {
	b, err := os.ReadFile(w.path(p))
	return string(b), err == nil
}

func (w *autoWorld) Run(_ context.Context, c Command) ([]byte, error) {
	w.calls = append(w.calls, c.Display())
	if c.Builtin {
		return nil, runFileStep(c, fileOps{
			chown:     func(int, int, int) error { return nil },
			chownLink: func(int, string, int, int) error { return nil },
		})
	}
	a := c.Argv
	switch {
	case a[0] == "mkdir":
		return nil, os.MkdirAll(a[3], 0o755)
	case a[0] == "env":
		status := "Package: unattended-upgrades\nStatus: deinstall ok config-files\n"
		if slices.Contains(a, "install") {
			status = pkgStatus
		}
		return nil, os.WriteFile(w.path(statusFile), []byte(status), 0o644)
	case a[0] == "systemctl":
		w.systemctlRun(a)
		return nil, nil
	}
	return nil, errors.New("unexpected command " + c.Display())
}

// systemctlRun changes the model of the timers: daemon-reload changes nothing, enable --now enables and starts,
// the other verbs act on the unit that follows the "--".
func (w *autoWorld) systemctlRun(a []string) {
	switch a[1] {
	case "daemon-reload":
	case "enable":
		if a[2] == "--now" {
			for _, u := range a[4:] {
				w.timers[u] = [2]string{"active", "enabled"}
			}
			return
		}
		fallthrough
	default:
		u := w.timers[a[3]]
		switch a[1] {
		case "restart":
			u[0] = "active"
		case "stop":
			u[0] = "inactive"
		case "enable":
			u[1] = "enabled"
		case "disable":
			u[1] = "disabled"
		}
		w.timers[a[3]] = u
	}
}

func (w *autoWorld) systemctl(_ context.Context, name string, args ...string) ([]byte, error) {
	unit := args[len(args)-1]
	if args[0] == "show" && args[2] == "TimersCalendar" {
		if w.calendar != "" {
			return []byte("TimersCalendar={ OnCalendar=" + w.calendar + " ; next_elapse=n/a }\n"), nil
		}
		conf, _ := w.read(timerConf)
		var specs []string
		for _, l := range strings.Split(conf, "\n") {
			if v, ok := strings.CutPrefix(l, "OnCalendar="); ok {
				specs = append(specs[:0:0], v) // an empty assignment clears the list
				if v == "" {
					specs = nil
				}
			}
		}
		out := "TimersCalendar="
		for _, s := range specs {
			out += "{ OnCalendar=" + s + " ; next_elapse=n/a }"
		}
		return []byte(out + "\n"), nil
	}
	u := w.timers[unit]
	return []byte("ActiveState=" + u[0] + "\nUnitFileState=" + u[1] + "\n"), nil
}

type autoFixture struct {
	*autoWorld
	runner *Runner
}

func newAutoFixture(t *testing.T, installed bool) *autoFixture {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := &autoWorld{root: filepath.Join(dir, "host"), timers: map[string][2]string{
		"apt-daily.timer": {"inactive", "disabled"}, "apt-daily-upgrade.timer": {"inactive", "disabled"}}}
	w.write(t, "/etc/os-release", "ID=debian\n")
	w.write(t, "/etc/systemd/system/placeholder", "")
	w.write(t, "/etc/apt/apt.conf.d/placeholder", "")
	w.write(t, statusFile, "Package: other\nStatus: install ok installed\n")
	if installed {
		w.write(t, statusFile, pkgStatus)
	}
	env := pkgmgr.Env{FS: os.DirFS(w.root), Run: w.systemctl}
	reg := NewRegistry()
	if err := RegisterAutoUpdateActions(reg, AutoHost{Root: w.root, Env: env}); err != nil {
		t.Fatal(err)
	}
	j, err := OpenJournal(filepath.Join(dir, "state", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	return &autoFixture{w, &Runner{Registry: reg, Journal: j, Exec: w, SudoUID: 1000,
		Now: func() time.Time { clock = clock.Add(time.Second); return clock }}}
}

func (f *autoFixture) apply(t *testing.T, r AutoSetupRequest) Result {
	t.Helper()
	res, err := f.runner.Apply(t.Context(), ActionUpdatesAutoSetup, AutoSetupArgs(r), nil)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (f *autoFixture) undo(t *testing.T, res Result) {
	t.Helper()
	u, err := f.runner.Undo(t.Context(), res.Entry.ID)
	if err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
}

var weekdays = AutoSetupRequest{Select: pkgmgr.SelectSecurity, Days: []string{"mon", "tue", "wed", "thu", "fri"}, Start: 3 * 60, Zone: "local"}

func TestAutoSetupWritesTheThreeFilesPerSelection(t *testing.T) {
	for name, tc := range map[string]struct {
		sel     string
		reboot  bool
		regular bool
	}{
		"security":        {pkgmgr.SelectSecurity, false, false},
		"all":             {pkgmgr.SelectAll, false, true},
		"security reboot": {pkgmgr.SelectSecurity, true, false},
		"all reboot":      {pkgmgr.SelectAll, true, true},
	} {
		f := newAutoFixture(t, true)
		req := weekdays
		req.Select, req.Reboot = tc.sel, tc.reboot
		res := f.apply(t, req)
		if res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.Reversible {
			t.Fatalf("%s: %+v", name, res.Entry)
		}
		conf, _ := f.read(aptConf)
		if strings.Contains(conf, "-updates") != tc.regular || strings.Contains(conf, `Automatic-Reboot "true"`) != tc.reboot ||
			strings.Contains(conf, "select: "+tc.sel) == false {
			t.Errorf("%s: apt file\n%s", name, conf)
		}
		timer, _ := f.read(timerConf)
		if !strings.Contains(timer, "OnCalendar=\nOnCalendar=Mon,Tue,Wed,Thu,Fri *-*-* 03:00:00\nRandomizedDelaySec=0\nPersistent=false") {
			t.Errorf("%s: timer\n%s", name, timer)
		}
		if svc, _ := f.read(svcConf); !strings.Contains(svc, "Wants=qhost-heavy-turn@host-update.service") {
			t.Errorf("%s: service\n%s", name, svc)
		}
		for _, u := range []string{"apt-daily.timer", "apt-daily-upgrade.timer"} {
			if f.timers[u] != [2]string{"active", "enabled"} {
				t.Errorf("%s: %s is %v", name, u, f.timers[u])
			}
		}
	}
}

func TestAutoSetupTimeAfterMidnightAndZone(t *testing.T) {
	f := newAutoFixture(t, true)
	req := weekdays
	req.Days, req.Start, req.Zone = []string{"wed", "sat"}, 90, "Europe/Berlin"
	f.apply(t, req)
	if timer, _ := f.read(timerConf); !strings.Contains(timer, "OnCalendar=Wed,Sat *-*-* 01:30:00 Europe/Berlin\n") {
		t.Fatalf("timer\n%s", timer)
	}
}

func TestAutoSetupRefusesWrongArguments(t *testing.T) {
	f := newAutoFixture(t, true)
	good := AutoSetupArgs(weekdays)
	for name, args := range map[string][]string{
		"no arguments": nil,
		"selection":    {"nothing", "no-reboot", "mon", "03:00", "local"},
		"reboot word":  {"all", "maybe", "mon", "03:00", "local"},
		"day":          {"all", "no-reboot", "funday", "03:00", "local"},
		"time":         {"all", "no-reboot", "mon", "3am", "local"},
		"zone":         {"all", "no-reboot", "mon", "03:00", "UTC\n[Service]"},
		"option":       append(append([]string{}, good...), "purge"),
	} {
		if _, err := f.runner.Registry.Describe(ActionUpdatesAutoSetup, args, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestAutoSetupLeavesFilesOfTheSystemUnchanged(t *testing.T) {
	f := newAutoFixture(t, true)
	f.write(t, auto20, "APT::Periodic::Update-Package-Lists \"0\";\nAPT::Periodic::Unattended-Upgrade \"0\";\n")
	f.write(t, auto50, "// the package's file\nUnattended-Upgrade::Automatic-Reboot \"true\";\n")
	res := f.apply(t, weekdays)
	for p, want := range map[string]string{
		auto20: "APT::Periodic::Update-Package-Lists \"0\";\nAPT::Periodic::Unattended-Upgrade \"0\";\n",
		auto50: "// the package's file\nUnattended-Upgrade::Automatic-Reboot \"true\";\n"} {
		if got, _ := f.read(p); got != want {
			t.Errorf("%s changed to %q", p, got)
		}
	}
	for _, c := range f.calls {
		if strings.Contains(c, "20auto") || strings.Contains(c, "50unattended") {
			t.Errorf("command touches a file of the system: %s", c)
		}
	}
	f.undo(t, res)
	if got, _ := f.read(auto20); !strings.Contains(got, "Unattended-Upgrade \"0\"") {
		t.Errorf("20auto-upgrades after undo: %q", got)
	}
}

func TestAutoSetupUndoOnAFreshHost(t *testing.T) {
	f := newAutoFixture(t, true)
	res := f.apply(t, weekdays)
	f.undo(t, res)
	for _, p := range []string{aptConf, timerConf, svcConf, filepath.Dir(timerConf), filepath.Dir(svcConf)} {
		if _, err := os.Lstat(f.path(p)); err == nil {
			t.Errorf("%s is still there", p)
		}
	}
	for u, s := range f.timers {
		if s != [2]string{"inactive", "disabled"} {
			t.Errorf("%s is %v after undo", u, s)
		}
	}
	if st, _ := f.read(statusFile); !strings.Contains(st, "install ok installed") {
		t.Errorf("the package that was there before is gone: %q", st)
	}
}

func TestAutoSetupUndoRestoresPreviousFilesAndTimers(t *testing.T) {
	f := newAutoFixture(t, true)
	f.write(t, aptConf, "// somebody's earlier file\n")
	f.write(t, timerConf, "[Timer]\nOnCalendar=\nOnCalendar=*-*-* 05:00:00\n")
	f.timers["apt-daily.timer"] = [2]string{"active", "enabled"}
	// apt-daily-upgrade.timer stays disabled and stopped; the service drop-in did not exist.
	res := f.apply(t, weekdays)
	f.undo(t, res)
	if got, _ := f.read(aptConf); got != "// somebody's earlier file\n" {
		t.Errorf("apt file = %q", got)
	}
	if got, _ := f.read(timerConf); got != "[Timer]\nOnCalendar=\nOnCalendar=*-*-* 05:00:00\n" {
		t.Errorf("timer drop-in = %q", got)
	}
	if _, ok := f.read(svcConf); ok {
		t.Error("service drop-in stays")
	}
	if got := f.timers["apt-daily.timer"]; got != [2]string{"active", "enabled"} {
		t.Errorf("apt-daily.timer = %v", got)
	}
	if got := f.timers["apt-daily-upgrade.timer"]; got != [2]string{"inactive", "disabled"} {
		t.Errorf("apt-daily-upgrade.timer = %v", got)
	}
}

func TestAutoSetupInstallsAndUndoRemovesOnlyWhatItInstalled(t *testing.T) {
	f := newAutoFixture(t, false)
	req := weekdays
	req.Install = true
	res := f.apply(t, req)
	// The same command as the package actions, which waits for the lock of apt.
	if c := res.Entry.Commands[0]; !strings.Contains(c, "DPkg::Lock::Timeout=") || !strings.HasSuffix(c, " install --no-upgrade -- unattended-upgrades") {
		t.Fatalf("first command %q", res.Entry.Commands[0])
	}
	if st, _ := f.read(statusFile); !strings.Contains(st, "install ok installed") {
		t.Fatal("not installed")
	}
	f.undo(t, res)
	if st, _ := f.read(statusFile); strings.Contains(st, "install ok installed") {
		t.Errorf("the package stays after undo: %q", st)
	}
	// With the package there already, the install option installs nothing new and undo keeps the package.
	f2 := newAutoFixture(t, true)
	res = f2.apply(t, req)
	f2.undo(t, res)
	if st, _ := f2.read(statusFile); !strings.Contains(st, "install ok installed") {
		t.Errorf("undo removed a package it did not install: %q", st)
	}
}

func TestAutoSetupRefusesMissingPackageWithoutInstall(t *testing.T) {
	f := newAutoFixture(t, false)
	res, err := f.runner.Apply(t.Context(), ActionUpdatesAutoSetup, AutoSetupArgs(weekdays), nil)
	if err == nil && res.Entry.Result == ResultApplied {
		t.Fatalf("applied without the package: %+v", res.Entry)
	}
	if len(f.calls) != 0 {
		t.Errorf("commands ran: %q", f.calls)
	}
}

func TestAutoSetupRefusesOnAHostWithoutABackend(t *testing.T) {
	f := newAutoFixture(t, true)
	f.write(t, "/etc/os-release", "ID=arch\n")
	res, err := f.runner.Apply(t.Context(), ActionUpdatesAutoSetup, AutoSetupArgs(weekdays), nil)
	if err == nil && res.Entry.Result == ResultApplied {
		t.Fatalf("applied on a host without a backend: %+v", res.Entry)
	}
	if len(f.calls) != 0 {
		t.Errorf("commands ran: %q", f.calls)
	}
}

func TestAutoSetupIsTakenBackWhenTheTimeDidNotTake(t *testing.T) {
	f := newAutoFixture(t, true)
	f.calendar = "*-*-* 06:00:00" // systemd still reports the default time
	res := f.apply(t, weekdays)
	if res.Entry.Result != ResultRestored || res.Entry.Check != CheckFailed {
		t.Fatalf("%+v", res.Entry)
	}
	if _, ok := f.read(aptConf); ok {
		t.Error("the file stays after the failed check")
	}
}

func TestAutoSetupUndoRefusesForeignRecordedState(t *testing.T) {
	f := newAutoFixture(t, true)
	h := AutoHost{Root: f.root, Env: pkgmgr.Env{FS: os.DirFS(f.root)}}
	for name, st := range map[string]autoState{
		"file":  {Files: []fileState{{Path: f.path("/etc/shadow")}}},
		"dir":   {NewDirs: []string{f.path("/etc")}},
		"timer": {Timers: []pkgmgr.TimerState{{Unit: "sshd.service", Active: "active", Enabled: "enabled"}}},
	} {
		raw, _ := json.Marshal(st)
		if _, err := h.inverseSetup(raw); err == nil {
			t.Errorf("a recorded foreign %s was accepted", name)
		}
	}
}

func (f *autoFixture) host() AutoHost {
	return AutoHost{Root: f.root, Env: pkgmgr.Env{FS: os.DirFS(f.root), Run: f.systemctl}}
}

func TestAutoSetupUndoAfterAChangeOfTheScheduleRestoresTheStart(t *testing.T) {
	f := newAutoFixture(t, true)
	res := f.apply(t, weekdays)
	set, err := f.host().Reschedule(t.Context(), []string{"sat", "sun"}, 4*60+30, "local")
	if err != nil || !set {
		t.Fatalf("reschedule: %v %v", set, err)
	}
	if got, _ := f.read(timerConf); !strings.Contains(got, "OnCalendar=Sat,Sun *-*-* 04:30:00\n") {
		t.Fatalf("timer drop-in after the change of the schedule = %q", got)
	}
	f.undo(t, res)
	for _, p := range []string{aptConf, timerConf, svcConf, filepath.Dir(timerConf), filepath.Dir(svcConf)} {
		if _, err := os.Lstat(f.path(p)); err == nil {
			t.Errorf("%s is still there", p)
		}
	}
	for u, s := range f.timers {
		if s != [2]string{"inactive", "disabled"} {
			t.Errorf("%s is %v after undo", u, s)
		}
	}
}

// A file changed by somebody else after the setup refuses the whole undo before its first step.
func TestAutoSetupUndoRefusesAChangedFileBeforeAnyStep(t *testing.T) {
	for name, change := range map[string]func(f *autoFixture){
		"apt file":             func(f *autoFixture) { f.write(t, aptConf, "// changed by hand\n") },
		"timer drop-in":        func(f *autoFixture) { f.write(t, timerConf, "[Timer]\nOnCalendar=\nOnCalendar=daily\n") },
		"file in a new folder": func(f *autoFixture) { f.write(t, filepath.Dir(svcConf)+"/10-admin.conf", "[Unit]\n") },
	} {
		t.Run(name, func(t *testing.T) {
			f := newAutoFixture(t, true)
			res := f.apply(t, weekdays)
			change(f)
			before := map[string]string{}
			for _, p := range []string{aptConf, timerConf, svcConf} {
				before[p], _ = f.read(p)
			}
			f.calls = nil
			u, err := f.runner.Undo(t.Context(), res.Entry.ID)
			if err == nil && u.Entry.Result == ResultApplied {
				t.Fatalf("undo applied: %+v", u.Entry)
			}
			if len(f.calls) != 0 {
				t.Errorf("steps ran: %q", f.calls)
			}
			for p, want := range before {
				if got, _ := f.read(p); got != want {
					t.Errorf("%s = %q, want it unchanged %q", p, got, want)
				}
			}
		})
	}
}

// On a host of the RHEL family the setup installs dnf-automatic when asked, writes the settings file next to the
// files of the package, and enables the one timer.
func TestAutoSetupPlanOnADnfHost(t *testing.T) {
	root := t.TempDir()
	h := AutoHost{Root: root, Env: pkgmgr.Env{
		FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=rocky\nID_LIKE=\"rhel centos fedora\"\n")}},
		Run: func(_ context.Context, name string, _ ...string) ([]byte, error) {
			return nil, errors.New("not found: " + name) // rpm -q: the package is missing; systemctl: unknown
		}}}
	req := AutoSetupRequest{Select: pkgmgr.SelectAll, Days: []string{"mon"}, Start: 3 * 60, Zone: "local", Install: true}
	plan, err := h.planSetup(AutoSetupArgs(req), nil)
	if err != nil {
		t.Fatal(err)
	}
	var shown []string
	for _, c := range plan.Commands {
		shown = append(shown, c.Display())
	}
	got := strings.Join(shown, "\n")
	for _, want := range []string{
		"dnf -y install dnf-automatic",
		"file-write " + root + "/etc/dnf/qhost-automatic.conf",
		"file-write " + root + "/etc/systemd/system/dnf-automatic.timer.d/50-qhost.conf",
		"file-write " + root + "/etc/systemd/system/dnf-automatic.service.d/50-qhost.conf",
		"systemctl enable --now -- dnf-automatic.timer",
		"systemctl restart -- dnf-automatic.timer",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the plan lacks %q:\n%s", want, got)
		}
	}
}

// A running variant timer of dnf-automatic is stopped and switched off before qhost's own timer is enabled, and
// the undo brings it back.
func TestAutoSetupStopsARunningDnfVariantAndTheUndoRestoresIt(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "etc/systemd/system"), 0o755); err != nil {
		t.Fatal(err)
	}
	h := AutoHost{Root: root, Env: pkgmgr.Env{
		FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=rocky\nID_LIKE=\"rhel centos fedora\"\n")}},
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			switch {
			case name == "rpm":
				return []byte("dnf-automatic\n"), nil
			case args[len(args)-1] == "dnf-automatic-install.timer":
				return []byte("ActiveState=active\nUnitFileState=enabled\n"), nil
			}
			return []byte("ActiveState=inactive\nUnitFileState=disabled\n"), nil
		}}}
	req := AutoSetupRequest{Select: pkgmgr.SelectSecurity, Days: []string{"mon"}, Start: 3 * 60, Zone: "local"}
	plan, err := h.planSetup(AutoSetupArgs(req), nil)
	if err != nil {
		t.Fatal(err)
	}
	var shown []string
	for _, c := range plan.Commands {
		shown = append(shown, c.Display())
	}
	got := strings.Join(shown, "\n")
	off, on := strings.Index(got, "systemctl disable --now -- dnf-automatic-install.timer"), strings.Index(got, "systemctl enable --now -- dnf-automatic.timer")
	if off < 0 || on < off {
		t.Errorf("the plan does not switch the variant off before its own timer on:\n%s", got)
	}
	if strings.Contains(got, "dnf-automatic-download.timer") || !strings.Contains(plan.Sentence, "dnf-automatic-install.timer") {
		t.Errorf("the plan names a variant that is off, or the sentence does not name the one that runs:\n%s\n%s", got, plan.Sentence)
	}
	raw, err := plan.Capture(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	inv, err := h.inverseSetup(raw)
	if err != nil {
		t.Fatal(err)
	}
	var undo []string
	for _, c := range inv.Commands {
		undo = append(undo, c.Display())
	}
	for _, want := range []string{"systemctl enable -- dnf-automatic-install.timer", "systemctl restart -- dnf-automatic-install.timer"} {
		if !slices.Contains(undo, want) {
			t.Errorf("the undo lacks %q: %q", want, undo)
		}
	}
}
