package hostservice

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

// readKey is the line of the station id with the key blob as pairing writes it.
func readKey(id, blob string) stationkeys.Key {
	return stationkeys.Key{ID: id, Type: "ssh-ed25519", Key: blob, Comment: "role=read"}
}

func rekey(e env, id, key string) (json.RawMessage, error) {
	var out json.RawMessage
	err := ask(context.Background(), e.endpoint, id, control.StationRekeyCommand, control.StationRekeyArgs{Key: key}, &out)
	return out, err
}

func TestAListedStationSwapsItsKeyThroughTheHelperAndTheSessionEnds(t *testing.T) {
	old, key := newBlob(t), newBlob(t)
	content := readKey("other-station", newBlob(t)).Line() + "\n" + readKey(testStation, old).Line() + "\n"
	e, seen := startPairing(t, content, result(t, struct{}{}), make(chan time.Time))
	ctx := client.WithStation(context.Background(), testStation)
	cl, err := client.Dial(ctx, e.endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	var res control.StationRekeyResult
	if err := cl.Call(ctx, control.StationRekeyCommand, control.StationRekeyArgs{Key: key}, &res); err != nil {
		t.Fatal(err)
	}
	if want := readKey(testStation, key).Fingerprint(); res.ID != testStation || res.Fingerprint != want || want == "" {
		t.Fatalf("result = %+v", res)
	}
	if err := cl.Call(ctx, control.StatusCommand, nil, nil); err == nil {
		t.Fatal("the connection answered after the swap")
	}
	wantRekeyRequest(t, <-seen, testStation, key)
	got := e.entries(t)
	if len(got) != 1 || got[0].Entry.Action != auditlog.OperationControlRekey || got[0].Entry.Result != auditlog.ResultSuccess ||
		got[0].Entry.Station != testStation {
		t.Fatalf("log = %+v", got)
	}
	logHoldsNone(t, e, key, old)
}

// wantRekeyRequest fails unless req asks the helper to swap the key of the station id for key, and nothing else.
func wantRekeyRequest(t *testing.T, req roothelper.Request, id, key string) {
	t.Helper()
	var args map[string]string
	if req.Task != roothelper.TaskStationRekey || json.Unmarshal(req.Args, &args) != nil || len(args) != 2 || args["id"] != id || args["key"] != key {
		t.Fatalf("helper request = %s %s", req.Task, req.Args)
	}
}

// logHoldsNone fails if a file of the action log holds one of keys.
func logHoldsNone(t *testing.T, e env, keys ...string) {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(e.stateDir, "logs", "*.jsonl"))
	for _, f := range files {
		data, _ := os.ReadFile(f)
		for _, k := range keys {
			if strings.Contains(string(data), k) {
				t.Fatalf("the log holds a key: %s", data)
			}
		}
	}
}

