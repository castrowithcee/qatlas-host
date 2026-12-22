package service_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
	"github.com/castrowithcee/qatlas-host/internal/registry/registrytest"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/service/servicetest"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// turnRig is a service whose demo-stack has an update in two steps, with example-admin as the caller.
type turnRig struct {
	*harness
	t     *testing.T
	p     *peers
	dep   *fakeDeployer
	group string
}

func startTurn(t *testing.T, d service.Docker) *turnRig {
	t.Helper()
	r := &turnRig{t: t, p: &peers{}, dep: &fakeDeployer{}}
	var seen atomic.Pointer[control.Registry]
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{"demo/app": {"0.9.1", "0.9.2", "1.2.3", "1.3.0", "2.0.0"}}})
	r.harness = boundWith(t, r.dep, map[string]string{servicetest.Settings("plain-stack"): manualRules,
		servicetest.Settings("demo-stack"): "version: 1\nupdate:\n  mode: automatic\n  ceiling: major\n"},
		withPeers(t, r.p, &seen), withDocker(d), withRegistry(srv.URL), func(c *service.Config) { r.group = c.GroupFile })
	return r
}

func (r *turnRig) remove(id string) {
	r.t.Helper()
	r.p.as(0)
	if err := r.call(control.GrantRemoveCommand, control.GrantRemoveArgs{ID: id}, nil); err != nil {
		r.t.Error(err)
	}
}

type updateAnswer struct {
	res control.UpdateRunResult
	err error
}

// begin starts the update of demo-stack as uid and returns once it holds the stack.
func (r *turnRig) begin(uid uint32) <-chan updateAnswer {
	r.t.Helper()
	r.p.as(uid)
	done := make(chan updateAnswer, 1)
	go func() {
		res, err := r.update(control.UpdateRunArgs{Stacks: []string{"demo-stack"}})
		done <- updateAnswer{res, err}
	}()
	for deadline := testwait.Deadline(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var st control.StatusResult
		if err := r.call(control.StatusCommand, nil, &st); err != nil {
			r.t.Fatal(err)
		}
		if slices.ContainsFunc(st.Engine.Stacks, func(s control.StackStatus) bool {
			return s.Name == "demo-stack" && (s.ActiveRun != "" || s.Busy != "")
		}) {
			return done
		}
		if time.Now().After(deadline) {
			r.t.Fatal("the update does not wait")
		}
	}
}

// logged returns the code the action log has for the newest request of command.
func (r *turnRig) logged(command string) (code, grant string) {
	r.t.Helper()
	r.p.as(0)
	var res control.DeployLogListResult
	if err := r.call(control.HostLogListCommand, control.HostLogListArgs{Action: command}, &res); err != nil || len(res.Entries) == 0 {
		r.t.Fatalf("log %+v, %v", res, err)
	}
	return res.Entries[0].ErrorCode, res.Entries[0].Grant
}

