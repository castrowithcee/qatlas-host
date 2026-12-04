package doctor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// asks records the commands an administrator without root sends and answers each target with its function.
type asks struct {
	sent    []string
	answers map[string]func(result any) error
}

func (a *asks) ask(_ context.Context, target, command string, result any) error {
	a.sent = append(a.sent, target+" "+command)
	if fn := a.answers[target+" "+command]; fn != nil {
		return fn(result)
	}
	return nil
}

func (f *fixture) asAdmin() *asks {
	a := &asks{answers: map[string]func(any) error{}}
	f.root0 = false
	f.env.Ask = a.ask
	return a
}

func TestAdminChecksTheActionLogThroughTheHostService(t *testing.T) {
	f := newFixture(t)
	a := f.asAdmin()
	a.answers["host log.verify"] = func(result any) error {
		*result.(*control.HostLogVerifyResult) = control.HostLogVerifyResult{Intact: true}
		return nil
	}
	f.want("host-audit", kit.SeverityOK)
	if len(a.sent) != 1 || a.sent[0] != "host log.verify" {
		t.Fatalf("sent %v", a.sent)
	}
	a.answers["host log.verify"] = func(result any) error {
		*result.(*control.HostLogVerifyResult) = control.HostLogVerifyResult{Problems: []control.HostLogProblem{
			{Date: "2030-01-02", Seq: 2, Line: 2, Code: "chain-broken"}}}
		return nil
	}
	got := f.want("host-audit.broken", kit.SeverityError)
	if !strings.Contains(got.Cause, "hash chain") || !strings.Contains(got.Cause, "2030-01-02") {
		t.Errorf("cause %q", got.Cause)
	}
}

func TestServiceThatCannotAnswerLeavesTheCheckUnchecked(t *testing.T) {
	for name, err := range map[string]error{
		"not running":     fmt.Errorf("%w: gone", client.ErrNotRunning),
		"no access":       client.ErrNoAccess,
		"older service":   control.NewError(control.CodeUnknownCommand, "no such command"),
		"not an admin":    control.ErrNotAdmin(),
		"no access reply": control.ErrNoAccess(),
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.setUpDeploy()
			a := f.asAdmin()
			a.answers["host log.verify"] = func(any) error { return err }
			a.answers["deploy state.check"] = func(any) error { return err }
			for _, id := range []string{"host-audit", "deploy-stored"} {
				if got := f.want(id, kit.SeverityUnchecked); !strings.Contains(got.Reason, "sudo qhost doctor") {
					t.Errorf("%s reason %q", id, got.Reason)
				}
			}
		})
	}
}

func TestOtherFailureOfTheServiceIsAnErrorNotUnchecked(t *testing.T) {
	f := newFixture(t)
	a := f.asAdmin()
	a.answers["host log.verify"] = func(any) error { return control.NewError(control.CodeInternal, "boom") }
	if got := f.want("host-audit", kit.SeverityError); !strings.Contains(got.Cause, "boom") {
		t.Errorf("cause %q", got.Cause)
	}
}

func TestAdminChecksTheEngineThroughTheDeployService(t *testing.T) {
	f := newFixture(t)
	f.withDocker()
	f.env.Dial = func(context.Context, string) error { t.Error("a socket was dialed without root"); return nil }
	a := f.asAdmin()
	a.answers["host log.verify"] = func(result any) error {
		*result.(*control.HostLogVerifyResult) = control.HostLogVerifyResult{Intact: true}
		return nil
	}
	f.want("engines-socket", kit.SeverityOK)
	if !slices.Contains(a.sent, "deploy container.list") {
		t.Fatalf("sent %v", a.sent)
	}
	for _, code := range []string{control.CodeDockerUnreachable, control.CodeDockerPermission, control.CodeDockerTimeout} {
		a.answers["deploy container.list"] = func(any) error { return control.NewError(code, "the container engine is not reachable") }
		got := f.want("engines-socket", kit.SeverityError)
		if got.Subject != "/var/run/docker.sock" || got.Repair != nil || !strings.Contains(got.Cause, "cannot reach the engine") {
			t.Errorf("%s: %+v", code, got)
		}
	}
	a.answers["deploy container.list"] = func(any) error { return errors.New("x") }
	f.want("engines-socket", kit.SeverityError)
	a.answers["deploy container.list"] = func(any) error { return control.NewError(control.CodeUnknownCommand, "old") }
	f.want("engines-socket", kit.SeverityUnchecked)
}

func TestAdminChecksTheStoredStateAndEngineOfAnInstanceThroughItsService(t *testing.T) {
	f := newFixture(t)
	f.setUpInstance()
	a := f.asAdmin()
	a.answers["instance:alice state.check"] = func(result any) error {
		*result.(*control.StateCheckResult) = control.StateCheckResult{Refusals: []control.StateRefusal{
			{File: aliceState + "/sources.json", Kind: control.StateRefusalFormat, Field: "version", Found: 99, Present: true, Expected: 2}}}
		return nil
	}
	f.env.Dial = func(context.Context, string) error { t.Error("a socket was dialed without root"); return nil }
	r := f.run()
	if got, ok := r.Find("instance-alice-engine"); !ok || got.Severity != kit.SeverityOK {
		t.Errorf("engine %+v (found %v)", got, ok)
	}
	got, ok := r.Find("instance-alice-stored.var-lib-qhost-deploy-alice-sources-json")
	if !ok {
		for _, x := range r.Findings {
			if x.Check == "instance-alice-stored" {
				got, ok = x, true
			}
		}
	}
	if !ok || got.Severity != kit.SeverityError || !strings.Contains(got.Cause, "format number 99") {
		t.Fatalf("stored %+v (found %v)", got, ok)
	}
	a.answers["instance:alice container.list"] = func(any) error { return control.NewError(control.CodeDockerUnreachable, "no") }
	f.want("instance-alice-engine", kit.SeverityError)
}

func TestTransitionsStayUncheckedForAnAdmin(t *testing.T) {
	f := newFixture(t)
	f.asAdmin()
	f.want("transitions", kit.SeverityUnchecked)
}
