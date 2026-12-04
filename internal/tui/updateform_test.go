package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/approval"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The way to the update rules form of the first stack, and from there to the fields: mode, ceiling, major
// jump, observation, tag filters and changelog repositories.
var (
	toUpdateForm = keys("enter", "e")
	toObserve    = seq(toUpdateForm, keys("down", "down", "down"))
	toTags       = seq(toUpdateForm, keys("down", "down", "down", "down", "down", "down", "down"))
	toTrigger    = seq(toUpdateForm, keys("down", "down", "down", "down", "down"))
	toChangelog  = seq(toTags, keys("down"))
	toLine       = seq(toChangelog, keys("down"))
	toPromote    = seq(toLine, keys("down"))
)

func intp(n int) *int { return &n }

// updateBackend has a remote stack folder and stored settings for the first stack that hold more than the
// update rules.
func updateBackend() *fakeBackend {
	b := settingsBackend()
	b.status.Engine.Sources = []control.SourceStatus{{ID: "src1", Path: "/srv/stacks", Kind: control.SourceKindRemote, URL: "ssh://git@example.test/ops/stacks.git"}}
	for i := range b.stacks.Stacks {
		b.stacks.Stacks[i].Source = "src1"
		switch b.stacks.Stacks[i].Name {
		case "mail-relay":
			b.stacks.Stacks[i].Trigger = "webhook"
		case "web-shop":
			b.stacks.Stacks[i].Trigger, b.stacks.Stacks[i].Interval = "interval", 120
		}
	}
	b.stackSettings = map[string]control.StackSettings{"demo-stack": {
		Version: 1,
		Compose: &control.StackComposeSettings{Files: []string{"compose.yaml", "compose.prod.yaml"}},
		Update: &control.StackUpdateSettings{Mode: "automatic", Ceiling: "patch", Major: "direct", Observe: intp(15),
			Tags: map[string]string{"APP_VERSION": `^1\.[0-9.]+$`}, Changelog: map[string]string{"APP_VERSION": "example/app"}, Line: map[string]string{"APP_VERSION": "minor"}, PromoteSource: "mail-relay"},
		Backup: &control.StackBackupSettings{Paths: []string{"data/db"}, Retention: &control.StackRetentionSettings{Keep: 3}},
		Check:  &control.StackCheckSettings{HTTP: &control.StackHTTPSettings{URL: "http://localhost:8080/health"}},
	}}
	return b
}

func TestUpdateFormShowsTheStoredRules(t *testing.T) {
	m := newSettingsModel(t, updateBackend())
	send(m, toUpdateForm...)
	contains(t, m, "Update rules of a stack", "demo-stack", "automatic", "patch", "direct", "15", `APP_VERSION → ^1\.[0-9.]+$`, "APP_VERSION → example/app")
}

func TestUpdateFormOfAStackWithoutSettingsShowsTheDefaults(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toUpdateForm...)
	contains(t, m, "manual", "minor", "stepwise", "60", "none")
}

func TestUpdateRulesAreSavedAfterConfirmationAndKeepTheRest(t *testing.T) {
	b := updateBackend()
	m := newSettingsModel(t, b)
	send(m, toUpdateForm...)
	// Mode manual, ceiling major, major jump stepwise, observation off.
	send(m, "enter", "down", "enter", "down", "enter", "down", "down", "enter", "down", "enter", "up", "enter")
	send(m, "down", "backspace", "backspace", "0")
	send(m, "f2")
	contains(t, m, "Save the update rules of the stack demo-stack?", "pushed to its remote", `update.mode: "automatic" -> "manual"`,
		`update.ceiling: "patch" -> "major"`, `update.major: "direct" -> "stepwise"`, "update.observe: 15 -> 0")
	if screen := m.render(); strings.Contains(screen, "update.promote_source") {
		t.Fatalf("an unchanged field is listed:\n%s", screen)
	}
	if len(b.settingsSets) != 0 {
		t.Fatal("saved before the confirmation")
	}
	send(m, "y")
	if len(b.settingsSets) != 1 {
		t.Fatalf("sets %+v", b.settingsSets)
	}
	got := b.settingsSets[0]
	old := updateBackend().stackSettings["demo-stack"]
	want := old
	want.Update = &control.StackUpdateSettings{Mode: "manual", Ceiling: "major", Major: "stepwise", Observe: intp(0), RunLimit: "30m",
		Tags: old.Update.Tags, Changelog: old.Update.Changelog, Line: old.Update.Line, PromoteSource: "mail-relay"}
	if got.Stack != "demo-stack" || !reflect.DeepEqual(got.Settings, want) {
		t.Fatalf("set %+v\nwant %+v", got.Settings.Update, want.Update)
	}
	contains(t, m, "Update rules of the stack demo-stack saved")
	wantFormReadAgain(t, m, formUpdate)
}

