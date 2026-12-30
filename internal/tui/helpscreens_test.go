package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func TestHelpScreenIDsPerKind(t *testing.T) {
	m := newActionModel(t, demoBackend())
	if got := m.helpScreens(); !slices.Equal(got, []string{"deployment/stacks", "deployment"}) {
		t.Errorf("area: %v", got)
	}
	m.set.keyOpen = true
	if got := m.helpScreens(); !slices.Equal(got, []string{"deployment/stacks/key", "deployment/stacks", "deployment"}) {
		t.Errorf("state: %v", got)
	}
	m.set.keyOpen = false
	send(m, "a")
	if got := m.helpScreens(); !slices.Equal(got, []string{"action:deploy", "deployment/stacks", "deployment"}) {
		t.Errorf("stack action: %v", got)
	}
	send(m, "esc")

	m = newActionModel(t, demoBackend())
	for section, want := range map[kittui.SectionID]string{uiprefs.SectionLook: "platform/general", uiprefs.SectionGeneral: "platform/general", "schedule": "platform/schedule", "areas": "platform/areas"} {
		drain(m, m.openSettings(section))
		if got := m.helpScreens(); !slices.Equal(got, []string{want, "platform"}) {
			t.Errorf("section: %v", got)
		}
		send(m, "esc")
	}

	m = newSettingsModel(t, settingsBackend())
	send(m, toFolders...)
	send(m, "n")
	want := []string{"title:" + string(m.set.form.title), "deployment/stacks", "deployment"}
	if got := m.helpScreens(); !slices.Equal(got, want) || !strings.HasPrefix(want[0], "title:title.") {
		t.Errorf("form: %v, want %v", got, want)
	}
}

func TestEveryActionKindHasAScreenID(t *testing.T) {
	for id, kind := range actionKinds {
		if got := kind.screen(); got != "action:"+string(id) {
			t.Errorf("%v: %q", id, got)
		}
	}
}

func TestHelpOpensOnThePageOfTheScreen(t *testing.T) {
	m := newActionModel(t, demoBackend())
	send(m, "?")
	if topic, name := m.help.Page(); topic != "stacks" || name != "list" {
		t.Errorf("page %s/%s, want stacks/list", topic, name)
	}
}

func TestHelpOpensOnTheStartPageWhenNoScreenHasOne(t *testing.T) {
	m := newActionModel(t, demoBackend())
	send(m, "?")
	if m.help.OpenScreen("no/such/screen") {
		t.Error("an unknown screen reported a page")
	}
	if topic, name := m.help.Page(); topic != "start" || name != "index" {
		t.Errorf("page %s/%s, want start/index", topic, name)
	}
}

func TestF9OpensTheHelpOverADialogAndClosingReturnsToIt(t *testing.T) {
	m := newActionModel(t, demoBackend())
	send(m, "a")
	if m.modal == nil || m.modal.screen == "" {
		t.Fatalf("no dialog with a screen ID: %+v", m.modal)
	}
	send(m, "f9")
	if !m.helpOpen || m.modal == nil {
		t.Fatalf("help %v, dialog %v", m.helpOpen, m.modal)
	}
	send(m, "f9")
	if m.helpOpen || m.modal == nil {
		t.Fatalf("f9 did not close the help and keep the dialog: help %v, dialog %v", m.helpOpen, m.modal)
	}
}

func TestF9OpensTheHelpOverAFormAndKeepsTheInput(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toFolders...)
	send(m, "n", "a", "b", "?")
	if !m.formFocused() || m.helpOpen {
		t.Fatal("the question mark in a text field did not type")
	}
	contains(t, m, "ab?")
	send(m, "f9")
	if !m.helpOpen {
		t.Fatal("f9 did not open the help over the form")
	}
	send(m, "esc")
	if m.helpOpen || m.set.form == nil {
		t.Fatalf("closing the help left the form: help %v, form %v", m.helpOpen, m.set.form)
	}
	contains(t, m, "ab?")
}

