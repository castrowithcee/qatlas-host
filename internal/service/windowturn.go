package service

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/heavy"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

// takeTurn waits for the turn of the run in the host's line of heavy tasks, so the windows of several deploy
// services never run at once, and returns the function that gives the turn back. The wait ends when the window
// closes; then the run goes on without its turn. It logs what it waited for. ok is false when ctx ended while it
// waited; then the run must not begin. Without a line it returns at once.
func (w *windowService) takeTurn(ctx context.Context) (release func(), ok bool) {
	if w.line == nil {
		return func() {}, true
	}
	until := w.clock.Now()
	if st, err := w.sched.Status(); err == nil && st.Open {
		until = st.OpenUntil
	}
	turn, err := w.line.Take(ctx, heavy.Window, until, func(k heavy.Kind) { w.waitingFor.Store(&k) })
	w.waitingFor.Store(nil)
	if err != nil {
		return nil, false
	}
	switch note := turn.Note(); {
	case turn.Late || turn.Unordered != nil:
		w.log.Warn(w.label + ": " + note)
	case note != "":
		w.log.Info(w.label + ": " + note)
	}
	if !turn.Held() {
		return func() {}, true
	}
	w.log.Info(w.label + ": turn in the line of heavy tasks began")
	return func() {
		// Logged before the release, so no other service's turn can begin before this line.
		w.log.Info(w.label + ": turn in the line of heavy tasks ended")
		turn.Release()
	}, true
}

// waiting is what the run waits for in the line of heavy tasks: window, backup, host-update, report, program-check, file-check or other; empty
// while it does not wait.
func (w *windowService) waiting() string {
	switch k := w.waitingFor.Load(); {
	case k == nil:
		return ""
	case *k == heavy.Unknown:
		return "other"
	default:
		return string(*k)
	}
}

func (w *windowService) result(st window.Status) control.WindowResult {
	return control.WindowResult{
		Days: st.Window.Days.Names(), Start: window.FormatStart(st.Window.Start),
		Duration: window.FormatDuration(st.Window.Duration), Zone: st.Window.Zone,
		Origin: string(st.Origin), Warning: st.Warning,
		Open: st.Open, OpenUntil: st.OpenUntil, NextOpening: st.Next, LastRun: st.LastRun, Running: st.Running,
		WaitingFor: w.waiting(),
	}
}
