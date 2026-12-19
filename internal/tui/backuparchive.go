package tui

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// The forms of the export of a snapshot and of the import of an archive file, on the regular backup page.
const (
	// formBackupExport asks the file and the path of an export of the snapshot under the cursor.
	formBackupExport formKind = 937
	// formBackupImport asks the archive file; formBackupImportPick shows what it holds and asks what comes back where.
	formBackupImport     formKind = 938
	formBackupImportPick formKind = 939
)

// The actions of the page: export of the snapshot under the cursor, and import of a file, which needs no snapshot. e
// and i are taken by the page, so both take the capital of their first letter.
const (
	actBackupExport kittui.ActionID = "bkexport"
	actBackupImport kittui.ActionID = "bkimport"
)

// maxImportChoices bounds the entries of the archive the form offers; the command line lists all of them.
const maxImportChoices = 60

func backupArchiveKeys() []kittui.Action {
	return []kittui.Action{act(actBackupExport, kittui.LevelLetter, textKeyBkExport, "X"), act(actBackupImport, kittui.LevelLetter, textKeyBkImport, "I")}
}

// openBackupExport opens the form for the file and the path of an export of the snapshot under the cursor.
func (m *Model) openBackupExport() tea.Cmd {
	_, snapshot, ok := m.selectedSnapshot()
	if !ok {
		return nil
	}
	f := m.newSettingsForm(formBackupExport, textTitleBkExport, []kittui.FormField{
		textField("file", textFieldBkxFile, textHintBkxFile, ""), textField("path", textFieldBkxPath, textHintBkxPath, "")})
	if f != nil {
		f.form.SetLead(textLeadBkExport)
		f.titleArg = snapshot
	}
	return m.openForm(f)
}

// submitBackupExport asks the export; the action checks the file and the question names it. The form closes with the
// question.
func (m *Model) submitBackupExport(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	target, snapshot, ok := m.selectedSnapshot()
	file, where := strings.TrimSpace(v["file"].Text), strings.TrimSpace(v["path"].Text)
	if !ok || snapshot != f.titleArg {
		f.problem(m.text.Lookup(textChooseOne), m.text.Lookup(textFormFix))
		return nil
	}
	if file == "" {
		f.problems(m.bad("file", textProblemRequired))
		return nil
	}
	args, what := []string{target, snapshot, file}, m.text.Lookup(textBkxWhatAll)
	if where != "" && where != "/" {
		args, what = append(args, where), kittui.Escape(where)
	}
	t := m.text
	a := hostAsk{id: hostchange.ActionBackupExport, args: args, live: true, output: new(bytes.Buffer),
		question: t.Lookup(textAskBkExport, what, snapshot, target, kittui.Escape(file)), final: t.Lookup(textWhatBkExport)}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}

// openBackupImport opens the form for the archive file to restore from.
func (m *Model) openBackupImport() tea.Cmd {
	f := m.newSettingsForm(formBackupImport, textTitleBkImport, []kittui.FormField{textField("file", textFieldBkiFile, textHintBkiFile, "")})
	if f != nil {
		f.form.SetLead(textLeadBkImport)
	}
	return m.openForm(f)
}

// archiveMsg carries what an archive file holds, read off the event loop.
type archiveMsg struct {
	file    string
	listing backuptarget.Listing
	err     error
}

// submitBackupImport checks the archive and reads what it holds; the choice follows with it.
func (m *Model) submitBackupImport(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	file := strings.TrimSpace(v["file"].Text)
	if file == "" {
		f.problems(m.bad("file", textProblemRequired))
		return nil
	}
	f.file = file
	return func() tea.Msg {
		l, err := hostchange.InspectArchive(file)
		return archiveMsg{file: file, listing: l, err: err}
	}
}

// applyTo shows what the archive holds as the choice of the next form, while the form of its file is open.
func (msg archiveMsg) applyTo(m *Model) {
	f := m.set.form
	if f == nil || f.kind != formBackupImport || f.file != msg.file {
		return
	}
	t := m.text
	if msg.err != nil {
		f.problem(msg.err.Error(), t.Lookup(textFormFix))
		return
	}
	l := msg.listing
	fields := []kittui.FormField{choiceField("path", textFieldBkiPath, textHintBkiPath, archiveChoices(l), "/"),
		textField("to", textFieldBkrTo, textHintBkrTo, "/"), textField("stack", textFieldBkiStack, textHintBkiStack, "")}
	pick := m.newSettingsForm(formBackupImportPick, textTitleBkImportPick, append(fields, m.restoreEngineFields()...))
	if pick == nil {
		return
	}
	pick.form.SetLead(textLeadBkImportPick)
	pick.titleArg = t.Lookup(textBkiSummary, kittui.Escape(msg.file), l.Files, l.Dirs, l.Links, l.Bytes)
	pick.file = msg.file
	m.openForm(pick)
}

