package stationrun

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
	"github.com/castrowithcee/qatlas-host/internal/stationrecords"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

const restartWeb = "systemctl restart -- " + web

func TestAnOrderRunsOnceThroughTheJournal(t *testing.T) {
	w := newWorld(t)
	data, number := w.restart(web)
	code, state := w.ask(request{Task: TaskRun, Station: "desk", Order: data})
	if code != "" || !reflect.DeepEqual(state, State{Number: number, State: control.StationOrderRunning}) || w.commands() != restartWeb {
		t.Fatalf("code %q, state %+v, ran %q", code, state, w.commands())
	}
	if got := w.state("desk", number); got != stateDone {
		t.Errorf("state %s", got)
	}
	open, err := w.runner.Records.Open()
	if err != nil || len(open) != 1 || open[0].JournalID == "" || open[0].Result != hostchange.ResultApplied {
		t.Fatalf("open %+v, %v", open, err)
	}
	j, _ := w.runner.Journal()
	if e, err := j.Get(open[0].JournalID); err != nil || e.Station != "desk" || e.Result != hostchange.ResultApplied {
		t.Errorf("journal %+v, %v", e, err)
	}
	w.refused("the same order again", data, control.CodeOrderUsed)
}

func TestTheSameOrderAtTheSameTimeRunsOnce(t *testing.T) {
	w := newWorld(t)
	client := w.socket()
	data, number := w.restart(web)
	var wg sync.WaitGroup
	var mu sync.Mutex
	codes := map[string]int{}
	for range 8 {
		wg.Go(func() {
			state, err := client.Run(t.Context(), "desk", data, nil)
			var refused *Error
			mu.Lock()
			defer mu.Unlock()
			switch {
			case errors.As(err, &refused):
				codes[refused.Code]++
			case err != nil:
				t.Errorf("run: %v", err)
			default:
				codes[state.State]++
			}
		})
	}
	wg.Wait()
	if codes[control.StationOrderRunning] != 1 || codes[control.CodeOrderUsed] != 7 {
		t.Errorf("answers %v", codes)
	}
	testwait.Until(t, 5*time.Second, "the end of the order", func() bool { return w.state("desk", number) == stateDone })
	if w.commands() != restartWeb {
		t.Errorf("ran %q", w.commands())
	}
}

