package station

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/hostwatch"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// moveHost starts a fake host that answers the preview question with preview, by its arguments.
func moveHost(t *testing.T, station pairings.Folder, role, version string, preview func(args string) string) (pairings.Pairing, *pairclienttest.Host) {
	t.Helper()
	key, err := pairings.LoadOrCreateKey(station)
	if err != nil {
		t.Fatal(err)
	}
	h := pairclienttest.Start(t, pairclienttest.Options{Invite: key.PublicKey(), Role: role, MaxLines: 8, Answer: func(line string) []byte {
		var q struct {
			Question string          `json:"question"`
			Args     json.RawMessage `json:"args"`
		}
		_ = json.Unmarshal([]byte(line), &q)
		switch q.Question {
		case control.StatusCommand:
			return []byte(`{"v":1,"ok":true,"result":{"version":"` + version + `"}}` + "\n")
		case control.HostUsageCommand:
			return []byte(`{"v":1,"ok":true,"result":{"cores":4,"memory":{"total_bytes":8589934592,"used_bytes":1}}}` + "\n")
		}
		return []byte(preview(string(q.Args)) + "\n")
	}})
	p := pairings.Pairing{Address: h.Address, Port: h.Port, HostKeyType: h.KeyType, HostKeyFingerprint: h.Fingerprint, ID: "office", Role: role}
	if err := pairings.Open(station).Add(p); err != nil {
		t.Fatal(err)
	}
	return p, h
}

func moveStation(t *testing.T, files pairings.Folder) *Station {
	t.Helper()
	s := &Station{Now: time.Now, Internal: func(_ string, err error) error { return err }, Hosts: &hostwatch.Watch{Files: files,
		AreaOn: func() bool { return true }, Log: slog.New(slog.DiscardHandler), KeyMu: &sync.Mutex{}}}
	ctx, cancel := context.WithCancel(context.Background())
	wait := s.Hosts.Attach(ctx)
	t.Cleanup(func() { cancel(); wait() })
	return s
}

func sourceAnswer(string) string {
	return `{"v":1,"ok":true,"result":{"engine":"system","stack":{"name":"web","blocks":["run-active"],"ports_complete":true}}}`
}

func targetAnswer(string) string {
	return `{"v":1,"ok":true,"result":{"engine":"system","host":{"ports_complete":true}}}`
}

func TestAPreviewAsksEachHostAboutItselfAndComparesBoth(t *testing.T) {
	files := pairings.Folder(t.TempDir())
	source, sh := moveHost(t, files, control.StationRolePropose, control.StationMovePreviewSince, sourceAnswer)
	target, th := moveHost(t, files, control.StationRolePropose, "v1.0.0", targetAnswer)
	got, err := moveStation(t, files).PreviewMove(control.ControlMovePreviewArgs{Source: stationquery.Name(source), Target: stationquery.Name(target),
		Stacks: []control.ControlMoveStack{{Stack: "web"}}}, func(string) {})
	if err != nil || got.Source.Reason != "" || got.Target.Reason != "" || got.Stacks[0].Data == nil || !got.Stacks[0].Blocked() || len(got.Findings) == 0 {
		t.Fatalf("preview %+v, %v", got, err)
	}
	for h, other := range map[*pairclienttest.Host]pairings.Pairing{sh: target, th: source} {
		for range len(h.Lines) {
			if line := <-h.Lines; strings.Contains(line, stationquery.Name(other)) {
				t.Errorf("a host learned of the other: %s", line)
			}
		}
	}
}

func TestAHostThatCannotTakePartIsNamedWithItsReason(t *testing.T) {
	old := func(string) string {
		return `{"v":1,"ok":false,"error":{"code":"not-allowed","message":"a control station may not ask this question"}}`
	}
	for name, tc := range map[string]struct {
		role, version, reason string
		answer                func(string) string
	}{
		"role read":        {control.StationRoleRead, "v1.0.0", control.MoveHostReadOnly, targetAnswer},
		"old release":      {control.StationRolePropose, "v0.11.0", control.MoveHostTooOld, targetAnswer},
		"unknown question": {control.StationRolePropose, "", control.MoveHostTooOld, old},
		"damaged answer":   {control.StationRolePropose, "v1.0.0", control.MoveHostUnreachable, func(string) string { return "nonsense" }},
		"another engine": {control.StationRolePropose, "v1.0.0", control.MoveHostUnreachable, func(string) string {
			return `{"v":1,"ok":true,"result":{"engine":"rootless:bob","host":{}}}`
		}},
		"oversized answer": {control.StationRolePropose, "v1.0.0", control.MoveHostUnreachable, func(string) string {
			return `{"v":1,"ok":true,"result":{"engine":"system","host":{"ports":[` +
				strings.Repeat(`{"protocol":"tcp","from":1,"to":1},`, control.MaxStationMovePorts) + `{"protocol":"tcp","from":1,"to":1}]}}}`
		}},
	} {
		t.Run(name, func(t *testing.T) {
			files := pairings.Folder(t.TempDir())
			source, _ := moveHost(t, files, control.StationRolePropose, "v1.0.0", sourceAnswer)
			target, _ := moveHost(t, files, tc.role, tc.version, tc.answer)
			got, err := moveStation(t, files).PreviewMove(control.ControlMovePreviewArgs{Source: stationquery.Name(source), Target: stationquery.Name(target),
				Stacks: []control.ControlMoveStack{{Stack: "web"}}}, func(string) {})
			if err != nil || got.Target.Reason != tc.reason || len(got.Findings) != 0 || got.Stacks[0].Data == nil {
				t.Fatalf("preview %+v, %v; want %s", got, err, tc.reason)
			}
		})
	}
}
