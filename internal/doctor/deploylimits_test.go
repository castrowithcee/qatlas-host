package doctor

import (
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// answerLimits makes the services answer container.limits with res, whoever asks.
func (f *fixture) answerLimits(res control.ContainerLimitsResult) *asks {
	a := &asks{answers: map[string]func(any) error{}}
	for _, target := range []string{TargetDeploy, InstanceTarget("alice")} {
		a.answers[target+" "+control.ContainerLimitsCommand] = func(result any) error {
			*result.(*control.ContainerLimitsResult) = res
			return nil
		}
	}
	f.env.Ask = a.ask
	return a
}

var (
	nearWeb = control.ContainerLimit{Stack: "shop", Name: "shop-web-1", Near: []control.LimitNear{{Resource: "memory", Detail: "memory reached 900 MiB of its limit of 1000 MiB (90%)",
		Suggestion: control.LimitSuggestion{Resource: "memory", Text: "set mem_limit: 1536m in the compose file"}}}}
	noLimitDB = control.ContainerLimit{Stack: "shop", Name: "shop-db-1", Missing: []control.LimitSuggestion{{Resource: "memory"}, {Resource: "processes"}}}
)

func TestDeployLimitsAreOkWithoutAFinding(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.answerLimits(control.ContainerLimitsResult{})
	f.want("deploy-limits", kit.SeverityOK)
}

func TestContainerNearALimitIsAWarningWithTheSuggestion(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.answerLimits(control.ContainerLimitsResult{Containers: []control.ContainerLimit{nearWeb}})
	got := f.want("deploy-limits.shop-shop-web-1-memory", kit.SeverityWarning)
	if !strings.Contains(got.Cause, "900 MiB") || !strings.Contains(got.NextStep, "mem_limit: 1536m") {
		t.Errorf("finding %+v", got)
	}
}

func TestContainersWithoutALimitAreOneInfoLine(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.answerLimits(control.ContainerLimitsResult{Containers: []control.ContainerLimit{noLimitDB, nearWeb}})
	got := f.want("deploy-limits.missing", kit.SeverityInfo)
	if !strings.Contains(got.Cause, "1 running containers") || !strings.Contains(got.Cause, "shop/shop-db-1 (memory and processes)") {
		t.Errorf("cause %q", got.Cause)
	}
	if _, ok := f.run().Find("deploy-limits.shop-shop-web-1-memory"); !ok {
		t.Error("the warning is missing next to the line")
	}
}

func TestManyContainersWithoutALimitAreCounted(t *testing.T) {
	var list []control.ContainerLimit
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		list = append(list, control.ContainerLimit{Stack: "s", Name: n, Missing: []control.LimitSuggestion{{Resource: "memory"}}})
	}
	if got := limitFindings("x", control.ContainerLimitsResult{Containers: list}); len(got) != 1 || !strings.Contains(got[0].Cause, "7 running containers") || !strings.HasSuffix(got[0].Cause, "and 2 more") {
		t.Errorf("findings %+v", got)
	}
}

func TestLimitsAreSkippedWithTheReason(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		want string
	}{
		{"service does not run", client.ErrNotRunning, NoServiceReason},
		{"older service", control.NewError(control.CodeUnknownCommand, "unknown command"), NoServiceReason},
		{"no runtime database", control.NewError(control.CodeNoMetrics, "no history of the containers"), "no history of the containers"},
	} {
		f := newFixture(t)
		f.setUpDeploy()
		a := f.answerLimits(control.ContainerLimitsResult{})
		a.answers[TargetDeploy+" "+control.ContainerLimitsCommand] = func(any) error { return c.err }
		if got := f.want("deploy-limits", kit.SeverityUnchecked); got.Reason != c.want {
			t.Errorf("%s: reason %q", c.name, got.Reason)
		}
	}
}

func TestLimitsWithoutAWayToAskAreUnchecked(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.want("deploy-limits", kit.SeverityUnchecked)
}

func TestInstanceLimitsAskTheInstance(t *testing.T) {
	f := newFixture(t)
	f.setUpInstance()
	a := f.answerLimits(control.ContainerLimitsResult{Containers: []control.ContainerLimit{nearWeb}})
	f.want("instance-alice-limits.shop-shop-web-1-memory", kit.SeverityWarning)
	if len(a.sent) == 0 || a.sent[len(a.sent)-1] != "instance:alice container.limits" {
		t.Errorf("sent %v", a.sent)
	}
}
