package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func TestKAndF4OpenTheActionOverview(t *testing.T) {
	for _, key := range []string{"k", "f4", "ctrl+space"} {
		m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
		send(m, key)
		if m.actionOv == nil || !m.helpOpen {
			t.Fatalf("%s did not open the action overview", key)
		}
		contains(t, m, "Actions")
		send(m, key)
		if m.actionOv != nil || m.helpOpen {
			t.Fatalf("%s did not close the action overview", key)
		}
		send(m, key, "esc")
		if m.actionOv != nil || m.helpOpen {
			t.Fatalf("esc did not close the action overview after %s", key)
		}
	}
}

func TestKTypesInATextFieldAndF4OpensTheActionOverview(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	send(m, "/", "k")
	if m.actionOv != nil || m.list.Query() != "k" {
		t.Fatalf("k in the filter: overview %v, query %q", m.actionOv != nil, m.list.Query())
	}
	send(m, "f4")
	if m.actionOv == nil {
		t.Fatal("f4 did not open the action overview from a text field")
	}
	send(m, "esc")
	if m.actionOv != nil || m.list.Query() != "k" {
		t.Fatalf("closing: overview %v, query %q", m.actionOv != nil, m.list.Query())
	}
}

func TestCtrlSpaceOpensTheActionOverviewFromATextField(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	send(m, "/", "k", "ctrl+space")
	if m.actionOv == nil || m.list.Query() != "k" {
		t.Fatalf("overview %v, query %q", m.actionOv != nil, m.list.Query())
	}
}

func TestAClickOnTheActionsHintOpensTheActionOverview(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	m.mouseOn = true
	if !strings.HasSuffix(strings.TrimSpace(barText(m)), "actions • help") {
		t.Fatalf("the bar does not end with the action overview and the help: %q", barText(m))
	}
	x, y := cellOf(t, m, "actions")
	clickAt(m, x, y)
	if m.actionOv == nil {
		t.Fatal("the click did not open the action overview")
	}
}

func TestTheActionBarKeepsTheActionOverviewInATextField(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	m.mouseOn = true
	send(m, "/")
	clickOn(t, m, "actions • ")
	if m.actionOv == nil {
		t.Fatalf("the click did not open the action overview from a text field: %q", barText(m))
	}
}

func TestARowOfTheActionOverviewRunsItsAction(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	send(m, "k")
	send(m, "/", "d", "e", "p", "l", "o", "y", "enter", "enter")
	if m.actionOv != nil || m.modal == nil {
		t.Fatalf("deploy from the overview: overview %v, question %v", m.actionOv != nil, m.modal != nil)
	}
}

func TestTheHelpEndsWithTheKeyOfTheActionOverview(t *testing.T) {
	for lang, want := range map[i18n.Lang]string{i18n.English: "All keys: k/F4", i18n.German: "Alle Tasten: k/F4"} {
		m := newTestModel(t, lang, demoBackend(), wideWidth, 60)
		send(m, "?", "end")
		contains(t, m, want)
	}
}

func TestTheCheckFormIsOnPercentAndKIsTheActionOverview(t *testing.T) {
	m := newSettingsModel(t, updateBackend())
	send(m, "enter", "k")
	if m.set.form != nil || m.actionOv == nil {
		t.Fatalf("k: form %v, overview %v", m.set.form != nil, m.actionOv != nil)
	}
	send(m, "esc", "H")
	if m.set.form == nil || m.set.form.kind != formCheck {
		t.Fatal("the percent key did not open the check form")
	}
}
