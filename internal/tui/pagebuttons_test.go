package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func TestTheFileBrowserShowsItsActionsInTheBarAndAClickRunsThem(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	fakeHostFolders(m, 42)
	toFolderPage(t, m)
	m.mouseOn = true
	screen := m.render()
	if !strings.Contains(screen, "[ n new ]") || !strings.Contains(screen, "[ e edit ]") {
		t.Fatalf("the bar does not show the actions of the browser\n%s", screen)
	}
	if strings.Contains(screen, "esc up") {
		t.Fatalf("the browser still draws a button below its list\n%s", screen)
	}
	lines := strings.Split(screen, "\n")
	if strings.Contains(strings.Join(lines[len(lines)-3:], "\n"), "n new") {
		t.Fatalf("the footer repeats an action of the bar\n%s", screen)
	}
	if formOpen(m) {
		t.Fatal("a form is open before the click")
	}
	clickOn(t, m, "[ n new ]")
	if !formOpen(m) {
		t.Fatalf("a click on New did not open the form the key opens\n%s", m.render())
	}
}

// buttonNames reads the actions of the bar of the frame in the order of their weight.
func buttonNames(m *Model) []string {
	var out []string
	for _, a := range m.pageButtons() {
		out = append(out, string(a.Action))
	}
	return out
}

func TestTheContainerBarShowsOnlyWhatTheMarkedContainerAllows(t *testing.T) {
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
				t.Fatalf("bar = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTheContainerBarOffersOnlyAdoptOnAForeignGroupRow(t *testing.T) {
	m := ctModel(t, containersBackend())
	send(m, "home", "left")
	if got := buttonNames(m); !slices.Equal(got, []string{"new"}) {
		t.Fatalf("bar = %v", got)
	}
}

func TestAClickOnAContainerBarButtonActsLikeItsKeyAndTheFooterDoesNotRepeatIt(t *testing.T) {
	b := containersBackend()
	m := ctModel(t, b)
	m.mouseOn = true
	selectContainer(t, m, "demo-stack-app-1")
	screen := m.render()
	for _, want := range []string{"[ o log ]", "[ ctrl+r restart ]", "[ S stop ]"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the bar misses %q\n%s", want, screen)
		}
	}
	lines := strings.Split(screen, "\n")
	if foot := strings.Join(lines[len(lines)-3:], "\n"); strings.Contains(foot, "stop") || strings.Contains(foot, "restart") {
		t.Fatalf("the footer repeats an action of the bar\n%s", screen)
	}
	clickOn(t, m, "[ S stop ]")
	if m.modal == nil || m.modal.kind != modalAsk {
		t.Fatalf("a click on stop did not ask like the key\n%s", m.render())
	}
}

func TestTheContainerBarCutsFromTheLeftOnANarrowScreen(t *testing.T) {
	m := newTestModel(t, i18n.English, containersBackend(), 40, 24)
	m.euid = func() int { return 0 }
	send(m, "go:containers")
	selectContainer(t, m, "legacy-blog-web-1")
	m.mouseOn = true
	screen := m.render()
	// The one-line footer has no room for the cut action; the action overview lists it.
	if !strings.Contains(screen, "[ o log ]") || strings.Contains(screen, "[ n adopt ]") || !strings.HasSuffix(strings.TrimSpace(footerLine(m)), "k actions") {
		t.Fatalf("a narrow bar does not cut from the left and keep the keys hint\n%s", screen)
	}
}
