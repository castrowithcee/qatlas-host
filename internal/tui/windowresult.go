package tui

import (
	"time"

	"charm.land/lipgloss/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// skippedMark is the number of windows skipped in a row from which the Stacks list marks a stack.
const skippedMark = 2

const (
	textDetailWindow    kittui.TextID = "detail.window"
	textWindowLine      kittui.TextID = "window.line"
	textWindowReason    kittui.TextID = "window.reason"
	textWindowRowOne    kittui.TextID = "window.rowone"
	textWindowRowMany   kittui.TextID = "window.rowmany"
	textWindowUpdated   kittui.TextID = "window.updated"
	textWindowNothing   kittui.TextID = "window.nothing"
	textWindowSkipped   kittui.TextID = "window.skipped"
	textWindowDeferred  kittui.TextID = "window.deferred"
	textFindingsSkipped kittui.TextID = "findings.windowskipped"
)

var windowResultTexts = map[string]kittui.TextID{
	"updated": textWindowUpdated, "nothing-to-do": textWindowNothing,
	"skipped": textWindowSkipped, "deferred": textWindowDeferred,
}

func windowEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDetailWindow:    "Last window",
		textWindowLine:      "%s %s",
		textWindowReason:    "%s: %s",
		textWindowRowOne:    "%s, %d window in a row",
		textWindowRowMany:   "%s, %d windows in a row",
		textWindowUpdated:   "updated",
		textWindowNothing:   "nothing to do",
		textWindowSkipped:   "skipped",
		textWindowDeferred:  "deferred",
		textFindingsSkipped: "%d windows skipped in a row",
	}
}

func windowGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDetailWindow:    "Letztes Fenster",
		textWindowLine:      "%s %s",
		textWindowReason:    "%s: %s",
		textWindowRowOne:    "%s, %d Fenster in Folge",
		textWindowRowMany:   "%s, %d Fenster in Folge",
		textWindowUpdated:   "aktualisiert",
		textWindowNothing:   "nichts zu tun",
		textWindowSkipped:   "übersprungen",
		textWindowDeferred:  "verschoben",
		textFindingsSkipped: "%d Fenster in Folge übersprungen",
	}
}

// windowLine is the result of the last maintenance window as the detail shows it: the result with its time, then
// the reason, which the service words in English, and the windows skipped in a row.
func windowLine(t kittui.Translator, loc *time.Location, w *control.WindowResultInfo) string {
	result := w.Result
	if id, ok := windowResultTexts[result]; ok {
		result = t.Lookup(id)
	}
	if !w.At.IsZero() {
		result = t.Lookup(textWindowLine, result, w.At.In(loc).Format(lastRunLayout))
	}
	if w.Reason != "" {
		result = t.Lookup(textWindowReason, result, w.Reason)
	}
	if w.SkippedInRow > 0 {
		result = plural2(t, w.SkippedInRow, textWindowRowOne, textWindowRowMany, result)
	}
	return result
}

// plural2 is plural for texts that take a leading string before the count.
func plural2(t kittui.Translator, n int, one, many kittui.TextID, lead string) string {
	if n == 1 {
		return t.Lookup(one, lead, n)
	}
	return t.Lookup(many, lead, n)
}

// windowStyle tones a skipped or deferred window as a warning.
func windowStyle(w *control.WindowResultInfo) kittui.TextStyle {
	if w.Result == "skipped" || w.Result == "deferred" {
		return kittui.StyleWarn
	}
	return kittui.StyleText
}

// windowLabel is the label of the last-window row; it widens the label column when the stack has a result.
func (m *Model) windowLabel(r stackRow, width *int) string {
	label := kittui.Escape(m.text.Lookup(textDetailWindow))
	if r.window != nil {
		*width = max(*width, lipgloss.Width(label))
	}
	return label
}