func TestUpdateSavedWithoutChangeIsRefused(t *testing.T) {
	b := updateBackend()
	m := newSettingsModel(t, b)
	send(m, toUpdateForm...)
	send(m, "f2")
	contains(t, m, "Nothing differs from the saved settings")
	if m.modal != nil || m.set.form == nil || len(b.settingsSets) != 0 {
		t.Fatal("a save without a change reached the confirmation or the service")
	}
}

func TestUpdateSavedWithoutChangeOfAStackWithoutSettingsIsRefused(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toUpdateForm...)
	send(m, "f2")
	contains(t, m, "Nothing differs from the saved settings")
	if m.modal != nil {
		t.Fatal("a save without a change reached the confirmation")
	}
}

func TestUpdateConfirmationNamesTheKindOfTheStackFolder(t *testing.T) {
	b := updateBackend()
	b.status.Engine.Sources[0].Kind = control.SourceKindLocal
	m := newSettingsModel(t, b)
	send(m, toUpdateForm...)
	send(m, "right", "f2")
	contains(t, m, "in the local stack")
	if screen := m.render(); strings.Contains(screen, "pushed") {
		t.Fatalf("a local folder pushes nothing:\n%s", screen)
	}
}

func TestUpdateFormRefusesALocalMistakeAtTheField(t *testing.T) {
	b := updateBackend()
	m := newSettingsModel(t, b)
	send(m, toObserve...)
	send(m, "backspace", "backspace", "9", "9", "9", "9", "f2")
	contains(t, m, "whole number of minutes from 0 to 1440")
	if m.modal != nil || len(b.settingsSets) != 0 {
		t.Fatal("a refused form reached the confirmation or the service")
	}
}

func TestUpdateFormRefusesWhatTheServiceRefusesAtTheField(t *testing.T) {
	b := updateBackend()
	b.errs["settingsset:demo-stack"] = control.NewError(control.CodeInvalid, "stack settings: update.tags.APP_VERSION: not an image variable of the stack")
	m := newSettingsModel(t, b)
	send(m, toUpdateForm...)
	send(m, "right", "f2", "y")
	contains(t, m, "update.tags.APP_VERSION: not an image")
	if m.set.form == nil || m.set.form.form.Focused() != "tags" {
		t.Fatalf("the problem is not at the tag field: %+v", m.set.form)
	}
}

func TestUpdateFormShowsOtherServiceErrorsAtTheForm(t *testing.T) {
	b := updateBackend()
	b.errs["settingsset:demo-stack"] = control.NewError(control.CodeRemote, "push rejected")
	m := newSettingsModel(t, b)
	send(m, toUpdateForm...)
	send(m, "right", "f2", "y")
	contains(t, m, "push rejected", "Correct the form")
	if m.set.form == nil {
		t.Fatal("the form closed on a failure")
	}
}

func TestRunTimeLimitOutsideItsBoundsIsRefusedAtTheField(t *testing.T) {
	b := updateBackend()
	m := newSettingsModel(t, b)
	send(m, toUpdateForm...)
	send(m, "down", "down", "down", "down", "backspace", "backspace", "backspace", "1", "m", "f2")
	contains(t, m, "The run time limit is a duration such as 30m or 2h, from 5m to 6h.")
	if len(b.settingsSets) != 0 {
		t.Fatalf("sets %+v", b.settingsSets)
	}
}

func TestUpdateFormReadFailureIsShown(t *testing.T) {
	b := updateBackend()
	b.errs["settings:demo-stack"] = errServiceBusy()
	m := newSettingsModel(t, b)
	send(m, toUpdateForm...)
	contains(t, m, "the service is busy")
	if m.set.form != nil {
		t.Fatal("a form opened without the stored rules")
	}
}

func TestEditorShowsTheEntriesAndTheVariablesOfTheStack(t *testing.T) {
	m := newSettingsModel(t, updateBackend())
	send(m, toTags...)
	send(m, "enter")
	contains(t, m, "Tag filters", "VARIABLE", `APP_VERSION  ^1\.[0-9.]+$`, "n add", "e edit", "d remove")
	send(m, "e")
	contains(t, m, "APP_VERSION", `^1\.[0-9.]+$`)
}