func TestAWaitingUpdateBeginsOnlyWhileTheRightOfItsUserHolds(t *testing.T) {
	for name, c := range map[string]struct {
		uid   uint32
		end   func(r *turnRig, id string)
		steps int
	}{
		"removed": {exampleAdmin, func(r *turnRig, id string) { r.remove(id) }, 0},
		"expired": {exampleAdmin, func(r *turnRig, id string) {
			formatnumtest.Seed(r.t, grantsFile(r.harness), `{"schema":1,"grants":[`+
				fmt.Sprintf(grantRow, id, "example-admin", exampleAdmin, control.GrantActionUpdateRun, "demo-stack", `,"expires":"2020-01-01"`)+`]}`)
		}, 0},
		"no administrator any more": {exampleAdmin, func(r *turnRig, _ string) {
			if err := os.WriteFile(r.group, []byte("sudo:x:27:\nqhost:x:990:example-admin,example-reader\n"), 0o600); err != nil {
				r.t.Error(err)
			}
		}, 0},
		"still valid": {exampleAdmin, func(*turnRig, string) {}, 2},
		"root":        {0, func(r *turnRig, id string) { r.remove(id) }, 2},
	} {
		t.Run(name, func(t *testing.T) {
			r := startTurn(t, &fakeDocker{})
			id := grant(t, r.harness, r.p, control.GrantActionUpdateRun, "demo-stack")
			entered, release := r.dep.hold()
			r.p.as(0)
			if err := r.call(control.DeployCommand, control.DeployArgs{Stack: "plain-stack"}, nil); err != nil {
				t.Fatal(err)
			}
			<-entered
			done := r.begin(c.uid)
			c.end(r, id)
			release()
			got := <-done
			if pushed := r.git.Pushed(); len(pushed) != c.steps {
				t.Fatalf("pushed %q, want %d", pushed, c.steps)
			}
			code, granted := r.logged(control.UpdateRunCommand)
			if c.steps > 0 {
				if got.err != nil || len(got.res.Stacks[0].Steps) != c.steps || code != "" {
					t.Fatalf("answer %+v, code %q", got, code)
				}
				return
			}
			wantCode(t, got.err, control.CodeNotRoot)
			if !strings.Contains(got.err.Error(), "the grant for this ended") {
				t.Errorf("answer %v", got.err)
			}
			if code != control.CodeNotRoot || granted != id {
				t.Errorf("logged code %q, grant %q", code, granted)
			}
		})
	}
}

func TestAnUpdateWhoseGrantEndsBetweenItsStepsStopsThere(t *testing.T) {
	r := startTurn(t, &fakeDocker{})
	id := grant(t, r.harness, r.p, control.GrantActionUpdateRun, "demo-stack")
	entered, release := r.dep.hold()
	done := r.begin(exampleAdmin)
	<-entered
	r.remove(id)
	release()
	got := <-done
	if got.err != nil {
		t.Fatal(got.err)
	}
	steps := got.res.Stacks[0].Steps
	if len(steps) != 2 || steps[0].Result != engine.ResultSucceeded || steps[1].Result != "" || steps[1].Run != "" ||
		!strings.Contains(steps[1].Error, "the right to this update ended") {
		t.Fatalf("steps %+v", steps)
	}
	if pushed := r.git.Pushed(); len(pushed) != 1 {
		t.Fatalf("pushed %q", pushed)
	}
	if code, granted := r.logged(control.UpdateRunCommand); code != control.CodeNotRoot || granted != id {
		t.Errorf("logged code %q, grant %q", code, granted)
	}
}

func TestARestartWhoseGrantEndsBeforeItBeginsDoesNotRun(t *testing.T) {
	d := &orderDocker{fakeDocker: &fakeDocker{details: map[string]docker.Details{}}}
	r := startTurn(t, d)
	ct := docker.Details{Container: running("c1", "demo-stack-app-1", map[string]string{lblProject: "demo-stack", lblDir: filepath.Join(r.dir, "demo-stack")})}
	d.details["demo-stack-app-1"], d.details["c1"] = ct, ct
	id := grant(t, r.harness, r.p, control.GrantActionContainerRestart, "demo-stack")
	restart := func() error {
		r.p.as(exampleAdmin)
		return r.call(control.ContainerRestartCommand, control.ContainerActionArgs{Name: "demo-stack-app-1"}, nil)
	}
	if err := restart(); err != nil {
		t.Fatal(err)
	}
	ran := d.calls()
	looks := 0
	end := func() {
		if looks++; looks == 2 { // the first look belongs to the check, the second to the action
			r.remove(id)
		}
	}
	d.looked.Store(&end)
	wantCode(t, restart(), control.CodeNotRoot)
	if got := d.calls(); len(ran) != 1 || !slices.Equal(got, ran) {
		t.Fatalf("calls %v, before %v", got, ran)
	}
	if code, granted := r.logged(control.ContainerRestartCommand); code != control.CodeNotRoot || granted != id {
		t.Errorf("logged code %q, grant %q", code, granted)
	}
}
