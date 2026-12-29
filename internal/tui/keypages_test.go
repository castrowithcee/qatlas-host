package tui

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	kitview "github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// A key acts on a screen only through the page of the screen: where the page sees a key, it triggers an action of
// that page or an action without a page, and the key of an action of another page changes nothing on the screen,
// not even the toast.
func TestKeysActOnlyThroughTheirPage(t *testing.T) {
	saveInto(t)
	saveDiagnoseTo(t, nil)
	for _, st := range commandStates() {
		m := commandModel(t, i18n.English, st)
		page, focus := m.page(), m.input()
		for _, a := range m.keys.Actions() {
			for _, name := range a.DefaultKeys {
				msg, _ := parseKey(name)
				if id, ok := m.pageKeys().Match(msg, focus); ok {
					if pages := actionPages[id]; len(pages) > 0 && !slices.Contains(pages, page) {
						t.Errorf("%s: %s triggers %q on page %s, which is not one of its pages %v", st.name, name, id, page, pages)
					}
					continue
				}
				if len(a.Pages) == 0 || slices.Contains(a.Pages, page) {
					continue
				}
				// Under a text field the key types a character: only a key that acts on its own page is of interest.
				if own, ok := m.keys.Page(a.Pages[0]).Match(msg, focus); !ok || own != a.ID {
					continue
				}
				screen := rendered(m)
				_, cmd := m.Update(msg)
				drain(m, cmd)
				if m.render() != screen {
					t.Errorf("%s: %s of %s acts on page %s, which does not see it:\n%s", st.name, name, a.ID, page, m.render())
					release(m)
					m = commandModel(t, i18n.English, st)
				}
			}
		}
		release(m)
	}
}

// Only the actions that act on every screen have no page: the moves, the answers of a question, the help keys, the
// standard actions and the actions of the doctor view of the kit.
func TestEveryOwnActionHasItsPages(t *testing.T) {
	kit := map[kittui.ActionID]bool{}
	for _, list := range [][]kittui.Action{kittui.StandardActions(), kitview.Actions()} {
		for _, a := range list {
			kit[a.ID] = true
		}
	}
	kit[kittui.ActionInbox], kit[actSidebar] = true, true
	table := map[kittui.ActionID]bool{}
	for _, a := range keyTable() {
		table[a.ID] = true
		own := !kit[a.ID] && (a.Level == kittui.LevelLetter || a.Level == kittui.LevelCtrl)
		if own != (len(a.Pages) > 0) {
			t.Errorf("%s (%s) has the pages %v", a.ID, a.Level, a.Pages)
		}
	}
	for id := range actionPages {
		if !table[id] {
			t.Errorf("pages for %s, which the table does not hold", id)
		}
	}
}

// The pages name the screens: a key of the stacks area acts there, and the page of System follows its tab.
func TestThePageFollowsTheAreaAndTheTabOfSettingsAndSystem(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	send(m, "go:stacks")
	if m.page() != onStacks {
		t.Fatalf("the page of Stacks is %q", m.page())
	}
	if id, ok := m.pageKeys().Match(tea.KeyPressMsg{Code: 'u', Text: "u"}, kittui.InputNavigation); !ok || id != actUpdate {
		t.Fatalf("u on Stacks is %q", id)
	}
	send(m, "go:system")
	m.sys.page = pageLog
	if m.page() != onHostLog || !m.pageKeys().Is(keyMsg("I"), actInstance, kittui.InputNavigation) {
		t.Fatalf("the page of the log of System is %q", m.page())
	}
	if m.pageKeys().Is(keyMsg("u"), actUpdate, kittui.InputNavigation) {
		t.Fatal("the update of a stack is seen on the log of System")
	}
}
