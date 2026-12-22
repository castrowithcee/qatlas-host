package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

const formStationPerm formKind = 996

// openStationPermOn opens the form that switches the marked group on. Its fields start empty: the fingerprint is
// typed from what the station shows, never taken from this host.
func (m *Model) openStationPermOn() tea.Cmd {
	if !m.canAllow() {
		m.warnNotAllowable()
		return nil
	}
	if r, ok := m.markedStationRow(); ok {
		return m.openStationAllStacks(r)
	}
	h, _ := m.markedPermission()
	f := m.newSettingsForm(formStationPerm, textTitleStationPerm, []kittui.FormField{
		textField("key", textFieldPermKey, textHintPermKey, ""),
		textField("expires", textFieldPermExpires, textHintPermExpires, ""),
	})
	if f != nil {
		f.form.SetLead(textLeadStationPerm)
		f.station = h.Group
	}
	return m.openForm(f)
}

// warnNotAllowable says why the marked row cannot be switched on.
func (m *Model) warnNotAllowable() {
	v := m.sys.stn.open
	if v == nil || !v.read {
		return
	}
	switch id, _ := v.list.Selected(); {
	case id == accessRow:
		m.warn(m.text.Lookup(textPermAccessWhy))
	case v.role != control.StationRolePropose:
		m.warn(m.text.Lookup(textPermRoleRead))
	}
}

func (m *Model) submitStationPerm(f *settingsForm, values map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	v := m.sys.stn.open
	if v == nil {
		m.dropForm()
		return nil
	}
	key, expires := strings.TrimSpace(values["key"].Text), strings.TrimSpace(values["expires"].Text)
	var ps []kittui.FormProblem
	if !stationperms.ValidKey(key) {
		ps = append(ps, m.bad("key", textProblemPermKey))
	}
	if expires != "" {
		if end, err := stationperms.ParseDate(expires); err != nil || !m.now().Before(end.In(time.UTC)) {
			ps = append(ps, m.bad("expires", textProblemPermExpires))
		}
	}
	if len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	group := f.station
	if engine, ok := strings.CutPrefix(group, offerRowPrefix); ok {
		m.askStationAllStacks(f, v.id, engine, key, expires)
		return nil
	}
	args := []string{v.id, group, key}
	if expires != "" {
		args = append(args, expires)
	}
	a := hostAsk{id: hostchange.ActionPermissionAdd, args: args,
		question: m.text.Lookup(textAskPermOn, kittui.Escape(v.id), group), note: m.text.Lookup(textWhatPermOn),
		lead: dialogLines([]string{m.text.Lookup(permGroupText(group))})}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}

// askStationPermOff asks to take the permission of the marked group back.
func (m *Model) askStationPermOff() tea.Cmd {
	if !m.canWithdraw() {
		return nil
	}
	if r, ok := m.markedStationRow(); ok {
		m.askGrantWithdraw(r.grant.Grant, r.engine, func(e string, a []string) []string { return withEngineFlag(a, e) })
		return nil
	}
	h, _ := m.markedPermission()
	id := m.sys.stn.open.id
	m.askHost(hostAsk{id: hostchange.ActionPermissionRemove, args: []string{id, h.Group},
		question: m.text.Lookup(textAskPermOff, h.Group, kittui.Escape(id)), note: m.text.Lookup(textWhatPermOff)}, nil)
	return nil
}