func TestEditorAddsChangesAndRemovesPairs(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toTags...)
	send(m, "enter", "n", "down")
	send(m, typed("^2")...)
	send(m, "f2")
	contains(t, m, "APP_VERSION  ^2")
	// Change the pattern of the entry.
	send(m, "e", "down", "backspace", "3")
	send(m, "f2")
	contains(t, m, "APP_VERSION  ^3")
	// Leaving the editor gives the summary to the field of the form.
	send(m, "esc")
	contains(t, m, "APP_VERSION → ^3")
	send(m, "enter", "d")
	contains(t, m, "No tag filters")
	send(m, "esc")
	contains(t, m, "none")
}

func TestEditorRefusesWhatTheRulesRefuse(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toTags...)
	send(m, "enter", "n", "down")
	send(m, "(")
	send(m, "f2")
	contains(t, m, "Not a valid regular expression")
	send(m, "esc", "esc", "down")
	send(m, "enter", "n", "down")
	send(m, typed("nowhere")...)
	send(m, "f2")
	contains(t, m, "Use a GitHub repository as owner/name.")
	send(m, "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	send(m, typed("example/app")...)
	send(m, "f2")
	contains(t, m, "APP_VERSION  example/app")
}

func TestEditorRefusesAKeyTwice(t *testing.T) {
	m := newSettingsModel(t, updateBackend())
	send(m, toTags...)
	send(m, "enter", "n", "down")
	send(m, typed("^1")...)
	send(m, "f2")
	contains(t, m, "APP_VERSION is already in the list.")
}

// A plain list of values, as the backup form will use it.
func TestEditorKeepsAPlainList(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	e := m.newListEditor(listEditorSpec{field: "paths", title: textTitleTags, valueLabel: textColPattern, valueHint: textHintPattern,
		intro: textTagsIntro, empty: textTagsEmpty}, []listEntry{{key: "data/db"}})
	if e.summary() != "data/db" {
		t.Fatalf("summary %q", e.summary())
	}
	m.openEntry(e, -1)
	e.entry.SetProblems(nil)
	if err := e.entry.SetValue("key", formText("data/files")); err != nil {
		t.Fatal(err)
	}
	m.submitEntry(e)
	if e.entry != nil || e.summary() != "data/db, data/files" {
		t.Fatalf("summary %q", e.summary())
	}
	m.openEntry(e, 0)
	_ = e.entry.SetValue("key", formText("data/db2"))
	m.submitEntry(e)
	if e.summary() != "data/db2, data/files" {
		t.Fatalf("summary %q", e.summary())
	}
	m.openEntry(e, -1)
	_ = e.entry.SetValue("key", formText("data/files"))
	m.submitEntry(e)
	if e.entry == nil {
		t.Fatal("a value twice was taken")
	}
}

func formText(s string) kittui.FormValue { return kittui.FormValue{Text: s} }

// toInterval chooses the trigger Polling and moves to the interval field.
var toInterval = seq(toTrigger, keys("enter", "down", "enter", "down"))

func TestUpdateFormShowsTheStoredTrigger(t *testing.T) {
	b := updateBackend()
	b.stackSettings["demo-stack"].Update.Trigger = "interval"
	b.stackSettings["demo-stack"].Update.Interval = intp(45)
	m := newSettingsModel(t, b)
	send(m, toUpdateForm...)
	contains(t, m, "Trigger", "Polling", "Interval (seconds)", "45")
}

func TestUpdateFormPollingIsSavedWithTheMinimumInterval(t *testing.T) {
	b := updateBackend()
	m := newSettingsModel(t, b)
	send(m, toInterval...)
	send(m, "backspace", "backspace", "3", "0", "f2")
	contains(t, m, `update.trigger: "window" -> "interval"`, "update.interval: none -> 30")
	send(m, "y")
	if len(b.settingsSets) != 1 {
		t.Fatalf("sets %+v", b.settingsSets)
	}
	u := b.settingsSets[0].Settings.Update
	if u.Trigger != "interval" || u.Interval == nil || *u.Interval != 30 {
		t.Fatalf("saved %+v", u)
	}
}

