package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
)

// The export of a stack writes it into an encrypted archive file, to move it to another host. Two forms lead to it: the
// file and whether the stack stops, then the passphrase, which is shown once and has its last group typed back. The
// check in between is the move check, which a person without root can read, so a stack that cannot be exported is
// refused before a passphrase exists. Only then comes the question of the action, which gets the passphrase on standard
// input. Leaving a form drops all of it, and the next attempt makes a new passphrase.

const (
	formStackExport    formKind = 971
	formStackExportKey formKind = 972
)

// actStackExport opens the form of the export; the letters of the neighbours are taken.
const actStackExport kittui.ActionID = "stackexport"

func stackExportKeys() []kittui.Action {
	return []kittui.Action{act(actStackExport, kittui.LevelLetter, textKeyStackExport, "Q")}
}

const (
	fieldExportFile = "file"
	fieldExportHow  = "how"
	exportStop      = "stop"
	exportKeep      = "keep"
)

// newStackPassphrase makes the passphrase of an archive; tests replace it with a fixed placeholder.
var newStackPassphrase = hostchange.NewStackPassphrase

// exportDraft is what the forms of an export collected. passphrase lives only as long as the form that shows it.
type exportDraft struct {
	stack, file, passphrase string
	keep                    bool
	// engine is the rootless engine of the stack, empty for the system engine.
	engine string
}

// exportCheckMsg carries the move check of the stack of an export, read off the event loop.
type exportCheckMsg struct {
	f   *settingsForm
	res control.StackMoveCheckResult
	err error
}

// openStackExport opens the form of the export for the stack of the detail, of the system engine or a rootless one.
func (m *Model) openStackExport() tea.Cmd {
	stack, ok := m.detailStack()
	if !ok || m.detailBusy() {
		return nil
	}
	if _, can := m.backend.(MoveCheckBackend); !can {
		m.warn(m.text.Lookup(textExportNoService))
		return nil
	}
	suggest := stack + stackarchive.Suffix
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		suggest = filepath.Join(home, suggest)
	}
	f := m.newSettingsForm(formStackExport, textTitleStackExport, []kittui.FormField{
		textField(fieldExportFile, textFieldExportFile, textHintExportFile, suggest),
		{ID: fieldExportHow, Kind: kittui.FieldChoice, Label: textFieldExportHow, Hint: textHintExportHow,
			Choices: []kittui.Choice{choice(exportStop, textExportChoiceStop), choice(exportKeep, textExportChoiceKeep)}},
	})
	if f != nil {
		f.form.SetLead(textLeadStackExport)
		f.titleArg = stack
	}
	return m.openForm(f)
}

// submitStackFileForm submits the forms of the detail that open a port or export the stack.
func (m *Model) submitStackFileForm(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	switch f.kind {
	case formStackImport:
		return m.submitStackImport(f, v)
	case formStackExport:
		return m.submitStackExport(f, v)
	case formStackExportKey:
		return m.submitStackExportKey(f, v)
	}
	return m.submitStackPort(f, v)
}

// submitStackExport checks the file as the action will, then asks the move check; the passphrase comes after it.
func (m *Model) submitStackExport(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	d := exportDraft{stack: f.titleArg, file: strings.TrimSpace(v[fieldExportFile].Text), keep: v[fieldExportHow].Choice == exportKeep}
	if strings.HasPrefix(m.detail.engine, hostchange.RootlessPrefix) {
		d.engine = m.detail.engine
	}
	if d.file == "" {
		f.problems(m.bad(fieldExportFile, textProblemRequired))
		return nil
	}
	// The action checks the file; a refusal belongs to the field. The input is a placeholder only the plan reads.
	probe := strings.TrimSuffix(strings.Repeat("aaaa-", 8), "-")
	in, _ := json.Marshal(hostchange.StackExportInput{Passphrase: probe, Confirm: "aaaa"})
	if _, refusal := m.planHost(hostAsk{id: hostchange.ActionStackExport, args: exportArgs(d), secret: in}); refusal != "" {
		f.problems(kittui.FormProblem{Field: fieldExportFile, Cause: refusal, NextStep: m.text.Lookup(textFormFix)})
		return nil
	}
	b, ok := m.backend.(MoveCheckBackend)
	if !ok {
		f.problem(m.text.Lookup(textExportNoService), m.text.Lookup(textFormFix))
		return nil
	}
	f.xp = &d
	ctx := m.engineCtx(m.detail.engine)
	return func() tea.Msg {
		res, err := b.StackMoveCheck(ctx, d.stack)
		return exportCheckMsg{f: f, res: res, err: err}
	}
}

