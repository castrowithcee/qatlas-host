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

func TestPlanRefusesAGroupForNow(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{
		"acme/sched": {"1.0.0", "1.1.0"}, "acme/start": {"1.0.0", "1.1.0"}, "acme/runner": {"1.0.0", "1.1.0"}, "other/db": {"1.0.0"},
	}})
	d := detector(srv.URL, anonymous)
	_, err := d.Plan(context.Background(), groupStack(), "", "", nil)
	var pe *PlanError
	if !errors.As(err, &pe) || pe.Kind != PlanRefused || pe.Variable != "SCHED_VERSION" {
		t.Fatalf("plan error = %v", err)
	}
	// A stack whose group has nothing to update, and variables outside a group, plan as before.
	st := groupStack()
	st.Rules.Update.Groups = nil
	if got, err := d.Plan(context.Background(), st, "", "", nil); err != nil || len(got) != 3 {
		t.Errorf("without the group: %+v, %v", got, err)
	}
}
