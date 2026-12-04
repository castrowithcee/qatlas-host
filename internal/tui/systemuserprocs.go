package tui

import (
	"strconv"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// Locking a user whose processes run can end them too, and deleting one needs it: both ask the chain once and
// run it as separate changes, so each has its own journal entry.

// formUserLock asks, for a user with running processes, whether the lock ends the sessions too.
const formUserLock formKind = formNotifyEdit + 1

const (
	fieldUserSessions = "sessions"
	sessionsKeep      = "keep"
	sessionsEnd       = "end"
	// maxProcessLines is how many processes the preview names before it counts the rest.
	maxProcessLines = 8
)

// procDir is the process file system System reads for the processes of a user; tests replace it.
var procDir = "/proc"

func (m *Model) userHost() hostchange.UserHost {
	return hostchange.UserHost{Accounts: m.accountsReader(), Proc: procDir}
}

// userProcesses lists the processes the chain would end; none for a user whose processes are not ended here, or
// whose processes cannot be read, where the root command keeps the last word.
func (m *Model) userProcesses(u hostadmin.User) []hostchange.Process {
	if !hostadmin.Regular(u.UID) {
		return nil
	}
	procs, err := hostchange.UserProcesses(m.userHost(), u.Name)
	if err != nil {
		return nil
	}
	return procs
}

// processLines is the preview of the processes: PID and command, the first few.
func processLines(procs []hostchange.Process) []kittui.DialogLine {
	var lines []kittui.DialogLine
	for i, p := range procs {
		if i == maxProcessLines {
			break
		}
		lines = append(lines, kittui.DialogLine{Prefix: strconv.Itoa(p.PID) + " ", Text: kittui.Escape(p.Command), Style: kittui.StyleHint})
	}
	return lines
}

// askChain confirms the steps as one question and runs them in order. It reports whether the confirmation is open;
// a refusal of a step, or of the engine and linger checks, goes to the form f or the message line.
func (m *Model) askChain(question, final string, procs []hostchange.Process, u hostadmin.User, steps []hostAsk, f *settingsForm) bool {
	refuse := func(text string) bool {
		if f != nil {
			f.problem(text, m.text.Lookup(textFormFix))
		} else {
			m.failure = m.text.Lookup(kittui.TextError, text)
		}
		return false
	}
	if err := hostchange.CheckEndProcesses(m.userHost(), u.Name, procs); err != nil {
		return refuse(err.Error())
	}
	var commands []string
	var irreversible string
	for i := range steps {
		steps[i].question = question
		p, refusal := m.planHost(steps[i])
		if refusal != "" {
			return refuse(refusal)
		}
		commands = append(commands, p.commands...)
		if p.notReversible != "" {
			irreversible = p.notReversible
		}
	}
	for i := len(steps) - 2; i >= 0; i-- {
		next := steps[i+1]
		steps[i].next = &next
	}
	first := steps[0]
	first.final, first.danger, first.risk = final, true, m.riskOf(u, nil)
	first.lead = append([]kittui.DialogLine{{Text: m.text.Lookup(textProcessesEnd, len(procs)), Style: kittui.StyleHint}}, processLines(procs)...)
	if len(procs) > maxProcessLines {
		first.lead = append(first.lead, kittui.DialogLine{Text: m.text.Lookup(textProcessesMore, len(procs)-maxProcessLines), Style: kittui.StyleHint})
	}
	m.confirmHost(hostPlanned{ask: first, commands: commands, notReversible: irreversible})
	return m.modal != nil
}

// lockSteps are the lock of u and, behind it, the end of its processes.
func lockSteps(u hostadmin.User) []hostAsk {
	return []hostAsk{{id: hostchange.ActionUserLock, args: []string{u.Name}},
		{id: hostchange.ActionUserEndProcesses, args: []string{u.Name}}}
}

// deleteSteps are the lock, the end of the processes and the delete; a user locked in full needs no lock.
func deleteSteps(u hostadmin.User, del hostAsk) []hostAsk {
	steps := append(lockSteps(u), del)
	if u.Locked != nil && *u.Locked && u.Expired != nil && *u.Expired {
		steps = steps[1:]
	}
	return steps
}

// pickLock handles the lock before the plain question: the guard against locking oneself, and the form for a user
// with running processes. handled is false where the plain question follows.
func (m *Model) pickLock(u hostadmin.User) (handled bool, cmd tea.Cmd) {
	if msg := m.selfGuard(u, textSelfLock, true); msg != "" {
		m.warn(msg)
		return true, nil
	}
	if len(m.userProcesses(u)) > 0 {
		return true, m.openForm(m.userLockForm(u))
	}
	return false, nil
}

func (m *Model) userLockForm(u hostadmin.User) *settingsForm {
	f := m.userForm(formUserLock, textTitleLockUser, userForm{user: u}, []kittui.FormField{
		choiceField(fieldUserSessions, textFieldSessions, textHintSessions,
			[]kittui.Choice{choice(sessionsKeep, textSessionsKeep), choice(sessionsEnd, textSessionsEnd)}, sessionsKeep),
	})
	if f != nil {
		f.form.SetLead(textLeadLockUser)
	}
	return f
}

func (m *Model) submitUserLock(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	u, t := f.user.user, m.text
	var ok bool
	if v[fieldUserSessions].Choice == sessionsEnd {
		ok = m.askChain(t.Lookup(textAskLockEnd, u.Name), "", m.userProcesses(u), u, lockSteps(u), f)
	} else {
		ok = m.askHost(m.lockAsk(u), f)
	}
	if ok {
		m.dropForm()
	}
	return nil
}

// lockAsk is the plain lock: running sessions stay open.
func (m *Model) lockAsk(u hostadmin.User) hostAsk {
	t := m.text
	return hostAsk{id: hostchange.ActionUserLock, args: []string{u.Name}, risk: m.riskOf(u, nil),
		question: t.Lookup(textAskLock, u.Name), note: t.Lookup(textLockStays)}
}
