package service

import (
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stackcheck"
)

// windowSkips reads, by stack name, how many maintenance windows in a row skipped the stack and why the last
// one did. Without a readable state it finds none.
func (r *repoService) windowSkips() map[string]stackcheck.SkippedWindows {
	if r.snapshot == nil {
		return nil
	}
	snap, err := r.snapshot()
	if err != nil {
		return nil
	}
	out := map[string]stackcheck.SkippedWindows{}
	for name, st := range snap.State.Stacks {
		if w := st.Window; w != nil && w.SkippedInRow > 0 {
			out[name] = stackcheck.SkippedWindows{InRow: w.SkippedInRow, Reason: printable(w.Reason)}
		}
	}
	return out
}

// skippedInRow is the number of windows in a row that skipped the stack once the running window ends: the
// stored count moved on by the note this window holds for it. Without a readable state it is 0.
func (w *windowService) skippedInRow(name string) int {
	snap, err := w.upd.eng.Snapshot()
	if err != nil {
		return 0
	}
	var prev *engine.WindowResult
	if st, ok := snap.State.Stacks[name]; ok {
		prev = st.Window
	}
	note, ok := w.results[name]
	if !ok {
		note.Result = engine.WindowDeferred
	}
	return engine.SkippedInRowAfter(prev, note.Result)
}
