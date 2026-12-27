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

// wantChangesPage fails unless Deployment > Changes shows with the stack marked and ticked.
func wantChangesPage(t *testing.T, m *Model, stack string) {
	t.Helper()
	if g, _, ok := m.selectedChangeRow(); m.area != areaChanges || !ok || !slices.Equal(g.Stacks, []string{stack}) {
		t.Fatalf("the changes of %s did not open:\n%s", stack, m.render())
	}
	wantTicked(t, m, stack)
}

// The key and :changes open Deployment > Changes with the stack marked and ticked; :diff is the same.
func TestChangesOpenFromAStackRow(t *testing.T) {
	for _, open := range []func(*Model){func(m *Model) { send(m, "N") }, func(m *Model) { runCommand(m, "changes") },
		func(m *Model) { runCommand(m, "diff") }} {
		m, _ := uncommittedModel(t, i18n.English, uncommittedBackend(), true, wideWidth)
		open(m)
		wantChangesPage(t, m, "demo-stack")
	}
	m, _ := uncommittedModel(t, i18n.English, uncommittedBackend(), true, wideWidth)
	selectStack(t, m, "mail-relay")
	send(m, "N")
	wantChangesPage(t, m, "mail-relay")
}

// A row of a folder without changes offers neither key; the keys say so.
func TestChangesAreNotOfferedOnACleanFolder(t *testing.T) {
	m, _ := uncommittedModel(t, i18n.English, demoBackend(), true, wideWidth)
	for _, h := range m.footerHints() {
		if h.Action == actChanges || h.Action == actCommit {
			t.Fatalf("the footer offers %s on a clean host", h.Action)
		}
	}
	if slices.ContainsFunc(m.stacksButtons(), func(a kittui.Hint) bool { return a.Action == actChanges }) {
		t.Fatal("the footer offers the changes on a clean host")
	}
}

// The bar offers the changes on the row of a stack of a folder that has some.
func TestFooterOffersChangesOnAStackRow(t *testing.T) {
	m, _ := uncommittedModel(t, i18n.English, uncommittedBackend(), true, wideWidth)
	if !slices.ContainsFunc(m.stacksButtons(), func(a kittui.Hint) bool { return a.Action == actChanges }) {
		t.Fatalf("the footer lacks the changes: %+v", m.stacksButtons())
	}
}

// The key and :commit on a stack row ask to commit that stack alone, with its files and the one command, also as root.
func TestCommitFromAStackRowAsksForTheStack(t *testing.T) {
	for name, commit := range map[string]func(*Model){"key": func(m *Model) { send(m, "+") }, "command": func(m *Model) { runCommand(m, "commit") }} {
		t.Run(name, func(t *testing.T) {
			b := uncommittedBackend()
			m, f := uncommittedModel(t, i18n.English, b, true, wideWidth)
			commit(m)
			if m.modal == nil {
				t.Fatalf("no question:\n%s", m.render())
			}
			containsFlat(t, m, "Commit demo-stack and roll it out?", envFile, composeFile)
			if strings.Contains(m.render(), "mail-relay/.env") || len(f.bgs) != 0 {
				t.Fatalf("another stack goes along, or something ran before the answer:\n%s", m.render())
			}
			send(m, "y")
			got := commandsOf(f)
			if len(b.commits) != 0 || len(got) != 1 || !strings.HasPrefix(got[0][len(got[0])-1], stackDir+":demo-stack@") {
				t.Fatalf("commits %+v, commands %q", b.commits, got)
			}
		})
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
	wantChangesPage(t, m, "demo-stack")

	sudo, f := uncommittedModel(t, i18n.English, uncommittedBackend(), false, wideWidth)
	f.reports, f.runErr = func([]string) string { return "" }, errors.New("exit status 1")
	f.stderr = "qhost: local-changes: the stack has local changes in the working copy\n"
	send(sudo, "a", "y")
	containsFlat(t, sudo, "show changes")
	send(sudo, "e")
	wantChangesPage(t, sudo, "demo-stack")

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
	containsFlat(t, m, "refused: the stack has local changes", "changes")
	send(m, "N")
	wantChangesPage(t, m, "demo-stack")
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
			wantChangesPage(t, m, "demo-stack")
		})
	}
	clean, _ := uncommittedModel(t, i18n.English, demoBackend(), true, wideWidth)
	clean.settingFailed(settingMsg{name: "demo-stack", err: control.NewError(control.CodeLocalChanges, "commit or discard them first")})
	if clean.modal != nil || !strings.Contains(toldFailure(clean), "commit or discard them first") {
		t.Fatalf("a refusal without known changes is not a line: %q", toldFailure(clean))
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
	if !strings.Contains(toldResult(m), "Saved, not committed yet. + commits the folder.") {
		t.Fatalf("result %q", toldResult(m))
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

// The row with the word, the mark of the header and the footer with the changes.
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
