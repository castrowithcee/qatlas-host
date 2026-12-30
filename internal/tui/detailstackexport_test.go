package tui

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

const exportPassphrase = "abcd-efgh-ijkl-mnop-qrst-uvwx-yz23-4567"

// stackExportModel is the detail of a stack, run as the user ada without root, whose move check says res. made counts the
// passphrases that were made.
func stackExportModel(t *testing.T, lang i18n.Lang, res control.StackMoveCheckResult) (m *Model, f *fakeRoot, made *int) {
	t.Helper()
	t.Setenv("HOME", "/home/ada")
	made = new(int)
	old := newStackPassphrase
	newStackPassphrase = func() (string, error) { *made++; return exportPassphrase, nil }
	t.Cleanup(func() { newStackPassphrase = old })
	m = newTestModel(t, lang, moveCheckBackend(res, nil)(), wideWidth, 80)
	m.euid = func() int { return 1000 }
	f = &fakeRoot{report: appliedReport(hostchange.ActionStackExport)}
	m.root = f.hook()
	send(m, "enter", "Q")
	return m, f, made
}

func TestDetailStackExportWalksFromTheFormToTheAction(t *testing.T) {
	m, f, made := stackExportModel(t, i18n.English, control.StackMoveCheckResult{})
	if screen := flat(m.render()); !strings.Contains(screen, "/home/ada/demo-stack.tar.age") || !strings.Contains(screen, "Stop the stack (recommended)") {
		t.Fatalf("the form lacks its suggestion or choice:\n%s", screen)
	}
	send(m, "ctrl+s")
	if screen := m.render(); *made != 1 || !strings.Contains(screen, exportPassphrase) || !strings.Contains(flat(screen), "Save this passphrase now") {
		t.Fatalf("the passphrase is not shown once:\n%s", screen)
	}
	send(m, seq(typed("zzzz"), keys("ctrl+s"))...)
	if m.modal != nil || len(f.reqs) != 0 || !strings.Contains(flat(m.render()), "not the last group of the passphrase") {
		t.Fatalf("a wrong group went on:\n%s", m.render())
	}
	for range 4 {
		send(m, "backspace")
	}
	send(m, seq(typed(backuptarget.ConfirmPart(exportPassphrase)), keys("ctrl+s"))...)
	if screen := flat(m.render()); m.modal == nil || m.set.form != nil || strings.Contains(screen, exportPassphrase) || !strings.Contains(screen, "stays stopped afterwards") {
		t.Fatalf("no question without the passphrase:\n%s", screen)
	}
	send(m, "y")
	checkStackExportRun(t, m, f)
}

// checkStackExportRun checks the run of the export: its arguments, the confirmed passphrase on standard input only, the
// input overwritten afterwards and a result without the passphrase.
func checkStackExportRun(t *testing.T, m *Model, f *fakeRoot) {
	t.Helper()
	want := []string{"-n", "qhost-fake", "host", "apply", "--confirm", "--output", "json", "--", hostchange.ActionStackExport, "demo-stack", "/home/ada/demo-stack.tar.age"}
	if len(f.bgs) != 1 || !slices.Equal(f.bgs[0].Args[1:], want) {
		t.Fatalf("runs %v, want one with %q", f.bgs, want)
	}
	var in hostchange.StackExportInput
	if err := json.Unmarshal(f.stdins[0], &in); err != nil || in.Passphrase != exportPassphrase || in.Confirm != backuptarget.ConfirmPart(exportPassphrase) {
		t.Fatalf("the standard input does not carry the confirmed passphrase: %v", err)
	}
	for _, req := range f.reqs {
		if bytes.ContainsFunc(req.Secret, func(r rune) bool { return r != 0 }) {
			t.Fatal("the input was not overwritten after the run")
		}
	}
	screen := flat(m.render())
	for _, w := range []string{"Done: Export the stack demo-stack", "belongs", "other host now", "stays", "stopped: start it again", "sudo qhost stack start"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the result lacks %q:\n%s", w, screen)
		}
	}
	if strings.Contains(screen, exportPassphrase) {
		t.Fatalf("the result shows the passphrase:\n%s", screen)
	}
}

func TestDetailStackExportCanKeepTheStackRunning(t *testing.T) {
	m, f, _ := stackExportModel(t, i18n.German, control.StackMoveCheckResult{})
	send(m, seq(keys("tab", "pick:next", "ctrl+s"), typed(backuptarget.ConfirmPart(exportPassphrase)), keys("ctrl+s"))...)
	if screen := flat(m.render()); m.modal == nil || !strings.Contains(screen, "läuft") && strings.Contains(screen, "Weiter") {
		t.Fatalf("the question does not say the stack keeps running:\n%s", screen)
	}
	send(m, "y")
	args := f.lastArgs(t)
	if got := args[len(args)-3:]; !slices.Equal(got, []string{"demo-stack", "/home/ada/demo-stack.tar.age", hostchange.StackExportKeepRunning}) {
		t.Fatalf("arguments %q", args)
	}
	if screen := flat(m.render()); !strings.Contains(screen, "lief") && strings.Contains(screen, "Weiter") {
		t.Fatalf("the result lacks its note:\n%s", screen)
	}
}

