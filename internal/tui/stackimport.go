package tui

import (
	"encoding/json"
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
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
	fieldImportInto   = "into"
	fieldImportEngine = "engine"
	// importOwn is the choice of a stack folder of its own, in place of a source that exists.
	importOwn = "own"
)

// importDraft is what the form of an import collected. loading is set while the preview is read.
type importDraft struct {
	file, passphrase, folder, into string
	loading                        bool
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
	fields := []kittui.FormField{
		textField(fieldImportFile, textFieldImportFile, textHintImportFile, ""),
		maskedField(fieldImportPass, textFieldImportPass, textHintImportPass),
	}
	if targets := m.importTargets(); len(targets) > 0 {
		fields = append(fields, m.importIntoField(targets))
	}
	fields = append(fields, textField(fieldImportFolder, textFieldImportFolder, textHintImportFolder, ""))
	f := m.newSettingsForm(formStackImport, textTitleStackImport, append(fields, m.importEngineFields()...))
	if f != nil {
		f.form.SetLead(textLeadStackImport)
	}
	return m.openForm(f)
}

// importEngineFields is the field for the engine of the import; a host with one engine has none.
func (m *Model) importEngineFields() []kittui.FormField {
	if !m.multiEngine() {
		return nil
	}
	choices := []kittui.Choice{choice(engineAuto, textImportEngineAuto)}
	for _, e := range m.offeredEngines() {
		choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(e), Label: dataLabel(e)})
	}
	return []kittui.FormField{choiceField(fieldImportEngine, textFieldImportEngine, textHintImportEngine, choices, engineAuto)}
}

// importTargets are the sources the stack can go into, of every engine: those of the system engine first, each by path.
// The preview blocks a source of an engine the archive does not fit, and the service decides again.
func (m *Model) importTargets() []control.SourceStatus {
	out := slices.Collect(maps.Values(m.set.folderData))
	system := func(s control.SourceStatus) bool { return s.Engine == "" || s.Engine == control.EngineSystem }
	slices.SortFunc(out, func(a, b control.SourceStatus) int {
		if system(a) != system(b) {
			if system(a) {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Path, b.Path)
	})
	return out
}

// importIntoField asks where the stack goes: into a folder of its own first, then into each source.
func (m *Model) importIntoField(targets []control.SourceStatus) kittui.FormField {
	t := m.text
	field := kittui.FormField{ID: fieldImportInto, Kind: kittui.FieldChoice, Label: textFieldImportInto, Hint: textHintImportInto,
		Value:   kittui.FormValue{Choice: importOwn},
		Choices: []kittui.Choice{choice(importOwn, textImportOwn)}}
	for _, s := range targets {
		id := textImportIntoLocal
		if s.Kind == control.SourceKindRemote {
			id = textImportIntoRemote
		}
		label := t.Lookup(id, s.Path)
		if s.Engine != "" && s.Engine != control.EngineSystem {
			label = t.Lookup(textImportIntoEngine, label, s.Engine)
		}
		field.Choices = append(field.Choices, choice(s.Path, kittui.TextID(kittui.Escape(label))))
	}
	return field
}

// submitStackImport checks the required fields, then reads the preview off the event loop.
func (m *Model) submitStackImport(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	b, ok := m.backend.(StackImportBackend)
	if !ok || (f.imp != nil && f.imp.loading) {
		return nil
	}
	d := importDraft{file: strings.TrimSpace(v[fieldImportFile].Text), passphrase: strings.TrimSpace(v[fieldImportPass].Text),
		folder: strings.TrimSpace(v[fieldImportFolder].Text)}
	if into := string(v[fieldImportInto].Choice); into != importOwn {
		d.into = into
	}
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
	if d.into != "" && d.folder != "" {
		bad = append(bad, m.bad(fieldImportFolder, textProblemImportFolderInto))
	}
	if len(bad) > 0 {
		f.problems(bad...)
		return nil
	}
	d.loading = true
	f.imp = &d
	f.form.SetLead(textLeadImportLoading)
	ctx := m.ctx
	if engine := string(v[fieldImportEngine].Choice); engine != "" && engine != engineAuto {
		ctx = m.engineCtx(engine)
	}
	return func() tea.Msg {
		p, err := b.StackImportPreview(ctx, d.file, d.passphrase, d.folder, d.into)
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
	args := p.ActionArgs(!p.HostChecked)
	note := ""
	ask, askArgs := textAskImport, []any{kittui.Escape(p.Stack), kittui.Escape(p.Folder)}
	switch {
	case p.Into.Path != "" && !p.HostChecked:
		m.failure = t.Lookup(kittui.TextError, t.Lookup(textImportIntoNoService))
		return nil
	case p.Into.Path != "":
		ask, askArgs = textAskImportInto, append(askArgs, kittui.Escape(p.Into.Path))
	case !p.HostChecked && !p.Rootless():
		note = t.Lookup(textAskImportDeploy)
	case p.Rootless():
		note = t.Lookup(textAskImportRootless, kittui.Escape(p.Engine))
	}
	adding := 1
	if !p.HostChecked {
		adding = 0
	}
	return m.withOver(p.Engine, adding, func(over string) tea.Cmd {
		a := hostAsk{id: hostchange.ActionStackImport, args: args, secret: secret, mask: [][]byte{[]byte(d.passphrase)}, danger: true, live: true,
			question: t.Lookup(ask, askArgs...), note: strings.TrimSpace(over + " " + note), final: t.Lookup(textWhatImport),
			then: func(bool) tea.Cmd { return m.reloadNow() }}
		m.askHost(a, nil)
		return nil
	})
}
