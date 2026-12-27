package doctor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/filecheck"
	"github.com/castrowithcee/qatlas-host/internal/host/programcheck"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
	"github.com/castrowithcee/qatlas-host/packaging"
)

// fixture is a copy of a healthy host below a temporary root with a faked systemd. The accounts resolve to the
// user of the test, so the test does not depend on the rights it runs with.
type fixture struct {
	t    *testing.T
	env  Env
	root string
	proc string
	// state is what the faked systemd answers for ActiveState; pid is its MainPID.
	state string
	pid   string
	root0 bool
	// channel is the channel directory of the deploy service, see setUpDeploy.
	channel channelInfo
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, root: t.TempDir(), proc: t.TempDir(), state: "active", pid: "42", root0: true}
	f.write(HostUnitPath, packaging.HostUnit, 0o644)
	f.write(deploysetup.HelperSocketPath(), packaging.HelperSocketUnit, 0o644)
	f.write(deploysetup.HelperTemplatePath(), packaging.HelperServiceUnit, 0o644)
	for _, r := range append(deploysetup.StationRunners(), deploysetup.BreakInReaction()) {
		f.write(r.SocketPath, r.SocketUnit, 0o644)
		f.write(r.TemplatePath, r.TemplateUnit, 0o644)
	}
	timer, _, err := deploysetup.ProgramCheckTimer(schedule.Default())
	if err != nil {
		t.Fatal(err)
	}
	f.write(deploysetup.HeavyTurnUnitPath(), packaging.HeavyTurnUnit, 0o644)
	f.write(programcheck.ServicePath, packaging.ProgramCheckUnit, 0o644)
	f.write(programcheck.TimerPath, []byte(timer), 0o644)
	if timer, _, err = deploysetup.FileCheckTimer(schedule.Default()); err != nil {
		t.Fatal(err)
	}
	f.write(filecheck.ServicePath, packaging.FileCheckUnit, 0o644)
	f.write(filecheck.TimerPath, []byte(timer), 0o644)
	f.write(ProgramPath, []byte("program"), 0o755)
	f.write("/etc/group", []byte("root:x:0:\nsudo:x:27:\nqhost:x:990:\n"), 0o644)
	f.dir(HostRunDir, 0o750)
	f.dir("/var/lib/qhost", 0o700)
	if err := os.Symlink(filepath.Join(f.root, ProgramPath), f.procExe("42")); err != nil {
		t.Fatal(err)
	}
	f.env = Env{
		WaitNoRun: func(context.Context, localipc.ServiceEndpoint) error { return nil },
		Root:      f.root, IsRoot: func() bool { return f.root0 }, ProcRoot: f.proc,
		LookupUser:    func(string) (uint32, error) { return uint32(os.Getuid()), nil },
		LookupGroup:   func(string) (uint32, error) { return uint32(os.Getgid()), nil },
		UserIDExists:  func(id uint32) (bool, error) { return id == uint32(os.Getuid()), nil },
		GroupIDExists: func(id uint32) (bool, error) { return id == uint32(os.Getgid()), nil },
		Query: func(_ context.Context, _ string, args ...string) ([]byte, error) {
			if strings.Contains(strings.Join(args, " "), "MainPID") {
				return []byte(f.pid + "\n"), nil
			}
			return []byte("LoadState=loaded\nActiveState=" + f.state + "\nSubState=running\nResult=success\n"), nil
		},
		InstalledVersion: func(context.Context) (string, error) { return "v1.2.0", nil },
		Services:         []Service{{Name: "host", Version: func(context.Context) (string, error) { return "v1.2.0", nil }}},
		Transitions:      []Transition{{Name: "first-step", Done: func(context.Context, string) (bool, error) { return true, nil }}},
	}
	return f
}

func (f *fixture) procExe(pid string) string {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Join(f.proc, pid), 0o755); err != nil {
		f.t.Fatal(err)
	}
	return filepath.Join(f.proc, pid, "exe")
}

