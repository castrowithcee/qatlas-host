package tui

import (
	"slices"
	"strings"
	"testing"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// subtabRow is the screen row of the sub-tab line: below the header and the tab line.
const subtabRow = 2

// clickSubtab clicks the sub-tab title on the sub-tab line.
func clickSubtab(t *testing.T, m *Model, title string) {
	t.Helper()
	line := strings.Split(m.render(), "\n")[subtabRow]
	i := strings.Index(line, title)
	if i < 0 {
		t.Fatalf("%q is not on the sub-tab line %q", title, line)
	}
	clickAt(m, len([]rune(line[:i])), subtabRow)
}

// wantPage checks the page shown, the kind of its form and whether the form has the focus.
func wantPage(t *testing.T, m *Model, tab detailTab, kind formKind, focused bool) {
	t.Helper()
	if m.detailTab() != tab {
		t.Fatalf("page %q, want %q", m.detailTab(), tab)
	}
	if f := m.set.form; f == nil || f.kind != kind {
		t.Fatalf("page %q shows no form of kind %d: %+v", tab, kind, f)
	}
	if m.formFocused() != focused {
		t.Fatalf("page %q: form focused %v, want %v (zone %s)", tab, m.formFocused(), focused, m.focus())
	}
}

// wantFormReadAgain checks that a saved form page keeps its form behind the result and reads it anew once the
// result is closed.
func wantFormReadAgain(t *testing.T, m *Model, kind formKind) {
	t.Helper()
	old := m.set.form
	if old == nil || m.detail.read {
		t.Fatal("the saved page lost its form or does not read it again")
	}
	send(m, "enter")
	if f := m.set.form; f == nil || f == old || f.kind != kind || f.form.Changed() {
		t.Fatalf("the page does not show its form read anew: %+v", f)
	}
}

func TestDetailPagesStandOnTheSectionLineAndStepWithTheArrows(t *testing.T) {
	m := newSettingsModel(t, updateBackend())
	send(m, "enter")
	line := strings.Split(m.render(), "\n")[sectionRow]
	for _, title := range []string{"Overview", "Update rules", "Backup", "Compose", "Check"} {
		if !strings.Contains(line, title) {
			t.Fatalf("the section line lacks %q: %q", title, line)
		}
	}
	if m.focus() != kittui.ZoneDetail {
		t.Fatalf("the detail opens with the focus %s", m.focus())
	}
	// Up at the top of the overview leads to the section line, the arrows step the pages there.
	send(m, "up")
	if m.focus() != kittui.ZoneSections {
		t.Fatalf("up at the top leads to %s", m.focus())
	}
	send(m, "right")
	wantPage(t, m, tabRules, formUpdate, false)
	contains(t, m, "Update rules of a stack", "automatic", "patch")
	send(m, "right")
	wantPage(t, m, tabBackup, formBackup, false)
	send(m, "right")
	wantPage(t, m, tabCompose, formCompose, false)
	send(m, "right")
	wantPage(t, m, tabCheck, formCheck, false)
	send(m, "right")
	if m.detailTab() != tabOverview || m.set.form != nil {
		t.Fatalf("right on the last page does not wrap to the overview: %q", m.detailTab())
	}
	send(m, "left")
	wantPage(t, m, tabCheck, formCheck, false)
}

func TestDetailPageTakesKeysOnlyAfterDown(t *testing.T) {
	m := newSettingsModel(t, updateBackend())
	send(m, "enter", "up", "right")
	wantPage(t, m, tabRules, formUpdate, false)
	// Outside the form a letter is a key of the screen, not text, and save does nothing.
	send(m, "ctrl+s")
	if m.modal != nil || m.set.form.form.Changed() {
		t.Fatal("the form took a key before the focus was in it")
	}
	send(m, "down")
	wantPage(t, m, tabRules, formUpdate, true)
	// Up above the first field leaves the form for the section line again.
	send(m, "up")
	wantPage(t, m, tabRules, formUpdate, false)
	if m.focus() != kittui.ZoneSections {
		t.Fatalf("up from the first field leads to %s", m.focus())
	}
}

func TestDetailPageKeysJumpIntoTheirForm(t *testing.T) {
	for _, c := range []struct {
		key  string
		tab  detailTab
		kind formKind
	}{{"e", tabRules, formUpdate}, {"b", tabBackup, formBackup}, {"p", tabCompose, formCompose}, {"H", tabCheck, formCheck}} {
		m := newSettingsModel(t, updateBackend())
		send(m, "enter", c.key)
		wantPage(t, m, c.tab, c.kind, true)
		// From another page outside its form the key jumps as well.
		send(m, "esc", "right", c.key)
		wantPage(t, m, c.tab, c.kind, true)
	}
}

func TestDetailPageClickOnASectionAndIntoTheForm(t *testing.T) {
	m := newSettingsModel(t, updateBackend())
	m.mouseOn = true
	send(m, "enter")
	clickSection(t, m, "Compose")
	wantPage(t, m, tabCompose, formCompose, false)
	clickSection(t, m, "Backup")
	wantPage(t, m, tabBackup, formBackup, false)
	clickOn(t, m, "Backups for this stack")
	wantPage(t, m, tabBackup, formBackup, true)
	clickSection(t, m, "Overview") // the list of values the click opened closes first
	clickSection(t, m, "Overview")
	if m.detailTab() != tabOverview || m.set.form != nil {
		t.Fatalf("a click on Overview shows %q", m.detailTab())
	}
	contains(t, m, "Image versions")
}

func TestDetailPageAsksBeforeLeavingUnsavedChanges(t *testing.T) {
	m := newSettingsModel(t, updateBackend())
	m.mouseOn = true
	send(m, "enter", "e", "pick:next")
	form := m.set.form
	if !form.form.Changed() {
		t.Fatal("right did not change the mode")
	}
	// Esc asks; the default answer keeps the form with its change and the focus in it.
	send(m, "esc")
	if m.modal == nil {
		t.Fatal("esc on a changed page did not ask")
	}
	send(m, "n")
	if m.set.form != form || !m.formFocused() {
		t.Fatal("cancel lost the form or its focus")
	}
	// A click on another page asks too, and yes shows that page with a fresh form.
	clickSection(t, m, "Check")
	if m.modal == nil || m.detailTab() != tabRules {
		t.Fatal("a click on another page left the changes without a question")
	}
	send(m, "y")
	wantPage(t, m, tabCheck, formCheck, false)
	// Back on the page, its form is read anew without the change.
	clickSection(t, m, "Update rules")
	wantPage(t, m, tabRules, formUpdate, false)
	if m.set.form == form || m.set.form.form.Changed() {
		t.Fatal("the page kept the discarded change")
	}
	// The key of another page asks as well; esc on an unchanged form only leaves it.
	send(m, "down", "pick:next", "esc")
	if m.modal == nil {
		t.Fatal("esc after a change did not ask")
	}
	send(m, "y")
	if m.modal != nil || m.focus() != kittui.ZoneSections {
		t.Fatalf("discarding leads to %s", m.focus())
	}
	send(m, "b")
	wantPage(t, m, tabBackup, formBackup, true)
}

func TestDetailPageSaveAsksWithOldAndNewAndRefusesWithoutAChange(t *testing.T) {
	m := newSettingsModel(t, updateBackend())
	send(m, "enter", "e", "ctrl+s")
	if m.modal != nil {
		t.Fatal("a save without a change asked")
	}
	contains(t, m, "Nothing differs from the saved settings.")
	send(m, "pick:next", "ctrl+s")
	if m.modal == nil {
		t.Fatal("a save with a change did not ask")
	}
	contains(t, m, "update.mode", `"automatic" -> "manual"`)
	send(m, "y")
	// The page stays and reads its form anew from what was saved.
	wantFormReadAgain(t, m, formUpdate)
	wantPage(t, m, tabRules, formUpdate, true)
}

func TestDetailKeepsTheMainActionsAndLeavesThePagesOut(t *testing.T) {
	m := newSettingsModel(t, dataDirBackend())
	send(m, "enter")
	got := buttonIDs(m)
	for _, want := range []kittui.ActionID{actDataDirs, actRemoveSettings} {
		if !slices.Contains(got, want) {
			t.Fatalf("the footer lacks %s: %v", want, got)
		}
	}
	for _, page := range []kittui.ActionID{actEdit, actBackup, actCompose, actCheckForm} {
		if slices.Contains(got, page) {
			t.Fatalf("the footer holds the page key %s: %v", page, got)
		}
	}
	send(m, "e")
	if got := buttonIDs(m); len(got) != 0 {
		t.Fatalf("a form page has a bar: %v", got)
	}
	// On a form page the actions of the overview do nothing.
	send(m, "esc", "D")
	if m.set.form == nil || m.set.form.kind != formUpdate {
		t.Fatal("a key of the overview acted on a form page")
	}
}