func TestDetailStackExportAnswersNoToTheQuestionWithoutRunning(t *testing.T) {
	m, f, _ := stackExportModel(t, i18n.English, control.StackMoveCheckResult{})
	send(m, seq(keys("ctrl+s"), typed(backuptarget.ConfirmPart(exportPassphrase)), keys("ctrl+s", "n"))...)
	if m.modal != nil || len(f.reqs) != 0 || strings.Contains(m.render(), exportPassphrase) {
		t.Fatalf("a refused question ran something or kept the passphrase:\n%s", m.render())
	}
}

func TestDetailStackExportRefusesABlockBeforeAPassphraseExists(t *testing.T) {
	block := control.StackMoveCheckResult{Blocks: []control.StackMoveIssue{{Code: control.StackMoveOutsideBind, Reason: "x", Fix: "y"}}}
	m, f, made := stackExportModel(t, i18n.English, block)
	send(m, "ctrl+s")
	screen := flat(m.render())
	if *made != 0 || m.set.form == nil || m.set.form.kind != formStackExport || len(f.reqs) != 0 || !strings.Contains(screen, "The stack cannot be exported") ||
		!strings.Contains(screen, "no passphrase was made") {
		t.Fatalf("the block is not refused in the form (%d made):\n%s", *made, screen)
	}
	unclear := control.StackMoveCheckResult{NotChecked: []control.StackMoveUnchecked{{What: "run-active", Blocker: true}}}
	m, _, made = stackExportModel(t, i18n.English, unclear)
	send(m, "ctrl+s")
	if screen := flat(m.render()); *made != 0 || !strings.Contains(screen, "not clear yet whether") {
		t.Fatalf("an unchecked blocker is not refused:\n%s", screen)
	}
}

func TestDetailStackExportShowsAFailedCheckAndABadFile(t *testing.T) {
	m := newTestModel(t, i18n.English, moveCheckBackend(control.StackMoveCheckResult{}, errors.New("no answer"))(), wideWidth, 80)
	send(m, "enter", "Q", "ctrl+s")
	if screen := flat(m.render()); !strings.Contains(screen, "could not be checked for the move: no answer") {
		t.Fatalf("the failed check is not shown:\n%s", screen)
	}
	m, _, made := stackExportModel(t, i18n.English, control.StackMoveCheckResult{})
	for range len("/home/ada/demo-stack.tar.age") {
		send(m, "backspace")
	}
	send(m, seq(typed("/srv/archive.tar"), keys("ctrl+s"))...)
	if screen := flat(m.render()); *made != 0 || !strings.Contains(screen, "name the file with the suffix .tar.age") {
		t.Fatalf("a file without the suffix goes on:\n%s", screen)
	}
}

func TestDetailStackExportOfARootlessStackOpensTheForm(t *testing.T) {
	m := newTestModel(t, i18n.English, moveCheckBackend(control.StackMoveCheckResult{}, nil)(), wideWidth, 80)
	send(m, "enter")
	m.detail.engine = aliceEngine
	send(m, "Q")
	if m.set.form == nil || m.set.form.kind != formStackExport {
		t.Fatalf("a rootless stack opens no form:\n%s", m.render())
	}
}

func TestDetailStackExportDropsThePassphraseOnCancelAndFailure(t *testing.T) {
	m, f, _ := stackExportModel(t, i18n.English, control.StackMoveCheckResult{})
	send(m, "ctrl+s", "esc")
	if m.set.form != nil || m.modal != nil || strings.Contains(m.render(), exportPassphrase) || len(f.reqs) != 0 {
		t.Fatalf("the passphrase outlives the form:\n%s", m.render())
	}
	m, f, _ = stackExportModel(t, i18n.English, control.StackMoveCheckResult{})
	f.report = strings.Replace(appliedReport(hostchange.ActionStackExport), `"result":"applied"`, `"result":"failed"`, 1)
	f.report = strings.Replace(f.report, `"error":""`, `"error":"the archive could not be read back"`, 1)
	send(m, seq(keys("ctrl+s"), typed(backuptarget.ConfirmPart(exportPassphrase)), keys("ctrl+s", "y"))...)
	screen := flat(m.render())
	if !strings.Contains(screen, "the archive could not be read back") || strings.Contains(screen, exportPassphrase) || strings.Contains(screen, "belongs") {
		t.Fatalf("the failure is not shown plainly:\n%s", screen)
	}
	send(m, "enter")
	if m.set.form != nil || strings.Contains(m.render(), exportPassphrase) {
		t.Fatalf("the passphrase stays after the failure:\n%s", m.render())
	}
}
