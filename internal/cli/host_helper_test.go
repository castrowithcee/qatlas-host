package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

func TestHostAuthEventsShowsTheFieldsAndPassesSince(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	var asked control.HostAuthEventsArgs
	startFakeHostService(t, fakeHandlers{control.HostAuthEventsCommand: func(raw json.RawMessage) any {
		_ = json.Unmarshal(raw, &asked)
		return control.HostAuthEventsResult{Truncated: true, Events: []roothelper.AuthEvent{{
			Time: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), User: "demo", From: "192.0.2.7", Success: true, Fingerprint: "SHA256:invented"}}}
	}})
	code, out, errOut := run(t, "host", "auth-events", "--since", "2030-01-02T00:00:00Z", "--output", "json")
	if code != 0 || asked.Since != "2030-01-02T00:00:00Z" || !strings.Contains(errOut, "more attempts follow") {
		t.Fatalf("code %d, since %q, stderr %q", code, asked.Since, errOut)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 1 || rows[0]["user"] != "demo" ||
		rows[0]["success"] != true || rows[0]["root"] != false || rows[0]["time"] != "2030-01-02T03:04:05Z" {
		t.Fatalf("out %q: %v", out, err)
	}
	if code, _, errOut := run(t, "host", "auth-events", "--since", "yesterday"); code == 0 || !strings.Contains(errOut, "--since") {
		t.Errorf("a bad --since: code %d, stderr %q", code, errOut)
	}
}

func TestHostSSHKeysShowsFingerprintsAndNamesUnreadableUsers(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	startFakeHostService(t, fakeHandlers{control.HostSSHKeysCommand: func(json.RawMessage) any {
		return control.HostSSHKeysResult{Keys: []roothelper.SSHKey{{User: "demo", Fingerprint: "SHA256:invented"}}, Unreadable: []string{"other"}}
	}})
	code, out, errOut := run(t, "host", "ssh-keys")
	if code != 0 || !strings.Contains(out, "SHA256:invented") || !strings.Contains(errOut, "other") {
		t.Fatalf("code %d, out %q, stderr %q", code, out, errOut)
	}
}

func TestHostAuthEventsNeedAnAdministrator(t *testing.T) {
	useHostFixture(t, 1001)
	for _, cmd := range []string{"auth-events", "ssh-keys"} {
		if code, _, errOut := run(t, "host", cmd); code != 1 || !strings.Contains(errOut, "reserved for administrators") {
			t.Errorf("%s: code %d, stderr %q", cmd, code, errOut)
		}
	}
}
