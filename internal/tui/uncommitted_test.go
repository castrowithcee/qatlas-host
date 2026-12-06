package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The stack folder with two uncommitted changes of demo-stack and one of mail-relay, and the finding the service
// reports for the first.
func uncommittedBackend() *fakeBackend {
	b := changesBackend()
	b.changes[stackDir] = append(b.changes[stackDir], control.SourceChange{Path: "mail-relay/.env", Kind: control.ChangeModified, Stack: "mail-relay"})
	for i, st := range b.status.Engine.Stacks {
		if st.Name == "demo-stack" || st.Name == "mail-relay" {
			b.status.Engine.Stacks[i].Findings = []control.FindingInfo{{Kind: findingLocalChanges, Detail: "uncommitted changes"}}
		}
	}
	return b
}

// uncommittedModel is the Stacks area on the row of demo-stack, as root or as ada (UID 1000) without root.
func uncommittedModel(t *testing.T, lang i18n.Lang, b *fakeBackend, root bool, width int) (*Model, *fakeRoot) {
	t.Helper()
	m := newTestModel(t, lang, b, width, settingsRows)
	uid := 1000
	if root {
		uid = 0
	}
	m.euid, m.human = func() int { return uid }, func() int { return 1000 }
	f := &fakeRoot{root: root}
	m.root = f.hook()
	selectStack(t, m, "demo-stack")
	return m, f
}

// The finding is the word "uncommitted" in the colour of a warning and counts as no error.
func TestUncommittedFindingIsAWarningWord(t *testing.T) {
	m, _ := uncommittedModel(t, i18n.English, uncommittedBackend(), true, wideWidth)
	var row stackRow
	for _, r := range m.rows {
		if r.name == "demo-stack" {
			row = r
		}
	}
	if !row.uncommitted || row.errors != 0 {
		t.Fatalf("row %+v: want uncommitted and no error", row)
	}
	tones := map[string]kittui.TextStyle{}
	row.warnings = 0
	cell := cells(row, m.text, m.loc, tones)[6]
	if cell != "uncommitted" || tones[cell] != kittui.StyleWarn {
		t.Fatalf("findings cell %q with tone %v", cell, tones[cell])
	}
	row.errors = 1
	tones = map[string]kittui.TextStyle{}
	if cell = cells(row, m.text, m.loc, tones)[6]; !strings.Contains(cell, "uncommitted") || tones[cell] != kittui.StyleFail {
		t.Fatalf("findings cell %q with tone %v, want an error tone", cell, tones[cell])
	}
	head := strings.SplitN(m.render(), "\n", 2)[0]
	if !strings.Contains(head, "uncommitted") {
		t.Fatalf("the header lacks the mark: %q", head)
	}
	clean, _ := uncommittedModel(t, i18n.English, demoBackend(), true, wideWidth)
	if strings.Contains(strings.SplitN(clean.render(), "\n", 2)[0], "uncommitted") {
		t.Fatalf("the header marks changes of a host without any")
	}
}

// = and :changes open the changes of the folder with the file of the stack marked; :diff is the same.
func TestChangesOpenFromAStackRow(t *testing.T) {
	for _, open := range []func(*Model){func(m *Model) { send(m, "N") }, func(m *Model) { runCommand(m, "changes") },
		func(m *Model) { runCommand(m, "diff") }} {
		m, _ := uncommittedModel(t, i18n.English, uncommittedBackend(), true, wideWidth)
		open(m)
		if m.shownChanges() == nil || m.sf.changes.folder.Path != stackDir {
			t.Fatalf("the changes did not open:\n%s", m.render())
		}
		if ch, ok := m.selectedChange(); !ok || ch.Stack != "demo-stack" {
			t.Fatalf("marked %+v", ch)
		}
	}
	m, _ := uncommittedModel(t, i18n.English, uncommittedBackend(), true, wideWidth)
	selectStack(t, m, "mail-relay")
	send(m, "N")
	if ch, _ := m.selectedChange(); ch.Path != "mail-relay/.env" {
		t.Fatalf("the file of the marked stack is not marked: %+v", ch)
	}
	send(m, "esc")
	if m.shownChanges() != nil {
		t.Fatal("esc did not leave the changes for the list")
	}
}

