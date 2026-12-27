package tui

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The actions of the Unusual activity page: M marks the origin of an entry or a finding as known, x clears a
// suspicion after a form for the reason, G compares the program files now.

// formSecurityClear is the form of the reason that clears a suspicion.
const formSecurityClear formKind = 976

const fieldClearReason = "reason"

// markedAnomalyRow is the row under the cursor.
func (m *Model) markedAnomalyRow() (anomalyRow, bool) {
	l := m.securityList()
	if l == nil {
		return anomalyRow{}, false
	}
	id, ok := l.Selected()
	r, found := m.sec.an.byID[id]
	return r, ok && found
}

// anomalyHints are the actions that apply now, the one for the marked row first.
func (m *Model) anomalyHints() []kittui.Hint {
	p := &m.sec.an
	if !p.read || p.list.Searching() {
		return nil
	}
	var out []kittui.Hint
	if r, ok := m.markedAnomalyRow(); ok {
		out = m.measureHints(r)
		switch {
		case r.suspicion != nil, r.of != nil:
			out = append(out, kittui.Hint{Action: actClear, Label: textKeyClear, Priority: 3})
		case r.finding != nil, r.program != nil, r.files != nil, r.file != nil, r.anomaly != nil && r.anomaly.Address != "" && !r.anomaly.Known:
			out = append(out, kittui.Hint{Action: actKnown, Label: textKeyKnown, Priority: 3})
		}
	}
	if p.res.ProgramCheck != nil {
		out = append(out, kittui.Hint{Action: actProgramCheck, Label: textKeyProgramCheck, Priority: 2})
	}
	if p.res.FileCheck != nil {
		out = append(out, kittui.Hint{Action: actFileCheck, Label: textKeyFileCheck, Priority: 2})
	}
	// Last, so that a narrow button row drops it before the actions on what was found.
	if p.res.Reaction != nil {
		out = append(out, kittui.Hint{Action: actEdit, Label: textKeyReaction, Priority: 1})
	}
	return out
}

// anomalyAction is the action of a key on the page; nil for a key that does not apply now.
func (m *Model) anomalyAction(id kittui.ActionID) func() tea.Cmd {
	for _, h := range m.anomalyHints() {
		if h.Action != id {
			continue
		}
		switch id {
		case actKnown:
			return m.askKnown
		case actClear:
			return m.openClearForm
		case actApprove:
			return m.askMeasures
		case actRecipeInstall:
			return m.askBanTool
		case actEdit:
			return m.openReactionForm
		}
		if id == actFileCheck {
			return m.askFileCheck
		}
		return m.askProgramCheck
	}
	return nil
}

// askKnown asks to mark the marked entry as known, with the exact sudo command.
func (m *Model) askKnown() tea.Cmd {
	r, ok := m.markedAnomalyRow()
	switch {
	case !ok:
		return nil
	case r.finding != nil:
		m.askAccept(r.finding.ID, m.findingDetail(*r.finding))
		return nil
	case r.program != nil:
		m.askAccept(r.program.ID, m.programFindingDetail(*r.program))
		return nil
	case r.files != nil:
		m.askAcceptFiles(r.files.ID, m.fileGroupSubject(*r.files))
		return nil
	case r.file != nil:
		m.askAcceptFiles(r.file.ID, r.file.Path)
		return nil
	case r.anomaly == nil || r.anomaly.Address == "" || r.anomaly.Known:
		return nil
	}
	a, t := r.anomaly, m.text
	m.askSudo(sudoAsk{title: textTitleKnown, question: t.Lookup(textAskKnown, kittui.Escape(a.Address)), consequence: t.Lookup(textWhatKnown),
		args: []string{"host", "security", "known", a.Address, "--output", "json"},
		done: func(r sudoRun) tea.Cmd {
			var res control.HostSecurityKnownResult
			if !r.decode(&res) || res.Address == "" {
				m.failAs("known:"+a.Address, r.problem)
				return nil
			}
			m.msgs.Settle("known:" + a.Address)
			m.done(t.Lookup(textAnoMarked, kittui.Escape(res.Address)))
			return m.readAnomalies()
		}})
	return nil
}

