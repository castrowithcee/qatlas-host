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
