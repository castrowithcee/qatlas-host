package hostservice

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
)

func TestAnOrderIsSignedForTheChosenHostAndSentOnce(t *testing.T) {
	const number = "0123456789abcdef0123456789abcdef"
	lines := make(chan []byte, 4)
	answer := `{"v":1,"ok":true,"result":{"number":"` + number + `","state":"running"}}` + "\n"
	f := startCoupledAs(t, 0, true, control.StationRolePropose, func(line string) []byte {
		if strings.Contains(line, `"`+control.StationOrderCommand+`"`) {
			lines <- []byte(line)
		}
		return []byte(answer)
	}, nil)
	var got control.StationOrderResult
	a := control.ControlOrderArgs{Host: f.name, RestartService: "nginx.service", Number: number}
	if err := f.env.do(control.ControlOrderCommand, a, &got); err != nil || got.State != control.StationOrderRunning {
		t.Fatalf("%+v, %v", got, err)
	}
	assertSignedOrder(t, f, <-lines, number)
	if len(lines) != 0 {
		t.Fatalf("sent %d more times", len(lines))
	}
	answer = `{"v":1,"ok":false,"error":{"code":"order-needs-approval","message":"/etc/invented"}}` + "\n"
	wantCode(t, f.env.do(control.ControlOrderCommand, a, nil), control.CodeOrderNeedsApproval)
	answer = "broken\n"
	wantCode(t, f.env.do(control.ControlOrderCommand, a, nil), control.CodeOrderUnclear)
	answer = `{"v":1,"ok":false,"error":{"code":"not-allowed","message":"x"}}` + "\n"
	wantCode(t, f.env.do(control.ControlOrderCommand, a, nil), control.CodeCoupledUnsupported)
	wantCode(t, f.env.do(control.ControlPermissionsCommand, control.ControlPermissionsArgs{Host: f.name}, nil), control.CodeCoupledUnsupported)
	var named int
	for _, r := range f.env.entries(t) {
		if r.Entry.Action == auditlog.OperationControlOrder && r.Entry.Station == "office" {
			named++
		}
	}
	if named != 4 {
		t.Errorf("%d entries of orders name the station, want 4", named)
	}
}

// assertSignedOrder checks that line carries the order of number, signed with the key of the station for the host of f.
func assertSignedOrder(t *testing.T, f coupledFixture, line []byte, number string) {
	t.Helper()
	var req struct {
		Question string
		Args     control.StationOrderArgs
	}
	if err := json.Unmarshal(line, &req); err != nil || req.Question != control.StationOrderCommand {
		t.Fatalf("%+v, %v", req, err)
	}
	keys, err := pairings.LoadKeys(pairings.Folder(f.env.stateDir))
	if err != nil {
		t.Fatal(err)
	}
	order, err := stationorder.Verifier{Key: func(string) ssh.PublicKey { return keys.Current.PublicKey() },
		Host: func(fp string) (bool, error) { return fp == f.host.Fingerprint, nil }, Now: time.Now}.Open(req.Args.Order)
	if err != nil || order.Station != "office" || order.Action != "service.restart" || order.Number != number ||
		len(order.Args) != 1 || order.Args[0] != "nginx.service" {
		t.Fatalf("%+v, %v", order, err)
	}
	var key control.ControlStationKeyResult
	if err := f.env.do(control.ControlStationKeyCommand, control.ControlPermissionsArgs{Host: f.name}, &key); err != nil ||
		key.KeyFingerprint != pairings.Fingerprint(keys.Current) {
		t.Errorf("the key of the station = %+v, %v", key, err)
	}
}

func TestOnlyRootMaySendAnOrder(t *testing.T) {
	f := startCoupled(t, true, control.StationRolePropose, always("broken\n"), nil)
	a := control.ControlOrderArgs{Host: f.name, RestartService: "nginx.service", Number: "0123456789abcdef0123456789abcdef"}
	wantCode(t, f.env.do(control.ControlOrderCommand, a, nil), control.CodeNotRoot)
}
