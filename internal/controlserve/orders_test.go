package controlserve

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	orderLine       = `{"v":1,"question":"station.order","args":{"order":"c2lnbmVk"}}` + "\n"
	orderStatusLine = `{"v":1,"question":"station.order-status","args":{"number":"0123456789abcdef0123456789abcdef"}}` + "\n"
)

func TestOrdersReachTheHostServiceForTheRoleProposeOnly(t *testing.T) {
	input := orderLine + orderStatusLine + question(control.StationPermissionsCommand)
	h := &fakeHost{}
	for _, a := range serveRole(t, h, control.StationRoleRead, input) {
		if a.OK || a.Error == nil || a.Error.Code != control.CodeNotAllowed {
			t.Errorf("read: %+v", a)
		}
	}
	if len(h.asked) != 0 {
		t.Fatalf("read asked %v", h.asked)
	}
	for _, a := range serveRole(t, h, control.StationRolePropose, input) {
		if !a.OK {
			t.Errorf("propose: %+v", a)
		}
	}
	if got := strings.Join(h.args, " "); got != `{"order":"c2lnbmVk"} {"number":"0123456789abcdef0123456789abcdef"} null` {
		t.Errorf("args %s", got)
	}
}

func TestAMalformedOrderNeverReachesTheHostService(t *testing.T) {
	h := &fakeHost{}
	for _, line := range []string{
		question(control.StationOrderCommand), question(control.StationOrderStatusCommand),
		`{"v":1,"question":"station.order","args":{"order":"c2lnbmVk","station":"lab"}}` + "\n",
		`{"v":1,"question":"station.order","args":{"order":"not base64!"}}` + "\n",
		`{"v":1,"question":"station.permissions","args":{}}` + "\n",
	} {
		a := serveRole(t, h, control.StationRolePropose, line)
		if len(a) != 1 || a[0].OK || a[0].Error.Code != control.CodeBadRequest {
			t.Errorf("%s: %+v", line, a)
		}
	}
	if len(h.asked) != 0 {
		t.Errorf("asked %v", h.asked)
	}
}

func TestARefusedOrderHasTheFixedTextOfItsCode(t *testing.T) {
	for _, code := range []string{control.CodeOrderInvalid, control.CodeOrderNotPermitted, control.CodeOrderNeedsApproval, control.CodeOrderUnclear} {
		h := &fakeHost{err: control.NewError(code, "/etc/qhost/station-permissions.json is damaged")}
		a := serveRole(t, h, control.StationRolePropose, orderLine)
		want, _ := control.ErrOrder(code)
		if len(a) != 1 || a[0].Error.Code != code || a[0].Error.Message != want.Message {
			t.Errorf("%s: %+v", code, a)
		}
	}
	h := &fakeHost{err: control.NewError(control.CodeInternal, "/run/qhost-station-runner.sock")}
	if a := serveRole(t, h, control.StationRolePropose, orderStatusLine); len(a) != 1 || strings.Contains(a[0].Error.Message, "/run") {
		t.Errorf("internal: %+v", a)
	}
}
