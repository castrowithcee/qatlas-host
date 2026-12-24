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
	if !strings.Contains(screen, "[ n new ]") || !strings.Contains(screen, "[ e edit ]") {
		t.Fatalf("the footer does not show the actions of the browser\n%s", screen)
	}
	if strings.Contains(screen, "esc up") {
		t.Fatalf("the browser still draws a button below its list\n%s", screen)
	}
	if formOpen(m) {
		t.Fatal("a form is open before the click")
	}
	clickOn(t, m, "[ n new ]")
	if !formOpen(m) {
		t.Fatalf("a click on New did not open the form the key opens\n%s", m.render())
	}
}

// buttonNames reads the actions of the footer of the frame in the order of their weight.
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
	if !strings.Contains(footerText(m), "[ l log ]") || strings.Count(screen, "ctrl+r restart") != 1 {
		t.Fatalf("the actions do not stand once, in the footer\n%s", screen)
	}
	for _, want := range []string{"[ l log ]", "[ ctrl+r restart ]", "[ S stop ]"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the footer misses %q\n%s", want, screen)
		}
	}
	clickOn(t, m, "[ S stop ]")
	if m.modal == nil || m.modal.kind != modalAsk {
		t.Fatalf("a click on stop did not ask like the key\n%s", m.render())
	}
}

func TestTheContainerFooterKeepsTheFirstOnANarrowScreen(t *testing.T) {
	m := newTestModel(t, i18n.English, containersBackend(), 40, 24)
	m.euid = func() int { return 0 }
	send(m, "go:containers")
	selectContainer(t, m, "legacy-blog-web-1")
	m.mouseOn = true
	screen := m.render()
	if !strings.Contains(screen, "[ l log ]") || strings.Contains(screen, "[ n adopt ]") || !strings.Contains(screen, "[ k actions ]") {
		t.Fatalf("a narrow footer does not keep the most important action and the action overview\n%s", screen)
	}
	send(m, "k", "/", "a", "d", "o", "p", "t")
	contains(t, m, "adopt")
}

// No screen has an action bar above its content: every main action stands in the footer or, where the room runs
// short, in the action overview, and the first one is the only primary button.
func TestEveryMainActionIsInTheFooterOrTheActionOverview(t *testing.T) {
	for _, st := range commandStates() {
		m := commandModel(t, i18n.English, st)
		m.width, m.height = narrowWidth, 30
		spec := m.frameSpec()
		if len(spec.Bar) != 0 {
			t.Errorf("%s: an action bar: %+v", st.name, spec.Bar)
		}
		screen, _ := m.overviewLists(m.pageKeys())
		foot := footerText(m)
		buttons := m.pageButtons()
		for i, b := range buttons {
			key, _ := m.pageKeys().KeyLabel(b.Action)
			shown := strings.Contains(foot, "[ "+key+" "+m.text.Lookup(b.Label)+" ]")
			listed := slices.ContainsFunc(screen, func(r kittui.ActionOverviewRow) bool { return r.Action == b.Action })
			if !shown && !listed {
				t.Errorf("%s: %s is neither in the footer nor in the action overview\n%s", st.name, b.Action, foot)
			}
			h := spec.Footer[i]
			if h.Action != b.Action || (h.Button == kittui.ButtonPrimary) != (i == 0 && b.Button == kittui.ButtonNormal) {
				t.Errorf("%s: footer entry %d is %+v, want %s", st.name, i, h, b.Action)
			}
		}
		if !strings.Contains(foot, "actions ]") {
			t.Errorf("%s: the footer lost the action overview\n%s", st.name, foot)
		}
	}
}

// The header names the product without a key, the way back is a button of the footer that a click and esc both take.
func TestBackIsAButtonOfTheFooterOnly(t *testing.T) {
	for _, back := range []func(*testing.T, *Model){
		func(t *testing.T, m *Model) { clickOn(t, m, "[ esc back ]") },
		func(_ *testing.T, m *Model) { send(m, "esc") },
	} {
		m := newTestModel(t, i18n.English, containersBackend(), wideWidth, 40)
		m.mouseOn = true
		send(m, "go:runs")
		if h := headerLine(m); !strings.Contains(h, "Qatlas Host") || strings.Contains(h, "esc") {
			t.Fatalf("header %q, want the product without a key", h)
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

// The way back stays in the footer where the room runs short, and a question shows only its own answers.
func TestBackStaysInANarrowFooter(t *testing.T) {
	for _, st := range commandStates() {
		m := commandModel(t, i18n.English, st)
		m.width, m.height = narrowWidth, 30
		var keys []string
		for _, h := range m.footerHints() {
			if h.Action == actBack {
				keys = append(keys, m.text.Lookup(h.Label))
			}
		}
		if len(keys) > 1 || len(keys) == 1 && !strings.Contains(footerText(m), "esc "+keys[0]) {
			t.Errorf("%s: the footer lacks the way back %v\n%s", st.name, keys, footerText(m))
		}
	}
	m := newTestModel(t, i18n.English, containersBackend(), narrowWidth, 30)
	send(m, "go:runs")
	contains(t, m, "[ esc back ]")
}
