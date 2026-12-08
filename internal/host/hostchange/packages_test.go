package hostchange

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

const aptEnv = "env DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=a apt-get -o DPkg::Lock::Timeout=600"
const aptInstall = " -y -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold"

// aptList is an invented "apt list --upgradable": one security update, one ordinary update, one held back.
const aptList = "Listing...\n" +
	"demo-lib/demo-security 2.0 amd64 [upgradable from: 1.0]\n" +
	"demo-tool/demo-updates 3.0 amd64 [upgradable from: 2.0]\n" +
	"demo-held/demo-security 4.0 amd64 [upgradable from: 3.0]\n"

const aptSimulation = "The following packages have been kept back:\n  demo-held\n"

type packageFixture struct {
	runner  *Runner
	exec    *fakeLive
	live    *bytes.Buffer
	audited []AuditEntry
}

// fakeLive records the commands and answers like a package manager that prints a line.
type fakeLive struct {
	calls []string
	fail  error
}

func (f *fakeLive) Run(_ context.Context, c Command) ([]byte, error) {
	f.calls = append(f.calls, c.Display())
	return []byte("fetched\n"), f.fail
}

type fakeLiveStream struct{ *fakeLive }

func (f fakeLiveStream) RunLive(_ context.Context, c Command, w io.Writer) error {
	f.calls = append(f.calls, c.Display())
	_, _ = io.WriteString(w, "waiting for the lock\n")
	return f.fail
}

