package updates

import (
	"context"
	"errors"
	"os"
	"path/filepath"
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

func TestPlanUpdatesAVersionThatOnlyTheComposeDefaultGives(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{"demo/app": demoTags}})
	d := detector(srv.URL, anonymous)
	tagVar := imgVar("X_TAG", host+"/demo/app", "1.0.0")
	for name, img := range map[string]stacks.ImageVar{
		"whole image, in .env": wholeVar("1.0.0", stacks.SourceEnv),
		"whole image, default": wholeVar("1.0.0", stacks.SourceDefault),
		"tag, default":         func() stacks.ImageVar { tagVar.Source = stacks.SourceDefault; return tagVar }(),
	} {
		got, err := d.Plan(context.Background(), planStack("minor", stacks.MajorStepwise, img), "1.1.0", "", nil)
		if err != nil || len(got) == 0 || got[0].Variable != img.Var || got[0].From != "1.0.0" || got[len(got)-1].To != "1.1.0" {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
	// Nothing to update is no refusal.
	if got, err := d.Plan(context.Background(), planStack("minor", stacks.MajorStepwise, wholeVar("2.1.0", stacks.SourceDefault)), "", "", nil); err != nil || got != nil {
		t.Errorf("current: %+v, %v", got, err)
	}
}

func TestPlanRefusesADefaultVersionThatSecretsEnvSets(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{"demo/app": demoTags}})
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, stacks.SecretsFile), []byte("X_IMAGE=demo/app:1.0.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	st := planStack("minor", stacks.MajorStepwise, wholeVar("1.0.0", stacks.SourceDefault))
	st.Dir = dir
	got, err := detector(srv.URL, anonymous).Plan(context.Background(), st, "1.1.0", "", nil)
	var pe *PlanError
	if !errors.As(err, &pe) || pe.Kind != PlanRefused || got != nil || !strings.Contains(pe.Text, "secrets.env") {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestCheckCarriesTheOriginOfAnEnvironmentVariable(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{"demo/app": demoTags}})
	img := wholeVar("1.0.0", stacks.SourceDefault)
	img.Origin = stacks.OriginEnvironment
	got := check(t, detector(srv.URL, anonymous), stackOf("plain", "major", nil, img), stackOf("image", "major", nil, wholeVar("1.0.0", stacks.SourceDefault)))
	if it := got["plain"].Items[0]; it.Origin != stacks.OriginEnvironment || it.Status != engine.UpdateAvailable {
		t.Errorf("environment: %+v", it)
	}
	if it := got["image"].Items[0]; it.Origin != "" {
		t.Errorf("image: %+v", it)
	}
}
