package tui

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// formBackupEnable is the form that chooses the target of the regular backup.
const formBackupEnable formKind = 913

// The actions of the regular backup page. E, D and B are free on this page: the actions of the other pages that
// use them act there only.
const (
	actBackupOn  kittui.ActionID = "bkon"
	actBackupOff kittui.ActionID = "bkoff"
	actBackupNow kittui.ActionID = "bknow"
	// actBackupAdopt takes over a backup that was found.
	actBackupAdopt kittui.ActionID = "bkadopt"
)

func backupRegularKeys() []kittui.Action {
	return append([]kittui.Action{act(actBackupOn, kittui.LevelLetter, textKeyBkOn, "E"), act(actBackupOff, kittui.LevelLetter, textKeyBkOff, "D"),
		act(actBackupNow, kittui.LevelLetter, textKeyBkNow, "B"), act(actBackupAdopt, kittui.LevelLetter, textKeyBkAdopt, "W")}, append(backupRestoreKeysAll(), guideKeys()...)...)
}

// backupRegularKey moves through the list of the snapshots; up from its first row and esc lead to the lines above.
func (m *Model) backupRegularKey(id kittui.ActionID) (tea.Cmd, bool) {
	if l := m.backupSnapshotList(); l != nil {
		if _, handled := l.Act(id); handled {
			return nil, true
		}
	}
	if id == actUp || id == actBack {
		m.setZone(m.above())
		return nil, true
	}
	return m.tabKey(id)
}

// regularOn says the regular backup was read and is switched on, which off and run now need.
func (m *Model) regularOn() bool { return m.bk.reg.read && m.bk.reg.err == nil && m.bk.reg.res.Enabled }

func (m *Model) backupRegularFooter(common, nav []kittui.Hint) []kittui.Hint {
	own := []kittui.Hint{{Action: actBackupOn, Label: textKeyBkOn, Priority: 3}}
	if _, list := m.bk.reg.listed(); len(list) > 0 {
		own = append(own, kittui.Hint{Action: actBackupBrowse, Label: textKeyBkBrowse, Priority: 2},
			kittui.Hint{Action: actBackupRestore, Label: textKeyBkRestore, Priority: 2},
			kittui.Hint{Action: actBackupRestoreStack, Label: textKeyBkRestoreStack, Priority: 2},
			kittui.Hint{Action: actBackupCompare, Label: textKeyBkCompare, Priority: 2},
			kittui.Hint{Action: actBackupExport, Label: textKeyBkExport, Priority: 2})
	}
	own = append(own, kittui.Hint{Action: actBackupImport, Label: textKeyBkImport, Priority: 2})
	if len(m.bk.reg.foreign.Findings) > 0 {
		own = append(own, kittui.Hint{Action: actBackupAdopt, Label: textKeyBkAdopt, Priority: 2})
	}
	if m.regularOn() {
		own = append(own, kittui.Hint{Action: actBackupNow, Label: textKeyBkNow, Priority: 3},
			kittui.Hint{Action: actBackupOff, Label: textKeyBkOff, Priority: 2})
	}
	return append(append(own, common...), nav...)
}

func (m *Model) backupRegularButtons() []kittui.Hint {
	out := []kittui.Hint{pageButton(actBackupOn, textKeyBkOn)}
	if _, list := m.bk.reg.listed(); len(list) > 0 {
		out = append(out, pageButton(actBackupBrowse, textKeyBkBrowse), pageButton(actBackupRestore, textKeyBkRestore),
			pageButton(actBackupRestoreStack, textKeyBkRestoreStack), pageButton(actBackupCompare, textKeyBkCompare))
	}
	if len(m.bk.reg.foreign.Findings) > 0 {
		out = append(out, pageButton(actBackupAdopt, textKeyBkAdopt))
	}
	if m.regularOn() {
		out = append(out, pageButton(actBackupNow, textKeyBkNow), dangerButton(actBackupOff, textKeyBkOff))
	}
	return out
}

