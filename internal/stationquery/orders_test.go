package stationquery

import (
	"context"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const testNumber = "0123456789abcdef0123456789abcdef"

func orderJSON(number, state string) string {
	return okAnswer(`{"number":"` + number + `","state":"` + state + `"}`)
}

func TestSendOrderSendsOnceAndReadsTheState(t *testing.T) {
	keys := newKeys(t)
	host, p := proposeFixture(t, []byte(orderJSON(testNumber, "running")), keys.Current)
	got, err := SendOrder(context.Background(), p, keys, testNumber, []byte("signed"))
	if err != nil || got.State != control.StationOrderRunning {
		t.Fatalf("%+v, %v", got, err)
	}
	if line := <-host.Lines; line != `{"v":1,"question":"station.order","args":{"order":"c2lnbmVk"}}` || lines(host) != 0 {
		t.Fatalf("sent %q and %d more", line, lines(host))
	}
	if got, err := OrderStatus(context.Background(), p, keys, testNumber); err != nil || got.State != control.StationOrderRunning {
		t.Fatalf("%+v, %v", got, err)
	}
	if line := <-host.Lines; line != `{"v":1,"question":"station.order-status","args":{"number":"`+testNumber+`"}}` {
		t.Fatalf("sent %q", line)
	}
}

func TestAnAnswerDecidesWhetherAnOrderMayHaveRun(t *testing.T) {
	for name, c := range map[string]struct {
		answer string
		send   Reason
		status Reason
	}{
		"another order":            {orderJSON("fedcba9876543210fedcba9876543210", "done"), ReasonUnclear, ReasonInvalidAnswer},
		"an unknown state":         {orderJSON(testNumber, "paused"), ReasonUnclear, ReasonInvalidAnswer},
		"nonsense":                 {"hello\n", ReasonUnclear, ReasonInvalidAnswer},
		"no permission":            {refusal(control.CodeOrderNotPermitted, "x"), ReasonRefused, ReasonRefused},
		"needs an approval":        {refusal(control.CodeOrderNeedsApproval, "x"), ReasonRefused, ReasonRefused},
		"no runner":                {refusal(control.CodeOrderUnavailable, "x"), ReasonRefused, ReasonRefused},
		"no answer of the runner":  {refusal(control.CodeOrderUnclear, "x"), ReasonUnclear, ReasonRefused},
		"no answer of the service": {refusal("unavailable", "x"), ReasonUnclear, ReasonRefused},
	} {
		keys := newKeys(t)
		_, p := proposeFixture(t, []byte(c.answer), keys.Current)
		_, err := SendOrder(context.Background(), p, keys, testNumber, []byte("signed"))
		if e := wantReason(t, err, c.send); e.Reason == ReasonRefused && e.Code == "" {
			t.Errorf("%s: no code", name)
		}
		_, err = OrderStatus(context.Background(), p, keys, testNumber)
		wantReason(t, err, c.status)
	}
}

func TestAnOlderHostSupportsNoOrders(t *testing.T) {
	// The forced command of an earlier release refuses the questions; one of this release in front of a host service that
	// was not restarted yet passes the refusal of that on.
	for _, code := range []string{control.CodeNotAllowed, control.CodeBadRequest} {
		keys := newKeys(t)
		_, p := proposeFixture(t, []byte(refusal(code, "x")), keys.Current)
		_, err := SendOrder(context.Background(), p, keys, testNumber, []byte("signed"))
		wantReason(t, err, ReasonUnsupported)
		_, err = OrderStatus(context.Background(), p, keys, testNumber)
		wantReason(t, err, ReasonUnsupported)
		_, err = Permissions(context.Background(), p, keys)
		wantReason(t, err, ReasonUnsupported)
	}
}

func TestPermissionsAreCleanedAndBounded(t *testing.T) {
	keys := newKeys(t)
	_, p := proposeFixture(t, []byte(okAnswer(`{"groups":[{"group":"services\u001b","actions":["service.restart"],"expires":"2030-01-11T00:00:00Z"}]}`)), keys.Current)
	got, err := Permissions(context.Background(), p, keys)
	if err != nil || len(got.Groups) != 1 || got.Groups[0].Group != "services" || got.Groups[0].Actions[0] != "service.restart" || got.Groups[0].Expires.Year() != 2030 {
		t.Fatalf("%+v, %v", got, err)
	}
	_, p = proposeFixture(t, []byte(okAnswer(`{"groups":[{"group":"services","expires":"0001-01-01T00:00:00Z"}]}`)), keys.Current)
	_, err = Permissions(context.Background(), p, keys)
	wantReason(t, err, ReasonInvalidAnswer)
}

func TestTheEndOfAListedOrderIsBounded(t *testing.T) {
	keys := newKeys(t)
	_, p := proposeFixture(t, []byte(okAnswer(`{"orders":[{"number":"`+testNumber+`","action":"recipe.install","args":["caddy"],"state":"done","started":"2030-01-11T00:00:00Z",`+
		`"reason":"/srv/secret-path","ports":["80/tcp","\u001b[31m"],"restart_needed":true}]}`)), keys.Current)
	got, err := Orders(context.Background(), p, keys)
	if err != nil || len(got.Orders) != 1 {
		t.Fatalf("%+v, %v", got, err)
	}
	if o := got.Orders[0]; o.Reason != "" || len(o.Ports) != 1 || o.Ports[0] != "80/tcp" || !o.RestartNeeded {
		t.Errorf("%+v", o)
	}
}