func TestUpdateFormRefusesAnIntervalBelowTheMinimumAtTheField(t *testing.T) {
	b := updateBackend()
	m := newSettingsModel(t, b)
	send(m, toInterval...)
	send(m, "backspace", "backspace", "2", "9", "f2")
	contains(t, m, "whole number of seconds from 30 to 86400")
	if m.modal != nil || len(b.settingsSets) != 0 || m.set.form.form.Focused() != "interval" {
		t.Fatal("a refused interval reached the confirmation or the service")
	}
}

func TestUpdateFormWritesNoIntervalForOtherTriggers(t *testing.T) {
	for _, tc := range []struct{ name, trigger string }{{"window", ""}, {"webhook", "webhook"}} {
		t.Run(tc.name, func(t *testing.T) {
			b := updateBackend()
			m := newSettingsModel(t, b)
			// The mode changes so that the save has a change; the interval typed below does not count.
			send(m, toUpdateForm...)
			send(m, "right", "down", "down", "down", "down", "down")
			if tc.trigger != "" {
				send(m, "enter", "down", "down", "enter")
			}
			// An invalid interval is ignored while the trigger is not Polling.
			send(m, "down", "backspace", "backspace", "1", "f2", "y")
			if len(b.settingsSets) != 1 {
				t.Fatalf("sets %+v", b.settingsSets)
			}
			u := b.settingsSets[0].Settings.Update
			if u.Trigger != tc.trigger || u.Interval != nil {
				t.Fatalf("saved %+v", u)
			}
		})
	}
}

func TestStackOverviewShowsTheTrigger(t *testing.T) {
	m := newTestModel(t, goldenLangs["en"], updateBackend(), 120, 40)
	contains(t, m, "automatic, polling 120s", "man · major, webhook")
}

