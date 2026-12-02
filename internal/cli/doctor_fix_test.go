package cli

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/doctor"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// useFixableHost is a healthy host with one pending transition that the repair makes; made counts the runs.
func useFixableHost(t *testing.T) (f *changeFixture, made *int) {
	t.Helper()
	f = newChangeFixture(t, 0)
	useHealthyHost(t, true)
	old := doctorEnv
	done, n := false, 0
	doctorEnv = func(r *redact.Redactor) doctor.Env {
		env := old(r)
		env.Transitions = append(env.Transitions, doctor.Transition{Name: "later-step",
			Done: func(context.Context, string) (bool, error) { return done, nil }})
		env.ApplyTransition = func(_ context.Context, name string) error {
			if name != "later-step" {
				t.Errorf("transition %q", name)
			}
			done = true
			n++
			return nil
		}
		return env
	}
	t.Cleanup(func() { doctorEnv = old })
	return f, &n
}

func TestDoctorFixWithoutConfirmShowsThePlanAndChangesNothing(t *testing.T) {
	f, made := useFixableHost(t)
	code, _, stderr := run(t, "doctor", "--fix")
	if code != 2 || *made != 0 || len(f.audited) != 0 || !strings.Contains(stderr, "transitions.later-step") {
		t.Fatalf("code %d, made %d, audited %v\n%s", code, *made, f.audited, stderr)
	}
}

func TestDoctorFixWithConfirmRepairsChecksAgainAndRecords(t *testing.T) {
	f, made := useFixableHost(t)
	code, stdout, stderr := run(t, "doctor", "--fix", "--confirm", "--yes", "--output", "json")
	if code != 0 || *made != 1 {
		t.Fatalf("code %d, made %d\n%s", code, *made, stderr)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(stdout), &rows); err != nil {
		t.Fatalf("invalid JSON %q: %v", stdout, err)
	}
	for _, r := range rows {
		if strings.HasPrefix(r["id"].(string), "transitions.") {
			t.Fatalf("the check was not run again: %v", r)
		}
	}
	if len(f.audited) != 1 || f.audited[0].Action != hostchange.ActionDoctorFix || f.audited[0].Result != hostchange.ResultApplied {
		t.Fatalf("audited %+v", f.audited)
	}
	if strings.Contains(stderr, "warning") {
		t.Errorf("stderr %s", stderr)
	}
	// A second run finds nothing: the transition runs exactly once.
	if code, _, stderr := run(t, "doctor", "--fix", "--confirm", "--yes"); code != 0 || *made != 1 || !strings.Contains(stderr, "nothing to repair") {
		t.Fatalf("code %d, made %d\n%s", code, *made, stderr)
	}
}

func TestDoctorFixWarnsWhenTheHostServiceIsNotReachable(t *testing.T) {
	f, made := useFixableHost(t)
	f.auditEr = errors.New("the host service is not running")
	code, _, stderr := run(t, "doctor", "--fix", "--confirm", "--yes")
	if code != 0 || *made != 1 || !strings.Contains(stderr, "warning: the repair of transitions.later-step ran, but recording it failed") ||
		!strings.Contains(stderr, "the host service is not running") {
		t.Fatalf("code %d, made %d\n%s", code, *made, stderr)
	}
}

func TestDoctorFixToolEntryIsRootAndTheReadingOneStaysRead(t *testing.T) {
	fix, ok := tools.Lookup("host.doctor.fix")
	if !ok || fix.Class != tools.ClassRoot || fix.Scope != tools.ScopeHost {
		t.Errorf("host.doctor.fix: %+v", fix)
	}
	if read, ok := tools.Lookup("host.doctor"); !ok || read.Class != tools.ClassRead {
		t.Errorf("host.doctor: %+v", read)
	}
}
