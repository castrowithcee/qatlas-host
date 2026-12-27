package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// --- delete ---

// The choices for the home of a deleted user.
const (
	homeKeep   = "keep"
	homeDelete = "delete"
)

// openUserDelete asks whether the home of the marked user goes too, and save leads to the red confirmation. Keeping
// the home is the default and the only delete that can be undone.
func (m *Model) openUserDelete() tea.Cmd {
	u, ok := m.selectedUser()
	if !ok {
		return nil
	}
	if msg := m.selfGuard(u, textSelfDelete, true); msg != "" {
		m.warn(msg)
		return nil
	}
	f := m.userForm(formUserDelete, textTitleDeleteUser, userForm{user: u}, []kittui.FormField{
		choiceField(fieldUserHome, textFieldHome, textHintHome, []kittui.Choice{choice(homeKeep, textHomeKeep), choice(homeDelete, textHomeDelete)}, homeKeep),
	})
	if f != nil {
		f.form.SetLead(textLeadDeleteUser)
	}
	return m.openForm(f)
}

func (m *Model) submitUserDelete(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	u, t := f.user.user, m.text
	a := hostAsk{id: hostchange.ActionUserDelete, args: []string{u.Name}, question: t.Lookup(textAskDeleteKeep, u.Name),
		risk: m.riskOf(u, nil), danger: true, note: t.Lookup(textDeleteKeeps)}
	if v[fieldUserHome].Choice == homeDelete {
		a.args, a.question, a.note = append(a.args, "with-home"), t.Lookup(textAskDeleteHome, u.Name), ""
		a.final = strings.TrimSpace(m.homeRiskText(u) + " " + t.Lookup(textDeleteFinal, u.Home))
	}
	if procs := m.userProcesses(u); len(procs) > 0 {
		question := t.Lookup(textAskDeleteChain, u.Name, a.question)
		if m.askChain(question, a.final, procs, u, deleteSteps(u, a), f) {
			m.dropForm()
		}
		return nil
	}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}

// homeRiskText says each way deleting the home of u reaches beyond its own files, in one plain sentence each. It
// reads only what the user running the interface may read.
func (m *Model) homeRiskText(u hostadmin.User) string {
	t := m.text
	risks, err := hostchange.HomeRisks(m.accountsReader(), u.Name, u.Home)
	var parts []string
	for _, r := range risks {
		who := strings.Join(r.Who, ", ")
		switch r.Kind {
		case hostchange.HomeSystemPath:
			parts = append(parts, t.Lookup(textHomeSystem, u.Home))
		case hostchange.HomeHoldsHome:
			parts = append(parts, t.Lookup(textHomeHolds, u.Home, who))
		case hostchange.HomeLink:
			parts = append(parts, t.Lookup(textHomeLink, u.Home))
		case hostchange.HomeNotDirectory:
			parts = append(parts, t.Lookup(textHomeNotDir, u.Home))
		case hostchange.HomeForeignOwner:
			parts = append(parts, t.Lookup(textHomeOwner, u.Home, who))
		}
	}
	if err != nil {
		parts = append(parts, t.Lookup(textHomeUnread, u.Home, err.Error()))
	}
	return strings.Join(parts, " ")
}
