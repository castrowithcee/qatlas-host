package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

const (
	saveButton    = "[ F2 save ]"
	discardButton = "[ esc discard ]"
)

func newFormMouseModel(t *testing.T, to ...string) *Model {
	t.Helper()
	m := newSettingsModel(t, settingsBackend())
	m.mouseOn = true
	send(m, to...)
	m.render()
	return m
}

func clickOn(t *testing.T, m *Model, needle string) {
	t.Helper()
	x, y := cellOf(t, m, needle)
	clickAt(m, x, y)
}

func TestAClickOnSaveActsLikeEnterOnSave(t *testing.T) {
	m := newFormMouseModel(t, toFolders...)
	send(m, "n")
	clickOn(t, m, saveButton)
	if !formOpen(m) || m.modal != nil {
		t.Fatal("save of an empty form")
	}
	contains(t, m, "folder is required")

	m = newFormMouseModel(t, secretFormKeysFromStart()...)
	clickOn(t, m, saveButton)
	if m.modal == nil {
		t.Fatal("a click on save did not ask for the confirmation F2 asks for")
	}
}

func TestAClickOnDiscardActsLikeEscape(t *testing.T) {
	m := newFormMouseModel(t, toFolders...)
	send(m, "n")
	clickOn(t, m, discardButton)
	if formOpen(m) || m.modal != nil {
		t.Fatal("an unchanged form stays or asks")
	}

	m = newFormMouseModel(t, secretFormKeysFromStart()...)
	form := m.set.form
	clickOn(t, m, discardButton)
	if m.modal == nil || m.set.form != form {
		t.Fatal("a changed form was not asked about")
	}
	values := form.form.Values()
	clickOn(t, m, saveButton) // the question is open: nothing reaches the form
	if m.set.form != form || !equalValues(values, form.form.Values()) {
		t.Fatal("a click reached the form under the question")
	}
	send(m, "enter") // cancel
	if m.modal != nil || m.set.form != form {
		t.Fatal("cancel did not keep the form")
	}
	clickOn(t, m, discardButton)
	send(m, "y")
	if formOpen(m) {
		t.Fatal("yes keeps the form")
	}
}

func TestAClickOnATextFieldTakesTheFocusAndTypesNothing(t *testing.T) {
	m := newFormMouseModel(t, seq(toCreds, keys("n"))...)
	form := m.set.form.form
	before := form.Focused()
	clickOn(t, m, "Registry user")
	if form.Focused() == before {
		t.Fatalf("the focus stayed on %s", before)
	}
	for _, v := range form.Values() {
		if v.Text != "" {
			t.Fatalf("a click typed %q", v.Text)
		}
	}
	if form.Changed() {
		t.Fatal("a click changed the form")
	}
}

func TestAClickOnAChoiceValueSelectsIt(t *testing.T) {
	m := newFormMouseModel(t, seq(toCreds, keys("n"))...)
	form := m.set.form.form
	clickOn(t, m, "registry login")
	clickOn(t, m, "GitHub token for changelogs")
	if got := form.Values()["kind"].Choice; got != credGitHub {
		t.Fatalf("kind = %q", got)
	}
}

func TestTheWheelMovesTheFocusOfTheForm(t *testing.T) {
	m := newFormMouseModel(t, seq(toCreds, keys("n"))...)
	form := m.set.form.form
	before := form.Focused()
	x, y := cellOf(t, m, "Registry host")
	_, cmd := m.Update(tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelDown})
	drain(m, cmd)
	if form.Focused() == before {
		t.Fatal("the wheel did not move the focus")
	}
}

func TestNoClickActsWhileAKeyIsCaptured(t *testing.T) {
	m := newFormMouseModel(t, seq(toFolders, keys("n"))...)
	f := m.set.form
	key, err := kittui.NewForm(kittui.FormSpec{Fields: []kittui.FormField{
		{ID: "k", Kind: kittui.FieldKey, Label: textFieldFolderPath},
	}, Keys: formKeys(), Buttons: []kittui.FormButton{{Action: actBack, Label: kittui.TextKeyDiscard}}}, m.keys, m.text)
	if err != nil {
		t.Fatal(err)
	}
	f.form = key
	send(m, "enter") // the field waits for a key
	if key.Input() != kittui.InputKeyCapture {
		t.Fatalf("input = %v", key.Input())
	}
	m.render()
	clickOn(t, m, discardButton)
	if !formOpen(m) {
		t.Fatal("a click acted while a key was captured")
	}
}

func TestAFormTargetOfAnEarlierFrameDoesNotAct(t *testing.T) {
	m := newFormMouseModel(t, seq(toFolders, keys("n"))...)
	m.prefs.FooterRows = 1 // no button of the page behind stands where the button of the form stood
	x, y := cellOf(t, m, discardButton)
	m.set.form = nil
	m.render() // the Settings page: the old button target is gone
	clickAt(m, x, y)
	if m.modal != nil || m.set.form != nil {
		t.Fatal("a target of the closed form acted")
	}
}

