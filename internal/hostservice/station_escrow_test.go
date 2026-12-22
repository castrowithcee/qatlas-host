package hostservice

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

func newRecipient(t *testing.T) string {
	t.Helper()
	k, err := keyescrow.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return k.Recipient()
}

func TestAPairingTakesTheRecipientOnlyWhenTheInvitationAllowsIt(t *testing.T) {
	to := newRecipient(t)
	for name, c := range map[string]struct {
		keep         bool
		escrow       string
		answer, sent string
	}{
		"allowed":           {true, to, `{"id":"office","escrow":true}`, to},
		"not allowed":       {false, to, `{"id":"office"}`, ""},
		"an older station":  {true, "", `{"id":"office"}`, ""},
		"neither wanted it": {false, "", `{"id":"office"}`, ""},
	} {
		inv := stationkeys.Invitation{ID: "office", Expires: serviceNow.Add(time.Hour), Key: newBlob(t), KeepKeys: c.keep}
		e, seen := startPairing(t, inv.Line()+"\n", result(t, struct{}{}), make(chan time.Time))
		key := newBlob(t)
		var out json.RawMessage
		err := ask(context.Background(), e.endpoint, "office", control.StationPairCommand, control.StationPairArgs{Key: key, Escrow: c.escrow}, &out)
		if err != nil || string(out) != c.answer {
			t.Fatalf("%s: %s, %v", name, out, err)
		}
		req := <-seen
		var args map[string]string
		if req.Task != roothelper.TaskStationPair || json.Unmarshal(req.Args, &args) != nil || args["key"] != key || args["escrow"] != c.sent ||
			(c.sent == "") != (len(args) == 2) {
			t.Fatalf("%s: helper request = %s %s", name, req.Task, req.Args)
		}
		if c.escrow != "" {
			logHoldsNone(t, e, c.escrow)
		}
	}
}

func TestAPairingWithAnUnusableRecipientIsRefused(t *testing.T) {
	inv := stationkeys.Invitation{ID: "office", Expires: serviceNow.Add(time.Hour), Key: newBlob(t), KeepKeys: true}
	e, seen := startPairing(t, inv.Line()+"\n", result(t, struct{}{}), make(chan time.Time))
	err := ask(context.Background(), e.endpoint, "office", control.StationPairCommand, control.StationPairArgs{Key: newBlob(t), Escrow: "yes"}, nil)
	wantCode(t, err, control.CodeBadKey)
	if len(seen) != 0 {
		t.Fatal("the helper was asked")
	}
}

func TestAPairingPassesTheVoucherOnAndRefusesAnotherForm(t *testing.T) {
	inv := stationkeys.Invitation{ID: "office", Expires: serviceNow.Add(time.Hour), Key: newBlob(t)}
	e, seen := startPairing(t, inv.Line()+"\n", result(t, struct{}{}), make(chan time.Time))
	voucher := strings.Repeat("A", 86) + "=="
	err := ask(context.Background(), e.endpoint, "office", control.StationPairCommand, control.StationPairArgs{Key: newBlob(t), Voucher: "x"}, nil)
	wantCode(t, err, control.CodeBadKey)
	if len(seen) != 0 {
		t.Fatal("the helper was asked")
	}
	if err := ask(context.Background(), e.endpoint, "office", control.StationPairCommand, control.StationPairArgs{Key: newBlob(t), Voucher: voucher}, nil); err != nil {
		t.Fatal(err)
	}
	var args map[string]string
	if req := <-seen; json.Unmarshal(req.Args, &args) != nil || args["voucher"] != voucher {
		t.Fatalf("helper request = %s", req.Args)
	}
	logHoldsNone(t, e, voucher)
}

func TestAStationThatKeepsTheBackupKeysSwapsItsKey(t *testing.T) {
	k := readKey(testStation, newBlob(t))
	k.Comment += " escrow=" + newRecipient(t)
	marked := readKey("marked", newBlob(t))
	marked.Comment += " escrow=yes"
	e, seen := startPairing(t, k.Line()+"\n"+marked.Line()+"\n", result(t, struct{}{}), make(chan time.Time))
	key := newBlob(t)
	if _, err := rekey(e, testStation, key); err != nil {
		t.Fatal(err)
	}
	wantRekeyRequest(t, <-seen, testStation, key)
	_, err := rekey(e, "marked", newBlob(t))
	wantCode(t, err, control.CodeNotRekeyable)
}

func TestTheListOfStationsSaysWhoKeepsTheBackupKeys(t *testing.T) {
	e := startWith(t, func(net.Conn) (uint32, error) { return 0, nil })
	keeps, plain := readKey("keeps", newBlob(t)), readKey("plain", newBlob(t))
	keeps.Comment += " escrow=" + newRecipient(t)
	if err := os.WriteFile(e.keysFile, []byte(keeps.Line()+"\n"+plain.Line()+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var res control.StationListResult
	if err := e.do(control.StationListCommand, nil, &res); err != nil || len(res.Stations) != 2 ||
		!res.Stations[0].KeepsBackupKeys || res.Stations[1].KeepsBackupKeys {
		t.Fatalf("list = %+v, %v", res, err)
	}
}
