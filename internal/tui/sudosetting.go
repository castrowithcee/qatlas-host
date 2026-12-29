package tui

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// settingChange is a change of the detail or the Settings area that the service takes only from root. Started as
// root it is the call of the service, otherwise the public command run through sudo; the answer of either goes
// through applySetting, so the result and the failure look the same.
type settingChange struct {
	title                 kittui.TextID
	question, consequence string
	// remote, when set, says that the command asks a server outside the host; it leads the consequence.
	remote  string
	details []string
	// lines, where set, are the detail lines instead of details, as when some are marked.
	lines []kittui.DialogLine
	// body, where set, gives lines to read for a width; the question is then a sheet that fills the workspace.
	body func(width int) []string
	// danger marks a change that cannot be undone.
	danger bool
	op     settingOp
	name   string
	// direct is the call made as root.
	direct func(b Backend) (any, error)
	// args are the arguments after qhost of the command made without root; it asks no question and prints JSON.
	args []string
	// input, where set, gives what the command reads on standard input. It runs before the command, so it reads
	// what the service holds now.
	input func(ctx context.Context, b Backend) ([]byte, error)
	// decode reads the answer of the command into what applySetting takes; false when the answer holds none.
	decode func(sudoRun) (any, bool)
	// then, where set, runs once the change has ended, however it ended.
	then func()
}

// settingEndMsg carries the answer of a change of root that something waits for.
type settingEndMsg struct {
	answer tea.Msg
	then   func()
}

func (msg settingEndMsg) step(m *Model) tea.Cmd {
	defer msg.then()
	_, cmd := m.dispatch(msg.answer)
	return cmd
}

// askSetting asks for the confirmation of a change; without root the question shows the command.
func (m *Model) askSetting(c settingChange) {
	lines := c.lines
	if lines == nil {
		lines = dialogLines(c.details)
	}
	if m.euid() == 0 && c.body != nil {
		m.askSheet(c.title, c.question, c.consequence, c.body, []kittui.Answer{{Action: actYes, Label: textAnswerYes}, {Action: actNo, Label: textAnswerCancel}},
			func() tea.Cmd { return m.writeCall(c.op, c.name, c.direct) })
		return
	}
	if m.euid() == 0 {
		m.askLines(c.title, c.question, c.consequence, lines, c.danger, func() tea.Cmd {
			call := m.writeCall(c.op, c.name, c.direct)
			if c.then == nil {
				return call
			}
			return func() tea.Msg { return settingEndMsg{answer: call(), then: c.then} }
		})
		if m.modal != nil {
			m.modal.drop = c.then
		}
		return
	}
	m.askSettingSudo(c)
}

// askSettingSudo asks for the change as the command run through sudo, also where the interface runs as root: for a
// change that only the command can make, as it also works out the parts of the host.
func (m *Model) askSettingSudo(c settingChange) {
	lines := c.lines
	if lines == nil {
		lines = dialogLines(c.details)
	}
	if m.settingsBusy() {
		m.info(m.text.Lookup(textActionBusy))
		return
	}
	var gen int
	m.askSudo(sudoAsk{title: c.title, question: c.question, consequence: c.consequence, remote: c.remote, lead: lines, body: c.body,
		danger: c.danger, args: c.args, input: c.input, drop: c.then,
		begin: func() { gen = m.beginSetting(); m.workBegin(c.op, c.name) },
		done: func(r sudoRun) tea.Cmd {
			msg := settingMsg{gen: gen, op: c.op, name: c.name}
			if res, ok := c.decode(r); ok {
				msg.res = res
			} else {
				msg.err = sudoFailed(r.problem, r.code)
			}
			cmd := m.applySetting(msg)
			if c.then != nil {
				c.then()
			}
			return cmd
		}})
}

// beginSetting marks a write as under way, as writeCall does, and returns its generation.
func (m *Model) beginSetting() int {
	m.workBegin(opNone, "")
	m.set.gen++
	return m.set.gen
}

