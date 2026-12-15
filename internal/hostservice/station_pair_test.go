package hostservice

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

// serviceNow is the clock of the test services.
var serviceNow = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func newBlob(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(k.Marshal())
}

// startPairing starts a service for the control station account whose key file holds content, with the root
// helper answering answer and the sweep ticking on tick.
func startPairing(t *testing.T, content string, answer roothelper.Response, tick chan time.Time) (env, chan roothelper.Request) {
	t.Helper()
	socket, seen := fakeHelper(t, answer)
	e := startCfg(t, func(net.Conn) (uint32, error) { return stationUID, nil }, func(_ string, c *Config) {
		c.helperSocket = socket
		c.inviteTicker = func(time.Duration) (<-chan time.Time, func()) { return tick, func() {} }
		if err := os.WriteFile(filepath.Join(c.stationHomes[control.StationRoleRead], ".ssh", "authorized_keys"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	return e, seen
}

func pair(e env, id, key string) (json.RawMessage, error) {
	var out json.RawMessage
	err := ask(context.Background(), e.endpoint, id, control.StationPairCommand, control.StationPairArgs{Key: key}, &out)
	return out, err
}

func TestAnInvitationTradesItsLineForThePermanentKeyThroughTheHelper(t *testing.T) {
	single := newBlob(t)
	inv := stationkeys.Invitation{ID: "office", Expires: serviceNow.Add(time.Hour), Key: single}
	e, seen := startPairing(t, inv.Line()+"\n", result(t, struct{}{}), make(chan time.Time))
	key := newBlob(t)
	out, err := pair(e, "office", key)
	if err != nil || string(out) != `{"id":"office"}` {
		t.Fatalf("pair = %s, %v", out, err)
	}
	req := <-seen
	var args map[string]string
	if req.Task != roothelper.TaskStationPair || json.Unmarshal(req.Args, &args) != nil || args["id"] != "office" || args["key"] != key {
		t.Fatalf("helper request = %s %s", req.Task, req.Args)
	}
	got := e.entries(t)
	if len(got) != 1 || got[0].Entry.Action != auditlog.OperationControlPair || got[0].Entry.Result != auditlog.ResultSuccess ||
		got[0].Entry.Station != "office" {
		t.Fatalf("log = %+v", got)
	}
	files, _ := filepath.Glob(filepath.Join(e.stateDir, "logs", "*.jsonl"))
	for _, f := range files {
		if data, _ := os.ReadFile(f); strings.Contains(string(data), key) || strings.Contains(string(data), single) {
			t.Fatalf("the log holds a key: %s", data)
		}
	}
}

func TestAPairingWithoutAValidInvitationOrWithAKnownKeyIsRefused(t *testing.T) {
	single := newBlob(t)
	valid := stationkeys.Invitation{ID: "office", Expires: serviceNow.Add(time.Hour), Key: single}
	late := stationkeys.Invitation{ID: "late", Expires: serviceNow, Key: newBlob(t)}
	station := stationkeys.Key{ID: testStation, Type: "ssh-ed25519", Key: newBlob(t)}
	content := valid.Line() + "\n" + late.Line() + "\n" + station.Line() + "\n"
	e, seen := startPairing(t, content, result(t, struct{}{}), make(chan time.Time))
	for name, c := range map[string]struct{ id, key, code string }{
		"no invitation":  {"nobody", newBlob(t), control.CodeNoInvitation},
		"expired":        {"late", newBlob(t), control.CodeNoInvitation},
		"a station":      {testStation, newBlob(t), control.CodeNoInvitation},
		"single-use key": {"office", single, control.CodeBadKey},
		"station key":    {"office", station.Key, control.CodeBadKey},
		"not a key":      {"office", "AAAA", control.CodeBadKey},
		"with type":      {"office", "ssh-ed25519 " + newBlob(t), control.CodeBadKey},
	} {
		out, err := pair(e, c.id, c.key)
		wantCode(t, err, c.code)
		if out != nil {
			t.Fatalf("%s: result %s", name, out)
		}
	}
	// The expired invitation brings a sweep at the start; no pairing may reach the helper.
	for len(seen) > 0 {
		if req := <-seen; req.Task != roothelper.TaskStationSweep {
			t.Fatalf("a refused pairing reached the helper: %+v", req)
		}
	}
	for _, r := range e.entries(t) {
		if en := r.Entry; en.Action != auditlog.OperationControlRefuse || en.Station == "" || en.ClientUID == nil || *en.ClientUID != stationUID {
			t.Fatalf("entry = %+v", en)
		}
	}
}

func TestTheRefusalOfTheHelperIsTheAnswerOfThePairing(t *testing.T) {
	inv := stationkeys.Invitation{ID: "office", Expires: serviceNow.Add(time.Hour), Key: newBlob(t)}
	e, _ := startPairing(t, inv.Line()+"\n", roothelper.Response{Error: roothelper.CodeNoInvitation}, make(chan time.Time))
	_, err := pair(e, "office", newBlob(t))
	wantCode(t, err, control.CodeNoInvitation)
	if got := e.entries(t); len(got) != 1 || got[0].Entry.Action != auditlog.OperationControlRefuse || got[0].Entry.Station != "office" {
		t.Fatalf("log = %+v", got)
	}
}

func TestOnlyTheControlStationAccountPairs(t *testing.T) {
	e := start(t, 4100)
	wantCode(t, e.do(control.StationPairCommand, control.StationPairArgs{Key: newBlob(t)}, nil), control.CodeUnknownCommand)
}

func TestTheServiceSweepsExpiredInvitationsAtTheStartAndOnEveryTick(t *testing.T) {
	late := stationkeys.Invitation{ID: "late", Expires: serviceNow.Add(-time.Minute), Key: newBlob(t)}
	tick := make(chan time.Time)
	e, seen := startPairing(t, late.Line()+"\n", result(t, roothelper.StationSweep{Removed: []string{"late"}}), tick)
	tick <- time.Time{} // taken once the sweep at the start is done
	tick <- time.Time{} // taken once the sweep of the first tick is done
	e.stop()
	sweeps := 0
	for len(seen) > 0 {
		req := <-seen
		switch {
		case req.Task == "" && len(req.Args) == 0:
			// The stop cut a third sweep short before its request was written.
		case req.Task != roothelper.TaskStationSweep || len(req.Args) != 0:
			t.Fatalf("request = %s %s", req.Task, req.Args)
		default:
			sweeps++
		}
	}
	if sweeps < 2 {
		t.Fatalf("the helper was asked %d times", sweeps)
	}
	// The stop may cut a third sweep short, which leaves an entry without a station.
	done := 0
	for _, r := range e.entries(t) {
		en := r.Entry
		if en.Action != auditlog.OperationHelperStationSweep || en.ClientUID == nil || *en.ClientUID != uint32(os.Getuid()) {
			t.Fatalf("entry = %+v", en)
		}
		if en.Result == auditlog.ResultSuccess && en.Station == "late" {
			done++
		}
	}
	if done < 2 {
		t.Fatalf("%d sweeps recorded", done)
	}
}

func TestWithoutAnExpiredInvitationTheSweepLeavesTheHelperAlone(t *testing.T) {
	valid := stationkeys.Invitation{ID: "office", Expires: serviceNow.Add(time.Minute), Key: newBlob(t)}
	tick := make(chan time.Time)
	e, seen := startPairing(t, valid.Line()+"\n", result(t, roothelper.StationSweep{}), tick)
	tick <- time.Time{}
	tick <- time.Time{}
	if len(seen) != 0 || len(e.entries(t)) != 0 {
		t.Fatalf("the helper was asked: %d requests", len(seen))
	}
}