func TestAClickInTheValueListOfTheModeShowsInTheConfirmation(t *testing.T) {
	m := newSettingsModel(t, manualBackend())
	m.mouseOn = true
	send(m, toUpdateForm...)
	m.render()
	// The click opens the list, which covers the fields below the mode; the second click lands in it.
	clickOn(t, m, "manual")
	m.render()
	clickOn(t, m, "automatic")
	send(m, "f2")
	wantRiskyModeChange(t, m)
}

// areaEntries are the three ways to show another area that are not a key press.
var areaEntries = map[string]func(t *testing.T, m *Model){
	"click":   func(t *testing.T, m *Model) { clickOn(t, m, "◎ Host") },
	"overlay": func(_ *testing.T, m *Model) { drain(m, m.choose(kittui.PathChoice{Area: areaHost})) },
	"command": func(_ *testing.T, m *Model) { drain(m, m.commandDone(kittui.Command{Area: areaHost}, true)) },
}

func TestAnAreaEntryFromAChangedFormAsksAndTypesNothing(t *testing.T) {
	for name, enter := range areaEntries {
		t.Run(name, func(t *testing.T) {
			m := newFormMouseModel(t, secretFormKeysFromStart()...)
			form := m.set.form
			values := form.form.Values()
			enter(t, m)
			m.render()
			if m.modal == nil || m.area != areaDetail || m.set.form != form || !equalValues(values, form.form.Values()) {
				t.Fatal("a changed form was not asked about, or the entry reached a field")
			}
			send(m, "enter") // cancel keeps the form and the area
			if m.modal != nil || m.set.form != form || m.area != areaDetail {
				t.Fatal("cancel did not keep the form")
			}
			enter(t, m)
			send(m, "y")
			if m.area != areaSystem || formOpen(m) {
				t.Fatalf("area = %s, form open %v", m.area, formOpen(m))
			}
		})
	}
}

func TestAnAreaEntryFromAnUnchangedFormClosesItWithoutAsking(t *testing.T) {
	for name, enter := range areaEntries {
		t.Run(name, func(t *testing.T) {
			m := newFormMouseModel(t, seq(toFolders, keys("n"))...)
			enter(t, m)
			if m.modal != nil || m.area != areaSystem || formOpen(m) {
				t.Fatalf("modal %v, area = %s, form open %v", m.modal != nil, m.area, formOpen(m))
			}
			m = newFormMouseModel(t)
			enter(t, m) // the General form
			if m.modal != nil || m.area != areaSystem || formOpen(m) {
				t.Fatalf("General: modal %v, area = %s, form open %v", m.modal != nil, m.area, formOpen(m))
			}
		})
	}
}

func TestASubTabClickAsksBeforeClosingAChangedForm(t *testing.T) {
	m := newFormMouseModel(t, seq(toNotify, keys("n"), typed("deploy-hook"))...)
	form := m.set.form
	values := form.form.Values()
	// The sub-tab Backups of Deployment, not the main point Backups of the tab line above it.
	_, y := cellOf(t, m, "Webhooks")
	line := strings.Split(m.render(), "\n")[y]
	clickAt(m, len([]rune(line[:strings.Index(line, "Backups")])), y)
	m.render()
	if m.modal == nil || m.set.form != form || !equalValues(values, form.form.Values()) {
		t.Fatal("a changed form was dropped without asking, or the click reached a field")
	}
	send(m, "y")
	if formOpen(m) || m.set.page != pageBackups {
		t.Fatalf("form open %v, page %v", formOpen(m), m.set.page)
	}
}

func TestATabClickFromAFocusedTextFieldOfTheUpdateRulesKeepsItsValue(t *testing.T) {
	m := newFormMouseModel(t, toObserve...)
	form := m.set.form
	values := form.form.Values()
	clickOn(t, m, "◎ Host")
	if m.modal != nil || m.area != areaSystem || formOpen(m) || !equalValues(values, form.form.Values()) {
		t.Fatalf("modal %v, area = %s, form open %v, observe = %q", m.modal != nil, m.area, formOpen(m), form.form.Values()["observe"].Text)
	}

	m = newFormMouseModel(t, seq(toObserve, keys("backspace"))...)
	form = m.set.form
	values = form.form.Values()
	clickOn(t, m, "◎ Host")
	m.render()
	if m.modal == nil || m.area != areaDetail || !equalValues(values, form.form.Values()) {
		t.Fatalf("a changed form was not asked about, or the click reached the field: observe = %q", form.form.Values()["observe"].Text)
	}
	send(m, "y")
	if m.area != areaSystem || formOpen(m) {
		t.Fatalf("area = %s, form open %v", m.area, formOpen(m))
	}
}
