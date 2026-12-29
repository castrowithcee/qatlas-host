package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// chgGroup is a group of modified files, ready unless reason is set.
func chgGroup(reason string, stacks []string, files ...string) control.SourceChangeGroup {
	g := control.SourceChangeGroup{Stacks: stacks, Ready: reason == "", Reason: reason}
	if reason != "" {
		g.Detail = "invented detail of " + reason
	}
	for _, f := range files {
		g.Files = append(g.Files, control.SourceChange{Path: f, Kind: control.ChangeModified})
	}
	g.State = stateOfFiles(g.Files)
	return g
}

// pageBackend is a host with two stack folders: two stacks that are ready, two that share a file, one with an active
// run and files without a stack in the first, and a folder that cannot be read beside it.
func pageBackend() *fakeBackend {
	b := uncommittedBackend()
	b.allChanges = map[string]control.SourceChangesAllResult{control.EngineSystem: {Folders: []control.SourceFolderChanges{
		{ID: "srv-stacks-example", Path: stackDir, Groups: []control.SourceChangeGroup{
			chgGroup("", []string{"demo-stack"}, envFile, composeFile),
			chgGroup("", []string{"mail-relay"}, "mail-relay/.env"),
			chgGroup("", []string{"shop", "shop-worker"}, "shared/app.env"),
			chgGroup(control.ChangesHeldRun, []string{"wiki"}, "wiki/.env"),
			chgGroup("", []string{}, "README.md")}},
		{ID: "srv-local-example", Path: localDir, Error: "cannot open the repository", Groups: []control.SourceChangeGroup{}}}}}
	return b
}

// pageModel shows Deployment > Changes, as root or as ada (UID 1000) without root.
func pageModel(t *testing.T, lang i18n.Lang, b *fakeBackend, root bool, width, rows int) (*Model, *fakeRoot) {
	t.Helper()
	m := newTestModel(t, lang, b, width, rows)
	uid := 1000
	if root {
		uid = 0
	}
	m.euid, m.human = func() int { return uid }, func() int { return 1000 }
	f := &fakeRoot{root: root}
	m.root = f.hook()
	send(m, "go:changes")
	return m, f
}

// markChange marks the row of the group with the stack, or of the files without one for an empty stack.
func markChange(t *testing.T, m *Model, stack string) {
	t.Helper()
	for _, g := range m.chg.groups {
		if stack == "" && len(g.Stacks) == 0 || slices.Contains(g.Stacks, stack) {
			if m.chg.list.Select(groupRowID(g)) {
				m.render()
				return
			}
		}
	}
	t.Fatalf("no row for %q:\n%s", stack, m.render())
}

// tickedNames are the ticked groups in the order of the list.
func tickedNames(m *Model) []string {
	var out []string
	for _, g := range m.chg.groups {
		if _, ok := m.chg.ticked[g.key()]; ok {
			out = append(out, m.groupName(g))
		}
	}
	return out
}

func wantTicked(t *testing.T, m *Model, want ...string) {
	t.Helper()
	if got := tickedNames(m); !slices.Equal(got, want) {
		t.Fatalf("ticked %q, want %q:\n%s", got, want, m.render())
	}
	// The boxes of the list say the same.
	for _, id := range m.chg.list.Ticked() {
		if _, ok := m.chg.ticked[m.chg.groups[m.chg.rows[id].group].key()]; !ok {
			t.Fatalf("the list ticks %s, which is not chosen", id)
		}
	}
}

func TestChangesPageListsEveryGroupWithItsState(t *testing.T) {
	m, _ := pageModel(t, i18n.English, pageBackend(), false, wideWidth, 40)
	contains(t, m, "demo-stack", "mail-relay", "shop, shop-worker", "Other files", "ready", "run under way", stackDir,
		"The changes of "+localDir+" could not be read: cannot open the repository")
	markChange(t, m, "wiki")
	contains(t, m, "invented detail of run-active", "N opens the folder")
	for reason, word := range map[string]string{control.ChangesHeldConflict: "conflict open", control.ChangesHeldUnreadable: "does not load",
		control.ChangesHeldNotRegular: "no regular file", control.ChangesHeldSecret: "looks like a secret", control.ChangesHeldTooMany: "too many files"} {
		if got := m.changeState(changeGroup{SourceChangeGroup: chgGroup(reason, nil)}); got != word {
			t.Errorf("%s reads %q, want %q", reason, got, word)
		}
	}
}