func (f *fixture) write(path string, data []byte, mode os.FileMode) {
	f.t.Helper()
	full := filepath.Join(f.root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(full, data, mode); err != nil {
		f.t.Fatal(err)
	}
	if err := os.Chmod(full, mode); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) dir(path string, mode os.FileMode) {
	f.t.Helper()
	full := filepath.Join(f.root, path)
	if err := os.MkdirAll(full, mode); err != nil {
		f.t.Fatal(err)
	}
	if err := os.Chmod(full, mode); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) run() kit.Report {
	f.t.Helper()
	reg, err := New(f.env)
	if err != nil {
		f.t.Fatal(err)
	}
	report, err := reg.Run(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return report
}

// severities maps every finding ID of the report to its severity.
func severities(r kit.Report) map[string]kit.Severity {
	out := map[string]kit.Severity{}
	for _, f := range r.Findings {
		out[f.ID] = f.Severity
	}
	return out
}

func (f *fixture) want(id string, sev kit.Severity) kit.Finding {
	f.t.Helper()
	r := f.run()
	got, ok := r.Find(id)
	if !ok || got.Severity != sev {
		f.t.Fatalf("finding %s: got %+v (found %v), want severity %s; report %v", id, got, ok, sev, severities(r))
	}
	return got
}

// notSetUp are the info findings of the areas that a fixture host does not have, and the checks that wait for the
// system engine, which it has not either.
var notSetUp = map[string]bool{"deploy-setup": true, "instances-setup": true, "hook-setup": true, "folders-setup": true,
	"engines-group": true, "engines-active": true, "engines-socket": true,
	// The fixture has no service to ask, so the vault is unchecked.
	"host-vault": true}

func TestHealthyHostHasOnlyOkFindings(t *testing.T) {
	f := newFixture(t)
	r := f.run()
	for _, x := range r.Findings {
		// The deploy service, the instances and the receiver are not set up in this fixture, which one info finding each says.
		if x.Severity != kit.SeverityOK && !notSetUp[x.ID] {
			t.Errorf("%s is %s: %s %s", x.ID, x.Severity, x.Cause, x.Reason)
		}
	}
	if len(r.Findings) != 32 || r.HasError() {
		t.Fatalf("findings %v", severities(r))
	}
}

func TestHostUnit(t *testing.T) {
	f := newFixture(t)
	if err := os.Remove(filepath.Join(f.root, HostUnitPath)); err != nil {
		t.Fatal(err)
	}
	f.want("host-unit.installed", kit.SeverityError)

	f = newFixture(t)
	f.write(HostUnitPath, []byte("[Service]\nUser=root\nExecStart=/usr/local/bin/qhost run\n"), 0o644)
	f.want("host-unit.valid", kit.SeverityError)
	f.want("host-unit.content", kit.SeverityError)

	f = newFixture(t)
	f.write("/etc/systemd/system/qhost.service", packaging.HostUnit, 0o644)
	f.want("host-unit.shadowed", kit.SeverityWarning)
}

func TestHostStateNeedsAnActiveService(t *testing.T) {
	f := newFixture(t)
	f.state = "failed"
	f.want("host-state.failed", kit.SeverityError)
	// The directory check waits for the service, so it does not report the missing directory of a stopped one.
	f.want("host-run-dir", kit.SeverityUnchecked)
}

func TestHostDirectories(t *testing.T) {
	f := newFixture(t)
	f.dir(HostRunDir, 0o755)
	if got := f.want("host-run-dir.dir", kit.SeverityError); !strings.Contains(got.Cause, "mode is 0755 instead of 0750") {
		t.Errorf("cause %q", got.Cause)
	}

	f = newFixture(t)
	f.env.LookupGroup = func(string) (uint32, error) { return uint32(os.Getgid()) + 1, nil }
	if got := f.want("host-run-dir.dir", kit.SeverityError); !strings.Contains(got.Cause, "group is gid") {
		t.Errorf("cause %q", got.Cause)
	}

	f = newFixture(t)
	f.env.LookupUser = func(string) (uint32, error) { return uint32(os.Getuid()) + 1, nil }
	f.want("host-state-dir.dir", kit.SeverityError)

	f = newFixture(t)
	if err := os.Remove(filepath.Join(f.root, "/var/lib/qhost")); err != nil {
		t.Fatal(err)
	}
	f.want("host-state-dir.dir", kit.SeverityError)
}

// writeLog appends three entries to the action log of the fixture and returns its day file.
func (f *fixture) writeLog() string {
	f.t.Helper()
	dir := filepath.Join(f.root, "/var/lib/qhost/logs")
	log, err := auditlog.Open(dir)
	if err != nil {
		f.t.Fatal(err)
	}
	for range 3 {
		if err := log.Append(auditlog.Fields{ClientUID: 1000, Action: auditlog.OperationControlStatus, Result: auditlog.ResultSuccess}); err != nil {
			f.t.Fatal(err)
		}
	}
	days, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil || len(days) != 1 {
		f.t.Fatalf("day files %v %v", days, err)
	}
	return days[0]
}

func TestAuditChain(t *testing.T) {
	f := newFixture(t)
	f.want("host-audit", kit.SeverityOK)

	day := f.writeLog()
	f.want("host-audit", kit.SeverityOK)

	data, err := os.ReadFile(day)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	lines[0], lines[1] = lines[1], lines[0]
	if err := os.WriteFile(day, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := f.want("host-audit.broken", kit.SeverityError)
	if !strings.Contains(got.Cause, "hash chain") || !strings.Contains(got.Cause, filepath.Base(day)[:10]) {
		t.Errorf("cause %q", got.Cause)
	}
}

func TestAuditCheckReadsOnly(t *testing.T) {
	f := newFixture(t)
	f.run()
	if _, err := os.Stat(filepath.Join(f.root, "/var/lib/qhost/logs")); !os.IsNotExist(err) {
		t.Fatalf("the check created the log directory: %v", err)
	}
}

func TestPendingTransitionIsAnErrorWithTheNextStep(t *testing.T) {
	f := newFixture(t)
	f.env.Transitions = append(f.env.Transitions,
		Transition{Name: "second-step", Done: func(_ context.Context, root string) (bool, error) {
			if root != f.root {
				t.Errorf("root %q", root)
			}
			return false, nil
		}},
		Transition{Name: "third-step", Done: func(context.Context, string) (bool, error) { return false, errors.New("unreadable") }})
	got := f.want("transitions.second-step", kit.SeverityError)
	if got.NextStep != "Run 'sudo qhost update migrate'." {
		t.Errorf("next step %q", got.NextStep)
	}
	if got := f.want("transitions.third-step", kit.SeverityError); !strings.Contains(got.Cause, "unreadable") {
		t.Errorf("cause %q", got.Cause)
	}
	if _, ok := f.run().Find("transitions.first-step"); ok {
		t.Error("a transition the host has is reported")
	}
}

func TestBinary(t *testing.T) {
	f := newFixture(t)
	if err := os.Remove(filepath.Join(f.root, ProgramPath)); err != nil {
		t.Fatal(err)
	}
	f.want("binary-installed", kit.SeverityError)
	f.want("binary-version", kit.SeverityUnchecked)

	f = newFixture(t)
	f.write(ProgramPath, []byte("program"), 0o644)
	f.want("binary-installed", kit.SeverityError)

	f = newFixture(t)
	f.env.Services[0].Version = func(context.Context) (string, error) { return "v1.1.0", nil }
	if got := f.want("binary-version.host", kit.SeverityWarning); !strings.Contains(got.Cause, "v1.1.0") {
		t.Errorf("cause %q", got.Cause)
	}

	f = newFixture(t)
	f.env.Services[0].Version = func(context.Context) (string, error) { return "", nil }
	f.want("binary-version", kit.SeverityOK)

	f = newFixture(t)
	f.env.Services[0].Version = func(context.Context) (string, error) { return "", errors.New("no access") }
	f.want("binary-version.host", kit.SeverityUnchecked)

	f = newFixture(t)
	f.env.InstalledVersion = func(context.Context) (string, error) { return "", errors.New("broken") }
	f.want("binary-version", kit.SeverityError)
}

func TestReplacedProgramOfARunningService(t *testing.T) {
	f := newFixture(t)
	f.write("/other", []byte("other"), 0o755)
	if err := os.Remove(f.procExe("42")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(f.root, "/other"), f.procExe("42")); err != nil {
		t.Fatal(err)
	}
	got := f.want("binary-replaced", kit.SeverityWarning)
	if got.Repair == nil {
		t.Fatal("the doctor offers no repair")
	}

	f = newFixture(t)
	f.pid = "0"
	f.want("binary-replaced", kit.SeverityOK)
}

func TestWithoutRootTheChecksThatNeedItAreUnchecked(t *testing.T) {
	f := newFixture(t)
	f.root0 = false
	for _, id := range []string{"host-audit", "transitions"} {
		got := f.want(id, kit.SeverityUnchecked)
		if !strings.Contains(got.Reason, "sudo qhost doctor") {
			t.Errorf("%s reason %q", id, got.Reason)
		}
	}
	f.want("host-unit", kit.SeverityOK)
}

func TestRunLeavesOutTheFindingsOfSkippedChecks(t *testing.T) {
	f := newFixture(t)
	f.state = "failed"
	f.env.Services[0].Version = func(context.Context) (string, error) { return "v1.1.0", nil }
	reg, err := New(f.env)
	if err != nil {
		t.Fatal(err)
	}
	all, err := Run(context.Background(), reg)
	if err != nil || len(all.Findings) != len(f.run().Findings) {
		t.Fatalf("without a selection every finding stays: %v, %v", err, severities(all))
	}
	got, err := Run(context.Background(), reg, "host-state", "binary-version", "binary-replaced*")
	if err != nil {
		t.Fatal(err)
	}
	ids := severities(got)
	for _, id := range []string{"host-state.failed", "binary-version.host", "binary-replaced"} {
		if _, ok := ids[id]; ok {
			t.Errorf("%s is reported: %v", id, ids)
		}
	}
	if _, ok := ids["host-unit"]; !ok {
		t.Errorf("a check that is not skipped is missing: %v", ids)
	}
	if _, ok := ids["host-state-dir"]; !ok {
		t.Errorf("the ID of a check is no prefix: %v", ids)
	}
}

func TestRunSkipsAWholeArea(t *testing.T) {
	f := newFixture(t)
	reg, err := New(f.env)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Run(context.Background(), reg, areaBinary)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range got.Findings {
		if x.Area == areaBinary {
			t.Errorf("%s of the skipped area is reported", x.ID)
		}
	}
	if len(got.Findings) == 0 {
		t.Fatal("nothing is reported")
	}
}
