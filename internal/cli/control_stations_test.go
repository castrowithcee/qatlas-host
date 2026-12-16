package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

func TestControlListShowsStationsWithFingerprintAndLastAccess(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	last := time.Date(2030, 3, 4, 5, 6, 7, 0, time.UTC)
	startFakeHostService(t, fakeHandlers{control.StationListCommand: func(json.RawMessage) any {
		return control.StationListResult{Stations: []control.StationInfo{
			{ID: "office", Role: "read", Fingerprint: "SHA256:examplefingerprint", LastAccess: &last},
			{ID: "quiet", Role: "propose"},
		}}
	}})
	code, stdout, stderr := run(t, "control", "list", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	for _, want := range []string{`"office"`, `SHA256:examplefingerprint`, `2030-03-04T05:06:07Z`, `"quiet"`, `"never"`, `"read"`, `"propose"`} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %s: %s", want, stdout)
		}
	}
}

func TestControlListIsForAdministrators(t *testing.T) {
	useHostFixture(t, 1001)
	code, out, errOut := run(t, "control", "list")
	if code != 1 || out != "" || !strings.Contains(errOut, "reserved for administrators") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
}

// demoRemove is the action control.remove with an invented plan, so that no test reads the key file of the host.
func demoRemove(t *testing.T) {
	t.Helper()
	err := changeEnv.registry().Register(hostchange.Definition{
		ID: hostchange.ActionControlRemove,
		Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
			return hostchange.Plan{
				Sentence: "Remove the station " + args[0] + ".",
				Commands: []hostchange.Command{{Argv: []string{"demo-remove", args[0]}, Builtin: false}},
				Capture:  func(context.Context) (json.RawMessage, error) { return json.RawMessage(`{}`), nil },
			}, nil
		},
		Inverse: func(json.RawMessage) (hostchange.Plan, error) { return hostchange.Plan{Sentence: "Put it back."}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestControlRemoveAsksFirstThenRunsTheActionAsRoot(t *testing.T) {
	f := newChangeFixture(t, 0)
	demoRemove(t)
	code, _, errOut := run(t, "control", "remove", "office")
	if code != 2 || !strings.Contains(errOut, "Remove the station office.") || !strings.Contains(errOut, "demo-remove office") || len(f.w.calls) != 0 {
		t.Fatalf("code %d, stderr %q, ran %v", code, errOut, f.w.calls)
	}
	code, out, errOut := run(t, "control", "remove", "office", "--confirm", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	if m := decode(t, out); m["action"] != hostchange.ActionControlRemove || m["result"] != "applied" || m["reversible"] != true {
		t.Fatalf("%v", m)
	}
	if strings.Join(f.w.calls, ";") != "demo-remove office" || len(f.audited) != 1 {
		t.Fatalf("ran %v, audit %+v", f.w.calls, f.audited)
	}
}

func TestControlRemoveNeedsRootAndAValidID(t *testing.T) {
	f := newChangeFixture(t, 1000)
	demoRemove(t)
	if code, _, errOut := run(t, "control", "remove", "office", "--confirm"); code != 1 || !strings.Contains(errOut, "sudo") {
		t.Fatalf("not root: code %d, stderr %q", code, errOut)
	}
	f = newChangeFixture(t, 0)
	demoRemove(t)
	for _, id := range []string{"Office", "a b", "a;id", "-x", strings.Repeat("a", 33)} {
		if code, _, _ := run(t, "control", "remove", id, "--confirm"); code == 0 {
			t.Errorf("%q accepted", id)
		}
	}
	if len(f.w.calls) != 0 {
		t.Fatalf("ran %v", f.w.calls)
	}
}

func TestTheActionOfTheRemovalFitsTheLinesOfTheKeyFile(t *testing.T) {
	for _, a := range control.StationAccounts() {
		if hostchange.StationKeysPath(a.Role) != a.KeysFile() {
			t.Fatalf("the action changes %s, the account reads %s", hostchange.StationKeysPath(a.Role), a.KeysFile())
		}
	}
	line := stationkeys.Key{ID: "office", Type: "ssh-ed25519", Key: "AAAAexample", Comment: "demo"}.Line()
	if !strings.HasPrefix(line, hostchange.StationLinePrefix("office")) {
		t.Fatalf("the action does not know the line %q", line)
	}
}

func TestAuditShowsTheStationOfAnEntry(t *testing.T) {
	if row := hostAuditRow(control.HostLogEntry{Action: "control.status", Result: "success", Station: "office"}); row["station"] != "office" {
		t.Fatalf("row = %v", row)
	}
	if _, ok := hostAuditRow(control.HostLogEntry{Action: "log.read", Result: "success"})["station"]; ok {
		t.Fatal("an entry of no station shows one")
	}
}