// A row of a folder without changes offers neither key; the keys say so.
func TestChangesAreNotOfferedOnACleanFolder(t *testing.T) {
	m, _ := uncommittedModel(t, i18n.English, demoBackend(), true, wideWidth)
	for _, h := range m.footer() {
		if h.Action == actChanges || h.Action == actCommit {
			t.Fatalf("the footer offers %s on a clean host", h.Action)
		}
	}
	if slices.ContainsFunc(m.stacksBarActions(), func(a kittui.BarAction) bool { return a.Action == actChanges }) {
		t.Fatal("the bar offers the changes on a clean host")
	}
}

// The bar offers the changes on the row of a stack of a folder that has some.
func TestBarOffersChangesOnAStackRow(t *testing.T) {
	m, _ := uncommittedModel(t, i18n.English, uncommittedBackend(), true, wideWidth)
	if !slices.ContainsFunc(m.stacksBarActions(), func(a kittui.BarAction) bool { return a.Action == actChanges }) {
		t.Fatalf("the bar lacks the changes: %+v", m.stacksBarActions())
	}
}

// > and :commit on a stack row ask to commit the folder and name every file, as the question of the view does.
func TestCommitFromAStackRowAsksForTheFolder(t *testing.T) {
	for name, commit := range map[string]func(*Model){"key": func(m *Model) { send(m, "+") }, "command": func(m *Model) { runCommand(m, "commit") }} {
		t.Run(name, func(t *testing.T) {
			b := uncommittedBackend()
			m, _ := uncommittedModel(t, i18n.English, b, true, wideWidth)
			commit(m)
			if m.modal == nil {
				t.Fatalf("no question:\n%s", m.render())
			}
			containsFlat(t, m, "Commit 3 files", envFile, composeFile, "mail-relay/.env")
			if len(b.commits) != 0 {
				t.Fatal("the commit ran before the answer")
			}
			send(m, "y")
			if len(b.commits) != 1 || b.commits[0].Path != stackDir || len(b.commits[0].Files) != 3 {
				t.Fatalf("commits %+v", b.commits)
			}
		})
	}
	sudo, f := uncommittedModel(t, i18n.English, uncommittedBackend(), false, wideWidth)
	send(sudo, "+")
	showsCommand(t, sudo, []string{"source", "commit", "--head", commitA, "--output", "json", "--", stackDir, envFile, composeFile, "mail-relay/.env"})
	if len(commandsOf(f)) != 0 {
		t.Fatal("sudo ran before the answer")
	}
}

// A refusal for uncommitted changes offers the answer that opens the changes: from the service and from the command
// run through sudo, which reports the code on its standard error.
func TestRefusedDeployLeadsToTheChanges(t *testing.T) {
	b := uncommittedBackend()
	b.errs["deploy:demo-stack"] = control.NewError(control.CodeLocalChanges, "the stack has local changes")
	m, _ := uncommittedModel(t, i18n.English, b, true, wideWidth)
	send(m, "a", "y")
	containsFlat(t, m, "the stack has local changes", "show changes")
	send(m, "e")
	if m.shownChanges() == nil || m.sf.changes.folder.Path != stackDir {
		t.Fatalf("the answer did not open the changes:\n%s", m.render())
	}

	sudo, f := uncommittedModel(t, i18n.English, uncommittedBackend(), false, wideWidth)
	f.reports, f.runErr = func([]string) string { return "" }, errors.New("exit status 1")
	f.stderr = "qhost: local-changes: the stack has local changes in the working copy\n"
	send(sudo, "a", "y")
	containsFlat(t, sudo, "show changes")
	send(sudo, "e")
	if sudo.shownChanges() == nil {
		t.Fatalf("the answer of the sudo way did not open the changes:\n%s", sudo.render())
	}

	other, o := uncommittedModel(t, i18n.English, uncommittedBackend(), false, wideWidth)
	o.reports, o.runErr = func([]string) string { return "" }, errors.New("exit status 1")
	o.stderr = "qhost: run-active: a run is under way\n"
	send(other, "a", "y")
	if strings.Contains(flat(other.render()), "show changes") {
		t.Fatalf("another refusal offers the changes:\n%s", other.render())
	}
}