func newPackageFixture(t *testing.T, osRelease string, streaming bool) *packageFixture {
	t.Helper()
	env := pkgmgr.Env{
		FS:  fstest.MapFS{"etc/os-release": {Data: []byte(osRelease)}},
		Now: time.Now,
		Run: func(_ context.Context, name string, _ ...string) ([]byte, error) {
			if name == "apt" {
				return []byte(aptList), nil
			}
			return []byte(aptSimulation), nil
		},
	}
	reg := NewRegistry()
	if err := RegisterPackageActions(reg, env); err != nil {
		t.Fatal(err)
	}
	j, err := OpenJournal(filepath.Join(t.TempDir(), "host", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	f := &packageFixture{exec: &fakeLive{}, live: &bytes.Buffer{}}
	var ex Executor = f.exec
	if streaming {
		ex = fakeLiveStream{f.exec}
	}
	clock := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	f.runner = &Runner{Registry: reg, Journal: j, Exec: ex, SudoUID: 1000, Live: f.live,
		Now:    func() time.Time { clock = clock.Add(time.Second); return clock },
		Record: func(a AuditEntry) error { f.audited = append(f.audited, a); return nil }}
	return f
}

func TestPackageActionsRunTheShownCommand(t *testing.T) {
	for _, c := range []struct {
		action  string
		args    []string
		command string
	}{
		{ActionPackagesRefresh, nil, aptEnv + " update"},
		{ActionPackagesUpgrade, nil, aptEnv + aptInstall + " upgrade"},
		{ActionPackagesUpgradeSecurity, []string{"demo-lib"}, aptEnv + aptInstall + " install --only-upgrade demo-lib"},
	} {
		f := newPackageFixture(t, "ID=ubuntu\nID_LIKE=debian\n", false)
		res, err := f.runner.Apply(context.Background(), c.action, c.args, nil)
		if err != nil || res.Entry.Result != ResultApplied || res.Entry.Reversible || res.Entry.NotReversible == "" {
			t.Fatalf("%s: %+v %v", c.action, res.Entry, err)
		}
		sameList(t, c.action+" executed", f.exec.calls, []string{c.command})
		sameList(t, c.action+" journaled", res.Entry.Commands, []string{c.command})
		if len(f.audited) != 1 || f.audited[0].Action != c.action || f.audited[0].SudoUID != 1000 || f.audited[0].Result != ResultApplied {
			t.Errorf("%s audit: %+v", c.action, f.audited)
		}
		if f.live.String() != "fetched\n" {
			t.Errorf("%s live output %q", c.action, f.live.String())
		}
	}
}

func TestPackageOutputStreamsWhileTheCommandRuns(t *testing.T) {
	f := newPackageFixture(t, "ID=debian\n", true)
	if _, err := f.runner.Apply(context.Background(), ActionPackagesUpgrade, nil, nil); err != nil {
		t.Fatal(err)
	}
	if f.live.String() != "waiting for the lock\n" {
		t.Errorf("live output %q", f.live.String())
	}
	// Without a writer the output stays out of sight.
	f.runner.Live, f.live = nil, nil
	if _, err := f.runner.Apply(context.Background(), ActionPackagesRefresh, nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestOtherActionsShowNoLiveOutput(t *testing.T) {
	f := newServiceFixture(t)
	var live bytes.Buffer
	f.runner.Live = &live
	if _, err := f.runner.Apply(context.Background(), ActionServiceStart, []string{"demo-idle.service"}, nil); err != nil {
		t.Fatal(err)
	}
	if live.Len() != 0 {
		t.Errorf("live output %q", live.String())
	}
}

func TestPackageUpdateWaitsForTheLockInTheCommand(t *testing.T) {
	f := newPackageFixture(t, "ID=debian\n", false)
	plan, err := f.runner.Registry.Preview(ActionPackagesUpgrade, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.Commands[0].Display(), "DPkg::Lock::Timeout=600") || !strings.Contains(plan.Sentence, "waits up to 10 minutes") {
		t.Errorf("%q %q", plan.Commands[0], plan.Sentence)
	}
}

func TestSecurityUpgradeRefusesOtherPackages(t *testing.T) {
	f := newPackageFixture(t, "ID=debian\n", false)
	for _, name := range []string{"demo-tool", "demo-held", "demo-unknown"} {
		_, err := f.runner.Apply(context.Background(), ActionPackagesUpgradeSecurity, []string{"demo-lib", name}, nil)
		var ref *RefusedError
		if !errors.As(err, &ref) || !strings.Contains(ref.Msg, name) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(f.exec.calls) != 0 {
		t.Errorf("ran %v", f.exec.calls)
	}
}

func TestPackageArgumentsAreChecked(t *testing.T) {
	f := newPackageFixture(t, "ID=debian\n", false)
	for _, tc := range []struct {
		action string
		args   []string
	}{
		{ActionPackagesUpgradeSecurity, nil},
		{ActionPackagesUpgradeSecurity, []string{"-o"}},
		{ActionPackagesUpgradeSecurity, []string{"Demo Lib"}},
		{ActionPackagesUpgrade, []string{"demo-lib"}},
		{ActionPackagesRefresh, []string{"x"}},
	} {
		_, err := f.runner.Registry.Preview(tc.action, tc.args)
		var arg *ArgumentError
		if !errors.As(err, &arg) {
			t.Errorf("%s %q: %v", tc.action, tc.args, err)
		}
	}
}

func TestPackageActionsRefuseAHostWithoutBackend(t *testing.T) {
	f := newPackageFixture(t, "ID=arch\n", false)
	_, err := f.runner.Apply(context.Background(), ActionPackagesUpgrade, nil, nil)
	var ref *RefusedError
	if !errors.As(err, &ref) || !strings.Contains(ref.Msg, "no supported package manager") {
		t.Fatalf("%v", err)
	}
}

func TestFailedUpdateIsReportedWithoutRestore(t *testing.T) {
	f := newPackageFixture(t, "ID=debian\n", false)
	f.exec.fail = errors.New("exit status 100")
	res, err := f.runner.Apply(context.Background(), ActionPackagesUpgrade, nil, nil)
	if err != nil || res.Entry.Result != ResultFailed {
		t.Fatalf("%+v %v", res.Entry, err)
	}
}

func TestPackageSentenceNamesTheLockWaitOfTheBackend(t *testing.T) {
	f := newPackageFixture(t, "ID=rocky\nID_LIKE=\"rhel centos fedora\"\n", false)
	plan, err := f.runner.Registry.Preview(ActionPackagesUpgrade, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(plan.Sentence, "up to") || !strings.Contains(plan.Sentence, "however long that takes") {
		t.Errorf("dnf does not bound the wait: %q", plan.Sentence)
	}
}

func TestRemoveSentenceTellsWhatHappensToConfigurationFiles(t *testing.T) {
	for osRelease, want := range map[string]string{
		"ID=debian\n":                         "Their configuration files stay.",
		"ID=rocky\nID_LIKE=\"rhel fedora\"\n": "stay as .rpmsave files",
	} {
		a := recipeActions{env: pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte(osRelease)}}}}
		plan, err := a.pkgPlan(pkgmgr.OpRemove, []string{"demo"}, false)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(plan.Sentence, want) {
			t.Errorf("%q: sentence %q lacks %q", osRelease, plan.Sentence, want)
		}
	}
}
