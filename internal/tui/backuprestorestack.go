package tui

import (
	"bytes"
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// formBackupRestoreStack asks which stack comes back from a snapshot.
const formBackupRestoreStack formKind = 936

// actBackupRestoreStack restores a stack from the snapshot under the cursor. r is rename and R is reload, so it takes
// the first letter of its next word.
const actBackupRestoreStack kittui.ActionID = "bkrestack"

// StackRestorePlanner names the arguments of the action backup.restore-stack from the parts the deploy service of the
// engine of the stack names for it: the engine WithEngine names for ctx, else the system engine. A backend without it
// offers no restore of a stack.
type StackRestorePlanner interface {
	RestoreStackArgs(ctx context.Context, target, snapshot, stack string) ([]string, error)
}

// restoreStackMsg carries the arguments of the restore of a stack, read off the event loop.
type restoreStackMsg struct {
	snapshot string
	args     []string
	err      error
}

// openBackupRestoreStack opens the form for the stack of a restore from the snapshot under the cursor.
func (m *Model) openBackupRestoreStack() tea.Cmd {
	_, snapshot, ok := m.selectedSnapshot()
	if !ok {
		return nil
	}
	if m.notSetUp || m.down != downNone {
		cause := textBkrStackNoService
		if m.down != downNone {
			cause = textBkrStackNoAnswer
		}
		m.notice = m.text.Lookup(kittui.TextWarning, m.text.Lookup(cause))
		return nil
	}
	f := m.newSettingsForm(formBackupRestoreStack, textTitleBkRestoreStack,
		append([]kittui.FormField{textField("stack", textFieldBkrStack, textHintBkrStack, "")}, m.restoreEngineFields()...))
	if f != nil {
		f.form.SetLead(textLeadBkRestoreStack)
		f.titleArg = snapshot
	}
	return m.openForm(f)
}

// submitBackupRestoreStack asks the deploy service for the parts of the stack; the question follows with them.
func (m *Model) submitBackupRestoreStack(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	target, snapshot, ok := m.selectedSnapshot()
	stack := strings.TrimSpace(v["stack"].Text)
	if !ok || snapshot != f.titleArg {
		f.problem(m.text.Lookup(textChooseOne), m.text.Lookup(textFormFix))
		return nil
	}
	if stack == "" {
		f.problems(m.bad("stack", textProblemRequired))
		return nil
	}
	plan := m.bk.reg.stackArgs
	if plan == nil {
		f.problem(m.text.Lookup(textBkrStackUnavailable), m.text.Lookup(textFormFix))
		return nil
	}
	ctx, ok := m.restoreCtx(f, v, stack)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		args, err := plan(ctx, target, snapshot, stack)
		return restoreStackMsg{snapshot: snapshot, args: args, err: err}
	}
}

// applyTo asks the restore with every folder, volume and database it touches, while the form of its snapshot is open.
func (msg restoreStackMsg) applyTo(m *Model) {
	f := m.set.form
	if f == nil || f.kind != formBackupRestoreStack || f.titleArg != msg.snapshot {
		return
	}
	t := m.text
	if msg.err != nil {
		f.problem(msg.err.Error(), t.Lookup(textFormFix))
		return
	}
	if len(msg.args) < 4 {
		f.problem(t.Lookup(textBkrStackUnavailable), t.Lookup(textFormFix))
		return
	}
	question := m.restoreStackQuestion(msg.args)
	a := hostAsk{id: hostchange.ActionBackupRestoreStack, args: msg.args, live: true, output: new(bytes.Buffer),
		question: question, final: t.Lookup(textWhatBkRestoreStack), danger: true}
	if m.askHost(a, f) {
		m.dropForm()
	}
}

// restoreStackQuestion names every folder, volume and database of the arguments of the restore of a stack, why it has
// no dump and that its anonymous volumes stay.
func (m *Model) restoreStackQuestion(args []string) string {
	t := m.text
	places, tail := m.stackPartsText(args[3:])
	question := t.Lookup(textAskBkRestoreStack, kittui.Escape(args[2]), args[1], args[0], strings.Join(places, ", "))
	if len(places) == 0 {
		question = t.Lookup(textAskBkRestoreStackDumps, kittui.Escape(args[2]), args[1], args[0])
	}
	return question + tail
}

// stackPartsText names the folders and volumes of the parts of a stack restore and, in the tail, its databases, why
// it has no dump and that its anonymous volumes stay.
func (m *Model) stackPartsText(parts []string) (places []string, tail string) {
	t := m.text
	var dbs []string
	way, engine, uids, gids, anonymous := "", "", "", "", false
	for _, a := range parts {
		kind, value, _ := strings.Cut(a, "=")
		switch kind {
		case "way":
			way = value
		case "anonymous":
			anonymous = true
		case "engine":
			engine = value
		case "user-ids":
			uids = value
		case "group-ids":
			gids = value
		case "folder":
			places = append(places, kittui.Escape(value))
		case "volume":
			places = append(places, t.Lookup(textBkrStackVolume, kittui.Escape(value)))
		case "dump":
			k, rest, _ := strings.Cut(value, "/")
			service, _, _ := strings.Cut(rest, "/")
			dbs = append(dbs, t.Lookup(textBkrStackDump, k, kittui.Escape(service)))
		}
	}
	note := map[string]kittui.TextID{"command": textBkrStackNoDumpCommand, "stop": textBkrStackNoDumpStop}[way]
	switch {
	case len(dbs) > 0:
		tail = " " + t.Lookup(textBkrStackDumps, strings.Join(dbs, ", "))
	case note != "":
		tail = " " + t.Lookup(note)
	default:
		tail = " " + t.Lookup(textBkrStackNoDumpFiles)
	}
	if anonymous {
		tail += " " + t.Lookup(textBkrStackAnonymous)
	}
	if engine != "" {
		tail = " " + t.Lookup(textBkrStackEngine, kittui.Escape(engine), kittui.Escape(uids), kittui.Escape(gids)) + tail
	}
	return places, tail
}