// The refusal of an update names no code; it leads to the changes where the folder has some.
func TestRefusedUpdateLeadsToTheChanges(t *testing.T) {
	b := uncommittedBackend()
	b.updateRuns = map[string]control.StackUpdateRun{"demo-stack": {Name: "demo-stack", Error: "the stack has local changes"}}
	m, _ := uncommittedModel(t, i18n.English, b, true, wideWidth)
	send(m, "u", "y")
	containsFlat(t, m, "refused: the stack has local changes", "N changes")
	send(m, "N")
	if m.shownChanges() == nil {
		t.Fatalf("the answer did not open the changes:\n%s", m.render())
	}
}

// A refused change of settings or of a proposal tells the refusal with the answer, from the service and through sudo.
func TestRefusedSettingLeadsToTheChanges(t *testing.T) {
	for name, err := range map[string]error{"service": control.NewError(control.CodeLocalChanges, "commit or discard them first"),
		"sudo": sudoFailed("commit or discard them first", control.CodeLocalChanges)} {
		t.Run(name, func(t *testing.T) {
			m, _ := uncommittedModel(t, i18n.English, uncommittedBackend(), true, wideWidth)
			m.set.busy = true
			m.settingFailed(settingMsg{gen: m.set.gen, name: "demo-stack", err: err})
			containsFlat(t, m, "Uncommitted changes", "commit or discard them", "show changes")
			send(m, "e")
			if m.shownChanges() == nil {
				t.Fatalf("the answer did not open the changes:\n%s", m.render())
			}
		})
	}
	clean, _ := uncommittedModel(t, i18n.English, demoBackend(), true, wideWidth)
	clean.settingFailed(settingMsg{name: "demo-stack", err: control.NewError(control.CodeLocalChanges, "commit or discard them first")})
	if clean.modal != nil || !strings.Contains(clean.failure, "commit or discard them first") {
		t.Fatalf("a refusal without known changes is not a line: %q", clean.failure)
	}
}

func TestErrorCodeOfSudoAndService(t *testing.T) {
	if got := errorCode(sudoFailed("x", "local-changes")); got != "local-changes" {
		t.Fatalf("code %q", got)
	}
	if got := errorCode(sudoFailed("x", "")); got != "" {
		t.Fatalf("code %q of a failure without one", got)
	}
	if got := errorCode(control.NewError(control.CodeBusy, "x")); got != control.CodeBusy {
		t.Fatalf("code %q", got)
	}
}

// After a write in a stack folder the line says that nothing is committed, with the key that commits.
func TestSavedHintNamesTheCommitKey(t *testing.T) {
	m, _ := uncommittedModel(t, i18n.English, uncommittedBackend(), true, wideWidth)
	m.afterStackWrite(stackDir + "/demo-stack/.env")
	if !strings.Contains(m.result, "Saved, not committed yet. + commits the folder.") {
		t.Fatalf("result %q", m.result)
	}
}

func goldenUncommitted(t *testing.T, prefix string, root bool, setup func(*fakeBackend), act func(*Model)) {
	t.Helper()
	for name, lang := range goldenLangs {
		for size, width := range goldenSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				b := uncommittedBackend()
				if setup != nil {
					setup(b)
				}
				m, _ := uncommittedModel(t, lang, b, root, width)
				if act != nil {
					act(m)
				}
				screen := m.render()
				checkScreen(t, screen, width, settingsRows)
				checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

// The row with the word, the mark of the header and the bar with the changes.
func TestGoldenStacksUncommitted(t *testing.T) {
	goldenUncommitted(t, "stacks.uncommitted", true, nil, nil)
}

func TestGoldenStacksSavedUncommitted(t *testing.T) {
	goldenUncommitted(t, "stacks.saveduncommitted", true, nil, func(m *Model) { m.afterStackWrite(stackDir + "/demo-stack/.env") })
}

func TestGoldenRefusedDeployChanges(t *testing.T) {
	goldenUncommitted(t, "stacks.refused.changes", true, func(b *fakeBackend) {
		b.errs["deploy:demo-stack"] = control.NewError(control.CodeLocalChanges, "the stack has local changes in the working copy and is skipped")
	}, func(m *Model) { send(m, "a", "y") })
}
