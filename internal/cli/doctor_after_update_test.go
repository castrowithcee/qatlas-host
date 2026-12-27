package cli

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/redact"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-host/internal/doctor"
)

// withDoctorEnv changes the environment of the doctor that useHealthyHost made.
func withDoctorEnv(t *testing.T, change func(*doctor.Env)) {
	t.Helper()
	base := doctorEnv
	doctorEnv = func(r *redact.Redactor) doctor.Env {
		env := base(r)
		change(&env)
		return env
	}
	t.Cleanup(func() { doctorEnv = base })
}

// useFailedHostService makes systemd report the host service as failed, a finding of the checks of running services.
func useFailedHostService(t *testing.T) {
	t.Helper()
	withDoctorEnv(t, func(env *doctor.Env) {
		env.Query = func(_ context.Context, _ string, args ...string) ([]byte, error) {
			if strings.Contains(strings.Join(args, " "), "MainPID") {
				return []byte("0\n"), nil
			}
			return []byte("LoadState=loaded\nActiveState=failed\nSubState=failed\nResult=exit-code\n"), nil
		}
	})
}

func TestMigrateEndsWithAWarningNamingTheDoctorForAnErrorFinding(t *testing.T) {
	useMigrateHost(t)
	useHealthyHost(t, true, "later-step")
	code, _, stderr := run(t, "update", "migrate")
	if code != 0 || !strings.Contains(stderr, "transitions.later-step") || !strings.Contains(stderr, "sudo qhost doctor") ||
		strings.Contains(stderr, "repairs") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestWarningNamesTheRepairWhereTheDoctorOffersOne(t *testing.T) {
	useMigrateHost(t)
	useHealthyHost(t, true, "later-step")
	withDoctorEnv(t, func(env *doctor.Env) { env.ApplyTransition = func(context.Context, string) error { return nil } })
	code, _, stderr := run(t, "update", "migrate")
	if code != 0 || !strings.Contains(stderr, "it repairs what it can after a question") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if strings.Contains(stderr, "transition later-step: applied") {
		t.Fatalf("the doctor repaired: %q", stderr)
	}
}

func TestMigrateWithAHealthyHostSaysNothingOfTheDoctor(t *testing.T) {
	useMigrateHost(t)
	useHealthyHost(t, true)
	if code, _, stderr := run(t, "update", "migrate"); code != 0 || strings.Contains(stderr, "doctor") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestMigrateLeavesOutTheChecksOfRunningServicesAndTheVersion(t *testing.T) {
	useMigrateHost(t)
	useHealthyHost(t, true)
	useFailedHostService(t)
	withDoctorEnv(t, func(env *doctor.Env) {
		env.InstalledVersion = func(context.Context) (string, error) { return "", errors.New("not asked here") }
	})
	if code, _, stderr := run(t, "update", "migrate"); code != 0 || strings.Contains(stderr, "doctor") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestMigrateStaysSuccessfulWhenTheDoctorFails(t *testing.T) {
	useMigrateHost(t)
	old := doctorRun
	doctorRun = func(context.Context, ...string) (kit.Report, error) {
		return kit.Report{}, errors.New("invented failure")
	}
	t.Cleanup(func() { doctorRun = old })
	code, _, stderr := run(t, "update", "migrate")
	if code != 0 || !strings.Contains(stderr, "invented failure") || !strings.Contains(stderr, "sudo qhost doctor") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestUpdateRunsTheFullDoctorAfterTheRestartAndWarnsWithoutFailing(t *testing.T) {
	signer := releasetest.NewSigner(t)
	h := useFakeHost(t, newFakeReleases(t, signer, false, "v0.1.0", "v0.2.0"), signer, "v0.1.0")
	useFailedHostService(t)
	code, _, stderr := run(t, "update", "--yes", "--confirm")
	if code != 0 || !strings.Contains(stderr, "host-state.failed") || !strings.Contains(stderr, "sudo qhost doctor") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if !strings.HasSuffix(h.program(t), "# new program v0.2.0\n") {
		t.Fatalf("program %q", h.program(t))
	}
	if _, err := os.Stat(h.unit); err != nil {
		t.Fatalf("the unit is gone: %v", err)
	}
}

func TestUpdateOfAHealthyHostSaysNothingOfTheDoctor(t *testing.T) {
	signer := releasetest.NewSigner(t)
	useFakeHost(t, newFakeReleases(t, signer, false, "v0.1.0", "v0.2.0"), signer, "v0.1.0")
	if code, _, stderr := run(t, "update", "--yes", "--confirm"); code != 0 || strings.Contains(stderr, "doctor") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestUpdateStaysSuccessfulWhenTheDoctorFails(t *testing.T) {
	signer := releasetest.NewSigner(t)
	useFakeHost(t, newFakeReleases(t, signer, false, "v0.1.0", "v0.2.0"), signer, "v0.1.0")
	old := doctorRun
	doctorRun = func(context.Context, ...string) (kit.Report, error) {
		return kit.Report{}, errors.New("invented failure")
	}
	t.Cleanup(func() { doctorRun = old })
	if code, _, stderr := run(t, "update", "--yes", "--confirm"); code != 0 || !strings.Contains(stderr, "invented failure") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}
