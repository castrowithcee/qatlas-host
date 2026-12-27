package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/doctor"
	"github.com/castrowithcee/qatlas-host/internal/host/filecheck"
	"github.com/castrowithcee/qatlas-host/internal/host/programcheck"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
	"github.com/castrowithcee/qatlas-host/packaging"
)

func writeProgramCheckUnits(t *testing.T, write func(path string, data []byte, mode os.FileMode)) {
	t.Helper()
	timer, _, err := deploysetup.ProgramCheckTimer(schedule.Default())
	if err != nil {
		t.Fatal(err)
	}
	write(deploysetup.HeavyTurnUnitPath(), packaging.HeavyTurnUnit, 0o644)
	write(programcheck.ServicePath, packaging.ProgramCheckUnit, 0o644)
	write(programcheck.TimerPath, []byte(timer), 0o644)
	if timer, _, err = deploysetup.FileCheckTimer(schedule.Default()); err != nil {
		t.Fatal(err)
	}
	write(filecheck.ServicePath, packaging.FileCheckUnit, 0o644)
	write(filecheck.TimerPath, []byte(timer), 0o644)
}

// useHealthyHost makes 'qhost doctor' read a copy of a healthy host below a temporary root with a faked systemd;
// the accounts resolve to the user of the test, so the result does not depend on its rights.
func useHealthyHost(t *testing.T, root bool, pending ...string) {
	t.Helper()
	dir := t.TempDir()
	write := func(path string, data []byte, mode os.FileMode) {
		full := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, data, mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(full, mode); err != nil {
			t.Fatal(err)
		}
	}
	mkdir := func(path string, mode os.FileMode) {
		full := filepath.Join(dir, path)
		if err := os.MkdirAll(full, mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(full, mode); err != nil {
			t.Fatal(err)
		}
	}
	write(doctor.HostUnitPath, packaging.HostUnit, 0o644)
	write(deploysetup.HelperSocketPath(), packaging.HelperSocketUnit, 0o644)
	write(deploysetup.HelperTemplatePath(), packaging.HelperServiceUnit, 0o644)
	for _, r := range append(deploysetup.StationRunners(), deploysetup.BreakInReaction()) {
		write(r.SocketPath, r.SocketUnit, 0o644)
		write(r.TemplatePath, r.TemplateUnit, 0o644)
	}
	writeProgramCheckUnits(t, write)
	write(doctor.ProgramPath, []byte("program"), 0o755)
	mkdir(doctor.HostRunDir, 0o750)
	mkdir("/var/lib/qhost", 0o700)
	list := []doctor.Transition{{Name: "done-step", Done: func(context.Context, string) (bool, error) { return true, nil }}}
	for _, name := range pending {
		list = append(list, doctor.Transition{Name: name, Done: func(context.Context, string) (bool, error) { return false, nil }})
	}
	old := doctorEnv
	doctorEnv = func(*redact.Redactor) doctor.Env {
		return doctor.Env{
			Root: dir, IsRoot: func() bool { return root }, ProcRoot: t.TempDir(), Transitions: list,
			LookupUser:  func(string) (uint32, error) { return uint32(os.Getuid()), nil },
			LookupGroup: func(string) (uint32, error) { return uint32(os.Getgid()), nil },
			Query: func(_ context.Context, _ string, args ...string) ([]byte, error) {
				if strings.Contains(strings.Join(args, " "), "MainPID") {
					return []byte("0\n"), nil
				}
				return []byte("LoadState=loaded\nActiveState=active\nSubState=running\nResult=success\n"), nil
			},
			InstalledVersion: func(context.Context) (string, error) { return "v1.0.0", nil },
		}
	}
	t.Cleanup(func() { doctorEnv = old })
}

func TestDoctorWithoutAnErrorFindingExitsZero(t *testing.T) {
	useHealthyHost(t, true)
	code, stdout, stderr := run(t, "doctor")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "host-unit") || strings.Contains(stdout, "error") {
		t.Fatalf("code %d\nstdout %s\nstderr %s", code, stdout, stderr)
	}
}

func TestDoctorWithAPendingTransitionExitsNonZeroAndReportsJSON(t *testing.T) {
	useHealthyHost(t, true, "later-step")
	code, stdout, _ := run(t, "doctor", "--output", "json")
	if code != 3 {
		t.Fatalf("code %d, want 3", code)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(stdout), &rows); err != nil {
		t.Fatalf("invalid JSON %q: %v", stdout, err)
	}
	for _, r := range rows {
		if r["id"] == "transitions.later-step" {
			if r["severity"] != "error" || r["next_step"] != "Run 'sudo qhost update migrate'." {
				t.Fatalf("finding %v", r)
			}
			return
		}
	}
	t.Fatalf("no finding for the pending transition in %s", stdout)
}

func TestDoctorWithoutRootLeavesUncheckedAndExitsZero(t *testing.T) {
	useHealthyHost(t, false, "later-step")
	code, stdout, _ := run(t, "doctor", "--output", "json")
	if code != 0 || !strings.Contains(stdout, "sudo qhost doctor") || strings.Contains(stdout, "later-step") {
		t.Fatalf("code %d\n%s", code, stdout)
	}
}

func TestDoctorNamesOneFindingAndRefusesAnUnknownOne(t *testing.T) {
	useHealthyHost(t, true, "later-step")
	if code, stdout, _ := run(t, "doctor", "host-unit"); code != 0 || strings.Contains(stdout, "later-step") {
		t.Fatalf("code %d, want 0 and only the named finding:\n%s", code, stdout)
	}
	if code, _, _ := run(t, "doctor", "no-such-finding"); code != 2 {
		t.Fatalf("code %d, want 2", code)
	}
}

func TestEveryTransitionOfTheRegisterIsAValidFindingID(t *testing.T) {
	id := regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	names := map[string]bool{}
	for _, tr := range append(append([]transition(nil), transitions...), deployServiceTransitions...) {
		if !id.MatchString(tr.name) {
			t.Errorf("transition %q cannot be a finding ID", tr.name)
		}
		names[tr.name] = true
	}
	if got := doctorEnv(nil).Transitions; len(got) != len(names) {
		t.Fatalf("the doctor sees %d transitions, the registers have %d", len(got), len(names))
	}
}