func TestUpdateFormSetsAndClearsThePromoteSource(t *testing.T) {
	b := updateBackend()
	m := newSettingsModel(t, b)
	send(m, toPromote...)
	send(m, "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	send(m, typed("wiki")...)
	send(m, "f2")
	contains(t, m, `update.promote_source: "mail-relay" -> "wiki"`)
	send(m, "y")
	if len(b.settingsSets) != 1 || b.settingsSets[0].Settings.Update.PromoteSource != "wiki" {
		t.Fatalf("sets %+v", b.settingsSets)
	}

	b = updateBackend()
	m = newSettingsModel(t, b)
	send(m, toPromote...)
	send(m, "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	send(m, "f2", "y")
	if len(b.settingsSets) != 1 || b.settingsSets[0].Settings.Update.PromoteSource != "" {
		t.Fatalf("sets %+v", b.settingsSets)
	}
}

func TestUpdateFormRefusesTheStackAsItsOwnPromoteSource(t *testing.T) {
	b := updateBackend()
	m := newSettingsModel(t, b)
	send(m, toPromote...)
	send(m, "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	send(m, typed("demo-stack")...)
	send(m, "f2")
	contains(t, m, "name of another stack, not this one")
	if m.modal != nil || len(b.settingsSets) != 0 {
		t.Fatal("a refused form reached the confirmation or the service")
	}
}

// manualBackend holds update rules with the mode manual, the state in which the mode must not change unnoticed.
func manualBackend() *fakeBackend {
	b := updateBackend()
	b.stackSettings["demo-stack"].Update.Mode = "manual"
	return b
}

// wantRiskyModeChange checks that the confirmation lists the change of the mode to automatic, marked as risky,
// and that the ceiling the person meant to change is not part of it.
func wantRiskyModeChange(t *testing.T, m *Model) {
	t.Helper()
	if m.modal == nil {
		t.Fatal("no confirmation")
	}
	contains(t, m, `! update.mode: "manual" -> "automatic"`)
	if strings.Contains(m.render(), "update.ceiling") {
		t.Fatal("an unchanged field is listed")
	}
}

func TestAnArrowKeyOnTheFocusedModeShowsInTheConfirmation(t *testing.T) {
	m := newSettingsModel(t, manualBackend())
	send(m, toUpdateForm...)
	send(m, "right", "f2")
	wantRiskyModeChange(t, m)
}

func TestEnterWithASelectionInTheValueListShowsInTheConfirmation(t *testing.T) {
	m := newSettingsModel(t, manualBackend())
	send(m, toUpdateForm...)
	// Enter opens the list, up moves to the first value, enter takes it.
	send(m, "enter", "up", "enter", "f2")
	wantRiskyModeChange(t, m)
}

func TestARiskyChangeIsMarkedAndAnyOtherIsNot(t *testing.T) {
	m := newSettingsModel(t, updateBackend())
	send(m, toUpdateForm...)
	send(m, "right", "f2") // mode automatic -> manual
	contains(t, m, `update.mode: "automatic" -> "manual"`)
	if strings.Contains(m.render(), "! update.mode") {
		t.Fatal("a change to manual updates is marked")
	}
}

func TestOnlyTheFourRiskyChangesAreMarked(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	for change, risky := range map[approval.Change]bool{
		{Path: "update.mode", Before: `"manual"`, After: `"automatic"`}:  true,
		{Path: "update.ceiling", Before: `"minor"`, After: `"major"`}:    true,
		{Path: "update.major", Before: `"stepwise"`, After: `"direct"`}:  true,
		{Path: "update.observe", Before: `60`, After: `0`}:               true,
		{Path: "update.mode", Before: `"automatic"`, After: `"manual"`}:  false,
		{Path: "update.ceiling", Before: `"major"`, After: `"minor"`}:    false,
		{Path: "update.observe", Before: `0`, After: `60`}:               false,
		{Path: "update.trigger", Before: `"window"`, After: `"webhook"`}: false,
	} {
		if _, got := m.settingsChangeLines([]approval.Change{change}); got != risky {
			t.Errorf("%+v: risky = %v", change, got)
		}
	}
}

// savedLine saves the open form and returns the line setting of the one set the backend received.
func savedLine(t *testing.T, m *Model, b *fakeBackend) map[string]string {
	t.Helper()
	send(m, "f2", "y")
	if len(b.settingsSets) != 1 || b.settingsSets[0].Settings.Update == nil {
		t.Fatalf("sets %+v", b.settingsSets)
	}
	return b.settingsSets[0].Settings.Update.Line
}

func TestUpdateFormShowsTheStoredLine(t *testing.T) {
	m := newSettingsModel(t, updateBackend())
	send(m, toLine...) // the field is below the first screen; focusing it scrolls it into view
	contains(t, m, "Release lines", "APP_VERSION → minor")
}

func TestLineEditorSetsAVariableAndTheFormSavesIt(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, toLine...)
	send(m, "enter", "n", "down")
	send(m, typed("minor")...)
	send(m, "f2")
	send(m, "esc")
	contains(t, m, "APP_VERSION → minor")
	if got := savedLine(t, m, b); !reflect.DeepEqual(got, map[string]string{"APP_VERSION": "minor"}) {
		t.Fatalf("line %v", got)
	}
}

func TestLineEditorChangesAndRemovesAVariable(t *testing.T) {
	b := updateBackend()
	m := newSettingsModel(t, b)
	send(m, toLine...)
	send(m, "enter", "e", "down", "backspace", "backspace", "backspace", "backspace", "backspace")
	send(m, typed("major")...)
	send(m, "f2", "esc")
	contains(t, m, "APP_VERSION → major")
	if got := savedLine(t, m, b); !reflect.DeepEqual(got, map[string]string{"APP_VERSION": "major"}) {
		t.Fatalf("line %v", got)
	}

	b = updateBackend()
	m = newSettingsModel(t, b)
	send(m, toLine...)
	send(m, "enter", "d", "esc")
	if got := savedLine(t, m, b); got != nil {
		t.Fatalf("line %v", got)
	}
}

func TestLineEditorRefusesAValueOtherThanMajorOrMinor(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toLine...)
	send(m, "enter", "n", "down")
	send(m, typed("later")...)
	send(m, "f2")
	contains(t, m, "The release line is major or minor.")
}

func TestUpdateFormWithoutALineWritesNoLine(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, toUpdateForm...)
	send(m, "enter", "up", "enter")
	if got := savedLine(t, m, b); got != nil {
		t.Fatalf("line %v", got)
	}
}

func TestUpdateFormKeepsTheGroupsItDoesNotShow(t *testing.T) {
	s := control.StackSettings{Version: 2, Update: &control.StackUpdateSettings{Mode: "manual",
		Groups: map[string][]string{"acme": {"SCHED_VERSION", "RUNNER_VERSION"}}}}
	updateEdit(updateRules{mode: "automatic", ceiling: "minor", major: "stepwise"})(&s)
	if s.Update.Mode != "automatic" || len(s.Update.Groups["acme"]) != 2 {
		t.Errorf("update = %+v", s.Update)
	}
}
