package controlserve

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const exampleOrderNumber = "0123456789abcdef0123456789abcdef"

func orderFor(engine string) control.StationStackOrderArgs {
	return control.StationStackOrderArgs{Engine: engine, Order: []byte("signed")}
}

func errorCode(err error) string {
	var e *control.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestAnOrderForAStackGoesToTheServiceOfItsEngineAlone(t *testing.T) {
	var asked []string
	running := control.StationOrderResult{Number: exampleOrderNumber, State: control.StationOrderRunning, Reason: "/srv/x", Ports: []string{"80/tcp"}}
	sources := []StackSource{proposalSource("system", false, running, nil, &asked), proposalSource("rootless:alice", false, running, nil, &asked)}
	raw, err := StackOrders(context.Background(), control.StationStackOrderCommand, orderFor("rootless:alice"), sources)
	if err != nil || string(raw) != `{"number":"`+exampleOrderNumber+`","state":"running"}` ||
		!slices.Equal(asked, []string{"rootless:alice " + control.StationStackOrderCommand}) {
		t.Fatalf("%s, %v, asked %v", raw, err, asked)
	}
	if _, err = StackOrders(context.Background(), control.StationStackOrderStatusCommand,
		control.StationStackOrderStatusArgs{Engine: "system", Number: "fedcba9876543210fedcba9876543210"}, sources); err == nil {
		t.Error("the answer about another order passed")
	}
}

func TestAnOrderThatNoServiceTakesTellsNothingAboutTheEngine(t *testing.T) {
	for name, tc := range map[string]struct {
		sources []StackSource
		code    string
	}{
		"unknown engine":           {nil, control.CodeOrderNotPermitted},
		"switched off":             {[]StackSource{proposalSource("system", false, nil, control.ErrStationsOff(), nil)}, control.CodeOrderNotPermitted},
		"private, not running":     {[]StackSource{proposalSource("system", true, nil, errors.Join(ErrNotConnected, errors.New("x")), nil)}, control.CodeOrderNotPermitted},
		"not running, nothing ran": {[]StackSource{proposalSource("system", false, nil, errors.Join(ErrNotConnected, errors.New("x")), nil)}, control.CodeOrderUnavailable},
		"used before":              {[]StackSource{proposalSource("system", false, nil, control.NewError(control.CodeOrderUsed, "/var/lib/x"), nil)}, control.CodeOrderUsed},
	} {
		_, err := StackOrders(context.Background(), control.StationStackOrderCommand, orderFor("system"), tc.sources)
		if errorCode(err) != tc.code {
			t.Errorf("%s: %v, want %s", name, err, tc.code)
			continue
		}
		var e *control.Error
		errors.As(err, &e)
		want, _ := control.ErrOrder(tc.code)
		if got := refusal(control.StationStackOrderCommand, e); got.Error.Code != tc.code || got.Error.Message != want.Message {
			t.Errorf("%s: %+v", name, got.Error)
		}
	}
	// A connection that broke after the order was sent leaves open whether it ran.
	_, err := StackOrders(context.Background(), control.StationStackOrderCommand, orderFor("system"), []StackSource{proposalSource("system", false, nil, errors.New("closed"), nil)})
	if err == nil || errorCode(err) != "" {
		t.Errorf("no answer: %v", err)
	}
}

func TestTheListsOfOrdersJoinTheServicesAndNameTheEngineThatAnswered(t *testing.T) {
	entry := func(engine string, minute int) control.StationOrder {
		return control.StationOrder{Number: exampleOrderNumber, Action: control.GrantActionStackRestart, Args: []string{engine, "web"}, State: control.StationOrderDone,
			Started: time.Now().Add(time.Duration(minute-10) * time.Minute)}
	}
	list := func(o ...control.StationOrder) control.StationStackOrdersResult {
		return control.StationStackOrdersResult{Orders: o}
	}
	raw, err := StackOrders(context.Background(), control.StationStackOrdersCommand, nil, []StackSource{
		proposalSource("system", false, list(entry("system", 1)), nil, nil),
		proposalSource("rootless:alice", false, list(entry("rootless:alice", 2), entry("system", 3)), nil, nil),
		proposalSource("rootless:bob", true, nil, control.ErrStationsOff(), nil),
		proposalSource("rootless:carol", false, nil, errors.New("not running"), nil),
	})
	var orders control.StationStackOrdersResult
	if err != nil || json.Unmarshal(raw, &orders) != nil || len(orders.Orders) != 2 || orders.Orders[0].Args[0] != "rootless:alice" || !orders.Unanswered {
		t.Fatalf("%s, %v", raw, err)
	}
	may := control.StationStackAllowedResult{Stacks: []control.StationStackAllowed{{Engine: "system", Stack: "web", Actions: []string{control.GrantActionStackRestart}}}}
	raw, err = StackOrders(context.Background(), control.StationStackAllowedCommand, nil, []StackSource{proposalSource("rootless:alice", false, may, nil, nil)})
	var allowed control.StationStackAllowedResult
	if err != nil || json.Unmarshal(raw, &allowed) != nil || len(allowed.Stacks) != 1 || allowed.Stacks[0].Engine != "rootless:alice" || allowed.Unanswered {
		t.Fatalf("%s, %v", raw, err)
	}
	if _, err = StackOrders(context.Background(), control.StationStackAllowedCommand, nil, []StackSource{proposalSource("system", false, nil, control.ErrNotAllowed(), nil)}); errorCode(err) != control.CodeNotAllowed {
		t.Errorf("a station that is not coupled: %v", err)
	}
}

func TestTheQuestionsAboutOrdersForStacksAreForTheRoleProposeAndDecodedStrictly(t *testing.T) {
	good := map[string]string{
		control.StationStackOrderCommand:       `{"engine":"system","order":"c2lnbmVk"}`,
		control.StationStackOrderStatusCommand: `{"engine":"system","number":"` + exampleOrderNumber + `"}`,
	}
	for command, args := range good {
		h := &fakeHost{}
		if a := serveRole(t, h, control.StationRoleRead, asked(command, args)); len(a) != 1 || a[0].Error == nil || a[0].Error.Code != control.CodeNotAllowed || len(h.asked) != 0 {
			t.Errorf("read, %s: %+v, asked %v", command, a, h.asked)
		}
		if a := serveRole(t, h, control.StationRolePropose, asked(command, args)); len(a) != 1 || !a[0].OK || len(h.asked) != 1 {
			t.Errorf("propose, %s: %+v, asked %v", command, a, h.asked)
		}
	}
	for name, line := range map[string]string{
		"station": asked(control.StationStackOrderCommand, `{"engine":"system","order":"c2lnbmVk","station":"lab"}`),
		"base64":  asked(control.StationStackOrderCommand, `{"engine":"system","order":"not base64!"}`),
		"none":    question(control.StationStackOrderCommand),
		"number":  asked(control.StationStackOrderStatusCommand, `{"engine":"system","number":1}`),
		"list":    asked(control.StationStackOrdersCommand, `{}`),
		"allowed": asked(control.StationStackAllowedCommand, `{"stack":"web"}`),
	} {
		h := &fakeHost{}
		if a := serveRole(t, h, control.StationRolePropose, line); len(a) != 1 || a[0].Error == nil || a[0].Error.Code != control.CodeBadRequest || len(h.asked) != 0 {
			t.Errorf("%s: %+v, asked %v", name, a, h.asked)
		}
	}
}