func TestASwapOfTheKeyIsRefusedWithoutOneOwnLineOrWithAKnownKey(t *testing.T) {
	own, other, single := newBlob(t), newBlob(t), newBlob(t)
	hand := readKey("hand", newBlob(t))
	hand.Comment = "laptop"
	inv := stationkeys.Invitation{ID: "invited", Expires: serviceNow.Add(time.Hour), Key: single}
	content := readKey(testStation, own).Line() + "\n" + readKey("other-station", other).Line() + "\n" + inv.Line() + "\n" +
		readKey("twice", newBlob(t)).Line() + "\n" + readKey("twice", newBlob(t)).Line() + "\n" + hand.Line() + "\n"
	e, seen := startPairing(t, content, result(t, struct{}{}), make(chan time.Time))
	for name, c := range map[string]struct{ id, key, code string }{
		"not listed":     {"nobody", newBlob(t), control.CodeNotAllowed},
		"an invitation":  {"invited", newBlob(t), control.CodeNotAllowed},
		"two lines":      {"twice", newBlob(t), control.CodeNotRekeyable},
		"another form":   {"hand", newBlob(t), control.CodeNotRekeyable},
		"own key":        {testStation, own, control.CodeBadKey},
		"other station":  {testStation, other, control.CodeBadKey},
		"single-use key": {testStation, single, control.CodeBadKey},
		"not a key":      {testStation, "AAAA", control.CodeBadKey},
		"with type":      {testStation, "ssh-ed25519 " + newBlob(t), control.CodeBadKey},
	} {
		out, err := rekey(e, c.id, c.key)
		wantCode(t, err, c.code)
		if out != nil {
			t.Fatalf("%s: result %s", name, out)
		}
	}
	if len(seen) != 0 {
		t.Fatalf("a refused swap reached the helper: %+v", <-seen)
	}
	for _, r := range e.entries(t) {
		if en := r.Entry; en.Action != auditlog.OperationControlRefuse || en.Station == "" || en.ClientUID == nil || *en.ClientUID != stationUID {
			t.Fatalf("entry = %+v", en)
		}
	}
	if data, _ := os.ReadFile(e.keysFile); string(data) != content {
		t.Fatalf("key file changed:\n%s", data)
	}
}

func TestASwapOfAnotherVersionIsRefusedAndRecorded(t *testing.T) {
	e, seen := startPairing(t, readKey(testStation, newBlob(t)).Line()+"\n", result(t, struct{}{}), make(chan time.Time))
	conn, err := e.endpoint.Dial(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	req := `{"v":2,"command":"station.rekey","args":{"key":"` + newBlob(t) + `"},"station":"` + testStation + `"}`
	if err := control.WriteFrame(conn, json.RawMessage(req), control.MaxRequestBytes); err != nil {
		t.Fatal(err)
	}
	raw, err := control.ReadFrame(bufio.NewReader(conn), control.MaxResponseBytes)
	var resp control.Response
	if err != nil || json.Unmarshal(raw, &resp) != nil || resp.Error == nil || resp.Error.Code != control.CodeVersion {
		t.Fatalf("answer %s, %v", raw, err)
	}
	if len(seen) != 0 {
		t.Fatal("the swap reached the helper")
	}
	if got := e.entries(t); len(got) != 1 || got[0].Entry.Action != auditlog.OperationControlRekey || got[0].Entry.Station != testStation ||
		got[0].Entry.ErrorCode != control.CodeVersion {
		t.Fatalf("log = %+v", got)
	}
}

func TestTheRefusalOfTheHelperIsTheAnswerOfTheSwap(t *testing.T) {
	for code, want := range map[string]string{
		roothelper.CodeNoStation: control.CodeNotRekeyable, roothelper.CodeKeyInUse: control.CodeBadKey, roothelper.CodeFailed: "helper-failed",
	} {
		e, _ := startPairing(t, readKey(testStation, newBlob(t)).Line()+"\n", roothelper.Response{Error: code}, make(chan time.Time))
		_, err := rekey(e, testStation, newBlob(t))
		wantCode(t, err, want)
		action := auditlog.OperationControlRefuse
		if code == roothelper.CodeFailed {
			action = auditlog.OperationControlRekey
		}
		if got := e.entries(t); len(got) != 1 || got[0].Entry.Action != action || got[0].Entry.Station != testStation {
			t.Fatalf("%s: log = %+v", code, got)
		}
	}
}

func TestOnlyTheControlStationAccountSwapsAKeyAndOnlyThatQuestionCarriesOne(t *testing.T) {
	e := start(t, 4100)
	wantCode(t, e.do(control.StationRekeyCommand, control.StationRekeyArgs{Key: newBlob(t)}, nil), control.CodeUnknownCommand)
	s := start(t, stationUID)
	for _, q := range control.StationQuestions() {
		err := ask(context.Background(), s.endpoint, testStation, q, control.StationRekeyArgs{Key: newBlob(t)}, nil)
		wantCode(t, err, control.CodeBadRequest)
	}
}
