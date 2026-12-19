package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func folderModel(t *testing.T, b *fakeBackend) *Model {
	t.Helper()
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	m.mouseOn = true
	m.render()
	return m
}

// Every bound folder has its row, with stacks or without, with one folder and with several.
func TestEveryFolderHasItsGroupRow(t *testing.T) {
	for name, c := range map[string]struct {
		b       func() *fakeBackend
		folders []string
	}{
		"one":      {oneFolderBackend, []string{stackDir}},
		"two":      {twoFoldersBackend, []string{stackDir, localDir}},
		"an empty": {threeFoldersBackend, []string{stackDir, localDir, "/srv/empty-example"}},
		"only an empty one": {func() *fakeBackend {
			b := threeFoldersBackend()
			b.status.Engine.Stacks, b.stacks.Stacks = nil, nil
			return b
		}, []string{stackDir, localDir, "/srv/empty-example"}},
	} {
		t.Run(name, func(t *testing.T) {
			m := folderModel(t, c.b())
			for _, dir := range c.folders {
				onFolder(t, m, dir)
				f, ok := m.selectedFolder()
				if !ok || f.Path != dir {
					t.Fatalf("marked %q, want %q", f.Path, dir)
				}
				contains(t, m, dir)
			}
		})
	}
}

func TestAGroupRowShowsTheKindAndThePollOrItsFailure(t *testing.T) {
	m := folderModel(t, twoFoldersBackend())
	contains(t, m, "clone", "poll failed: cannot reach", "local", "polled 2026-10-30 14:25")
}

func TestTheDetailOfTheMarkedFolderStandsBelowTheList(t *testing.T) {
	m := folderModel(t, twoFoldersBackend())
	if strings.Contains(m.render(), "address: "+repoURL) {
		t.Fatal("the detail shows without a marked folder")
	}
	onFolder(t, m, stackDir)
	contains(t, m, "address: "+repoURL, "last poll: ", "poll failed: cannot reach git.example.test: connection refused")
	send(m, "down")
	if strings.Contains(m.render(), "address: "+repoURL) {
		t.Fatal("the detail stays on a stack row")
	}
}

func TestFolderKeysActOnTheMarkedFolderAndNotOnAStack(t *testing.T) {
	b := foldersBackend()
	m := folderModel(t, b)
	// The first row marked is a stack.
	if _, ok := m.selectedFolder(); ok {
		t.Fatal("a folder is marked at the start")
	}
	send(m, "F", "d", "e")
	if m.modal != nil || m.set.keyOpen || len(b.actions()) != 0 {
		t.Fatalf("a folder key acted on a stack: calls %v", b.actions())
	}
	if hints := hintLabels(m); slices.ContainsFunc(hints, func(h string) bool { return strings.HasPrefix(h, "fetch") || h == "release" || h == "deploy key" }) {
		t.Fatalf("the key line offers folder keys on a stack: %v", hints)
	}
	onFolder(t, m, stackDir)
	hints := hintLabels(m)
	for _, want := range []string{"fetch now", "deploy key", "release", "add"} {
		if !slices.Contains(hints, want) {
			t.Fatalf("the key line lacks %q on a folder: %v", want, hints)
		}
	}
	send(m, "d")
	contains(t, m, "Release the stack folder "+stackDir)
	send(m, "y")
	if !slices.Equal(b.removes, []string{stackDir}) {
		t.Fatalf("released %v", b.removes)
	}
}

func TestALocalFolderOffersNeitherFetchNorKey(t *testing.T) {
	b := foldersBackend()
	m := folderModel(t, b)
	onFolder(t, m, localDir)
	hints := hintLabels(m)
	if slices.Contains(hints, "fetch now") || slices.Contains(hints, "deploy key") || !slices.Contains(hints, "release") {
		t.Fatalf("hints %v", hints)
	}
	send(m, "e")
	if m.set.keyOpen {
		t.Fatal("a local folder opened the key view")
	}
	contains(t, m, "A local stack folder has no deploy key.")
}

func TestAddOpensTheFormFromTheEmptyAndFromTheFilledList(t *testing.T) {
	for name, b := range map[string]*fakeBackend{"empty": emptyHost(), "filled": settingsBackend(), "folders": foldersBackend()} {
		t.Run(name, func(t *testing.T) {
			m := folderModel(t, b)
			send(m, "n")
			if m.set.form == nil || m.set.form.kind != formFolder {
				t.Fatal("n did not open the form to add a folder")
			}
			contains(t, m, "Add a stack folder")
			send(m, "esc")
			if m.set.form != nil {
				t.Fatal("esc left the form open")
			}
		})
	}
}