// backupRegularAction runs a key of the page; handled is false for a key it has no action for.
func (m *Model) backupRegularAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	switch id {
	case actBackupOn:
		return m.openBackupEnable(), true
	case actBackupAdopt:
		return m.openBackupAdopt(), true
	case actBackupBrowse:
		m.askBackupBrowse()
		return nil, true
	case actBackupRestore:
		return m.openBackupRestore(), true
	case actBackupRestoreStack:
		return m.openBackupRestoreStack(), true
	case actBackupCompare:
		m.askBackupCompare()
		return nil, true
	case actBackupExport:
		return m.openBackupExport(), true
	case actBackupImport:
		return m.openBackupImport(), true
	case actBackupOff, actBackupNow:
		if !m.regularOn() {
			m.warn(m.text.Lookup(textBkrNotOn))
		} else if id == actBackupOff {
			m.askBackupOff()
		} else {
			m.askBackupNow()
		}
		return nil, true
	}
	return nil, false
}

// openBackupEnable opens the choice of the target; without a target or a time it says what is missing instead.
func (m *Model) openBackupEnable() tea.Cmd {
	t, r := m.text, &m.bk.reg
	switch {
	case !m.bk.read || len(m.bk.st.Targets) == 0:
		m.warn(t.Lookup(textBkrNeedTarget))
		return nil
	case r.placeProblem != "":
		m.warn(t.Lookup(textBkrNoPlaceWarn, r.placeProblem))
		return nil
	}
	var choices []kittui.Choice
	for _, name := range slices.Sorted(maps.Keys(m.bk.st.Targets)) {
		choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(name), Label: dataLabel(name)})
	}
	f := m.newSettingsForm(formBackupEnable, textTitleBkEnable, []kittui.FormField{
		choiceField("target", textFieldBkTarget, textHintBkTarget, choices, r.res.Target)})
	if f != nil {
		f.form.SetLead(textLeadBkEnable)
	}
	return m.openForm(f)
}

// startMinutes is the start time of the backup place in minutes after midnight.
func (r *regularBackup) startMinutes() (int, bool) {
	hour, minute, _ := strings.Cut(r.place.Start, ":")
	h, errH := strconv.Atoi(hour)
	mi, errM := strconv.Atoi(minute)
	return h*60 + mi, errH == nil && errM == nil
}

// submitBackupEnable asks the change with the target chosen, at the time of the backup place of the schedule.
func (m *Model) submitBackupEnable(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t, r := m.text, &m.bk.reg
	name := string(v["target"].Choice)
	target, ok := m.bk.st.Targets[name]
	if !ok {
		f.problems(m.bad("target", textProblemRequired))
		return nil
	}
	start, ok := r.startMinutes()
	if !ok {
		f.problem(t.Lookup(textBkrNoPlaceWarn, r.place.Start), t.Lookup(textFormFix))
		return nil
	}
	args := hostchange.BackupEnableArgs(name, r.place.Days, start, r.zone)
	a := hostAsk{id: hostchange.ActionBackupEnable, args: args,
		question: t.Lookup(textAskBkEnable, name, kittui.Escape(target.Repository()), r.placeText()), final: t.Lookup(textWhatBkEnable),
		then: func(bool) tea.Cmd { return tea.Batch(m.readBackupRegular(), m.refreshGuide()) }}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}

func (m *Model) askBackupOff() {
	t := m.text
	m.askHost(hostAsk{id: hostchange.ActionBackupDisable, danger: true, question: t.Lookup(textAskBkOff, m.bk.reg.res.Target),
		final: t.Lookup(textWhatBkOff), then: func(bool) tea.Cmd { return m.readBackupRegular() }}, nil)
}

func (m *Model) askBackupNow() {
	t := m.text
	m.askHost(hostAsk{id: hostchange.ActionBackupRun, question: t.Lookup(textAskBkNow, m.bk.reg.res.Target), final: t.Lookup(textWhatBkNow),
		then: func(bool) tea.Cmd { return m.readBackupRegular() }}, nil)
}
