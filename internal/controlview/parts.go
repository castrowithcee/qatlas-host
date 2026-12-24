package controlview

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The parts both interfaces share, under the names the view uses.
const (
	actBack         = kittui.ActionBack
	actRename       = kittui.ActionRename
	actUp           = tuiparts.ActUp
	actUpdate       = tuiparts.ActStackUpdate
	actDeploy       = tuiparts.ActDeploy
	actStackRestart = tuiparts.ActStackRestart

	actEnter      = tuiparts.ActEnter
	detailMargin  = tuiparts.Margin
	detailIndent  = tuiparts.Indent
	minListRows   = tuiparts.MinListRows
	lastRunLayout = tuiparts.ShortTime

	textNoValue    = tuiparts.TextNoValue
	textYes        = tuiparts.TextYes
	textNo         = tuiparts.TextNo
	textActionBusy = tuiparts.TextActionBusy

	textStateRunning     = tuiparts.TextStateRunning
	textStatePending     = tuiparts.TextStatePending
	textStateStopped     = tuiparts.TextStateStopped
	textStatePaused      = tuiparts.TextStatePaused
	textStateRemoved     = tuiparts.TextStateRemoved
	textStateNotDeployed = tuiparts.TextStateNotDeployed
	textLogNotRunning    = tuiparts.TextServiceDown
	textLogNoAccess      = tuiparts.TextServiceNoAccess
)

func act(id kittui.ActionID, level kittui.KeyLevel, help kittui.TextID, keys ...string) kittui.Action {
	return tuiparts.Act(id, level, help, keys...)
}

func choice(id string, label kittui.TextID) kittui.Choice { return tuiparts.Choice(id, label) }

func choiceField(id string, label, hint kittui.TextID, choices []kittui.Choice, value string) kittui.FormField {
	return tuiparts.ChoiceField(id, label, hint, choices, value)
}

func textField(id string, label, hint kittui.TextID, value string) kittui.FormField {
	return tuiparts.TextField(id, label, hint, value)
}

func dataLabel(s string) kittui.TextID { return tuiparts.DataLabel(s) }

func dialogLines(texts []string) []kittui.DialogLine { return tuiparts.DialogLines(texts) }

func humanSize(n int64) string { return tuiparts.HumanSize(n) }
