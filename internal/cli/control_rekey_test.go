package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func rekeyHandlers(res control.RekeyResult) fakeHandlers {
	return fakeHandlers{control.ControlRekeyCommand: func(json.RawMessage) any { return res }}
}

func TestRekeyShowsEachHostWithResultReasonAndNextStep(t *testing.T) {
	asRoot(t)
	fake := startFakeHostService(t, rekeyHandlers(control.RekeyResult{Fingerprint: "SHA256:newDemo", Hosts: []control.RekeyHost{
		{Name: "203.0.113.7", StationID: "office", Swapped: true},
		{Name: "203.0.113.8:2222", StationID: "office", Reason: "no-connection"},
		{Name: "198.51.100.9", StationID: "lab", Reason: "refused", Code: control.CodeNotRekeyable},
	}}))
	code, out, errOut := run(t, "control", "rekey", "--confirm")
	if code != 0 || fake.count(control.ControlRekeyCommand) != 1 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"203.0.113.7", "swapped", "203.0.113.8:2222", "no-connection", "next contact", "not-rekeyable", "sudo qhost control remove lab"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q: %s", want, out)
		}
	}
	for _, want := range []string{"SHA256:newDemo", "1 of 3", "2 still accept only an older key", "purpose area control", "sudo qhost control rekey"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr lacks %q: %s", want, errOut)
		}
	}
}

func TestRekeyWithAllHostsSwappedNamesNoOpenHost(t *testing.T) {
	asRoot(t)
	startFakeHostService(t, rekeyHandlers(control.RekeyResult{Fingerprint: "SHA256:newDemo", Hosts: []control.RekeyHost{{Name: "203.0.113.7", Swapped: true}}}))
	code, out, errOut := run(t, "control", "rekey", "--confirm", "--output", "json")
	if code != 0 || !strings.Contains(errOut, "1 of 1") || strings.Contains(errOut, "older key") || !strings.Contains(out, `"swapped"`) {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestRekeyNeedsRootAndAConfirmation(t *testing.T) {
	fake := startFakeHostService(t, rekeyHandlers(control.RekeyResult{}))
	if code, _, errOut := run(t, "control", "rekey", "--confirm"); code == 0 || !strings.Contains(errOut, "sudo") {
		t.Fatalf("not root: code %d, stderr %q", code, errOut)
	}
	asRoot(t)
	if code, _, errOut := run(t, "control", "rekey"); code != 2 || !strings.Contains(errOut, "make a new key") {
		t.Fatalf("unconfirmed: code %d, stderr %q", code, errOut)
	}
	if fake.count(control.ControlRekeyCommand) != 0 {
		t.Fatal("the service was asked")
	}
}

func TestRekeyHelpNamesTheWayForALostKey(t *testing.T) {
	_, out, _ := run(t, "control", "rekey", "--help")
	out = strings.Join(strings.Fields(out), " ")
	for _, want := range []string{"old key", "sudo qhost control remove <id>", "sudo qhost control invite", "does not help"} {
		if !strings.Contains(out, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}

func TestHostsShowAnOpenKeySwap(t *testing.T) {
	row := hostsCollection([]control.HostEntry{{Name: "203.0.113.7", State: control.HostReachable, KeySwapOpen: true}}).Rows[0]
	if row["key_swap"] != "open" {
		t.Fatalf("row = %+v", row)
	}
}