func TestClaimIsExclusiveWithoutTheLockOfTheJournal(t *testing.T) {
	w := newWorld(t)
	data, _ := w.restart(web)
	o, err := w.gate.Check(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	won := make(chan *stationrecords.Claimed, 8)
	for range 8 {
		wg.Go(func() {
			if c, err := w.runner.Records.Claim(o, o.Args, 0); err == nil {
				won <- c
			} else if !errors.Is(err, stationrecords.ErrUsed) {
				t.Errorf("claim: %v", err)
			}
		})
	}
	wg.Wait()
	if len(won) != 1 {
		t.Fatalf("%d claims", len(won))
	}
	(<-won).Release()
}

// The answer comes while the action still runs, and the run needs nobody to wait for it.
func TestTheRunGoesOnWithoutTheConnection(t *testing.T) {
	w := newWorld(t)
	release := make(chan struct{})
	w.onRun = func(context.Context) error { <-release; return nil }
	client := w.socket()
	data, number := w.restart(web)
	if s, err := client.Run(t.Context(), "desk", data, nil); err != nil || s.State != control.StationOrderRunning {
		t.Fatalf("%+v, %v", s, err)
	}
	if s, err := client.State(t.Context(), "desk", number); err != nil || s.State != control.StationOrderRunning {
		t.Errorf("%+v, %v", s, err)
	}
	w.runner.LockWait = time.Millisecond
	other, _ := w.restart(web)
	var refused *Error
	if _, err := client.Run(t.Context(), "desk", other, nil); !errors.As(err, &refused) || refused.Code != control.CodeOrderBusy {
		t.Errorf("a second order during the first: %v", err)
	}
	close(release)
	testwait.Until(t, 5*time.Second, "the end of the order", func() bool { return w.state("desk", number) == stateDone })
	if w.commands() != restartWeb {
		t.Errorf("ran %q", w.commands())
	}
}

func TestACrashAfterTheClaimIsUnclearAndNeverRunsAgain(t *testing.T) {
	w := newWorld(t)
	data, number := w.restart(web)
	o, err := w.gate.Check(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	c, err := w.runner.Records.Claim(o, o.Args, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := w.state("desk", number); got != control.StationOrderRunning {
		t.Errorf("state before the crash %s", got)
	}
	c.Release()
	if got := w.state("desk", number); got != stateUnclear {
		t.Errorf("state after the crash %s", got)
	}
	w.refused("after the crash", data, control.CodeOrderUsed)
	open, err := w.runner.Records.Open()
	if err != nil || len(open) != 1 || open[0].State != stateUnclear {
		t.Errorf("open %+v, %v", open, err)
	}
}

func TestARunThatIsBrokenOffIsUnclear(t *testing.T) {
	w := newWorld(t)
	ctx, cancel := context.WithCancel(t.Context())
	w.onRun = func(ctx context.Context) error { cancel(); <-ctx.Done(); return ctx.Err() }
	data, number := w.restart(web)
	raw, _ := json.Marshal(request{Task: TaskRun, Station: "desk", Order: data})
	_, run := w.runner.serve(ctx, strings.NewReader(string(raw)))
	run()
	if got := w.state("desk", number); got != stateUnclear {
		t.Errorf("state %s", got)
	}
}

func TestAFailedActionTellsNoReason(t *testing.T) {
	w := newWorld(t)
	w.onRun = func(context.Context) error { return errors.New("exit status 1: /srv/secret-path") }
	data, number := w.restart(web)
	if code := w.send(data); code != "" {
		t.Fatal(code)
	}
	resp, _ := w.start(request{Task: TaskState, Station: "desk", Number: number})
	if got := string(resp.Result); got != `{"number":"`+number+`","state":"failed"}` {
		t.Errorf("answer %s", got)
	}
}

func TestRemovingThePermissionCountsAtTheNextOrder(t *testing.T) {
	w := newWorld(t)
	first, _ := w.restart(web)
	second, _ := w.restart(web)
	if code := w.send(first); code != "" {
		t.Fatal(code)
	}
	w.permit()
	w.refused("after the removal", second, control.CodeOrderNotPermitted)
}

// The removal holds the lock of the journal, so an order that waits for it is checked against what holds afterwards.
func TestAnOrderThatWaitsForTheRemovalOfItsPermissionDoesNotRun(t *testing.T) {
	w := newWorld(t)
	client := w.socket()
	j, err := w.runner.Journal()
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := j.Lock()
	if err != nil {
		t.Fatal(err)
	}
	checked := make(chan struct{}, 2)
	check := w.runner.Check
	w.runner.Check = func(ctx context.Context, data []byte) (stationorder.Order, error) {
		o, err := check(ctx, data)
		checked <- struct{}{}
		return o, err
	}
	data, _ := w.restart(web)
	done := make(chan error, 1)
	go func() { _, err := client.Run(t.Context(), "desk", data, nil); done <- err }()
	<-checked
	w.permit()
	unlock()
	var refused *Error
	if err := <-done; !errors.As(err, &refused) || refused.Code != control.CodeOrderNotPermitted || w.commands() != "" {
		t.Errorf("error %v, ran %q", err, w.commands())
	}
}

func TestEveryCallerWithoutTheKeyOfAPermittedStationRunsNothing(t *testing.T) {
	w := newWorld(t)
	good, _ := w.restart(web)

	// The caller has the rights of the host service, so it may connect and may ask for everything, but it has no key.
	forged := map[string]any{}
	if err := json.Unmarshal(good, &forged); err != nil {
		t.Fatal(err)
	}
	other, _ := w.restart("demo-db.service")
	stolen := map[string]any{}
	if err := json.Unmarshal(other, &stolen); err != nil {
		t.Fatal(err)
	}
	forged["order"] = stolen["order"]
	mixed, _ := json.Marshal(forged)
	w.refused("the signature of another order", mixed, control.CodeOrderInvalid)
	w.refused("no order", nil, control.CodeOrderInvalid)
	w.refused("not an order", []byte(`{"action":"service.restart"}`), control.CodeOrderInvalid)

	lab, _ := w.order("lab", hostchange.ActionServiceRestart, web)
	w.refused("the order of another station", lab, control.CodeOrderNotPermitted)
	if code, _ := w.ask(request{Task: TaskRun, Station: "lab", Order: lab}); code != control.CodeOrderNotPermitted {
		t.Errorf("a station without a permission: %s", code)
	}
	if code, _ := w.ask(request{Task: TaskRun, Station: "lab", Order: good}); code != control.CodeOrderInvalid {
		t.Errorf("a good order in the name of another station: %s", code)
	}
	w.pass(2 * stationorder.Lifetime)
	w.refused("an order that was kept back", good, control.CodeOrderExpired)
	for _, req := range []request{{Task: "service.restart", Station: "desk"}, {}} {
		if code, _ := w.ask(req); code != control.CodeOrderInvalid {
			t.Errorf("task %q: %s", req.Task, code)
		}
	}
	if w.commands() != "" {
		t.Errorf("ran %q", w.commands())
	}
	if names, err := os.ReadDir(w.runner.Records.Dir); err == nil && len(names) != 0 {
		t.Errorf("a refused order left %v", names)
	}
}

func TestACallerWhoMayNotConnectGetsNothing(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root may always connect")
	}
	w := newWorld(t)
	w.runner.Allowed = nil
	data, _ := w.restart(web)
	var refused *Error
	if _, err := w.socket().Run(t.Context(), "desk", data, nil); !errors.As(err, &refused) || refused.Code != control.CodeOrderUnavailable || w.commands() != "" {
		t.Errorf("error %v, ran %q", err, w.commands())
	}
}

func TestAStationSeesOnlyItsOwnOrders(t *testing.T) {
	w := newWorld(t)
	data, number := w.restart(web)
	if code := w.send(data); code != "" {
		t.Fatal(code)
	}
	for name, got := range map[string]string{
		"another station":   w.state("lab", number),
		"an unknown number": w.state("desk", strings.Repeat("0", 32)),
		"a path":            w.state("desk", "../journal/x"),
		"no number":         w.state("desk", ""),
	} {
		if got != control.CodeOrderUnknown {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestAnUnreadableFileLeavesEveryOrderToAnApproval(t *testing.T) {
	w := newWorld(t)
	data, _ := w.restart(web)
	if err := os.WriteFile(w.gate.Permissions, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.refused("damaged permissions", data, control.CodeOrderUnavailable)
}

func TestARequestThatIsTooLargeOrHasMoreIsRefused(t *testing.T) {
	w := newWorld(t)
	for _, raw := range []string{strings.Repeat(" ", maxRequest) + `{"task":"open"}`, `{"task":"open"}{"task":"open"}`, `{"task":"open","uid":0}`} {
		if resp, run := w.runner.serve(t.Context(), strings.NewReader(raw)); resp.Error != control.CodeOrderInvalid || run != nil {
			t.Errorf("%.40q: %+v", raw, resp)
		}
	}
}

func TestClientTellsWhetherAnOrderWasSent(t *testing.T) {
	w := newWorld(t)
	data, _ := w.restart(web)
	if _, err := (Client{Socket: filepath.Join(t.TempDir(), "none")}).Run(t.Context(), "desk", data, nil); !errors.Is(err, ErrNotSent) {
		t.Errorf("no socket: %v", err)
	}
}

// Every action a permission can hold must have its own check of the target, else no order could ever run it. Those on stacks
// have none: only a deploy service runs them.
func TestEveryActionOfAGroupHasItsCheck(t *testing.T) {
	for _, g := range stationperms.Groups() {
		for _, action := range stationperms.Actions(g) {
			if (direct[action] == nil) != (g == stationperms.GroupStacks) {
				t.Errorf("%s of %s has no check", action, g)
			}
		}
	}
}

// Orders for stacks belong to the deploy services, which check them themselves; the runner has no way to run one.
func TestTheRunnerRunsNoOrderForAStack(t *testing.T) {
	w := newWorld(t)
	w.permit(stationperms.Permission{Station: "desk", Key: ssh.FingerprintSHA256(w.keys["desk"].PublicKey()), Group: stationperms.GroupStacks})
	for _, action := range control.GrantActions {
		args := []string{control.EngineSystem, "web"}
		if action == control.GrantActionContainerRestart {
			args = append(args, "web-app-1")
		}
		data, _ := w.order("desk", action, args...)
		w.refused(action, data, control.CodeOrderNeedsApproval)
	}
}
