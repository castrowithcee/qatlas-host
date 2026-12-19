package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestStackHandoverListShowsWhatToCompareOnBothHosts(t *testing.T) {
	useFolderHost(t)
	h := control.HandoverInfo{ID: "m-" + strings.Repeat("0a", 16), Side: control.HandoverTarget, State: control.HandoverNeedsAdmin, Stack: "shop", Station: "office", Peer: "old-host",
		Fingerprint: "SHA256:demo", Size: 20, SHA256: strings.Repeat("ab", 32), Received: 10, Expires: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), Proposal: approveID, Note: "look\x1b[31m here"}
	f := startFakeService(t, fakeHandlers{control.HandoverListCommand: func(json.RawMessage) any {
		return control.HandoverListResult{Handovers: []control.HandoverInfo{h}, Unreadable: []control.UnreadableInfo{{File: "/x", Error: "damaged"}}}
	}})
	for _, args := range [][]string{nil, {"--engine", "system"}} {
		code, out, errOut := run(t, append([]string{"stack", "handover", "list", "--output", "json"}, args...)...)
		var rows []map[string]any
		if err := json.Unmarshal([]byte(out), &rows); code != 0 || err != nil || len(rows) != 1 || !strings.Contains(errOut, "damaged") {
			t.Fatalf("%v: code %d, stdout %q, stderr %q", args, code, out, errOut)
		}
		for name, want := range map[string]any{"engine": "system", "side": "target", "state": "needs-admin", "peer": "old-host", "station": "office", "fingerprint": "SHA256:demo", "sha256": h.SHA256, "received": 10.0, "size": 20.0, "proposal": approveID} {
			if rows[0][name] != want {
				t.Errorf("%s = %v, want %v", name, rows[0][name], want)
			}
		}
	}
	if _, out, _ := run(t, "stack", "handover", "list"); strings.Contains(out, "\x1b") || !strings.Contains(out, "2030-01-02") {
		t.Errorf("as text: %q", out)
	}
	// A handover on the source ends by itself.
	oldEnv := hostEnv
	hostEnv.euid = func() int { return 0 }
	t.Cleanup(func() { hostEnv = oldEnv })
	h.Side = control.HandoverSource
	if code, _, errOut := run(t, "stack", "handover", "resolve", h.ID, "--outcome", "failed", "--confirm", "--yes"); code != 2 || !strings.Contains(errOut, "sudo qhost stack start shop") || f.count(control.HandoverDoneCommand) != 0 {
		t.Errorf("the source: code %d, stderr %q", code, errOut)
	}
}