func TestChangesPageTicksWholeGroupsThatAreReady(t *testing.T) {
	m, _ := pageModel(t, i18n.English, pageBackend(), false, wideWidth, 40)
	markChange(t, m, "shop")
	send(m, "space")
	wantTicked(t, m, "shop, shop-worker")
	markChange(t, m, "wiki")
	send(m, "space")
	wantTicked(t, m, "shop, shop-worker")
	if !strings.Contains(toldNotice(m), "wiki cannot be ticked: run under way") {
		t.Fatalf("notice %q", toldNotice(m))
	}
	markChange(t, m, "")
	send(m, "space")
	wantTicked(t, m, "shop, shop-worker", "Other files")
	send(m, "space")
	wantTicked(t, m, "shop, shop-worker")
	send(m, "a")
	wantTicked(t, m, "demo-stack", "mail-relay", "shop, shop-worker", "Other files")
	// A tick on a file stands for its whole group.
	markChange(t, m, "demo-stack")
	send(m, "enter", "down", "space")
	wantTicked(t, m, "mail-relay", "shop, shop-worker", "Other files")
}

func TestChangesPageTicksByClick(t *testing.T) {
	m, _ := pageModel(t, i18n.English, pageBackend(), false, wideWidth, 40)
	m.mouseOn = true
	clickOn(t, m, "[ ] ▸ mail-relay")
	wantTicked(t, m, "mail-relay")
	clickOn(t, m, "[ ] ▸ wiki")
	wantTicked(t, m, "mail-relay")
}

func TestChangesPageKeepsATickWhileTheStateIsTheSame(t *testing.T) {
	b := pageBackend()
	m, _ := pageModel(t, i18n.English, b, false, wideWidth, 40)
	send(m, "a", "R")
	wantTicked(t, m, "demo-stack", "mail-relay", "shop, shop-worker", "Other files")
	folder := b.allChanges[control.EngineSystem].Folders[0]
	folder.Groups[0].State = stateOfFiles(nil)
	folder.Groups[1] = chgGroup(control.ChangesHeldUnreadable, []string{"mail-relay"}, "mail-relay/.env")
	b.allChanges[control.EngineSystem].Folders[0].Groups = slices.Delete(folder.Groups, 4, 5)
	// A refresh of the service reads the page again too.
	drain(m, m.reload())
	wantTicked(t, m, "shop, shop-worker")
	if !strings.Contains(toldNotice(m), "no longer ticked: demo-stack, mail-relay") {
		t.Fatalf("notice %q", toldNotice(m))
	}
}

func TestChangesPageOpensFilesAndDiffs(t *testing.T) {
	b := pageBackend()
	m, f := pageModel(t, i18n.English, b, false, wideWidth, 40)
	f.reports = func([]string) string {
		return jsonOf(t, control.SourceDiffResult{Path: stackDir, File: envFile, Diff: envDiff})
	}
	markChange(t, m, "demo-stack")
	send(m, "enter")
	contains(t, m, envFile, composeFile, "modified")
	send(m, "down", "enter")
	showsCommand(t, m, []string{"source", "diff", "--output", "json", "--", stackDir, envFile})
	send(m, "y")
	contains(t, m, "+APP_VERSION=1.5.0")
	send(m, "esc")
	if m.chg.diff != nil || m.area != areaChanges {
		t.Fatalf("esc did not lead back to the list:\n%s", m.render())
	}
	markChange(t, m, "demo-stack")
	send(m, "enter")
	if strings.Contains(m.render(), composeFile) {
		t.Fatalf("the files are still shown:\n%s", m.render())
	}
}

// A search takes text, and esc clears it before it leads up.
func TestChangesPageSearches(t *testing.T) {
	m, _ := pageModel(t, i18n.English, pageBackend(), false, wideWidth, 40)
	send(m, "/", "m", "a", "i", "l", "enter")
	if got := m.chg.list.Shown(); len(got) != 1 {
		t.Fatalf("shown %v", got)
	}
	send(m, "esc")
	if got := m.chg.list.Shown(); len(got) != 5 || m.focus() != kittui.ZoneRows {
		t.Fatalf("shown %v, focus %s", got, m.focus())
	}
	send(m, "esc")
	if m.focus() != kittui.ZoneSidebar {
		t.Fatalf("focus %s", m.focus())
	}
}

