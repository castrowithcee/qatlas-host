package tui

import (
	"context"
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// waitBackend adds the wait for a change to the fake backend and records the engines it was asked for.
type waitBackend struct {
	*fakeBackend
	engines []string
}

func (w *waitBackend) WaitChange(ctx context.Context, _ uint64) (control.ChangesWaitResult, error) {
	w.engines = append(w.engines, EngineOf(ctx))
	return control.ChangesWaitResult{}, nil
}

func waitModel(t *testing.T) (*Model, *waitBackend) {
	t.Helper()
	b := &waitBackend{fakeBackend: demoBackend()}
	m := newTestModel(t, i18n.English, b, wideWidth, goldenRows)
	m.Update(changeEnginesMsg{engines: []string{"system", "rootless:demo"}})
	return m, b
}

func TestChangeAnswerReadsAgainAndWaitsAgain(t *testing.T) {
	m, _ := waitModel(t)
	if !m.pushing() || !m.cw.by["system"].open || !m.cw.by["rootless:demo"].open {
		t.Fatalf("no wait per service: %+v", m.cw)
	}
	if m.startWaits() != nil {
		t.Fatal("a second wait opened for a service that has one")
	}
	m.Update(changeWaitMsg{engine: "system", res: control.ChangesWaitResult{Version: 7}})
	if m.loading || !m.cw.by["system"].open || m.cw.by["system"].since != 7 {
		t.Fatal("an answer without a change read or did not wait on from its version")
	}
	m.Update(changeWaitMsg{engine: "system", res: control.ChangesWaitResult{Version: 8, Changed: true}})
	if !m.loading || !m.cw.by["system"].open || m.cw.by["system"].since != 8 {
		t.Fatal("an answer with a change did not read and wait again")
	}
}

func TestTimersReadNothingWhileEveryServiceWaits(t *testing.T) {
	m, _ := waitModel(t)
	m.Update(tickMsg{})
	if m.loading {
		t.Fatal("the stacks timer read although every service waits")
	}
	m.area, m.ct.gen = areaContainers, 1
	m.Update(containerTickMsg{gen: 1})
	if m.ct.loading {
		t.Fatal("the containers timer read although every service waits")
	}
}

func TestFailedWaitFallsBackToTheTimers(t *testing.T) {
	m, _ := waitModel(t)
	m.Update(changeWaitMsg{engine: "system", err: errors.New("unknown command")})
	if m.pushing() {
		t.Fatal("a failed wait still counts as waiting")
	}
	m.Update(tickMsg{})
	if !m.loading {
		t.Fatal("the stacks timer did not read after a failed wait")
	}
	if !m.cw.by["system"].open {
		t.Fatal("the failed wait was not tried again")
	}
	m.area, m.ct.gen = areaContainers, 1
	m.Update(changeWaitMsg{engine: "system", err: errors.New("unknown command")})
	m.Update(containerTickMsg{gen: 1})
	if !m.ct.loading {
		t.Fatal("the containers timer did not read after a failed wait")
	}
}

func TestBackendWithoutWaitKeepsTheTimers(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	m.Update(changeEnginesMsg{engines: []string{"system"}})
	if m.pushing() {
		t.Fatal("a backend that cannot wait counts as waiting")
	}
	m.Update(tickMsg{})
	if !m.loading {
		t.Fatal("no read on the timer")
	}
}
