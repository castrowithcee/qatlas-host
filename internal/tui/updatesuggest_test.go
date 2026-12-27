package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestTagEditorShowsTheProposalMarked(t *testing.T) {
	m := newSettingsModel(t, suggestedBackend())
	send(m, seq(toTags, keys("enter"))...)
	contains(t, m, `APP_VERSION`, `^[0-9]+\.[0-9]+\.[0-9]+$`, "(suggestion)", "Allows tags like 1.4.2", "counts only once the form is")
}

func TestChangelogEditorProposesTheLabelRepository(t *testing.T) {
	m := newSettingsModel(t, suggestedBackend())
	send(m, seq(toChangelog, keys("enter"))...)
	contains(t, m, "APP_VERSION", "example/app", "(suggestion)", "image label")
}

func TestUnsavedProposalIsNeverStored(t *testing.T) {
	b := suggestedBackend()
	m := newSettingsModel(t, b)
	send(m, seq(toTags, keys("enter"))...)
	contains(t, m, "(suggestion)")
	send(m, "esc") // leave the editor without taking the proposal over
	send(m, "ctrl+s")
	// The proposal changed nothing, so the form has nothing to save.
	contains(t, m, "Nothing differs from the saved settings")
	if m.modal != nil || len(b.settingsSets) != 0 {
		t.Fatalf("an untaken proposal reached the confirmation or the service: %+v", b.settingsSets)
	}
}

func TestProposalCountsAfterTakingItOverAndSaving(t *testing.T) {
	b := suggestedBackend()
	m := newSettingsModel(t, b)
	send(m, seq(toTags, keys("enter", "e"))...)
	contains(t, m, `^[0-9]+\.[0-9]+\.[0-9]+$`)
	send(m, "ctrl+s", "esc", "ctrl+s", "y")
	if len(b.settingsSets) != 1 || b.settingsSets[0].Settings.Update.Tags["APP_VERSION"] != `^[0-9]+\.[0-9]+\.[0-9]+$` {
		t.Fatalf("taken-over proposal not saved: %+v", b.settingsSets)
	}
}

func TestNoProposalForAVariableWithAFilter(t *testing.T) {
	b := suggestedBackend()
	b.stackSettings = map[string]control.StackSettings{"demo-stack": {Version: 1, Update: &control.StackUpdateSettings{Mode: "manual",
		Tags: map[string]string{"APP_VERSION": `^1\.`}}}}
	m := newSettingsModel(t, b)
	send(m, seq(toTags, keys("enter"))...)
	if screenHas(m, "(suggestion)") {
		t.Fatal("a variable with a filter is proposed another one")
	}
}

func TestFormStaysUsableWithoutService(t *testing.T) {
	b := suggestedBackend()
	b.errs["suggest:demo-stack"] = control.NewError(control.CodeBusy, "the registry query did not finish in time")
	m := newSettingsModel(t, b)
	send(m, seq(toTags, keys("enter"))...)
	contains(t, m, "No suggestions", "did not finish in time")
	send(m, "n")
	contains(t, m, "Tag filters")
}

func TestPreviewWaitsForThePause(t *testing.T) {
	b := suggestedBackend()
	m := newSettingsModel(t, b)
	send(m, seq(toTags, keys("enter", "n", "down"))...)
	before := b.called("suggest")
	send(m, typed("^1")...)
	if b.called("suggest") != before {
		t.Fatal("the registry was asked per key")
	}
	contains(t, m, "Looking up the tags")
	tm := timersOf[m]
	// Every key set a timer; only the last one asks, the earlier ones are stale.
	for len(tm.fns) > 1 {
		tm.fire(t, m)
	}
	if b.called("suggest") != before {
		t.Fatal("a stale pause asked the registry")
	}
	tm.fire(t, m)
	if b.called("suggest") != before+1 {
		t.Fatalf("the pause did not ask once: %d calls", b.called("suggest")-before)
	}
	last := b.suggests[len(b.suggests)-1]
	if last.Variable != "APP_VERSION" || last.Filter != "^1" || last.Stack != "demo-stack" {
		t.Fatalf("asked %+v", last)
	}
	contains(t, m, "Matching tags, newest first: 1.5.0, 1.4.3, 1.4.2, and 7 more", "Qatlas Host would choose: 1.5.0")
}

func TestPreviewOfAClosedEntryIsDropped(t *testing.T) {
	b := suggestedBackend()
	m := newSettingsModel(t, b)
	send(m, seq(toTags, keys("enter", "n", "down"))...)
	send(m, typed("^1")...)
	send(m, "esc")
	before := b.called("suggest")
	timersOf[m].fire(t, m)
	if b.called("suggest") != before {
		t.Fatal("a closed entry asked the registry")
	}
}

func TestPreviewShowsTheFailureAsText(t *testing.T) {
	b := suggestedBackend()
	b.suggestOne["APP_VERSION"] = control.VariableSuggestion{Variable: "APP_VERSION", Error: "the registry did not answer"}
	m := newSettingsModel(t, b)
	send(m, seq(toTags, keys("enter", "n", "down"))...)
	send(m, typed("^1")...)
	for len(timersOf[m].fns) > 0 {
		timersOf[m].fire(t, m)
	}
	contains(t, m, "No preview: the registry did not answer")
}

func TestPreviewEscapesForeignTags(t *testing.T) {
	b := suggestedBackend()
	b.suggestOne["APP_VERSION"] = control.VariableSuggestion{Variable: "APP_VERSION", Tags: []string{"1.0\x1b[31m"}, Selected: "1.0"}
	m := newSettingsModel(t, b)
	send(m, seq(toTags, keys("enter", "n", "down"))...)
	send(m, typed("^1")...)
	for len(timersOf[m].fns) > 0 {
		timersOf[m].fire(t, m)
	}
	if screenHas(m, "\x1b[31m") {
		t.Fatal("a control character of a tag reached the screen")
	}
}

func TestInvalidFilterAsksNothing(t *testing.T) {
	b := suggestedBackend()
	m := newSettingsModel(t, b)
	send(m, seq(toTags, keys("enter", "n", "down"))...)
	before := b.called("suggest")
	send(m, typed("(")...)
	contains(t, m, "not a valid regular expression")
	if len(timersOf[m].fns) != 0 || b.called("suggest") != before {
		t.Fatal("an invalid filter started a query")
	}
}

func TestTemplateFillsThePattern(t *testing.T) {
	m := newSettingsModel(t, suggestedBackend())
	send(m, seq(toTags, keys("enter", "n", "down", "down", "enter", "down", "enter"))...)
	contains(t, m, `^[0-9]+\.[0-9]+\.[0-9]+$`, "choose to fill the pattern")
}

func screenHas(m *Model, want string) bool { return containsText(m.render(), want) }
