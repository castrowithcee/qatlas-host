package tui

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
	"github.com/castrowithcee/qatlas-host/internal/stackimport"
)

// Importing a stack sets it up from the archive of an export on another host. A form asks for the file, its passphrase
// and the folder, the preview is read off the event loop with the rights of the user of the interface, and a sheet of its
// own shows it. Only a preview without a block leads to the question of the action, which gets the passphrase on standard
// input. The passphrase lives as long as the form, the sheet and the question, and is never drawn.

// actStackImport opens the form of the import on the page of the stacks; the neighbours' letters are taken.
const actStackImport kittui.ActionID = "stackimport"

const formStackImport formKind = 973

func stackImportKeys() []kittui.Action {
	return []kittui.Action{act(actStackImport, kittui.LevelLetter, textKeyStackImport, "Q")}
}

const (
	fieldImportFile   = "file"
	fieldImportPass   = "passphrase"
	fieldImportFolder = "folder"
)

// importDraft is what the form of an import collected. loading is set while the preview is read.
type importDraft struct {
	file, passphrase, folder string
	loading                  bool
}

// importPreviewMsg carries the preview of an import, read off the event loop, to the form that asked.
type importPreviewMsg struct {
	f   *settingsForm
	d   importDraft
	p   stackimport.Preview
	err error
}

// openStackImport opens the form of the import; it works on a page without a stack folder too.
func (m *Model) openStackImport() tea.Cmd {
	if _, ok := m.backend.(StackImportBackend); !ok {
		m.warn(m.text.Lookup(textImportNoBackend))
		return nil
	}
	f := m.newSettingsForm(formStackImport, textTitleStackImport, []kittui.FormField{
		textField(fieldImportFile, textFieldImportFile, textHintImportFile, ""),
		maskedField(fieldImportPass, textFieldImportPass, textHintImportPass),
		textField(fieldImportFolder, textFieldImportFolder, textHintImportFolder, ""),
	})
	if f != nil {
		f.form.SetLead(textLeadStackImport)
	}
	return m.openForm(f)
}

// submitStackImport checks the required fields, then reads the preview off the event loop.
func (m *Model) submitStackImport(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	b, ok := m.backend.(StackImportBackend)
	if !ok || (f.imp != nil && f.imp.loading) {
		return nil
	}
	d := importDraft{file: strings.TrimSpace(v[fieldImportFile].Text), passphrase: strings.TrimSpace(v[fieldImportPass].Text),
		folder: strings.TrimSpace(v[fieldImportFolder].Text)}
	var bad []kittui.FormProblem
	switch {
	case d.file == "":
		bad = append(bad, m.bad(fieldImportFile, textProblemRequired))
	case !filepath.IsAbs(d.file):
		bad = append(bad, m.bad(fieldImportFile, textProblemImportAbs))
	}
	if d.passphrase == "" {
		bad = append(bad, m.bad(fieldImportPass, textProblemRequired))
	}
	if len(bad) > 0 {
		f.problems(bad...)
		return nil
	}
	d.loading = true
	f.imp = &d
	f.form.SetLead(textLeadImportLoading)
	ctx := m.ctx
	return func() tea.Msg {
		p, err := b.StackImportPreview(ctx, d.file, d.passphrase, d.folder, "")
		return importPreviewMsg{f: f, d: d, p: p, err: err}
	}
}

// applyTo keeps a failure in the form that asked, and shows a preview in a sheet of its own; a form that is gone has
// nobody to answer, and the passphrase goes with it.
func (msg importPreviewMsg) applyTo(m *Model) {
	f, t := msg.f, m.text
	if m.set.form != f || f.kind != formStackImport || f.imp == nil {
		return
	}
	f.imp.loading = false
	f.form.SetLead(textLeadStackImport)
	if msg.err != nil {
		cause := t.Lookup(textImportUnreadable, kittui.Escape(msg.err.Error()))
		field := fieldImportFile
		if errors.Is(msg.err, stackarchive.ErrPassphrase) {
			field = fieldImportPass
		}
		f.problems(kittui.FormProblem{Field: kittui.FieldID(field), Cause: cause, NextStep: t.Lookup(textFormFix)})
		return
	}
	f.imp = nil
	m.dropForm()
	m.showImportPreview(msg.d, msg.p)
}

// showImportPreview shows the preview as a sheet. A block ends the flow: the question of the import is not asked.
func (m *Model) showImportPreview(d importDraft, p stackimport.Preview) {
	t := m.text
	body := func(width int) []string { return m.importLines(p, width) }
	if p.Blocked() {
		m.askSheet(textTitleImportPlan, t.Lookup(textAskImportBlocked, kittui.Escape(p.Stack)), t.Lookup(textWhatImportBlocked), body, nil, nil)
		return
	}
	yes := []kittui.Answer{{Action: actYes, Label: textAnswerYes}, {Action: actNo, Label: textAnswerCancel}}
	m.askSheet(textTitleImportPlan, t.Lookup(textAskImportPlan, kittui.Escape(p.Stack), kittui.Escape(p.Folder)), t.Lookup(textWhatImportPlan), body, yes,
		func() tea.Cmd { return m.askImport(d, p) })
}

// askImport asks the change of the action; without the deploy service it also sets it up first.
func (m *Model) askImport(d importDraft, p stackimport.Preview) tea.Cmd {
	t := m.text
	secret, err := json.Marshal(hostchange.StackImportInput{Passphrase: d.passphrase})
	if err != nil {
		m.failure = t.Lookup(kittui.TextError, err.Error())
		return nil
	}
	args := []string{p.File, p.Folder, p.SHA256}
	note := ""
	if !p.HostChecked {
		args = append(args, hostchange.StackImportEnableDeploy)
		note = t.Lookup(textAskImportDeploy)
	}
	a := hostAsk{id: hostchange.ActionStackImport, args: args, secret: secret, mask: [][]byte{[]byte(d.passphrase)}, danger: true, live: true,
		question: t.Lookup(textAskImport, kittui.Escape(p.Stack), kittui.Escape(p.Folder)), note: note, final: t.Lookup(textWhatImport),
		then: func(bool) tea.Cmd { return m.reloadNow() }}
	m.askHost(a, nil)
	return nil
}
