package service

import (
	"maps"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/updates"
)

// record notes the result a stack got in the running window; the last note of a stack wins, so a stack asked
// again after a transient failure ends with the result of the later pass. An empty result is no note. Only the
// window sets outcome; the regular check records nothing.
func (u stackUpdater) record(name string, r engine.WindowResult) {
	if u.outcome != nil && r.Result != "" {
		u.outcome(name, r)
	}
}

// skipped logs the skip and returns it as the result of the window.
func (u stackUpdater) skipped(name, reason string) engine.WindowResult {
	u.skip(name, reason)
	return engine.WindowResult{Result: engine.WindowSkipped, Reason: reason}
}

// checkOutcome is the result for a stored check that offers no update: skipped with the class of the first
// failed variable, or nothing-to-do when none failed.
func checkOutcome(check engine.UpdateCheck, reason string) engine.WindowResult {
	i := slices.IndexFunc(check.Items, func(it engine.UpdateItem) bool { return it.Status == engine.UpdateError })
	if i < 0 {
		return engine.WindowResult{Result: engine.WindowNothingToDo}
	}
	return engine.WindowResult{Result: engine.WindowSkipped, Reason: reason, Class: updates.ClassOf(check.Items[i].Error)}
}

// stepsOutcome is the result for the steps of an update that began: updated when a step rolled out (a
// not-ready step counts, its commit is deployed), skipped when every step that ran failed, deferred when the
// window closed before any began.
func stepsOutcome(results []engine.StepResult) engine.WindowResult {
	failed := ""
	for _, r := range results {
		switch {
		case r.Run == "":
		case r.Result == engine.ResultSucceeded || r.Result == engine.ResultNotReady:
			return engine.WindowResult{Result: engine.WindowUpdated}
		case failed == "":
			failed = r.Result
		}
	}
	if failed != "" {
		return engine.WindowResult{Result: engine.WindowSkipped, Reason: "the update step ended " + failed}
	}
	return engine.WindowResult{Result: engine.WindowDeferred, Reason: "the window has closed"}
}

// setResult is the outcome hook of the window: it keeps the note until the window ends.
func (w *windowService) setResult(name string, r engine.WindowResult) {
	r.At = w.clock.Now()
	if w.results == nil {
		w.results = map[string]engine.WindowResult{}
	}
	w.results[name] = r
}

// storeResults writes the notes of the window that ended to the engine state, in name order.
func (w *windowService) storeResults() {
	results := w.results
	w.results = nil
	if len(results) == 0 {
		return
	}
	err := w.upd.eng.Together(func() {
		for _, name := range slices.Sorted(maps.Keys(results)) {
			if err := w.upd.eng.RecordWindow(name, results[name]); err != nil {
				w.log.Warn("maintenance window: the result cannot be stored", "stack", name, "error", err)
			}
		}
	})
	if err != nil {
		w.log.Warn("maintenance window: the results cannot be stored", "error", err)
	}
}

// windowInfo is the stored result as the channel shows it; the texts come from the state and may reach a terminal.
func windowInfo(w *engine.WindowResult) *control.WindowResultInfo {
	if w == nil {
		return nil
	}
	return &control.WindowResultInfo{At: w.At, Result: printable(w.Result), Reason: printable(w.Reason),
		Class: printable(w.Class), SkippedInRow: w.SkippedInRow}
}