// archiveChoices offers the whole archive and the entries near its top, as the archive names them.
func archiveChoices(l backuptarget.Listing) []kittui.Choice {
	choices := []kittui.Choice{{ID: "/", Label: textBkiAll}}
	for _, e := range l.Entries {
		if len(choices) > maxImportChoices {
			break
		}
		if p := "/" + e.Path; e.Kind != backuptarget.EntryHardlink && strings.Count(e.Path, "/") < 3 {
			choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(p), Text: fmt.Sprintf("%s (%s)", p, e.Kind)})
		}
	}
	return choices
}

// submitBackupImportPick asks the restore of the choice, or of a stack when one is named. The form closes with the
// question.
func (m *Model) submitBackupImportPick(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	file, to, stack := f.file, strings.TrimSpace(v["to"].Text), strings.TrimSpace(v["stack"].Text)
	if to == "" {
		to = "/"
	}
	if stack != "" {
		return m.importStackParts(f, v, file, stack)
	}
	where := string(v["path"].Choice)
	place := m.text.Lookup(textBkrPlaceOld)
	if to != "/" {
		place = m.text.Lookup(textBkrPlaceBelow, kittui.Escape(to))
	}
	if where == "/" {
		where = m.text.Lookup(textBkiWhole)
	}
	t := m.text
	a := hostAsk{id: hostchange.ActionBackupImportFiles, args: []string{file, to, string(v["path"].Choice)}, live: true, output: new(bytes.Buffer),
		question: t.Lookup(textAskBkImport, kittui.Escape(where), kittui.Escape(file), place), final: t.Lookup(textWhatBkImport), danger: true}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}

// importStackMsg carries the parts of a stack the deploy service names, read off the event loop.
type importStackMsg struct {
	file  string
	stack string
	parts []string
	err   error
}

// importStackParts asks the deploy service for the parts of the stack. The planner names them after a target and a
// snapshot that it does not read for the parts, so placeholders stand in for both.
func (m *Model) importStackParts(f *settingsForm, v map[kittui.FieldID]kittui.FormValue, file, stack string) tea.Cmd {
	plan := m.bk.reg.stackArgs
	if plan == nil {
		f.problem(m.text.Lookup(textBkrStackUnavailable), m.text.Lookup(textFormFix))
		return nil
	}
	ctx, ok := m.restoreCtx(f, v, stack)
	if !ok {
		return nil
	}
	return func() tea.Msg { return stackPartsOf(ctx, plan, file, stack) }
}

func stackPartsOf(ctx context.Context, plan func(context.Context, string, string, string) ([]string, error), file, stack string) importStackMsg {
	args, err := plan(ctx, "-", "-", stack)
	msg := importStackMsg{file: file, stack: stack, err: err}
	if err == nil && len(args) > 3 {
		msg.parts = args[3:]
	}
	return msg
}

// applyTo asks the import of the stack with every folder, volume and database it touches, while the form is open.
func (msg importStackMsg) applyTo(m *Model) {
	f := m.set.form
	if f == nil || f.kind != formBackupImportPick || f.file != msg.file {
		return
	}
	t := m.text
	if msg.err != nil || len(msg.parts) == 0 {
		cause := t.Lookup(textBkrStackUnavailable)
		if msg.err != nil {
			cause = msg.err.Error()
		}
		f.problem(cause, t.Lookup(textFormFix))
		return
	}
	places, tail := m.stackPartsText(msg.parts)
	question := t.Lookup(textAskBkImportStack, kittui.Escape(msg.stack), kittui.Escape(msg.file), strings.Join(places, ", "))
	if len(places) == 0 {
		question = t.Lookup(textAskBkImportStackDumps, kittui.Escape(msg.stack), kittui.Escape(msg.file))
	}
	a := hostAsk{id: hostchange.ActionBackupImportStack, args: append([]string{msg.file, msg.stack}, msg.parts...), live: true, output: new(bytes.Buffer),
		question: question + tail, final: t.Lookup(textWhatBkImportStack), danger: true}
	if m.askHost(a, f) {
		m.dropForm()
	}
}
