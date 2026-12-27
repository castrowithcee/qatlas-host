package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestHostSecurityShowListsTheAnomaliesAndSendsTheLimit(t *testing.T) {
	useHostFixture(t, 1000)
	var got control.HostSecurityArgs
	startFakeService(t, fakeHandlers{})
	startFakeHostService(t, fakeHandlers{control.HostSecurityCommand: func(raw json.RawMessage) any {
		_ = json.Unmarshal(raw, &got)
		return control.HostSecurityResult{Anomalies: []control.HostAnomaly{{ID: 2, Time: time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC),
			Kind: "login-new-origin", User: "alice", Address: "192.0.2.7", Known: true}}}
	}})
	code, stdout, stderr := run(t, "host", "security", "show", "--limit", "5", "--output", "json")
	rows := rowsOf(t, stdout)
	if code != 0 || got.Limit != 5 || len(rows) != 1 || rows[0]["kind"] != "login-new-origin" || rows[0]["address"] != "192.0.2.7" || rows[0]["known"] != true {
		t.Fatalf("code %d, sent %+v, stdout %q, stderr %q", code, got, stdout, stderr)
	}
}

func TestHostSecurityKnownSendsTheAddressAndNeedsRoot(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	svc := startFakeHostService(t, fakeHandlers{control.HostSecurityKnownCommand: func(json.RawMessage) any { return control.ErrNotRoot() }})
	code, _, stderr := run(t, "host", "security", "known", "192.0.2.7")
	if code != 1 || !strings.Contains(stderr, "sudo") || svc.count(control.HostSecurityKnownCommand) != 1 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	var got control.HostSecurityKnownArgs
	startFakeHostService(t, fakeHandlers{control.HostSecurityKnownCommand: func(raw json.RawMessage) any {
		_ = json.Unmarshal(raw, &got)
		return control.HostSecurityKnownResult{Address: got.Address, Changed: true}
	}})
	code, stdout, stderr := run(t, "host", "security", "known", "192.0.2.7", "--output", "json")
	if o := objectOf(t, stdout); code != 0 || got.Address != "192.0.2.7" || o["address"] != "192.0.2.7" || o["changed"] != true {
		t.Fatalf("code %d, sent %+v, stdout %q, stderr %q", code, got, stdout, stderr)
	}
}

func TestHostSecurityShowListsSuspicionsFirstAndClearSendsTheReason(t *testing.T) {
	useHostFixture(t, 0)
	var got control.HostSecurityClearArgs
	startFakeService(t, fakeHandlers{})
	startFakeHostService(t, fakeHandlers{control.HostSecurityCommand: func(json.RawMessage) any {
		return control.HostSecurityResult{Suspicions: []control.HostSuspicion{{ID: 3, User: "demo", Address: "192.0.2.7", Reason: "a ban by fail2ban in the 24 hours before"}},
			Anomalies: []control.HostAnomaly{{ID: 9, Kind: "port-opened"}}}
	}, control.HostSecurityClearCommand: func(raw json.RawMessage) any {
		_ = json.Unmarshal(raw, &got)
		return control.HostSecurityClearResult{ID: got.ID}
	}})
	_, stdout, _ := run(t, "host", "security", "show", "--output", "json")
	if rows := rowsOf(t, stdout); len(rows) != 2 || rows[0]["kind"] != "break-in-suspicion" || rows[0]["detail"] != "a ban by fail2ban in the 24 hours before" {
		t.Fatalf("rows = %v", rows)
	}
	code, _, stderr := run(t, "host", "security", "clear", "3", "was me")
	if code != 0 || got.ID != 3 || got.Reason != "was me" {
		t.Fatalf("code %d, sent %+v, stderr %q", code, got, stderr)
	}
}

func TestHostSecurityShowListsTheProposalsBelowTheirSuspicion(t *testing.T) {
	useHostFixture(t, 0)
	startFakeService(t, fakeHandlers{})
	startFakeHostService(t, fakeHandlers{control.HostSecurityCommand: func(json.RawMessage) any {
		return control.HostSecurityResult{Suspicions: []control.HostSuspicion{{ID: 3, User: "demo", Address: "192.0.2.7", Reason: "12 failed logins",
			Proposals: []control.HostCountermeasure{{ID: "h-0123456789abcdef", Action: "user.lock", Args: []string{"demo"}, State: control.ProposalWithdrawn, Message: "nothing to change"}},
			Gaps:      []control.HostCountermeasureGap{{Action: "address.block", Reason: control.GapNoBlockingTool}, {Action: "user.lock", Reason: control.GapLastAdmin}}}}}
	}})
	_, stdout, _ := run(t, "host", "security", "show", "--output", "json")
	rows := rowsOf(t, stdout)
	if len(rows) != 4 || rows[1]["kind"] != "countermeasure" || rows[1]["id"] != rows[0]["id"] ||
		rows[1]["detail"] != "proposal h-0123456789abcdef, withdrawn: user.lock demo (nothing to change)" {
		t.Fatalf("rows = %v", rows)
	}
	for i, want := range []string{"software install fail2ban", "another administrator"} {
		if detail, _ := rows[i+2]["detail"].(string); rows[i+2]["kind"] != "countermeasure-missing" || !strings.Contains(detail, want) {
			t.Fatalf("row %d = %v", i+2, rows[i+2])
		}
	}
}
