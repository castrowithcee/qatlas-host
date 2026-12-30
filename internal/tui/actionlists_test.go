package tui

import (
	"cmp"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// overviewStates are the views of the commands, a question over the Stacks list and the folder row with ticked
// stacks.
func overviewStates() []commandState {
	return append(commandStates(), commandState{"question", demoBackend, []string{"u"}, false},
		commandState{"ticked folder", foldersBackend, []string{"up", "space"}, false})
}

// The action overview lists exactly what acts, apart from the moves and the
// keys that open the overview itself: the key of
// every listed action answers on the screen, and the key of any other action changes nothing but the toast,
// where a key the screen refuses says why.
func TestTheActionOverviewListsWhatActs(t *testing.T) {
	saveInto(t)
	saveDiagnoseTo(t, nil)
	for _, st := range overviewStates() {
		probe := commandModel(t, i18n.English, st)
		keys := probe.pageKeys()
		listed := listedActions(t, st.name, keys, probe)
		focus, overlays := probe.input(), []kittui.KeyLevel(nil)
		if probe.modal != nil {
			focus, overlays = probe.helpFocus(), []kittui.KeyLevel{kittui.LevelConfirm}
		}
		release(probe)
		acted, tried := actedActions(t, st, keys, listed, func(msg tea.KeyPressMsg) (kittui.ActionID, bool) {
			return keys.Match(msg, focus, overlays...)
		})
		for id := range tried {
			if acted[id] != listed[id] {
				t.Errorf("%s: %s listed %v, but its key does not match", st.name, id, listed[id])
			}
		}
		for id := range listed {
			if !tried[id] {
				t.Errorf("%s: %s is listed, but no key reaches it", st.name, id)
			}
		}
	}
}

// listedActions are the actions of both lists of the overview of m.
func listedActions(t *testing.T, state string, keys *kittui.Keymap, m *Model) map[kittui.ActionID]bool {
	t.Helper()
	screen, everywhere := m.overviewLists(keys)
	listed := map[kittui.ActionID]bool{}
	for _, r := range screen {
		listed[r.Action] = true
	}
	for _, id := range everywhere {
		if listed[id] {
			t.Errorf("%s: %s stands in both lists", state, id)
		}
		listed[id] = true
	}
	return listed
}

// actedActions presses every key of the table that match resolves, apart from the moves, in the state st. A listed
// action acts where its key answers at all, any other where it changes more than the toast.
func actedActions(t *testing.T, st commandState, keys *kittui.Keymap, listed map[kittui.ActionID]bool,
	match func(tea.KeyPressMsg) (kittui.ActionID, bool)) (acted, tried map[kittui.ActionID]bool) {
	t.Helper()
	first := map[kittui.ActionID]kittui.ActionID{}
	for _, a := range keys.Actions() {
		if a.SecondWayOf != "" {
			first[a.ID] = a.SecondWayOf
		}
	}
	acted, tried = map[kittui.ActionID]bool{}, map[kittui.ActionID]bool{}
	var m *Model
	for _, a := range keys.Actions() {
		for _, name := range a.DefaultKeys {
			msg, _ := parseKey(name)
			id, found := match(msg)
			if !found || id != a.ID || neverListed(cmp.Or(first[id], id)) {
				continue
			}
			id = cmp.Or(first[id], id)
			tried[id] = true
			if m == nil {
				m = commandModel(t, i18n.English, st)
			}
			changed, answered := keyActs(m, msg)
			acted[id] = acted[id] || listed[id] && answered || !listed[id] && changed
			if answered {
				release(m)
				m = nil
			}
		}
	}
	release(m)
	return acted, tried
}

// neverListed are the moves and the keys that open the overview itself.
func neverListed(id kittui.ActionID) bool {
	return slices.Contains(overviewLeftOut, id) || id == actCommand || id == actMenu
}

// keyActs presses msg and reports whether it changed the screen apart from the toast or started work, and
// whether it changed anything at all.
func keyActs(m *Model, msg tea.KeyPressMsg) (changed, answered bool) {
	before, failure := rendered(m), toldFailure(m)
	_, cmd := m.Update(msg)
	started := ran(m, cmd)
	message := toldNotice(m) != "" || toldResult(m) != "" || toldFailure(m) != failure
	changed = started || rendered(m) != before
	return changed, changed || message
}

// ran runs cmd as drain does and reports whether it yielded a message.
func ran(m *Model, cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	switch msg := cmd().(type) {
	case nil:
		return false
	case tea.BatchMsg:
		got := false
		for _, c := range msg {
			got = ran(m, c) || got
		}
		return got
	default:
		_, next := m.Update(msg)
		ran(m, next)
		return true
	}
}
