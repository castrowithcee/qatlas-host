package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// opCancelRun labels the write; no branch reads the op of a cancel, so it shares the one of the return.
const opCancelRun = opReturn

// cancelKeys is the key of ending the run of a stack that is going. The letters t, T, L and V are taken
// by the log view of the kit and k, ^, ~, @, < and > by other actions, so it is a sign that none uses.
func cancelKeys() []kittui.Action {
	return []kittui.Action{act(actCancelRun, kittui.LevelLetter, textKeyCancelRun, ";")}
}

// cancelledRun is the answer of a cancelled run, from the service or read from the command.
type cancelledRun struct{ control.CancelResult }

func (c cancelledRun) finish(m *Model, done func(string, ...string)) tea.Cmd {
	done(m.text.Lookup(textDoneCancelRun, c.Stack))
	return m.reloadNow()
}

// activeRunOf is the run of the stack that is going now.
func (m *Model) activeRunOf(stack, engine string) (runRow, bool) {
	for _, r := range m.runData {
		if r.active && r.stack == stack && inEngine(r.engine, engine) {
			return r, true
		}
	}
	return runRow{}, false
}

// cancelTarget is the active run the key acts on in the shown screen: the one of the marked stack, of the stack
// of the detail overview or under the cursor of the Runs list.
func (m *Model) cancelTarget() (runRow, bool) {
	switch m.area {
	case areaStacks:
		id, ok := m.list.Selected()
		r, isStack := m.rows[id]
		if !ok || !isStack || !m.stacksBarShown() || m.set.keyOpen {
			return runRow{}, false
		}
		return m.activeRunOf(r.name, r.engine)
	case areaDetail:
		stack, ok := m.detailStack()
		if !ok || m.pick != nil || m.formTab() || m.modal != nil {
			return runRow{}, false
		}
		return m.activeRunOf(stack, m.stackEngineOf(stack))
	case areaRuns:
		r, ok := m.selectedRun()
		return r, ok && r.active && !m.log.open && !m.runsList.Searching()
	}
	return runRow{}, false
}

// cancelHints offers the key where an active run is the target.
func (m *Model) cancelHints() []kittui.Hint {
	if _, ok := m.cancelTarget(); ok {
		return []kittui.Hint{{Action: actCancelRun, Label: textKeyCancelRun, Priority: 2}}
	}
	return nil
}

// cancelBarActions is the same for the action bar.
func (m *Model) cancelBarActions() []kittui.BarAction {
	if _, ok := m.cancelTarget(); ok {
		return []kittui.BarAction{{Action: actCancelRun, Label: textKeyCancelRun}}
	}
	return nil
}

// cancelRunKey asks to cancel the active run; handled is false where there is none, so the key does nothing.
func (m *Model) cancelRunKey() (tea.Cmd, bool) {
	r, ok := m.cancelTarget()
	if !ok {
		return nil, false
	}
	t := m.text
	ctx, stack := m.engineCtx(r.engine), r.stack
	m.askSetting(settingChange{title: textTitleCancelRun, question: t.Lookup(textAskCancelRun, stack),
		consequence: t.Lookup(textWhatCancelRun), danger: true, op: opCancelRun, name: stack,
		direct: func(b Backend) (any, error) {
			res, err := b.(CancelBackend).Cancel(ctx, stack)
			return cancelledRun{res}, err
		},
		args: m.engineArgs(r.engine, []string{"stack", "cancel", "--yes", "--output", "json", "--", stack}),
		decode: func(r sudoRun) (any, bool) {
			var v struct {
				Stack     string `json:"stack"`
				Run       string `json:"run"`
				Cancelled bool   `json:"cancelled"`
			}
			if !r.decode(&v) || !v.Cancelled {
				return nil, false
			}
			return cancelledRun{control.CancelResult{Stack: v.Stack, Run: v.Run}}, true
		}})
	return nil, true
}

// runsAction is a key of the Runs list that acts on the run under the cursor.
func (m *Model) runsAction(id kittui.ActionID) (tea.Cmd, bool) {
	switch {
	case id == actCancelRun:
		return m.cancelRunKey()
	case id == actRollback && !m.log.open:
		return m.rollbackFromRuns(), true
	}
	return nil, false
}
