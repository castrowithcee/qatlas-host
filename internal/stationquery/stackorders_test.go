package stationquery

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
)

var restartWeb = control.StackOrder{Action: control.GrantActionStackRestart, Engine: "rootless:alice", Stack: "web"}

func TestAnOrderForAStackIsSignedForItsHostAndSentOnce(t *testing.T) {
	keys := newKeys(t)
	host, p := proposeFixture(t, []byte(orderJSON(testNumber, "running")), keys.Current)
	p.KeyFingerprint = pairings.Fingerprint(keys.Current)
	got, err := SendStackOrder(context.Background(), p, keys, testNumber, restartWeb)
	if err != nil || got.State != control.StationOrderRunning {
		t.Fatalf("%+v, %v", got, err)
	}
	var sent struct {
		Question string                        `json:"question"`
		Args     control.StationStackOrderArgs `json:"args"`
	}
	if err := json.Unmarshal([]byte(<-host.Lines), &sent); err != nil || lines(host) != 0 || sent.Question != control.StationStackOrderCommand || sent.Args.Engine != restartWeb.Engine {
		t.Fatalf("sent %+v, %v", sent, err)
	}
	order, err := stationorder.Verifier{
		Key:  func(id string) ssh.PublicKey { return keys.Current.PublicKey() },
		Host: func(f string) (bool, error) { return f == host.Fingerprint, nil },
		Now:  time.Now,
	}.Open(sent.Args.Order)
	if err != nil || order.Number != testNumber || order.Station != p.ID || order.Action != restartWeb.Action || !slices.Equal(order.Args, restartWeb.Args()) {
		t.Fatalf("order %+v, %v", order, err)
	}
	if got, err := StackOrderStatus(context.Background(), p, keys, "rootless:alice", testNumber); err != nil || got.State != control.StationOrderRunning {
		t.Fatalf("%+v, %v", got, err)
	}
	if line := <-host.Lines; line != `{"v":1,"question":"station.stack.order-status","args":{"engine":"rootless:alice","number":"`+testNumber+`"}}` {
		t.Fatalf("sent %q", line)
	}
}

func TestAnOrderThatIsNotValidOrCannotBeSignedIsNotSent(t *testing.T) {
	keys := newKeys(t)
	host, p := proposeFixture(t, []byte(orderJSON(testNumber, "running")), keys.Current)
	p.KeyFingerprint = pairings.Fingerprint(keys.Current)
	bad := restartWeb
	bad.Action = "stack.stop"
	if _, err := SendStackOrder(context.Background(), p, keys, testNumber, bad); err == nil {
		t.Error("an action that is none was sent")
	}
	if _, err := SendStackOrder(context.Background(), p, keys, "1", restartWeb); err == nil {
		t.Error("a number that is none was sent")
	}
	p.KeyFingerprint = "SHA256:other"
	if _, err := SendStackOrder(context.Background(), p, keys, testNumber, restartWeb); err == nil {
		t.Error("an order without the key of the pairing was sent")
	}
	if n := lines(host); n != 0 {
		t.Errorf("sent %d lines", n)
	}
}

func TestTheAnswerAboutAnOrderForAStackDecidesWhetherItMayHaveRun(t *testing.T) {
	for name, tc := range map[string]struct {
		answer string
		want   Reason
	}{
		"another order":  {orderJSON("fedcba9876543210fedcba9876543210", "done"), ReasonUnclear},
		"no permission":  {refusal(control.CodeOrderNotPermitted, "x"), ReasonRefused},
		"no answer":      {refusal("unavailable", "x"), ReasonUnclear},
		"unclear":        {refusal(control.CodeOrderUnclear, "x"), ReasonUnclear},
		"earlier host":   {refusal(control.CodeNotAllowed, "x"), ReasonUnsupported},
		"earlier host 2": {refusal(control.CodeBadRequest, "x"), ReasonUnsupported},
	} {
		keys := newKeys(t)
		_, p := proposeFixture(t, []byte(tc.answer), keys.Current)
		p.KeyFingerprint = pairings.Fingerprint(keys.Current)
		_, err := SendStackOrder(context.Background(), p, keys, testNumber, restartWeb)
		if e := wantReason(t, err, tc.want); tc.want == ReasonRefused && e.Code != control.CodeOrderNotPermitted {
			t.Errorf("%s: code %q", name, e.Code)
		}
	}
}

func TestTheListsAboutOrdersForStacksAreCleaned(t *testing.T) {
	keys := newKeys(t)
	_, p := proposeFixture(t, []byte(okAnswer(`{"orders":[{"number":"`+testNumber+`","action":"stack.restart","args":["system","web"],"state":"failed","started":"2030-01-11T00:00:00Z","reason":"/srv/x"},`+
		`{"number":"`+testNumber+`","action":"service.restart","args":["a.service"],"state":"done","started":"2030-01-11T00:00:00Z"}]}`)), keys.Current)
	orders, err := StackOrders(context.Background(), p, keys)
	if err != nil || len(orders.Orders) != 1 || orders.Orders[0].Reason != "" {
		t.Fatalf("%+v, %v", orders, err)
	}
	_, p = proposeFixture(t, []byte(okAnswer(`{"stacks":[{"engine":"system","stack":"web","actions":["container.restart","x"],"containers":["web-1","\u001b[31m"]},{"engine":"other","stack":"web","actions":["stack.restart"]}]}`)), keys.Current)
	allowed, err := AllowedStacks(context.Background(), p, keys)
	if err != nil || len(allowed.Stacks) != 1 || !slices.Equal(allowed.Stacks[0].Containers, []string{"web-1"}) || len(allowed.Stacks[0].Actions) != 1 {
		t.Fatalf("%+v, %v", allowed, err)
	}
	_, p = proposeFixture(t, []byte(refusal(control.CodeNotAllowed, "x")), keys.Current)
	_, err = AllowedStacks(context.Background(), p, keys)
	wantReason(t, err, ReasonUnsupported)
}
