package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

func recordWindow(t *testing.T, r *rig, result, reason string) WindowResult {
	t.Helper()
	at := time.Date(2026, 5, 4, 3, 0, 0, 0, time.UTC)
	if err := r.eng.RecordWindow("web", WindowResult{At: at, Result: result, Reason: reason, SkippedInRow: 99}); err != nil {
		t.Fatal(err)
	}
	st, _, err := r.eng.Stack("web")
	if err != nil || st.Window == nil {
		t.Fatalf("stack = %+v, %v", st, err)
	}
	return *st.Window
}

func TestRecordWindowStoresEachResultAndCountsSkippedInARow(t *testing.T) {
	r := newRig(t, "web")
	r.deployAll()
	steps := []struct {
		result string
		want   int
	}{
		{WindowUpdated, 0},
		{WindowSkipped, 1},
		{WindowSkipped, 2},
		{WindowDeferred, 2}, // the stack was not served: the count stays
		{WindowSkipped, 3},
		{WindowNothingToDo, 0},
		{WindowSkipped, 1},
		{WindowUpdated, 0},
	}
	for i, s := range steps {
		reason := ""
		if s.result == WindowSkipped || s.result == WindowDeferred {
			reason = "the registry did not answer in time"
		}
		w := recordWindow(t, r, s.result, reason)
		if w.Result != s.result || w.SkippedInRow != s.want || w.Reason != reason || w.At.IsZero() {
			t.Fatalf("step %d: window = %+v, want %s and count %d", i, w, s.result, s.want)
		}
	}
}

func TestRecordWindowRedactsTheReasonAndRejectsInvalid(t *testing.T) {
	r := newRig(t, "web")
	r.deployAll()
	for _, bad := range []WindowResult{
		{At: time.Now(), Result: "other"},
		{Result: WindowUpdated},
		{At: time.Now(), Result: WindowSkipped, SkippedInRow: -1},
	} {
		if err := r.eng.RecordWindow("web", bad); err == nil {
			t.Errorf("%+v was stored", bad)
		}
	}
	if st, _, _ := r.eng.Stack("web"); st.Window != nil {
		t.Fatalf("an invalid result was kept: %+v", st.Window)
	}
	// A long reason is cut to fit, like every stored text, instead of being refused.
	if w := recordWindow(t, r, WindowSkipped, strings.Repeat("x", MaxUpdateText+1)); len(w.Reason) > MaxUpdateText {
		t.Fatalf("reason of %d bytes was stored", len(w.Reason))
	}
}

func TestRecordWindowTouchesNothingElseAndSurvivesARecordedCheck(t *testing.T) {
	r := newRig(t, "web")
	r.deployAll()
	if err := r.eng.RecordUpdates("web", sampleCheck); err != nil {
		t.Fatal(err)
	}
	recordWindow(t, r, WindowSkipped, "x")
	if err := r.eng.RecordUpdates("web", sampleCheck); err != nil {
		t.Fatal(err)
	}
	st, _, err := r.eng.Stack("web")
	if err != nil || st.Updates == nil || st.Window == nil || st.Window.SkippedInRow != 1 {
		t.Fatalf("stack = %+v, %v", st, err)
	}
}

func TestStateWithAWindowResultRoundTripsAndItsCloneIsIndependent(t *testing.T) {
	r := newRig(t, "web")
	r.deployAll()
	recordWindow(t, r, WindowSkipped, "x")
	st, _, _ := r.eng.Stack("web")
	snap, err := r.eng.Snapshot()
	if err != nil || snap.State.Schema != stateSchema || snap.State.Stacks["web"].Window == nil || *snap.State.Stacks["web"].Window != *st.Window {
		t.Fatalf("snapshot = %+v, %v", snap.State, err)
	}
	if clone := snap.State.clone(); clone.Stacks["web"].Window == snap.State.Stacks["web"].Window {
		t.Fatal("clone shares the window result")
	}
}

// stateFormat3 is an engine state as the release that wrote format 3 left it: a stack with an update check and
// no window result.
const stateFormat3 = `{
  "schema": 3,
  "head": "0123456789abcdef0123456789abcdef01234567",
  "stacks": {
    "web": {
      "deployed": "0123456789abcdef0123456789abcdef01234567",
      "updates": {
        "checked": "2026-01-02T03:04:05Z",
        "items": [{"variable": "APP_VERSION", "image": "registry.example.test/demo/app", "status": "current"}]
      }
    }
  },
  "runs": [
    {
      "id": "20260102T030405Z-0a1b2c3d",
      "stack": "web",
      "commit": "0123456789abcdef0123456789abcdef01234567",
      "trigger": "update",
      "started": "2026-01-02T03:04:05Z",
      "duration": 1000000000,
      "result": "succeeded"
    }
  ]
}
`

func TestStateInFormat3IsReadAndKept(t *testing.T) {
	r := newRig(t, "web")
	path := filepath.Join(r.state, engineDir, stateFile)
	formatnumtest.Seed(t, path, stateFormat3)

	st, ok, err := r.eng.Stack("web")
	if err != nil || !ok || st.Updates == nil || st.Window != nil {
		t.Fatalf("stack = %+v, %v, %v", st, ok, err)
	}
	if err := CheckFormat(r.state); err != nil {
		t.Fatal(err)
	}
	formatnumtest.Unchanged(t, path, stateFormat3)

	// the next change writes the current format and keeps what format 3 held
	recordWindow(t, r, WindowNothingToDo, "")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	flat := strings.ReplaceAll(string(b), " ", "")
	if !strings.Contains(flat, `"schema":6`) || !strings.Contains(flat, `"window"`) || !strings.Contains(flat, `"updates"`) {
		t.Fatalf("written state:\n%s", b)
	}
	if runs, err := r.eng.Runs(""); err != nil || len(runs) != 1 {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
}
