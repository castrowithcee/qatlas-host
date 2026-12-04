package updates

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/registry/registrytest"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

var planTags = []string{"1.0.0", "1.0.1", "1.1.0", "2.0.0", "2.2.0", "2.3.0-rc.1", "3.0.0", "3.1.0", "3.1.0-alpine"}

func planStack(ceiling, major string, imgs ...stacks.ImageVar) stacks.Stack {
	st := stackOf("web", ceiling, nil, imgs...)
	st.Rules.Update.Major = major
	return st
}

func steps(variable string, versions ...string) []engine.VersionStep {
	var out []engine.VersionStep
	for i := 1; i < len(versions); i++ {
		out = append(out, engine.VersionStep{Variable: variable, From: versions[i-1], To: versions[i]})
	}
	return out
}

func TestPlanTargets(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{"demo/app": planTags, "demo/db": {"5.0.0", "5.0.1"}}})
	d := detector(srv.URL, anonymous)
	app := imgVar("APP_VERSION", host+"/demo/app", "1.0.0")
	for _, tc := range []struct {
		name   string
		st     stacks.Stack
		target string
		want   []engine.VersionStep
	}{
		{"within the ceiling", planStack("minor", stacks.MajorStepwise, app), "", steps("APP_VERSION", "1.0.0", "1.1.0")},
		{"major ceiling stepwise", planStack("major", stacks.MajorStepwise, app), "", steps("APP_VERSION", "1.0.0", "1.1.0", "2.2.0", "3.1.0")},
		{"major ceiling direct", planStack("major", stacks.MajorDirect, app), "", steps("APP_VERSION", "1.0.0", "3.1.0")},
		{"explicit above the ceiling", planStack("patch", stacks.MajorStepwise, app), "2.0.0", steps("APP_VERSION", "1.0.0", "1.1.0", "2.0.0")},
		{"explicit direct", planStack("patch", stacks.MajorDirect, app), "3.0.0", steps("APP_VERSION", "1.0.0", "3.0.0")},
		{"nothing newer", planStack("minor", stacks.MajorStepwise, imgVar("APP_VERSION", host+"/demo/app", "1.1.0")), "", nil},
		{"not comparable is skipped", planStack("minor", stacks.MajorStepwise, imgVar("APP_VERSION", host+"/demo/app", "latest")), "", nil},
		{"each variable in turn", planStack("minor", stacks.MajorStepwise, app, imgVar("DB_VERSION", host+"/demo/db", "5.0.0"), app),
			"", append(steps("APP_VERSION", "1.0.0", "1.1.0"), steps("DB_VERSION", "5.0.0", "5.0.1")...)},
	} {
		got, err := d.Plan(context.Background(), tc.st, tc.target, "", nil)
		if err != nil || !sameSteps(got, tc.want) {
			t.Errorf("%s: %+v, %v; want %+v", tc.name, got, err, tc.want)
		}
	}
}

func TestPlanMinorLine(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{"demo/app": planTags, "demo/db": {"5.0.0", "5.0.1"}}})
	d := detector(srv.URL, anonymous)
	app := imgVar("APP_VERSION", host+"/demo/app", "1.0.0")
	minor := func(ceiling, major string) stacks.Stack {
		st := planStack(ceiling, major, app)
		st.Rules.Update.Line = map[string]string{"APP_VERSION": stacks.LineMinor}
		return st
	}
	for _, tc := range []struct {
		name   string
		st     stacks.Stack
		target string
		want   []engine.VersionStep
	}{
		{"ceiling minor stays in the major version", minor("minor", stacks.MajorStepwise), "", steps("APP_VERSION", "1.0.0", "1.0.1", "1.1.0")},
		{"ceiling major goes line by line", minor("major", stacks.MajorStepwise), "", steps("APP_VERSION", "1.0.0", "1.0.1", "1.1.0", "2.0.0", "2.2.0", "3.0.0", "3.1.0")},
		{"major direct does not apply", minor("major", stacks.MajorDirect), "", steps("APP_VERSION", "1.0.0", "1.0.1", "1.1.0", "2.0.0", "2.2.0", "3.0.0", "3.1.0")},
		{"explicit target", minor("patch", stacks.MajorDirect), "2.2.0", steps("APP_VERSION", "1.0.0", "1.0.1", "1.1.0", "2.0.0", "2.2.0")},
	} {
		got, err := d.Plan(context.Background(), tc.st, tc.target, "", nil)
		if err != nil || !sameSteps(got, tc.want) {
			t.Errorf("%s: %+v, %v; want %+v", tc.name, got, err, tc.want)
		}
	}
}

func TestPlanVariable(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{"demo/app": planTags, "demo/db": {"5.0.0", "5.0.1"}}})
	d := detector(srv.URL, anonymous)
	st := planStack("minor", stacks.MajorStepwise, imgVar("APP_VERSION", host+"/demo/app", "1.0.0"), imgVar("DB_VERSION", host+"/demo/db", "5.0.0"))
	got, err := d.Plan(context.Background(), st, "5.0.1", "DB_VERSION", nil)
	if err != nil || !sameSteps(got, steps("DB_VERSION", "5.0.0", "5.0.1")) {
		t.Errorf("named variable: %+v, %v", got, err)
	}
	for _, tc := range []struct{ variable, want string }{
		{"", "--var: APP_VERSION, DB_VERSION"},
		{"OTHER", "no image version variable OTHER; its variables are APP_VERSION, DB_VERSION"},
	} {
		got, err := d.Plan(context.Background(), st, "5.0.1", tc.variable, nil)
		var pe *PlanError
		if !errors.As(err, &pe) || pe.Kind != PlanVersion || got != nil || !strings.Contains(pe.Text, tc.want) {
			t.Errorf("variable %q: %+v, %v; want %q", tc.variable, got, err, tc.want)
		}
	}
}

