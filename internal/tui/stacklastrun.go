package tui

import (
	"time"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// lastRunCell is the last-run cell of a stack row: the result word with its time, toned unless it succeeded.
func lastRunCell(r stackRow, t kittui.Translator, loc *time.Location, tones map[string]kittui.TextStyle, none string) string {
	if r.lastResult == "" {
		return none
	}
	last := r.lastResult
	if id, ok := resultTexts[last]; ok {
		last = t.Lookup(id)
	}
	if !r.lastAt.IsZero() {
		last += " " + r.lastAt.In(loc).Format(lastRunLayout)
	}
	if tone, ok := resultTones[r.lastResult]; ok && tone != kittui.StyleOK {
		tones[last] = tone
	}
	return last
}
