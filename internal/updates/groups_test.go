package updates

import (
	"context"
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/registry/registrytest"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

func groupStack() stacks.Stack {
	st := planStack("major", stacks.MajorStepwise,
		imgVar("SCHED_VERSION", host+"/acme/sched", "1.0.0"),
		imgVar("START_VERSION", host+"/acme/start", "1.0.0"),
		imgVar("RUNNER_VERSION", host+"/acme/runner", "1.0.0"),
		imgVar("DB_VERSION", host+"/other/db", "1.0.0"))
	st.Rules.Update.Groups = map[string][]string{"acme": {"SCHED_VERSION", "START_VERSION", "RUNNER_VERSION"}}
	return st
}

func TestGroupOffersOnlyAVersionEveryVariableHas(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{
		"acme/sched":  {"1.0.0", "1.1.0", "1.2.0", "1.3.0"},
		"acme/start":  {"1.0.0", "1.1.0", "1.3.0"},
		"acme/runner": {"1.0.0", "1.1.0", "1.2.0", "1.3.0", "1.4.0"},
		"other/db":    {"1.0.0", "1.4.0"},
	}})
	d := detector(srv.URL, anonymous)
	for _, it := range check(t, d, groupStack())["web"].Items {
		want := "1.3.0"
		if it.Variable == "DB_VERSION" {
			want = "1.4.0" // not in the group: its own tags only
		}
		if it.Status != engine.UpdateAvailable || it.Selected != want {
			t.Errorf("item = %+v; want update to %s", it, want)
		}
	}
}

func TestGroupFailureOfOneImageFailsTheWholeGroup(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{
		"acme/sched": {"1.0.0", "1.1.0"}, "acme/runner": {"1.0.0", "1.1.0"}, "other/db": {"1.0.0", "1.1.0"},
	}})
	d := detector(srv.URL, anonymous)
	for _, it := range check(t, d, groupStack())["web"].Items {
		switch {
		case it.Variable == "DB_VERSION" && it.Status != engine.UpdateAvailable:
			t.Errorf("DB_VERSION = %+v", it)
		case it.Variable == "START_VERSION" && (it.Status != engine.UpdateError || it.Error != textNotFound):
			t.Errorf("START_VERSION = %+v; want its own error", it)
		case it.Variable != "DB_VERSION" && it.Variable != "START_VERSION" && it.Error != TextPeerFailed:
			t.Errorf("%s = %+v; want the peer text", it.Variable, it)
		}
	}
}

func groupRegistry(t *testing.T, tags []string) *Detector {
	t.Helper()
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{
		"acme/sched": tags, "acme/start": tags, "acme/runner": tags, "other/db": {"1.0.0"},
	}})
	return detector(srv.URL, anonymous)
}

func TestPlanMovesAGroupInOneStep(t *testing.T) {
	d := groupRegistry(t, []string{"1.0.0", "1.1.0"})
	got, err := d.Plan(context.Background(), groupStack(), "", "", nil)
	want := []engine.VersionStep{{Variable: "SCHED_VERSION", Also: []string{"START_VERSION", "RUNNER_VERSION"}, From: "1.0.0", To: "1.1.0"}}
	if err != nil || !sameSteps(got, want) {
		t.Fatalf("plan %+v, %v; want %+v", got, err, want)
	}
	// A stack without the group plans one step per variable.
	st := groupStack()
	st.Rules.Update.Groups = nil
	if got, err := d.Plan(context.Background(), st, "", "", nil); err != nil || len(got) != 3 {
		t.Errorf("without the group: %+v, %v", got, err)
	}
}

func TestPlanGroupGoesStepwiseForTheWholeGroup(t *testing.T) {
	d := groupRegistry(t, []string{"1.0.0", "1.2.0", "2.3.0", "3.1.0"})
	got, err := d.Plan(context.Background(), groupStack(), "3.1.0", "START_VERSION", nil)
	if err != nil || len(got) != 3 {
		t.Fatalf("plan %+v, %v", got, err)
	}
	for i, to := range []string{"1.2.0", "2.3.0", "3.1.0"} {
		if got[i].Variable != "START_VERSION" || len(got[i].Also) != 2 || got[i].To != to {
			t.Errorf("step %d = %+v", i, got[i])
		}
	}
}

func TestPlanGroupLockOfOneVariableCutsThePathForAll(t *testing.T) {
	d := groupRegistry(t, []string{"1.0.0", "1.1.0"})
	got, err := d.Plan(context.Background(), groupStack(), "", "", map[string]string{"RUNNER_VERSION": "1.1.0"})
	if err != nil || len(got) != 0 {
		t.Fatalf("plan %+v, %v", got, err)
	}
}

func TestPlanRefusesAGroupOnDifferentVersions(t *testing.T) {
	d := groupRegistry(t, []string{"1.0.0", "1.1.0"})
	st := groupStack()
	st.Images[1].Value = "0.9.0"
	_, err := d.Plan(context.Background(), st, "", "", nil)
	var pe *PlanError
	if !errors.As(err, &pe) || pe.Kind != PlanRefused || pe.Variable != "START_VERSION" {
		t.Fatalf("plan error = %v", err)
	}
}
