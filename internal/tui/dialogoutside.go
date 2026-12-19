package tui

import (
	"slices"
	"time"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// newDialog is kittui.NewDialog on the keys of the page with the answer of a click outside the frame set to the one
// Esc gives: no, or back where the dialog has no no. The kit ignores it for a dialog with a danger answer. A dialog
// that comes after the key of yes takes that key only after a pause, so a double tap answers no question unread.
func (m *Model) newDialog(spec kittui.DialogSpec) (*kittui.Dialog, error) {
	has := func(id kittui.ActionID) bool {
		return slices.ContainsFunc(spec.Answers, func(a kittui.Answer) bool { return a.Action == id })
	}
	switch {
	case has(actNo):
		spec.CloseOutside = actNo
	case has(actBack):
		spec.CloseOutside = actBack
	}
	if m.yesPressed {
		spec.OpenedBy, spec.Now = actYes, func() time.Time { return m.now() }
	}
	return kittui.NewDialog(spec, m.pageKeys(), m.text)
}
