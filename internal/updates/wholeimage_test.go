package updates

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/registry/registrytest"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

func wholeVar(value, source string) stacks.ImageVar {
	return stacks.ImageVar{Service: "app", Image: host + "/demo/app", Var: "X_IMAGE", Value: value, Source: source, Whole: true}
}

func TestCheckFindsVersionsOfAWholeImageVariableUnderItsRules(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{"demo/app": demoTags}})
	filter := map[string]*regexp.Regexp{"X_IMAGE": regexp.MustCompile(`^1\.0\.`)}
	got := check(t, detector(srv.URL, anonymous),
		stackOf("plain", "major", nil, wholeVar("1.0.0", stacks.SourceEnv)),
		stackOf("filtered", "major", filter, wholeVar("1.0.0", stacks.SourceEnv)))
	if it := got["plain"].Items[0]; it.Status != engine.UpdateAvailable || it.Selected != "2.0.0" || it.Variable != "X_IMAGE" || it.Current != "1.0.0" {
		t.Errorf("plain: %+v", it)
	}
	if it := got["filtered"].Items[0]; it.Status != engine.UpdateAvailable || it.Selected != "1.0.1" {
		t.Errorf("the tag filter did not apply: %+v", it)
	}
}

func TestPlanRefusesAWholeImageVariable(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{"demo/app": demoTags}})
	d := detector(srv.URL, anonymous)
	for _, target := range []string{"", "1.1.0"} {
		got, err := d.Plan(context.Background(), planStack("minor", stacks.MajorStepwise, wholeVar("1.0.0", stacks.SourceEnv)), target, "", nil)
		var pe *PlanError
		if !errors.As(err, &pe) || pe.Kind != PlanRefused || got != nil || !strings.Contains(pe.Text, "whole-image variables are updated from the next release") {
			t.Errorf("target %q: %+v, %v", target, got, err)
		}
	}
	// Nothing to update is no refusal.
	if got, err := d.Plan(context.Background(), planStack("minor", stacks.MajorStepwise, wholeVar("2.1.0", stacks.SourceEnv)), "", "", nil); err != nil || got != nil {
		t.Errorf("current: %+v, %v", got, err)
	}
}
