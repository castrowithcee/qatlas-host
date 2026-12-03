package updates

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/registry/registrytest"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

func sharedStack(major string, value string, repos ...string) stacks.Stack {
	var imgs []stacks.ImageVar
	for _, r := range repos {
		imgs = append(imgs, imgVar("APP_VERSION", host+"/demo/"+r, value))
	}
	return planStack("major", major, imgs...)
}

func TestSharedVariableOnlyMovesToVersionsAllImagesHave(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{
		"demo/web":      {"1.0.0", "1.1.0", "1.2.0", "1.3.0"},
		"demo/api":      {"1.0.0", "1.1.0", "1.3.0"},
		"demo/exporter": {"1.0.0", "1.1.0", "1.2.0", "1.3.0", "1.4.0"},
	}})
	d := detector(srv.URL, anonymous)
	st := sharedStack(stacks.MajorStepwise, "1.0.0", "web", "api", "exporter")
	// 1.2.0 is missing at one image and 1.4.0 at two: neither is taken
	got, err := d.Plan(context.Background(), st, "", "", nil)
	if want := steps("APP_VERSION", "1.0.0", "1.3.0"); err != nil || !slices.Equal(got, want) {
		t.Fatalf("plan = %+v, %v; want %+v", got, err, want)
	}
	items := check(t, d, st)["web"].Items
	if len(items) != 3 {
		t.Fatalf("items = %+v", items)
	}
	for _, it := range items {
		if it.Status != engine.UpdateAvailable || it.Selected != "1.3.0" {
			t.Errorf("item = %+v; want update to 1.3.0", it)
		}
	}
	// the version only some images have cannot be asked for either
	if _, err := d.Plan(context.Background(), st, "1.2.0", "", nil); err == nil {
		t.Error("a version missing at one image was planned")
	}
}

func TestSharedVariableMajorStepsAreInTheIntersection(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{
		"demo/web": {"1.0.0", "1.5.0", "2.0.0", "2.4.0", "3.0.0"},
		"demo/api": {"1.0.0", "1.5.0", "2.1.0", "2.4.0", "3.0.0"},
		"demo/job": {"1.0.0", "1.4.0", "2.4.0", "3.0.0"},
	}})
	d := detector(srv.URL, anonymous)
	got, err := d.Plan(context.Background(), sharedStack(stacks.MajorStepwise, "1.0.0", "web", "api", "job"), "", "", nil)
	if want := steps("APP_VERSION", "1.0.0", "2.4.0", "3.0.0"); err != nil || !slices.Equal(got, want) {
		t.Errorf("plan = %+v, %v; want %+v", got, err, want)
	}
}

func TestSharedVariableRegistryErrorFailsTheVariable(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{
		"demo/web": {"1.0.0", "1.1.0"},
		"demo/api": {"1.0.0", "1.1.0"},
	}})
	d := detector(srv.URL, anonymous)
	st := sharedStack(stacks.MajorStepwise, "1.0.0", "web", "gone", "api")
	got, err := d.Plan(context.Background(), st, "", "", nil)
	var pe *PlanError
	if !errors.As(err, &pe) || pe.Kind != PlanRegistry || pe.Text != textNotFound || got != nil {
		t.Errorf("plan = %+v, %v; want the registry error of the missing repository", got, err)
	}
	for _, it := range check(t, d, st)["web"].Items {
		want := TextPeerFailed
		if it.Image == host+"/demo/gone" {
			want = textNotFound
		}
		if it.Status != engine.UpdateError || it.Selected != "" || it.Error != want {
			t.Errorf("item = %+v; want error %q", it, want)
		}
		if Throttled(it) {
			t.Errorf("item %+v is throttled", it)
		}
	}
}

func TestSingleImageVariableInSeveralServicesFindsWhatItDid(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{"demo/app": planTags}})
	d := detector(srv.URL, anonymous)
	one := planStack("major", stacks.MajorStepwise, imgVar("APP_VERSION", host+"/demo/app", "1.0.0"))
	many := planStack("major", stacks.MajorStepwise,
		imgVar("APP_VERSION", host+"/demo/app", "1.0.0"), imgVar("APP_VERSION", host+"/demo/app", "1.0.0"))
	want := steps("APP_VERSION", "1.0.0", "1.1.0", "2.2.0", "3.1.0")
	for _, st := range []stacks.Stack{one, many} {
		got, err := d.Plan(context.Background(), st, "", "", nil)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("plan = %+v, %v; want %+v", got, err, want)
		}
		items := check(t, d, st)["web"].Items
		if len(items) != 1 || items[0].Status != engine.UpdateAvailable || items[0].Selected != "3.1.0" {
			t.Errorf("items = %+v", items)
		}
	}
}

func TestPreviewOfASharedVariableUsesTagsAllImagesHave(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{
		"demo/web":      {"1.0.0", "1.1.0", "1.2.0", "1.3.0"},
		"demo/api":      {"1.0.0", "1.1.0", "1.3.0"},
		"demo/exporter": {"1.0.0", "1.1.0", "1.2.0", "1.3.0", "1.4.0"},
	}})
	d := detector(srv.URL, anonymous)
	got, err := d.Preview(context.Background(), sharedStack(stacks.MajorStepwise, "1.0.0", "web", "api", "exporter"), "", nil)
	if err != nil || len(got) != 1 || got[0].Error != "" || got[0].Selected != "1.3.0" || !slices.Equal(got[0].Tags, []string{"1.3.0", "1.1.0", "1.0.0"}) {
		t.Errorf("preview = %+v, %v", got, err)
	}
	got, err = d.Preview(context.Background(), sharedStack(stacks.MajorStepwise, "1.0.0", "web", "gone", "api"), "", nil)
	if err != nil || len(got) != 1 || got[0].Error != textNotFound || got[0].Selected != "" || len(got[0].Tags) != 0 {
		t.Errorf("failed preview = %+v, %v", got, err)
	}
}
