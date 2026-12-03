package tui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// endsWithHint reports whether the hints of the footer line end with hint, apart from the right-aligned part
// with the position, which a wider gap than the one between hints sets off.
func endsWithHint(m *Model, hint string) bool {
	return strings.HasSuffix(rightPart.Split(strings.TrimSpace(footerLine(m)), 2)[0], hint)
}

var rightPart = regexp.MustCompile(`\s{3,}`)

func TestKAndF4OpenTheKeyOverview(t *testing.T) {
	for _, key := range []string{"k", "f4"} {
		m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
		send(m, key)
		if m.keyOv == nil || !m.helpOpen {
			t.Fatalf("%s did not open the key overview", key)
		}
		contains(t, m, "Keys")
		send(m, key)
		if m.keyOv != nil || m.helpOpen {
			t.Fatalf("%s did not close the key overview", key)
		}
		send(m, key, "esc")
		if m.keyOv != nil || m.helpOpen {
			t.Fatalf("esc did not close the key overview after %s", key)
		}
	}
}

func TestKTypesInATextFieldAndF4OpensTheKeyOverview(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	send(m, "/", "k")
	if m.keyOv != nil || m.list.Query() != "k" {
		t.Fatalf("k in the filter: overview %v, query %q", m.keyOv != nil, m.list.Query())
	}
	send(m, "f4")
	if m.keyOv == nil {
		t.Fatal("f4 did not open the key overview from a text field")
	}
	send(m, "esc")
	if m.keyOv != nil || m.list.Query() != "k" {
		t.Fatalf("closing: overview %v, query %q", m.keyOv != nil, m.list.Query())
	}
}

func TestAClickOnTheKeysHintOpensTheKeyOverview(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	m.mouseOn = true
	if !endsWithHint(m, "k keys") {
		t.Fatalf("the footer does not end with the keys hint: %q", footerLine(m))
	}
	x, y := cellOf(t, m, "k keys")
	clickAt(m, x, y)
	if m.keyOv == nil {
		t.Fatal("the click did not open the key overview")
	}
}

func TestTheFooterHintOfTheKeyOverviewNamesF4InATextField(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	send(m, "/")
	if !endsWithHint(m, "F4 keys") {
		t.Fatalf("the footer in a text field: %q", footerLine(m))
	}
}

func TestARowOfTheKeyOverviewRunsItsAction(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	send(m, "k")
	send(m, "/", "d", "e", "p", "l", "o", "y", "enter", "enter")
	if m.keyOv != nil || m.modal == nil {
		t.Fatalf("deploy from the overview: overview %v, question %v", m.keyOv != nil, m.modal != nil)
	}
}

func TestTheHelpEndsWithTheKeyOfTheKeyOverview(t *testing.T) {
	for lang, want := range map[i18n.Lang]string{i18n.English: "All keys: k/F4", i18n.German: "Alle Tasten: k/F4"} {
		m := newTestModel(t, lang, demoBackend(), wideWidth, 60)
		send(m, "?", "end")
		contains(t, m, want)
	}
}

func TestTheCheckFormIsOnPercentAndKIsTheKeyOverview(t *testing.T) {
	m := newSettingsModel(t, updateBackend())
	send(m, "enter", "k")
	if m.set.form != nil || m.keyOv == nil {
		t.Fatalf("k: form %v, overview %v", m.set.form != nil, m.keyOv != nil)
	}
	send(m, "esc", "%")
	if m.set.form == nil || m.set.form.kind != formCheck {
		t.Fatal("the percent key did not open the check form")
	}
}
