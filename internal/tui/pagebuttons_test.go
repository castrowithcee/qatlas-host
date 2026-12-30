package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func TestTheFileBrowserShowsItsActionsInTheFooterAndAClickRunsThem(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	fakeHostFolders(m, 42)
	toFolderPage(t, m)
	m.mouseOn = true
	screen := m.render()
	if !strings.Contains(screen, " New ") || !strings.Contains(screen, " Edit ") {
		t.Fatalf("the footer does not show the actions of the browser\n%s", screen)
	}
	if strings.Contains(screen, "esc up") {
		t.Fatalf("the browser still draws a button below its list\n%s", screen)
	}
	if formOpen(m) {
		t.Fatal("a form is open before the click")
	}
	clickOn(t, m, " New ")
	if !formOpen(m) {
		t.Fatalf("a click on New did not open the form the key opens\n%s", m.render())
	}
}

// buttonNames reads the actions of the action bar in the order of their weight.
func buttonNames(m *Model) []string {
	var out []string
	for _, a := range m.pageButtons() {
		out = append(out, string(a.Action))
	}
	return out
}

func TestTheContainerActionsShowOnlyWhatTheMarkedContainerAllows(t *testing.T) {
	for _, tt := range []struct {
		name, container string
		detail          bool
		want            []string
	}{
		{"running own", "demo-stack-app-1", false, []string{"containerlogs", "stackrestart", "stackstop"}},
		{"stopped foreign", "legacy-blog-db-1", false, []string{"containerlogs", "stackstart", "new"}},
		{"running foreign", "legacy-blog-web-1", false, []string{"containerlogs", "stackrestart", "stackstop", "new"}},
		{"stopped foreign detail", "legacy-blog-db-1", true, []string{"containerlogs", "stackstart", "new"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := ctModel(t, containersBackend())
			selectContainer(t, m, tt.container)
			if tt.detail {
				send(m, "enter")
			}
			if got := buttonNames(m); !slices.Equal(got, tt.want) {
				t.Fatalf("actions = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTheContainerActionsOfferOnlyAdoptOnAForeignGroupRow(t *testing.T) {
	m := ctModel(t, containersBackend())
	send(m, "home", "left")
	if got := buttonNames(m); !slices.Equal(got, []string{"new"}) {
		t.Fatalf("actions = %v", got)
	}
}

func TestAClickOnAContainerButtonActsLikeItsKey(t *testing.T) {
	b := containersBackend()
	m := ctModel(t, b)
	m.mouseOn = true
	selectContainer(t, m, "demo-stack-app-1")
	screen := m.render()
	if !strings.Contains(barText(m), " Log ") || strings.Count(barText(m), "Restart") != 1 {
		t.Fatalf("the actions do not stand once, in the footer\n%s", screen)
	}
	for _, want := range []string{" Log ", " Restart ", " Stop "} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the footer misses %q\n%s", want, screen)
		}
	}
	clickOn(t, m, " Stop ")
	if m.modal == nil || m.modal.kind != modalAsk {
		t.Fatalf("a click on stop did not ask like the key\n%s", m.render())
	}
}

func TestTheContainerBarWrapsOnANarrowScreen(t *testing.T) {
	m := newTestModel(t, i18n.English, containersBackend(), 40, 24)
	m.euid = func() int { return 0 }
	send(m, "go:containers")
	selectContainer(t, m, "legacy-blog-web-1")
	m.mouseOn = true
	screen := m.render()
	if !strings.Contains(screen, " Log ") || !strings.Contains(screen, "Adopt") || !strings.Contains(screen, " Actions ") {
		t.Fatalf("a narrow bar does not keep every action and the action overview\n%s", screen)
	}
}

// The main actions of a page stand first in the action bar at the top; one the room has no place for is in the action
// overview, whose button always stands.
func TestEveryMainActionIsInTheActionBarOrTheActionOverview(t *testing.T) {
	for _, st := range commandStates() {
		m := commandModel(t, i18n.English, st)
		m.width, m.height = narrowWidth, 30
		spec := m.frameSpec()
		buttons := m.pageButtons()
		if len(spec.Bar) != len(buttons) {
			t.Fatalf("%s: %d actions in the bar, want %d", st.name, len(spec.Bar), len(buttons))
		}
		screen, _ := m.overviewLists(m.pageKeys())
		bar := barText(m)
		for i, b := range buttons {
			if spec.Bar[i].Action != b.Action {
				t.Errorf("%s: bar entry %d is %s, want %s", st.name, i, spec.Bar[i].Action, b.Action)
			}
			listed := slices.ContainsFunc(screen, func(r kittui.ActionOverviewRow) bool { return r.Action == b.Action })
			if !strings.Contains(bar, m.text.Lookup(b.Label)) && !listed {
				t.Errorf("%s: %s is neither in the action bar nor in the action overview\n%s", st.name, b.Action, bar)
			}
		}
		if !strings.Contains(bar, "Actions") {
			t.Errorf("%s: the bar lost the action overview\n%s", st.name, bar)
		}
	}
}

// The header names the product without a way back, which is a button of the action bar that a click and esc both take.
func TestBackIsAButtonOfTheActionBarOnly(t *testing.T) {
	for _, back := range []func(*testing.T, *Model){
		func(t *testing.T, m *Model) { clickOn(t, m, "Back ") },
		func(_ *testing.T, m *Model) { send(m, "esc") },
	} {
		m := newTestModel(t, i18n.English, containersBackend(), wideWidth, 40)
		m.mouseOn = true
		send(m, "go:runs")
		if h := headerLine(m); !strings.Contains(h, "Qatlas Host") || strings.Contains(h, "Back") {
			t.Fatalf("header %q, want the product without a way back", h)
		}
		before := m.focus()
		back(t, m)
		if m.focus() == before {
			t.Fatalf("back did not leave the content\n%s", m.render())
		}
	}
}

func TestNoFooterNamesTheArrowsToChoose(t *testing.T) {
	for _, st := range commandStates() {
		m := commandModel(t, i18n.English, st)
		for _, h := range m.frameSpec().Footer {
			if (h.Action == actUp || h.Action == actDown) && h.Label == kittui.TextKeyChoose {
				t.Errorf("%s: the footer names %s to choose", st.name, h.Action)
			}
		}
	}
}

// The way back stays in the bar where the room runs short.
func TestBackStaysInANarrowActionBar(t *testing.T) {
	for _, st := range commandStates() {
		m := commandModel(t, i18n.English, st)
		m.width, m.height = narrowWidth, 30
		var keys []string
		for _, h := range m.footerHints() {
			if h.Action == actBack {
				keys = append(keys, m.text.Lookup(h.Label))
			}
		}
		if len(keys) > 1 || len(keys) == 1 && !strings.Contains(barText(m), " "+strings.ToUpper(keys[0][:1])+keys[0][1:]) {
			t.Errorf("%s: the action bar lacks the way back %v\n%s", st.name, keys, barText(m))
		}
	}
}

func TestAClickOnAButtonInTheSecondRowOfTheBarActs(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	m.mouseOn = true
	x, y := cellOf(t, m, "+ Add")
	if y != 3 {
		t.Fatalf("add stands in line %d, not in the second row of the bar:\n%s", y, m.render())
	}
	clickAt(m, x, y)
	if m.set.form == nil && m.modal == nil {
		t.Fatalf("the click did not act:\n%s", m.render())
	}
}