func exportArgs(d exportDraft) []string {
	args := []string{d.stack, d.file}
	if d.keep {
		args = append(args, hostchange.StackExportKeepRunning)
	}
	if d.engine != "" {
		args = append(args, hostchange.StackExportEngine+d.engine)
	}
	return args
}

// applyTo shows the passphrase when the check lets the stack go, and the reason when it does not, in the form that asked.
func (msg exportCheckMsg) applyTo(m *Model) {
	f, t := msg.f, m.text
	if m.set.form != f || f.kind != formStackExport || f.xp == nil {
		return
	}
	switch {
	case msg.err != nil:
		f.problem(t.Lookup(textExportNoCheck, msg.err.Error()), t.Lookup(textFormFix))
	case msg.res.UnconditionalBlock():
		var reasons []string
		for _, i := range msg.res.Blocks {
			if i.Condition != "" {
				continue
			}
			reason := i.Reason
			if _, known := moveIssueTexts[i.Code]; known {
				reason = t.Lookup(moveIssueID(i.Code, "reason"))
			}
			reasons = append(reasons, reason)
		}
		f.problem(t.Lookup(textExportBlocked, strings.Join(reasons, " ")), t.Lookup(textExportSeeCheck))
	case msg.res.BlockerUnchecked():
		f.problem(t.Lookup(textExportUnclear), t.Lookup(textExportSeeCheck))
	default:
		passphrase, err := newStackPassphrase()
		if err != nil {
			f.problem(err.Error(), t.Lookup(textFormFix))
			return
		}
		d := *f.xp
		d.passphrase = passphrase
		f.xp = nil
		m.dropForm()
		m.openForm(m.stackExportKeyForm(d))
	}
}

func (m *Model) stackExportKeyForm(d exportDraft) *settingsForm {
	f := m.newSettingsForm(formStackExportKey, textTitleStackExportKey, []kittui.FormField{
		{ID: "passphrase", Kind: kittui.FieldReadOnly, Label: textFieldExportPassphrase, Value: kittui.FormValue{Text: d.passphrase}},
		textField("confirm", textFieldBkConfirm, textHintBkConfirm, ""),
	})
	if f != nil {
		f.form.SetLead(textLeadStackExportKey)
		f.titleArg, f.xp = d.stack, &d
	}
	return f
}

// submitStackExportKey goes on only with the last group of the passphrase typed back, then asks the change. The form
// closes with the question, and with it the passphrase on the screen.
func (m *Model) submitStackExportKey(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	d, t := f.xp, m.text
	typed := strings.TrimSpace(v["confirm"].Text)
	if typed != backuptarget.ConfirmPart(d.passphrase) {
		f.problems(m.bad("confirm", textProblemExportConfirm))
		return nil
	}
	secret, err := json.Marshal(hostchange.StackExportInput{Passphrase: d.passphrase, Confirm: typed})
	if err != nil {
		f.problem(err.Error(), t.Lookup(textFormFix))
		return nil
	}
	how, done := textAskStackExportStop, textDoneStackExportStop
	if d.keep {
		how, done = textAskStackExportKeep, textDoneStackExportKeep
	}
	note := t.Lookup(how)
	if d.engine != "" {
		note = t.Lookup(textAskStackExportRootless, kittui.Escape(d.engine)) + " " + note
	}
	a := hostAsk{id: hostchange.ActionStackExport, args: exportArgs(*d), secret: secret, mask: [][]byte{[]byte(d.passphrase)},
		question: t.Lookup(textAskStackExport, d.stack, kittui.Escape(d.file)), note: note, final: t.Lookup(textWhatStackExport),
		doneNote: t.Lookup(done, kittui.Escape(d.file), d.stack),
		then:     func(bool) tea.Cmd { return m.reloadNow() }}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}