func headerLine(m *Model) string { return strings.SplitN(m.render(), "\n", 2)[0] }

// shown is the text of the screen on one line and after it that of a standing toast, which wraps on the screen.
func shown(m *Model) string { return flat(m.render()) + " " + m.msgs.Toast().Text }

// tall gives the terminal room for a whole page.
func tall(m *Model) { m.Update(tea.WindowSizeMsg{Width: m.width, Height: 90}) }

// offers checks that the screen offers the actions of labels, in the action bar or, where that has no room, in the
// action overview.
func offers(t *testing.T, m *Model, labels ...string) {
	t.Helper()
	for _, want := range labels {
		if !slices.ContainsFunc(m.footerHints(), func(h kittui.Hint) bool { return m.text.Lookup(h.Label) == want }) {
			t.Errorf("the screen does not offer %q:\n%s", want, m.render())
		}
	}
}

// barText is the action bar at the top: the line above the content.
func barText(m *Model) string {
	room := m.frame().Workspace(m.styles, m.frameSpec())
	return strings.Join(strings.Split(m.render(), "\n")[2:room.Y], "\n")
}

// footerText are the lines of the footer, up to two.
func footerText(m *Model) string {
	spec := m.frameSpec()
	lines := strings.Split(strings.TrimRight(m.render(), "\n"), "\n")
	room := m.frame().Workspace(m.styles, spec)
	return strings.Join(lines[max(len(lines)-2, room.Y+room.Height):], "\n")
}

// footerLine is the last line of the screen.
func footerLine(m *Model) string {
	lines := strings.Split(strings.TrimRight(m.render(), "\n"), "\n")
	return lines[len(lines)-1]
}

func TestTheActionBarOpensTheHelpFromEveryPart(t *testing.T) {
	for name, keys := range map[string][]string{"list": toFolders, "text field": seq(toFolders, keys("n")), "choice field": toUpdateForm} {
		m := newSettingsModel(t, settingsBackend())
		m.mouseOn = true
		send(m, keys...)
		clickOn(t, m, " Help ")
		if !m.helpOpen {
			t.Errorf("%s: a click on the help opened nothing: %q", name, barText(m))
		}
	}
}

func TestTheHeaderCarriesNoKeyHint(t *testing.T) {
	m := newActionModel(t, demoBackend())
	if h := headerLine(m); strings.Contains(h, "Help") || strings.Contains(h, "[?]") || strings.Contains(h, "keys") {
		t.Errorf("the header names a key: %q", h)
	}
}

func TestQuestionMarkOpensTheHelpInAFormAndADialog(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toUpdateForm...)
	send(m, "?")
	if !m.helpOpen || m.set.form == nil {
		t.Fatalf("form: help %v, form %v", m.helpOpen, m.set.form)
	}
	m = newActionModel(t, demoBackend())
	send(m, "a", "?")
	if !m.helpOpen || m.modal == nil {
		t.Fatalf("dialog: help %v, dialog %v", m.helpOpen, m.modal)
	}
}

func TestQuestionMarkInADialogInputTypesAndFooterNamesF9(t *testing.T) {
	m, _ := newMouseModel(t)
	d, err := m.newDialog(kittui.DialogSpec{Title: textAnswerYes, Question: "Name?", Input: &kittui.DialogInput{},
		Answers: []kittui.Answer{{Action: actEnter, Label: textAnswerYes}, {Action: actBack, Label: textAnswerCancel}}})
	if err != nil {
		t.Fatal(err)
	}
	m.modal = &modal{kind: modalAsk, dialog: d}
	send(m, "?")
	if m.helpOpen || d.Value() != "?" {
		t.Fatalf("help %v, input %q", m.helpOpen, d.Value())
	}
	if f := barText(m); !strings.Contains(f, "Help") {
		t.Errorf("bar over a dialog input: %q", f)
	}
}