func TestPlanRefusals(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{"demo/app": planTags}})
	d := detector(srv.URL, anonymous)
	app := imgVar("APP_VERSION", host+"/demo/app", "2.0.0")
	unset := app
	unset.Source = stacks.SourceUnset
	filtered := planStack("minor", stacks.MajorStepwise, app)
	filtered.Rules.Update.Tags = map[string]*regexp.Regexp{"APP_VERSION": regexp.MustCompile(`^2\.`)}
	for _, tc := range []struct {
		name, target, kind string
		st                 stacks.Stack
	}{
		{"below", "1.1.0", PlanVersion, planStack("minor", stacks.MajorStepwise, app)},
		{"equal", "2.0.0", PlanVersion, planStack("minor", stacks.MajorStepwise, app)},
		{"unknown", "9.0.0", PlanVersion, planStack("minor", stacks.MajorStepwise, app)},
		{"other variant", "3.1.0-alpine", PlanVersion, planStack("minor", stacks.MajorStepwise, app)},
		{"pre-release", "2.3.0-rc.1", PlanVersion, planStack("minor", stacks.MajorStepwise, app)},
		{"filtered", "3.1.0", PlanVersion, filtered},
		{"not comparable", "3.1.0", PlanVersion, planStack("minor", stacks.MajorStepwise, imgVar("APP_VERSION", host+"/demo/app", "latest"))},
		{"two variables", "3.1.0", PlanVersion, planStack("minor", stacks.MajorStepwise, app, imgVar("DB_VERSION", host+"/demo/app", "1.0.0"))},
		{"deploy-only", "", PlanRefused, func() stacks.Stack {
			st := planStack("minor", stacks.MajorStepwise, app)
			st.EnvErr = errors.New(".env: line 3: expected KEY=VALUE")
			return st
		}()},
		{"no rules", "", PlanRefused, stacks.Stack{Name: "web", Images: []stacks.ImageVar{app}}},
		{"not in .env", "", PlanRefused, planStack("minor", stacks.MajorStepwise, unset)},
		{"registry", "", PlanRegistry, planStack("minor", stacks.MajorStepwise, imgVar("APP_VERSION", host+"/demo/missing", "2.0.0"))},
	} {
		got, err := d.Plan(context.Background(), tc.st, tc.target, "", nil)
		var pe *PlanError
		if !errors.As(err, &pe) || pe.Kind != tc.kind || got != nil {
			t.Errorf("%s: %+v, %v; want a %s error", tc.name, got, err, tc.kind)
		}
	}
}

func TestPlanSkipsAFailedVersionWithoutTarget(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{"demo/app": planTags}})
	d := detector(srv.URL, anonymous)
	app := imgVar("APP_VERSION", host+"/demo/app", "1.0.0")
	st := planStack("major", stacks.MajorStepwise, app)
	for _, tc := range []struct {
		name   string
		failed map[string]string
		target string
		want   []engine.VersionStep
	}{
		{"locked version is not planned, the steps before it are", map[string]string{"APP_VERSION": "3.1.0"}, "", steps("APP_VERSION", "1.0.0", "1.1.0", "2.2.0")},
		{"locked step of the path stops the path before it", map[string]string{"APP_VERSION": "2.2.0"}, "", steps("APP_VERSION", "1.0.0", "1.1.0")},
		{"locked first step plans nothing", map[string]string{"APP_VERSION": "1.1.0"}, "", nil},
		{"another variable does not lock", map[string]string{"DB_VERSION": "3.1.0"}, "", steps("APP_VERSION", "1.0.0", "1.1.0", "2.2.0", "3.1.0")},
		{"a lower lock does not matter", map[string]string{"APP_VERSION": "0.9.0"}, "", steps("APP_VERSION", "1.0.0", "1.1.0", "2.2.0", "3.1.0")},
		{"explicit version ignores the lock", map[string]string{"APP_VERSION": "1.1.0"}, "1.1.0", steps("APP_VERSION", "1.0.0", "1.1.0")},
	} {
		got, err := d.Plan(context.Background(), st, tc.target, "", tc.failed)
		if err != nil || !sameSteps(got, tc.want) {
			t.Errorf("%s: %+v, %v; want %+v", tc.name, got, err, tc.want)
		}
	}
	// A higher version than the locked one is planned, as the path to it does not visit the locked one.
	st = planStack("minor", stacks.MajorStepwise, app)
	got, err := d.Plan(context.Background(), st, "", "", map[string]string{"APP_VERSION": "1.0.1"})
	if err != nil || !sameSteps(got, steps("APP_VERSION", "1.0.0", "1.1.0")) {
		t.Errorf("higher version: %+v, %v", got, err)
	}
}

// sameSteps compares plans, where nil and empty are the same.
func sameSteps(a, b []engine.VersionStep) bool {
	return slices.EqualFunc(a, b, func(x, y engine.VersionStep) bool { return reflect.DeepEqual(x, y) })
}
