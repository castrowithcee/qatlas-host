package control

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/rootresult"
)

// The answers are the wire format between versions of qhost and the answers of the root helper.
func TestTheAnswersOfTheRootHelperKeepTheirJSON(t *testing.T) {
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		answer any
		want   string
	}{
		{HostAuthEventsResult{Events: []rootresult.AuthEvent{{Time: at, User: "demo", From: "192.0.2.1", Fingerprint: "SHA256:invented", Success: true, Root: true}, {Time: at}}, Truncated: true},
			`{"events":[{"time":"2026-01-01T10:00:00Z","user":"demo","from":"192.0.2.1","fingerprint":"SHA256:invented","success":true,"root":true},` +
				`{"time":"2026-01-01T10:00:00Z","user":"","from":"","success":false,"root":false}],"truncated":true}`},
		{HostSSHKeysResult{Keys: []rootresult.SSHKey{{User: "demo", Fingerprint: "SHA256:invented"}}, Unreadable: []string{"other"}},
			`{"keys":[{"user":"demo","fingerprint":"SHA256:invented"}],"unreadable":["other"],"truncated":false}`},
		{HostAlertsResult{OOM: []rootresult.OOMEvent{{Time: at, Program: "demo", Service: "demo-app.service"}}},
			`{"oom":[{"time":"2026-01-01T10:00:00Z","program":"demo","service":"demo-app.service"}]}`},
	} {
		got, err := json.Marshal(c.answer)
		if err != nil || string(got) != c.want {
			t.Errorf("%T = %s, %v, want %s", c.answer, got, err, c.want)
		}
	}
}