func emptyHost() *fakeBackend {
	b := settingsBackend()
	b.status.Engine.Stacks, b.stacks.Stacks = nil, nil
	b.check, b.updates = control.StacksCheckResult{}, control.UpdatesResult{}
	return b
}

func TestWithoutFolderStacksLeadsToAdding(t *testing.T) {
	m := folderModel(t, emptyHost())
	contains(t, m, "No stack folders yet.", "n adds one", "sudo qhost source add <path>")
	x, y := cellOf(t, m, "No stack folders yet.")
	clickAt(m, x, y)
	if m.set.form == nil || m.set.form.kind != formFolder {
		t.Fatal("a click on the text did not open the form like the key")
	}
}

func TestAClickOnAFolderRowMarksItAndTheKeysOfTheLineAct(t *testing.T) {
	b := foldersBackend()
	m := folderModel(t, b)
	x, y := cellOf(t, m, localDir)
	clickAt(m, x, y)
	if f, ok := m.selectedFolder(); !ok || f.Path != localDir {
		t.Fatalf("marked %q (%v)", f.Path, ok)
	}
	x, y = cellOf(t, m, "release")
	clickAt(m, x, y)
	contains(t, m, "Release the stack folder "+localDir)
	send(m, "n")
	x, y = cellOf(t, m, "n add")
	clickAt(m, x, y)
	if m.set.form == nil || m.set.form.kind != formFolder {
		t.Fatal("a click on the key to add did not open the form")
	}
}

func TestTheMarkStaysOnTheFolderPathWhenTheListChanges(t *testing.T) {
	b := threeFoldersBackend()
	m := folderModel(t, b)
	onFolder(t, m, localDir)
	// A folder appears above the marked one and a stack below it goes away.
	b.status.Engine.Sources = append([]control.SourceStatus{{ID: "srv-a-example", Path: "/srv/a-example", Kind: control.SourceKindLocal}},
		b.status.Engine.Sources...)
	b.status.Engine.Stacks = b.status.Engine.Stacks[:len(b.status.Engine.Stacks)-1]
	load(t, m)
	if f, ok := m.selectedFolder(); !ok || f.Path != localDir {
		t.Fatalf("marked %q (%v) after the reload", f.Path, ok)
	}
	// A question names the path it was opened for, whatever the list does afterwards.
	send(m, "d")
	contains(t, m, "Release the stack folder "+localDir)
	b.status.Engine.Sources = b.status.Engine.Sources[1:]
	load(t, m)
	send(m, "y")
	if !slices.Equal(b.removes, []string{localDir}) {
		t.Fatalf("released %v", b.removes)
	}
}

func TestUpOnTheFirstFolderRowLeadsToTheSubtabLine(t *testing.T) {
	m := folderModel(t, threeFoldersBackend())
	send(m, "home")
	if _, ok := m.selectedFolder(); !ok {
		t.Fatal("the first row is no folder")
	}
	wantZone(t, m, kittui.ZoneRows)
	send(m, "up")
	wantZone(t, m, kittui.ZoneSubtabs)
	// Esc in the folder rows leads there too.
	send(m, "down", "esc")
	wantZone(t, m, kittui.ZoneSubtabs)
}

func TestTheKeyViewBelongsToTheStacksAreaAndLeavesWithEsc(t *testing.T) {
	m := folderModel(t, keyBackend())
	send(m, toKey...)
	if m.area != areaStacks || !m.set.keyOpen {
		t.Fatalf("area %s, key view %v", m.area, m.set.keyOpen)
	}
	contains(t, m, "Deploy key", "stack folder: "+stackDir, "No deploy key yet")
	send(m, "esc")
	if m.set.keyOpen {
		t.Fatal("esc left the key view open")
	}
	// The folder row is the first row, so up leads on to the tab line.
	if _, ok := m.selectedFolder(); !ok {
		t.Fatal("the marked row is no longer the folder")
	}
	send(m, "up")
	wantZone(t, m, kittui.ZoneTabs)
}

// hintLabels are the labels of the key line, the ones a click can take.
func hintLabels(m *Model) []string {
	var out []string
	for _, h := range m.footerHints() {
		out = append(out, m.text.Lookup(h.Label))
	}
	return out
}

func hintActions(hints []kittui.Hint) []kittui.ActionID {
	var out []kittui.ActionID
	for _, h := range hints {
		out = append(out, h.Action)
	}
	return out
}