// Every engine is asked; one that does not answer is named and hides no other.
func TestChangesPageReadsEveryEngine(t *testing.T) {
	b := pageBackend()
	b.engines = []string{control.EngineSystem, aliceEngine}
	b.allChanges[aliceEngine] = control.SourceChangesAllResult{Truncated: true, Folders: []control.SourceFolderChanges{
		{ID: "home", Path: "/home/alice/stacks", Groups: []control.SourceChangeGroup{chgGroup("", []string{"demo-stack"}, "demo-stack/.env")}}}}
	m, f := pageModel(t, i18n.English, b, false, pageWidth, 40)
	contains(t, m, aliceEngine, "/home/alice/stacks", "The list is cut")
	send(m, "a", "+")
	send(m, "y")
	args := commandsOf(f)[0]
	if !slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "/home/alice/stacks:demo-stack@") }) ||
		!slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, stackDir+":demo-stack@") }) || slices.Contains(args, "--engine") {
		t.Fatalf("one command does not take the groups of both engines: %v", args)
	}
	b.errs["sourcechangesall:"+aliceEngine] = control.NewError(control.CodeInternal, "invented failure")
	send(m, "R")
	contains(t, m, "engine "+aliceEngine+" was not checked", "mail-relay")
	// What could not be read keeps its tick for the next read, and is not committed meanwhile.
	if len(m.chg.ticked) != 5 || len(m.chosenChanges()) != 4 {
		t.Fatalf("ticked %v, chosen %d", m.chg.ticked, len(m.chosenChanges()))
	}
	b.errs["sourcechangesall:"+control.EngineSystem] = control.NewError(control.CodeInternal, "invented failure")
	send(m, "R")
	contains(t, m, "invented failure")
}

// Every way from a stack leads to the page with the stack marked and ticked; the row of a folder keeps its view.
func TestWaysToTheChangesPage(t *testing.T) {
	onPage := func(t *testing.T, m *Model, ticked ...string) {
		t.Helper()
		if m.area != areaChanges || m.tabArea() != areaDeployment {
			t.Fatalf("shows %s:\n%s", m.area, m.render())
		}
		wantTicked(t, m, ticked...)
	}
	for name, open := range map[string]func(*Model){"key": func(m *Model) { send(m, "N") }, "command": func(m *Model) { runCommand(m, "changes") }} {
		t.Run(name, func(t *testing.T) {
			m, _ := uncommittedModel(t, i18n.English, pageBackend(), true, wideWidth)
			open(m)
			onPage(t, m, "demo-stack")
			if g, _, ok := m.selectedChangeRow(); !ok || !slices.Equal(g.Stacks, []string{"demo-stack"}) {
				t.Fatalf("marked %+v", g)
			}
		})
	}
	m, _ := uncommittedModel(t, i18n.English, pageBackend(), true, wideWidth)
	runCommand(m, "deployment changes")
	onPage(t, m)
	b := pageBackend()
	b.allChanges[control.EngineSystem].Folders[0].Groups[0] = chgGroup(control.ChangesHeldUnreadable, []string{"demo-stack"}, envFile)
	held, _ := uncommittedModel(t, i18n.English, b, true, wideWidth)
	send(held, "+")
	onPage(t, held)
	if held.modal != nil || !strings.Contains(toldNotice(held), "demo-stack cannot be ticked: does not load") {
		t.Fatalf("a stack that is not ready: notice %q", toldNotice(held))
	}
	send(held, "go:stacks")
	onFolder(t, held, stackDir)
	send(held, "N")
	if held.shownChanges() == nil {
		t.Fatalf("the row of the folder did not open its view:\n%s", held.render())
	}
}

// The folder of a group opens from the page, for what is settled only there, and esc leads back.
func TestChangesPageOpensTheFolderAndComesBack(t *testing.T) {
	m, _ := pageModel(t, i18n.English, pageBackend(), false, wideWidth, 40)
	markChange(t, m, "mail-relay")
	send(m, "N")
	if c := m.shownChanges(); c == nil || c.folder.Path != stackDir {
		t.Fatalf("the folder did not open:\n%s", m.render())
	}
	if ch, _ := m.selectedChange(); ch.Stack != "mail-relay" {
		t.Fatalf("marked %+v", ch)
	}
	send(m, "esc")
	if m.area != areaChanges {
		t.Fatalf("esc led to %s", m.area)
	}
}

// The page and its command go with the area Deployment.
func TestHiddenDeploymentHidesTheChangesPage(t *testing.T) {
	d := instanceDeploy()
	d.hidden = true
	m, _ := deployModel(t, i18n.English, d, 1000, wideWidth, goldenRows, true)
	for _, c := range m.commands() {
		if c.Area == areaDeployment {
			t.Fatalf("the command %q is offered", c.Name)
		}
	}
	if !m.areaHidden(areaChanges) {
		t.Fatal("the page is not part of Deployment")
	}
}

func TestChangesPageWithoutChanges(t *testing.T) {
	b := demoBackend()
	m, _ := pageModel(t, i18n.English, b, false, wideWidth, 40)
	contains(t, m, "No uncommitted changes.")
	send(m, "a", "+", "N")
	if m.modal != nil || m.area != areaChanges {
		t.Fatalf("a key acted on nothing:\n%s", m.render())
	}
}
