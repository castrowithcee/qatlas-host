package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// setBusy sets the work without a run of the stack in the fake status; the fake hands out its own stacks, which
// the model holds since the last read.
func setBusy(b *fakeBackend, stack, word string) {
	b.status.Engine.Stacks = slices.Clone(b.status.Engine.Stacks)
	for i := range b.status.Engine.Stacks {
		if b.status.Engine.Stacks[i].Name == stack {
			b.status.Engine.Stacks[i].Busy = word
		}
	}
}

func TestHeaderNamesWorkWithoutARunByItsWord(t *testing.T) {
	b := quietBackend()
	setBusy(b, "mail-relay", "backup")
	m := newTestModel(t, i18n.English, b, wideWidth, goldenRows)
	if h := statusLine(m); !strings.Contains(h, "Backup mail-relay") || strings.Contains(h, "Run mail-relay") {
		t.Fatalf("status bar %q", h)
	}
	setBusy(b, "mail-relay", "container restart")
	load(t, m)
	if h := statusLine(m); !strings.Contains(h, "Container restart mail-relay") || strings.Contains(h, "ended") {
		t.Fatalf("status bar after the word changed %q", h)
	}
}

func TestHeaderKeepsOneEntryPerStackThroughWaitRunAndSteps(t *testing.T) {
	b := quietBackend()
	setBusy(b, "mail-relay", "update")
	m := newTestModel(t, i18n.English, b, wideWidth, goldenRows)
	steps := []struct{ run, busy string }{
		{"20261030T145900Z-00000011", ""}, // the wait is over, the step runs
		{"", "update"},                    // between two steps
		{"20261030T150100Z-00000012", ""}, // the next step
		{"", "update"},
	}
	for _, s := range steps {
		setActive(b, "mail-relay", s.run)
		setBusy(b, "mail-relay", s.busy)
		load(t, m)
		if h := statusLine(m); strings.Contains(h, "ended") || !strings.Contains(h, "mail-relay") {
			t.Fatalf("step %+v: status bar %q", s, statusLine(m))
		}
		if n := len(m.hw.ends); n != 0 {
			t.Fatalf("step %+v: %d ends", s, n)
		}
	}
	setBusy(b, "mail-relay", "")
	load(t, m)
	if h := statusLine(m); !strings.Contains(h, "mail-relay: ended") || strings.Contains(h, "⠋") {
		t.Fatalf("status bar at the end %q", h)
	}
}

func TestStackWithOnlyAWordIsRunningAndHasNoRunRow(t *testing.T) {
	st := control.StackStatus{Busy: "restore"}
	if got := stateOf(st); got != stateRunning {
		t.Fatalf("state %v", got)
	}
	b := quietBackend()
	setBusy(b, "mail-relay", "update")
	rows := runRows(b.snapshot(), nil)
	if i := slices.IndexFunc(rows, func(r runRow) bool { return r.id == "update" || r.stack == "mail-relay" && r.active }); i >= 0 {
		t.Fatalf("a run row for the work without a run: %+v", rows[i])
	}
}

func TestProgressShowsNoErrorWhileTheStepWaits(t *testing.T) {
	b := demoBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, progressRows)
	startUpdate(t, m, b, "demo-stack")
	setActive(b, "demo-stack", "")
	setBusy(b, "demo-stack", "update")
	load(t, m)
	send(m, "l")
	fireProgress(t, m)
	if err := m.sf.progress.err; err != nil {
		t.Fatalf("progress error %v", err)
	}
	if strings.Contains(m.render(), "no such run") {
		t.Fatalf("an error line while the step waits:\n%s", m.render())
	}
}
