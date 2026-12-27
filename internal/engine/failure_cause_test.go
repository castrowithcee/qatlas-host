package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

// stateFormat4 is an engine state as the release that wrote format 4 left it: an open failure without a cause.
const stateFormat4 = `{
  "schema": 4,
  "stacks": {
    "web": {
      "deployed": "0123456789abcdef0123456789abcdef01234567",
      "failure": {"kind": "unhealthy", "container": "web-app-1", "since": "2026-01-02T03:04:05Z"}
    }
  }
}
`

func TestStateInFormat4IsReadAndKept(t *testing.T) {
	r := newRig(t, "web")
	path := filepath.Join(r.state, engineDir, stateFile)
	formatnumtest.Seed(t, path, stateFormat4)

	st, ok, err := r.eng.Stack("web")
	if err != nil || !ok || st.Failure == nil || st.Failure.Finding != nil || st.Failure.Cause != "" {
		t.Fatalf("stack = %+v, %v, %v", st, ok, err)
	}
	if err := CheckFormat(r.state); err != nil {
		t.Fatal(err)
	}
	formatnumtest.Unchanged(t, path, stateFormat4)

	// the next change writes the current format with the cause and keeps what format 4 held
	f := *st.Failure
	f.Cause, f.Finding = "oom", &ContainerFinding{Service: "app", State: "running", Health: "unhealthy",
		Probes: []HealthProbe{{ExitCode: 1, Output: "refused"}}, Lines: []string{"last line"}}
	if stored, err := r.eng.RecordFailureCause("web", f); err != nil || !stored {
		t.Fatalf("stored = %v, %v", stored, err)
	}
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(strings.ReplaceAll(string(b), " ", ""), `"schema":6`) {
		t.Fatalf("written state: %v\n%s", err, b)
	}
	if st, _, err = r.eng.Stack("web"); err != nil || !reflect.DeepEqual(*st.Failure, f) {
		t.Fatalf("failure = %+v, %v", st.Failure, err)
	}
	st.Failure.Finding.Lines[0] = "changed"
	if again, _, _ := r.eng.Stack("web"); again.Failure.Finding.Lines[0] != "last line" {
		t.Fatal("the returned state shares memory with the engine")
	}
}

func TestACauseIsStoredOnlyForTheFailureItBelongsTo(t *testing.T) {
	r := newRig(t, "web")
	r.deployAll()
	since := time.Date(2026, 5, 4, 3, 2, 1, 0, time.UTC)
	f := Failure{Kind: FailureExited, Container: "web-app-1", Since: since, Cause: "oom"}
	if stored, err := r.eng.RecordFailureCause("web", f); stored || err != nil {
		t.Fatalf("without a failure: %v, %v", stored, err)
	}
	open := Failure{Kind: FailureExited, Container: "web-app-1", Since: since.Add(time.Minute)}
	if err := r.eng.RecordMonitor("web", &open, nil); err != nil {
		t.Fatal(err)
	}
	if stored, err := r.eng.RecordFailureCause("web", f); stored || err != nil {
		t.Fatalf("for another failure: %v, %v", stored, err)
	}
	for name, d := range map[string]ContainerFinding{
		"too many lines":  {Lines: make([]string, MaxFindingLines+1)},
		"too long a line": {Lines: []string{strings.Repeat("x", MaxFindingText+1)}},
		"too many probes": {Probes: make([]HealthProbe, MaxFindingProbes+1)},
		"too long output": {Probes: []HealthProbe{{Output: strings.Repeat("x", MaxFindingText+1)}}},
	} {
		bad := open
		bad.Finding = &d
		if _, err := r.eng.RecordFailureCause("web", bad); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