// askAccept asks to mark a finding as known.
func (m *Model) askAccept(id int64, what string) {
	t, key := m.text, "accept:"+strconv.FormatInt(id, 10)
	m.askSudo(sudoAsk{title: textTitleAccept, question: t.Lookup(textAskAccept, kittui.Escape(what)), consequence: t.Lookup(textWhatAccept),
		args: []string{"host", "security", "accept", strconv.FormatInt(id, 10), "--output", "json"},
		done: func(r sudoRun) tea.Cmd {
			// The command prints its own field name, not that of the answer of the service.
			var res struct {
				ID int64 `json:"accepted"`
			}
			if !r.decode(&res) || res.ID != id {
				m.failAs(key, r.problem)
				return m.readAnomalies()
			}
			m.msgs.Settle(key)
			m.done(t.Lookup(textAnoAccepted, kittui.Escape(what)))
			return m.readAnomalies()
		}})
}

// openClearForm asks why the marked suspicion is resolved.
func (m *Model) openClearForm() tea.Cmd {
	r, ok := m.markedAnomalyRow()
	if r.of != nil {
		r.suspicion = r.of
	}
	if !ok || r.suspicion == nil {
		return nil
	}
	s := *r.suspicion
	f := m.newSettingsForm(formSecurityClear, textTitleClear, []kittui.FormField{textField(fieldClearReason, textFieldClearReason, textHintClearReason, "")})
	if f == nil {
		return nil
	}
	f.suspicion, f.titleArg = &s, s.User+" "+s.Address
	f.form.SetLead(textLeadClear)
	return m.openForm(f)
}

// submitSecurityClear turns the reason into the question of the root command. The reason stands after "--", so one that
// starts like an option stays a reason.
func (m *Model) submitSecurityClear(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	reason := strings.TrimSpace(v[fieldClearReason].Text)
	switch {
	case reason == "":
		f.problems(m.bad(fieldClearReason, textProblemReasonEmpty))
		return nil
	case utf8.RuneCountInString(reason) > control.HostSecurityMaxReasonChars:
		f.problems(m.bad(fieldClearReason, textProblemReasonLong, control.HostSecurityMaxReasonChars))
		return nil
	case strings.IndexFunc(reason, unicode.IsControl) >= 0:
		f.problems(m.bad(fieldClearReason, textProblemReasonChars))
		return nil
	}
	t, s := m.text, *f.suspicion
	id := strconv.FormatInt(s.ID, 10)
	key := "clear:" + id
	m.askSudo(sudoAsk{title: textTitleClear, question: t.Lookup(textAskClear, kittui.Escape(s.User), kittui.Escape(s.Address)),
		consequence: t.Lookup(textWhatClear),
		args:        []string{"host", "security", "clear", "--output", "json", "--", id, reason},
		done: func(r sudoRun) tea.Cmd {
			var res struct {
				ID int64 `json:"cleared"`
			}
			if !r.decode(&res) || res.ID != s.ID {
				m.failAs(key, r.problem)
				return m.readAnomalies()
			}
			m.msgs.Settle(key)
			m.done(t.Lookup(textAnoCleared, kittui.Escape(s.User), kittui.Escape(s.Address)))
			return m.readAnomalies()
		}})
	if m.modal != nil {
		m.dropForm()
	}
	return nil
}

// askProgramCheck asks to start the comparison of the program files now.
func (m *Model) askProgramCheck() tea.Cmd {
	m.askCheck("programcheck", "check", textTitleProgramCheck, textAskProgramCheck, textWhatProgramCheck,
		[3]kittui.TextID{textAnoCheckStarted, textAnoCheckWaiting, textAnoCheckRunning})
	return nil
}

// askCheck asks to start the check that "host security <verb>" runs; said are the messages for a check that was started,
// waits or runs already.
func (m *Model) askCheck(key, verb string, title, question, what kittui.TextID, said [3]kittui.TextID) {
	t := m.text
	m.askSudo(sudoAsk{title: title, question: t.Lookup(question), consequence: t.Lookup(what),
		args: []string{"host", "security", verb, "--output", "json"},
		done: func(r sudoRun) tea.Cmd {
			var res struct {
				State string `json:"state"`
			}
			switch {
			case !r.decode(&res):
				m.failAs(key, r.problem)
				return nil
			case res.State == "started":
				m.done(t.Lookup(said[0]))
			case res.State == "waiting":
				m.info(t.Lookup(said[1]))
			case res.State == "running":
				m.info(t.Lookup(said[2]))
			default:
				m.failAs(key, t.Lookup(textSudoErrOutput))
				return nil
			}
			m.msgs.Settle(key)
			return m.readAnomalies()
		}})
}
