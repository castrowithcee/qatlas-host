package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

type batchOutput struct {
	Summary  string `json:"summary"`
	Projects []struct {
		Path    string `json:"path"`
		Outcome string `json:"outcome"`
		Reason  string `json:"reason"`
	} `json:"projects"`
}

// startBatch starts the fake service with a second folder, which the service blocks from its second preview
// on when blockSecond is set, or from its first preview on when blockFirst is set.
func startBatch(t *testing.T, blockFirst, blockSecond bool) (f *moveFake, other string) {
	t.Helper()
	var mu sync.Mutex
	calls := map[string]int{}
	f = startMove(t, func(f *moveFake) {
		other = filepath.Join(filepath.Dir(f.path), "otherapp")
		if err := os.MkdirAll(other, 0o700); err != nil {
			t.Fatal(err)
		}
		f.extra = fakeHandlers{control.SourceMoveCommand: func(raw json.RawMessage) any {
			var a control.SourceMoveArgs
			_ = json.Unmarshal(raw, &a)
			res := f.preview
			res.Path, res.Into, res.Target = a.Path, a.Into, filepath.Join(a.Into, filepath.Base(a.Path))
			mu.Lock()
			calls[a.Path]++
			n := calls[a.Path]
			mu.Unlock()
			if a.Path == other && (blockFirst || blockSecond && n > 1) {
				res.Blocks = []control.SourceMoveIssue{{Code: control.MoveTargetExists, Reason: "the target exists", Fix: "remove it"}}
			}
			return res
		}}
	})
	return f, other
}

func TestSourceMoveOfSeveralFoldersSkipsAProjectThatIsBlockedOnTheSecondLook(t *testing.T) {
	f, other := startBatch(t, false, true)
	code, stdout, stderr := run(t, "source", "move", f.path, other, "--into", f.into, "--yes", "--output", "json")
	var out batchOutput
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("%v: %s (%s)", err, stdout, stderr)
	}
	if code != 1 || len(out.Projects) != 2 || out.Projects[0].Outcome != "moved" || out.Projects[1].Outcome != "skipped" ||
		!strings.Contains(out.Projects[1].Reason, "target-exists") {
		t.Fatalf("code %d, output %+v", code, out)
	}
	if !exists(filepath.Join(f.target, "compose.yaml")) || exists(f.path) {
		t.Fatal("the first project did not move")
	}
	if !exists(other) {
		t.Fatal("the skipped folder was touched")
	}
}

func TestSourceMoveOfSeveralFoldersStopsOnABlockBeforeAnythingChanges(t *testing.T) {
	f, other := startBatch(t, true, false)
	code, _, stderr := run(t, "source", "move", f.path, other, "--into", f.into, "--yes", "--output", "json")
	if code != 2 || !strings.Contains(stderr, other) || !strings.Contains(stderr, "target-exists") {
		t.Fatalf("code %d, stderr %s", code, stderr)
	}
	f.wantBackAsBefore(t)
	if got := f.recorded(); len(got) != 0 {
		t.Fatalf("calls after the block = %v", got)
	}
}

func TestSourceMoveOfSeveralFoldersWithoutYesIsThePreviewOnly(t *testing.T) {
	f, other := startBatch(t, false, false)
	code, stdout, stderr := run(t, "source", "move", f.path, other, "--into", f.into, "--output", "json")
	var out struct {
		Projects []struct {
			Path    string `json:"path"`
			Movable bool   `json:"movable"`
		} `json:"projects"`
	}
	if err := json.Unmarshal([]byte(stdout), &out); err != nil || code != 0 || len(out.Projects) != 2 || !out.Projects[0].Movable {
		t.Fatalf("code %d, %v, %s (%s)", code, err, stdout, stderr)
	}
	f.wantBackAsBefore(t)
}

func TestSourceMoveOfSeveralFoldersRefusesIncludeAndEqualNames(t *testing.T) {
	f, other := startBatch(t, false, false)
	twin := filepath.Join(f.into, "elsewhere", "myapp")
	for _, args := range [][]string{
		{"source", "move", f.path, other, "--into", f.into, "--include", "README.md"},
		{"source", "move", f.path, twin, "--into", f.into},
		{"source", "move", f.path, "relative", "--into", f.into},
	} {
		if code, _, _ := run(t, args...); code != 2 {
			t.Errorf("%v: code %d, want 2", args, code)
		}
	}
}
