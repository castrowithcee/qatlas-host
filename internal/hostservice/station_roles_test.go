package hostservice

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/channeltest"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// proposeUID is the user ID of control.StationProposeUser in the invented passwd file.
const proposeUID = 4301

// startRoles starts a service for the peer uid with the key files of both roles and the root helper answering answer.
func startRoles(t *testing.T, uid uint32, read, propose string, answer roothelper.Response) (env, chan roothelper.Request) {
	t.Helper()
	socket, seen := fakeHelper(t, answer)
	e := startCfg(t, func(net.Conn) (uint32, error) { return uid, nil }, func(_ string, c *Config) {
		c.helperSocket = socket
		c.inviteTicker = func(time.Duration) (<-chan time.Time, func()) { return nil, func() {} }
		for role, content := range map[string]string{control.StationRoleRead: read, control.StationRolePropose: propose} {
			p := writeStationKeys(t, c.stationHomes[role])
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	return e, seen
}

func proposeKey(id, blob string) stationkeys.Key {
	return stationkeys.Key{ID: id, Type: "ssh-ed25519", Key: blob, Comment: "role=propose"}
}

func TestTheRoleOfAStationComesFromItsAccountAndKeyFileOnly(t *testing.T) {
	// The comments say the opposite of the file: they are no right.
	read := proposeKey("office", newBlob(t)).Line() + "\n"
	propose := readKey("desk", newBlob(t)).Line() + "\n"
	for _, c := range []struct {
		uid         uint32
		own, others string
	}{{stationUID, "office", "desk"}, {proposeUID, "desk", "office"}} {
		e, _ := startRoles(t, c.uid, read, propose, result(t, struct{}{}))
		for _, q := range control.StationQuestions() {
			if err := ask(context.Background(), e.endpoint, c.own, q, nil, nil); err != nil {
				t.Errorf("user %d, %s: %v", c.uid, q, err)
			}
			wantCode(t, ask(context.Background(), e.endpoint, c.others, q, nil, nil), control.CodeNotAllowed)
		}
		wantCode(t, ask(context.Background(), e.endpoint, c.own, control.ProposalSubmitCommand, nil, nil), control.CodeNotAllowed)
		wantCode(t, ask(context.Background(), e.endpoint, c.own, control.StationListCommand, nil, nil), control.CodeNotAllowed)
		for _, r := range e.entries(t) {
			if en := r.Entry; en.ClientUID == nil || *en.ClientUID != c.uid {
				t.Fatalf("entry = %+v", en)
			}
		}
	}
}

func TestAnAccountOfTheControlStationsIsRefusedOnTheChannelOfTheOther(t *testing.T) {
	var peer atomic.Uint32
	channels := map[string]localipc.ServiceEndpoint{control.StationRoleRead: channeltest.Endpoint(t), control.StationRolePropose: channeltest.Endpoint(t)}
	e := startWith(t, func(net.Conn) (uint32, error) { return peer.Load(), nil }, func(c *Config) {
		c.StationEndpoints = channels
		writeStationKeys(t, c.stationHomes[control.StationRolePropose], testStation)
	})
	// A channel closes a connection unanswered while two others are still counted, so such a close is retried.
	askOn := func(role string) (err error) {
		testwait.Until(t, 5*time.Second, "an answer from the channel of "+role, func() bool {
			err = ask(context.Background(), channels[role], testStation, control.StatusCommand, nil, nil)
			var remote *control.Error
			return err == nil || errors.As(err, &remote)
		})
		return err
	}
	for uid, own := range map[uint32]string{stationUID: control.StationRoleRead, proposeUID: control.StationRolePropose} {
		peer.Store(uid)
		for role := range channels {
			err := askOn(role)
			if role == own {
				if err != nil {
					t.Errorf("user %d on its channel: %v", uid, err)
				}
				continue
			}
			wantCode(t, err, control.CodeNoAccess)
		}
	}
	refused := 0
	for _, r := range e.entries(t) {
		if r.Entry.Action == auditlog.OperationControlRefuse && r.Entry.ErrorCode == control.CodeNoAccess {
			refused++
		}
	}
	if refused != 2 {
		t.Fatalf("%d refusals in the log", refused)
	}
}

func TestOneUserIDForBothAccountsIsNoControlStation(t *testing.T) {
	e := startCfg(t, func(net.Conn) (uint32, error) { return stationUID, nil }, func(_ string, c *Config) {
		passwd := "qhost-control:x:4300:4300::/x:/x\nqhost-control-propose:x:4300:4300::/x:/x\n"
		if err := os.WriteFile(c.PasswdFile, []byte(passwd), 0o600); err != nil {
			t.Fatal(err)
		}
	})
	wantCode(t, ask(context.Background(), e.endpoint, testStation, control.StatusCommand, nil, nil), control.CodeNotAdmin)
}

func TestPairingUsesTheKeyFileOfTheAccountAndNamesItsRoleToTheHelper(t *testing.T) {
	inv := func(id, role string) string {
		return stationkeys.Invitation{ID: id, Expires: serviceNow.Add(time.Hour), Key: newBlob(t), Role: role}.Line() + "\n"
	}
	known := newBlob(t)
	read := inv("office", "read") + inv("wrong-role", "propose") + readKey("alpha", known).Line() + "\n"
	propose := inv("desk", "propose") + inv("alpha", "propose") + inv("wrong-role", "read")
	e, seen := startRoles(t, proposeUID, read, propose, result(t, struct{}{}))
	for name, c := range map[string]struct{ id, key, code string }{
		"invitation of the other account":        {"office", newBlob(t), control.CodeNoInvitation},
		"invitation that names the other role":   {"wrong-role", newBlob(t), control.CodeNoInvitation},
		"id that is a station of the other file": {"alpha", newBlob(t), control.CodeNoInvitation},
		"key of the other file":                  {"desk", known, control.CodeBadKey},
	} {
		if _, err := pair(e, c.id, c.key); err == nil {
			t.Errorf("%s: paired", name)
		} else {
			wantCode(t, err, c.code)
		}
	}
	if len(seen) != 0 {
		t.Fatalf("a refused pairing reached the helper: %+v", <-seen)
	}
	key := newBlob(t)
	if out, err := pair(e, "desk", key); err != nil || string(out) != `{"id":"desk"}` {
		t.Fatalf("pair = %s, %v", out, err)
	}
	if req := <-seen; req.Task != roothelper.TaskStationPair || string(req.Args) != `{"id":"desk","key":"`+key+`","role":"propose"}` {
		t.Fatalf("helper request = %s %s", req.Task, req.Args)
	}
}

func TestTheSwapOfAKeyUsesTheKeyFileOfTheAccount(t *testing.T) {
	known := newBlob(t)
	e, seen := startRoles(t, proposeUID, readKey("office", known).Line()+"\n",
		proposeKey("desk", newBlob(t)).Line()+"\n"+readKey("hand", newBlob(t)).Line()+"\n", result(t, struct{}{}))
	for name, c := range map[string]struct{ id, key, code string }{
		"station of the other file":    {"office", newBlob(t), control.CodeNotAllowed},
		"line that names another role": {"hand", newBlob(t), control.CodeNotRekeyable},
		"key of the other file":        {"desk", known, control.CodeBadKey},
	} {
		if _, err := rekey(e, c.id, c.key); err == nil {
			t.Errorf("%s: swapped", name)
		} else {
			wantCode(t, err, c.code)
		}
	}
	key := newBlob(t)
	if _, err := rekey(e, "desk", key); err != nil {
		t.Fatal(err)
	}
	if req := <-seen; req.Task != roothelper.TaskStationRekey || string(req.Args) != `{"id":"desk","key":"`+key+`","role":"propose"}` || len(seen) != 0 {
		t.Fatalf("helper request = %s %s", req.Task, req.Args)
	}
}

func TestAnExpiredInvitationOfTheRoleProposeBringsTheSweep(t *testing.T) {
	late := stationkeys.Invitation{ID: "late", Expires: serviceNow, Key: newBlob(t), Role: "propose"}
	e, seen := startRoles(t, stationUID, "", late.Line()+"\n", result(t, roothelper.StationSweep{Removed: []string{"late"}}))
	if req := <-seen; req.Task != roothelper.TaskStationSweep || len(req.Args) != 0 {
		t.Fatalf("helper request = %s %s", req.Task, req.Args)
	}
	testwait.Until(t, 5*time.Second, "the entry of the sweep", func() bool {
		got := e.entries(t)
		return len(got) == 1 && got[0].Entry.Action == auditlog.OperationHelperStationSweep && got[0].Entry.Station == "late"
	})
}

func TestTheListNamesTheRoleOfEachStation(t *testing.T) {
	e, _ := startRoles(t, 0, readKey("office", newBlob(t)).Line()+"\n", proposeKey("desk", newBlob(t)).Line()+"\n", result(t, struct{}{}))
	var res control.StationListResult
	if err := e.do(control.StationListCommand, nil, &res); err != nil || len(res.Stations) != 2 ||
		res.Stations[0].ID != "office" || res.Stations[0].Role != "read" || res.Stations[1].ID != "desk" || res.Stations[1].Role != "propose" {
		t.Fatalf("list = %+v, %v", res, err)
	}
	if err := os.Chmod(filepath.Join(e.proposeHome, ".ssh", "authorized_keys"), 0o666); err != nil {
		t.Fatal(err)
	}
	var out json.RawMessage
	if err := e.do(control.StationListCommand, nil, &out); err == nil {
		t.Fatalf("a doubtful key file is listed as empty: %s", out)
	}
}