// settingsEdit changes the settings the service holds now.
type settingsEdit func(s *control.StackSettings)

// askSettingsSet asks for the replacement of the settings of stack by what edit makes of the ones held now.
func (m *Model) askSettingsSet(title kittui.TextID, question, consequence string, lines []kittui.DialogLine, danger bool, stack string, edit settingsEdit) {
	ctx := m.engineCtx(m.stackEngineOf(stack))
	m.askSetting(settingChange{title: title, question: question, consequence: m.stackObserve(consequence, control.ObserveActionSettingsSet, stack),
		lines: lines, danger: danger,
		op: opStackSettingsSet, name: stack,
		direct: func(b Backend) (any, error) {
			s, err := currentSettings(ctx, b, stack)
			if err != nil {
				return control.StackSettingsSetResult{}, err
			}
			edit(&s)
			return b.StackSettingsSet(ctx, stack, s)
		},
		args: m.engineArgs(m.stackEngineOf(stack), []string{"stack", "settings", "set", "--file", "-", "--output", "json", "--", stack}),
		input: func(_ context.Context, b Backend) ([]byte, error) {
			s, err := currentSettings(ctx, b, stack)
			if err != nil {
				return nil, err
			}
			edit(&s)
			return json.Marshal(s)
		},
		decode: decodeSudo[control.StackSettingsSetResult](func(r control.StackSettingsSetResult) bool { return r.Stack != "" })})
}

// secretInput gives the standard input of a command that reads a secret: a copy for each run, which the run
// overwrites once it is over. The value is never part of the question or the arguments.
func secretInput(value string) func(context.Context, Backend) ([]byte, error) {
	return func(context.Context, Backend) ([]byte, error) { return []byte(value), nil }
}

// decodeSudo reads the JSON answer of a command as T; ok says whether it holds an answer.
func decodeSudo[T any](ok func(T) bool) func(sudoRun) (any, bool) {
	return func(r sudoRun) (any, bool) {
		var v T
		if !r.decode(&v) || !ok(v) {
			return nil, false
		}
		return v, true
	}
}

// decodeRestore reads what `stack backup restore` prints.
func decodeRestore(r sudoRun) (any, bool) {
	var v struct {
		Backup string `json:"backup"`
		Stack  string `json:"stack"`
	}
	if !r.decode(&v) || v.Backup == "" || v.Stack == "" {
		return nil, false
	}
	return control.BackupRestoreResult{Backup: control.BackupInfo{ID: v.Backup, Stack: v.Stack}}, true
}

// decodeFlag reads the answer of a command that prints a name and one flag, as `credential delete`; the change has
// no result of its own, so the answer holds none.
func decodeFlag(flag string) func(sudoRun) (any, bool) {
	return func(r sudoRun) (any, bool) {
		var v map[string]any
		if !r.decode(&v) || v[flag] != true {
			return nil, false
		}
		return nil, true
	}
}

// decodeWindow reads what `window set` and `window reset` print: the window as scalar fields, the weekdays as one comma list.
func decodeWindow(r sudoRun) (any, bool) {
	var v struct {
		Days        string    `json:"days"`
		Start       string    `json:"start"`
		Duration    string    `json:"duration"`
		Zone        string    `json:"zone"`
		Origin      string    `json:"origin"`
		Open        bool      `json:"open"`
		OpenUntil   time.Time `json:"open_until"`
		NextOpening time.Time `json:"next_opening"`
		LastRun     time.Time `json:"last_run"`
		Running     bool      `json:"running"`
		WaitingFor  string    `json:"waiting_for"`
	}
	if !r.decode(&v) || v.Start == "" {
		return nil, false
	}
	return control.WindowResult{Days: strings.Split(v.Days, ","), Start: v.Start, Duration: v.Duration, Zone: v.Zone, Origin: v.Origin,
		Open: v.Open, OpenUntil: v.OpenUntil, NextOpening: v.NextOpening, LastRun: v.LastRun, Running: v.Running, WaitingFor: v.WaitingFor}, true
}
