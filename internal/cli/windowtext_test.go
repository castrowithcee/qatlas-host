package cli

import (
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestWindowTextOfTheLastWindow(t *testing.T) {
	at := time.Date(2026, 3, 4, 2, 10, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		in   *control.WindowResultInfo
		want string
	}{
		"none":     {nil, ""},
		"updated":  {&control.WindowResultInfo{At: at, Result: "updated"}, "updated at 2026-03-04T02:10:00Z"},
		"skipped":  {&control.WindowResultInfo{At: at, Result: "skipped", Reason: "the registry could not be asked", SkippedInRow: 3}, "skipped at 2026-03-04T02:10:00Z: the registry could not be asked, 3 windows in a row"},
		"one skip": {&control.WindowResultInfo{At: at, Result: "skipped", Reason: "why", SkippedInRow: 1}, "skipped at 2026-03-04T02:10:00Z: why, 1 window in a row"},
	} {
		if got := windowText(tc.in); got != tc.want {
			t.Errorf("%s: windowText = %q, want %q", name, got, tc.want)
		}
	}
}

func TestStatusAndUpdatesCarryTheLastWindow(t *testing.T) {
	w := &control.WindowResultInfo{At: time.Date(2026, 3, 4, 2, 10, 0, 0, time.UTC), Result: "skipped", Reason: "why", SkippedInRow: 2}
	want := "skipped at 2026-03-04T02:10:00Z: why, 2 windows in a row"
	fields := engineFields(control.EngineSystem, control.EngineStatus{Stacks: []control.StackStatus{
		{Name: "web-stack", Source: "srv", Window: w}, {Name: "ok-stack", Source: "srv"}}})
	seen := map[string]any{}
	for _, f := range fields {
		seen[f.Name] = f.Value
	}
	if seen["stack.web-stack.window"] != want {
		t.Errorf("status window = %v, want %q", seen["stack.web-stack.window"], want)
	}
	if _, ok := seen["stack.ok-stack.window"]; ok {
		t.Error("status shows a window for a stack without a result")
	}

	rows := updateRows(control.UpdatesResult{Stacks: []control.StackUpdates{
		{Name: "web-stack", Window: w}, {Name: "ok-stack", Checked: time.Now(), Items: []control.UpdateInfo{{Variable: "V", Status: "current"}}}}})
	for _, r := range rows {
		got, has := r["window"]
		if r["stack"] == "web-stack" && got != want {
			t.Errorf("updates window = %v, want %q", got, want)
		}
		if r["stack"] == "ok-stack" && has {
			t.Errorf("updates shows a window for a stack without a result: %v", r)
		}
	}
}