// On a folder row the footer, the help and the command line name what acts there: the tick always, update and
// deploy with ticked stacks, and without them only the check of all among the stack actions.
func TestFolderRowHintsNameWhatActs(t *testing.T) {
	stackOnly := []kittui.ActionID{actPause, actUnpause, actPin, actUnpin, actCheck, actStackStart, actStackStop,
		actStackRestart, actResume}
	for _, c := range []struct {
		state             commandState
		ticked, stackRow  bool
		footerUD, helpAll bool
	}{
		{commandState{"unticked folder", foldersBackend, []string{"up"}, false}, false, false, false, false},
		{commandState{"ticked folder", foldersBackend, []string{"up", "space"}, false}, true, false, true, true},
		{commandState{"stacks", foldersBackend, []string{"down"}, false}, false, true, true, true},
	} {
		t.Run(c.state.name, func(t *testing.T) {
			m := commandModel(t, i18n.English, c.state)
			_, onFolder := m.selectedFolder()
			if onFolder == c.stackRow {
				t.Fatalf("on a folder row: %v", onFolder)
			}
			if got := len(m.tickedStacks()) > 0; got != c.ticked && !c.stackRow {
				t.Fatalf("ticked stacks: %v", got)
			}
			footer := hintActions(m.footerHints())
			if !slices.Contains(footer, actToggle) {
				t.Errorf("the footer lacks the tick: %v", footer)
			}
			for _, id := range []kittui.ActionID{actUpdate, actDeploy} {
				if slices.Contains(footer, id) != c.footerUD {
					t.Errorf("footer %v: %s want %v", footer, id, c.footerUD)
				}
			}
			for name, hints := range map[string][]kittui.Hint{"help": m.helpScreen(), "command line": m.commandHints()} {
				got := hintActions(hints)
				if !slices.Contains(got, actCheckAll) {
					t.Errorf("%s lacks the check of all", name)
				}
				for _, id := range stackOnly {
					if slices.Contains(got, id) != c.helpAll {
						t.Errorf("%s: %s want %v", name, id, c.helpAll)
					}
				}
			}
		})
	}
}

// folderKeyReaches presses msg on a fresh model of st and reports whether it reaches the stacks: the screen changes or
// the action answers, even with a refusal of its own (a stack that cannot be resumed), but not with "choose a stack".
func folderKeyReaches(t *testing.T, st commandState, msg tea.KeyPressMsg) bool {
	t.Helper()
	m := commandModel(t, i18n.English, st)
	defer release(m)
	before := rendered(m)
	_, cmd := m.Update(msg)
	started := ran(m, cmd)
	none := m.text.Lookup(textActionNoStack)
	if strings.Contains(m.notice, none) || strings.Contains(m.failure, none) {
		return false
	}
	return started || m.notice != "" || rendered(m) != before
}

// namedActions are the actions of the hints.
func namedActions(sets ...[]kittui.Hint) map[kittui.ActionID]bool {
	out := map[kittui.ActionID]bool{}
	for _, hints := range sets {
		for _, id := range hintActions(hints) {
			out[id] = true
		}
	}
	return out
}

// folderOwn are the keys of the folder itself: their hints depend on the kind and state of the folder (a remote, an
// unsafe .git, a followed branch) and they answer, or refuse with a message, on any folder. They are not stack
// actions, so the folder hints are not the subject of TestFolderRowHintsMatchWhatActs.
var folderOwn = map[kittui.ActionID]bool{
	actRemote: true, actSecure: true, actChanges: true, actCommit: true, actFollow: true, actMerge: true,
}

// On a folder row every stack action the help or the command line names acts when its key is pressed, and every key
// of the Stacks page that acts there is named by the footer or the help.
func TestFolderRowHintsMatchWhatActs(t *testing.T) {
	saveInto(t)
	saveDiagnoseTo(t, nil)
	for _, st := range []commandState{
		{"unticked folder", foldersBackend, []string{"up"}, false},
		{"ticked folder", foldersBackend, []string{"up", "space"}, false},
	} {
		probe := commandModel(t, i18n.English, st)
		if _, ok := probe.selectedFolder(); !ok {
			t.Fatalf("%s: not on a folder row", st.name)
		}
		helped := namedActions(probe.helpScreen(), probe.commandHints())
		named := namedActions(probe.footerHints(), probe.helpScreen(), probe.commandHints())
		focus, keys, all := probe.input(), probe.pageKeys(), probe.keys.Actions()
		release(probe)
		for _, a := range all {
			if folderOwn[a.ID] || a.ID != actToggle && !slices.Contains(actionPages[a.ID], onStacks) {
				continue
			}
			for _, name := range a.DefaultKeys {
				msg, _ := parseKey(name)
				if id, ok := keys.Match(msg, focus); !ok || id != a.ID {
					continue
				}
				acts := folderKeyReaches(t, st, msg)
				if helped[a.ID] && a.ID != actToggle && !acts {
					t.Errorf("%s: %s is named by the help, but %q does not act", st.name, a.ID, name)
				}
				if acts && !named[a.ID] {
					t.Errorf("%s: %q of %s acts, but no footer or help names it", st.name, name, a.ID)
				}
			}
		}
	}
}
