package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

func TestBackupRestoreStationsListsThenRuns(t *testing.T) {
	f := newChangeFixture(t, 0)
	if err := changeEnv.registry().Register(hostchange.Definition{ID: hostchange.ActionBackupRestoreStations,
		Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "Couple the demo stations.",
				Commands: []hostchange.Command{{Argv: []string{"demo-set", strings.Join(args[2:], ","), "alpha"}}}}, nil
		},
		Inverse: func(json.RawMessage) (hostchange.Plan, error) { return hostchange.Plan{Sentence: "Put it back."}, nil }}); err != nil {
		t.Fatal(err)
	}
	old := restoreStations
	t.Cleanup(func() { restoreStations = old })
	restoreStations = func(context.Context, string, string) ([]hostchange.RestoreCheck, error) {
		return []hostchange.RestoreCheck{
			{ID: "station:alpha", Name: "alpha, may only read, SHA256:demo"},
			{ID: "old-line-read-1", Name: "open invitation of beta", Problem: "open invitations are left out"},
		}, nil
	}
	args := []string{"backup", "restore-stations", "disk", "0123abcd", "--output", "json"}
	code, stdout, _ := run(t, args...)
	if code != 2 || !strings.Contains(stdout, "open invitations are left out") || len(f.w.calls) != 0 {
		t.Errorf("preview: code %d, ran %v, stdout %q", code, f.w.calls, stdout)
	}
	code, stdout, stderr := run(t, append(args, "--confirm")...)
	if code != 0 || len(f.w.calls) != 1 || f.w.calls[0] != "demo-set station:alpha alpha" {
		t.Errorf("code %d, ran %v, stdout %q, stderr %q", code, f.w.calls, stdout, stderr)
	}
}
