package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	kitview "github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// Every key acts on every screen as it did while the table had no pages: where the page of the screen sees a key,
// it triggers the action it triggered before, and the key of an action of another page changed nothing on the
// screen before and changes nothing now, not even the message line.
func TestKeysActAsWithoutPages(t *testing.T) {
	saveInto(t)
	saveDiagnoseTo(t, nil)
	for _, st := range commandStates() {
		paged, flat := pagedAndFlat(t, st)
		page, focus := paged.page(), paged.input()
		for _, a := range paged.keys.Actions() {
			for _, name := range a.DefaultKeys {
				msg, _ := parseKey(name)
				was, before := paged.allKeys.Match(msg, focus)
				is, now := paged.pageKeys().Match(msg, focus)
				switch {
				case now && (!before || is != was):
					t.Errorf("%s: %s triggers %q on page %s, before %q", st.name, name, is, page, was)
					continue
				case now || !before || was != a.ID:
					continue
				}
				for _, m := range []*Model{flat, paged} {
					screen := rendered(m)
					_, cmd := m.Update(msg)
					drain(m, cmd)
					if m.render() != screen {
						t.Errorf("%s: %s of %s acts on page %s, which does not see it:\n%s", st.name, name, a.ID, page, m.render())
						release(paged, flat)
						paged, flat = pagedAndFlat(t, st)
						break
					}
				}
			}
		}
		release(paged, flat)
	}
}

// pagedAndFlat builds the state twice: with the key table and with the same table without pages, as it was before.
func pagedAndFlat(t *testing.T, st commandState) (paged, flat *Model) {
	paged, flat = commandModel(t, i18n.English, st), commandModel(t, i18n.English, st)
	flat.keys = flat.allKeys
	return paged, flat
}

// Only the actions that act on every screen have no page: the moves, the answers of a question, the help keys, the
// standard actions and the actions of the views of the kit.
func TestEveryOwnActionHasItsPages(t *testing.T) {
	kit := map[kittui.ActionID]bool{}
	for _, list := range [][]kittui.Action{kittui.StandardActions(), kittui.LogViewActions(), kittui.TextViewActions(), kitview.Actions()} {
		for _, a := range list {
			kit[a.ID] = true
		}
	}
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
	send(m, "2")
	if m.page() != onStacks {
		t.Fatalf("the page of Stacks is %q", m.page())
	}
	if id, ok := m.pageKeys().Match(tea.KeyPressMsg{Code: 'u', Text: "u"}, kittui.InputNavigation); !ok || id != actUpdate {
		t.Fatalf("u on Stacks is %q", id)
	}
	send(m, "7")
	m.sys.page = pageLog
	if m.page() != onHostLog || !m.pageKeys().Is(keyMsg("H"), actInstance, kittui.InputNavigation) {
		t.Fatalf("the page of the log of System is %q", m.page())
	}
	if m.pageKeys().Is(keyMsg("u"), actUpdate, kittui.InputNavigation) {
		t.Fatal("the update of a stack is seen on the log of System")
	}
}
