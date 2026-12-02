package service

import (
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/engine"
)

func TestStackStatusCarriesOnlyTheNotReadyState(t *testing.T) {
	since := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	snap := engine.Snapshot{State: engine.State{Stacks: map[string]engine.StackState{
		"down": {Readiness: &engine.Readiness{Checked: since.Add(time.Minute), Since: since}},
		"up":   {Readiness: &engine.Readiness{Ready: true, Checked: since, Since: since}},
		"none": {},
	}}}
	got := map[string]bool{}
	for _, s := range stackStatuses(snap) {
		got[s.Name] = s.NotReady != nil
		if s.NotReady != nil && !s.NotReady.Since.Equal(since) {
			t.Errorf("%s since %v", s.Name, s.NotReady.Since)
		}
	}
	if !got["down"] || got["up"] || got["none"] {
		t.Fatalf("not ready: %v", got)
	}
}
