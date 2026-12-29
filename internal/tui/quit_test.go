package tui

import (
	"os/exec"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// pressAll presses the keys without running what they start, so a call stays under way.
func pressAll(m *Model, keys ...string) tea.Cmd {
	var last tea.Cmd
	for _, k := range keys {
		last = press(m, k)
	}
	return last
}

func wantQuitQuestion(t *testing.T, m *Model, cmd tea.Cmd, want string) {
	t.Helper()
	if isQuit(cmd) || !m.quitAsked() {
		t.Fatalf("no question before quitting, quit %v", isQuit(cmd))
	}
	if losses := strings.Join(m.quitLosses(), " "); !strings.Contains(losses, want) {
		t.Fatalf("question lacks %q: %s", want, losses)
	}
}

func TestQuitWithoutLossEndsAtOnce(t *testing.T) {
	for _, key := range []string{"q", "ctrl+c"} {
		m := newActionModel(t, demoBackend())
		if !isQuit(press(m, key)) || len(m.quitNotes) != 0 {
			t.Fatalf("%s: no quit at once, notes %q", key, m.quitNotes)
		}
	}
	// The settings without changes lose nothing.
	m := newSettingsModel(t, settingsBackend())
	send(m, toGeneral...)
	if !isQuit(press(m, "ctrl+c")) {
		t.Fatal("ctrl+c in unchanged settings does not quit at once")
	}
}

func TestQuitAsksForAnUnsavedForm(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	changeHostPage(t, m)
	wantQuitQuestion(t, m, press(m, "ctrl+c"), "not saved")
	send(m, "n")
	if m.modal != nil || !m.set.pane.open || !m.set.pane.view.Changed() {
		t.Fatal("stay did not keep the settings with their changes")
	}
	wantQuitQuestion(t, m, press(m, "ctrl+c"), "not saved")
	if cmd := press(m, "q"); isQuit(cmd) {
		t.Fatal("q answers the question")
	}
	if !isQuit(press(m, "ctrl+c")) {
		t.Fatal("a second ctrl+c does not quit")
	}
}

func TestQuitStoresATextStillTypedInTheDeviceSettings(t *testing.T) {
	s := &savedPrefs{}
	m := generalModel(t, s)
	send(m, toGeneral...)
	toGeneralField(t, m, uiprefs.FieldEditor)
	send(m, "v", "i")
	if m.quitNow(); len(s.calls) != 1 || s.calls[0].Editor != "vi" {
		t.Fatalf("saved %+v", s.calls)
	}
}

func TestQuitAsksForTheRestOfASequence(t *testing.T) {
	m := newActionModel(t, demoBackend())
	pressAll(m, "space", "down", "space", "a", "y")
	if m.run == nil || len(m.run.plan.stacks) != 2 {
		t.Fatalf("no sequence of two stacks under way: %+v", m.run)
	}
	wantQuitQuestion(t, m, press(m, "q"), "not started yet: 1")
	if !isQuit(press(m, "y")) {
		t.Fatal("yes does not quit")
	}
	first, second := m.run.plan.stacks[0], m.run.plan.stacks[1]
	notes := strings.Join(m.quitNotes, "\n")
	if !strings.Contains(notes, "qhost stack runs "+first) || !strings.Contains(notes, "did not start on: "+second) {
		t.Fatalf("notes %q", m.quitNotes)
	}
}

func TestStayRestoresTheQuestionBehind(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, seq(toSecretForm, typed("SERVICE_TOKEN"), keys("esc"))...)
	discard := m.modal
	if discard == nil {
		t.Fatal("no discard question")
	}
	wantQuitQuestion(t, m, press(m, "ctrl+c"), "not saved")
	send(m, "n")
	if m.modal != discard {
		t.Fatal("stay lost the question behind")
	}
}

func TestQuitDuringAServiceCallNamesItAfterTheEnd(t *testing.T) {
	m := newActionModel(t, demoBackend())
	pressAll(m, "a", "y")
	if m.run == nil {
		t.Fatal("no call under way")
	}
	stack := m.run.plan.stacks[0]
	if !isQuit(press(m, "q")) {
		t.Fatal("a call the service carries out asks before quitting")
	}
	want := "The action deploy on " + stack + " goes on in the deploy service. Follow it with: qhost stack runs " + stack
	if len(m.quitNotes) != 1 || m.quitNotes[0] != want {
		t.Fatalf("notes %q, want %q", m.quitNotes, want)
	}
}

func TestQuitAsksWhileARootCommandRuns(t *testing.T) {
	m := newActionModel(t, demoBackend())
	m.root.bg = func(*exec.Cmd) error { return nil }
	// The command of the run is never started: the test holds it under way.
	m.runHostBackground(exec.Command("true"), nil, func([]byte, error) tea.Cmd { return nil })
	wantQuitQuestion(t, m, press(m, "q"), "sudo qhost host journal")
	if !isQuit(press(m, "ctrl+c")) {
		t.Fatal("a second ctrl+c does not quit")
	}
	if len(m.quitNotes) != 1 || !strings.Contains(m.quitNotes[0], "may have broken off") {
		t.Fatalf("notes %q", m.quitNotes)
	}
}

func TestQuitAsksOnlyForAWriteThatChanges(t *testing.T) {
	m := newActionModel(t, demoBackend())
	m.writeCall(opInspect, "/srv/example", nil)
	if !isQuit(press(m, "q")) {
		t.Fatal("a read under way asks before quitting")
	}
	m = newActionModel(t, demoBackend())
	m.writeCall(opFolderAdd, "/srv/example", nil)
	wantQuitQuestion(t, m, press(m, "q"), "half done")
}

func TestQuitQuestionFitsAndIsTranslated(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		for _, width := range []int{minWidth, narrowWidth, wideWidth} {
			m := newTestModel(t, lang, demoBackend(), width, minHeight)
			pressAll(m, "space", "down", "space", "a", "y", "q")
			if !m.quitAsked() {
				t.Fatalf("%s %d: no question", lang, width)
			}
			checkScreen(t, m.render(), width, minHeight)
		}
	}
}

func TestGoldenQuitQuestionForAForm(t *testing.T) {
	goldenScreens(t, "quit.form", settingsRows, settingsBackend, seq(toSecretForm, typed("SERVICE_TOKEN"), keys("esc", "ctrl+c"))...)
}

func TestGoldenQuitQuestionForASequence(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, width := range goldenSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m := newTestModel(t, lang, demoBackend(), width, settingsRows)
				pressAll(m, "space", "down", "space", "a", "y", "q")
				screen := m.render()
				checkScreen(t, screen, width, settingsRows)
				checkGolden(t, "quit.sequence."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}
