package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// The actions of Host > Updates refresh the package list and install updates. They run as the root actions
// packages.refresh, packages.upgrade and packages.upgrade-security through `sudo qhost host apply`, which takes the
// terminal over so that the output of the package manager shows while it runs.

// maxUpdateLines is how many packages the confirmation names before it counts the rest.
const maxUpdateLines = 8

// isUpdatesAction reports whether id is one of the actions of the updates page.
func isUpdatesAction(id kittui.ActionID) bool {
	switch id {
	case actUpdatesRefresh, actUpdatesInstall, actUpdatesSecurity:
		return true
	}
	return false
}

// updatesAction is the action of a key on the updates page; nil for a key that is none there.
func (m *Model) updatesAction(id kittui.ActionID) func() tea.Cmd {
	if a := m.rebootAction(id); a != nil {
		return a
	}
	if a := m.restartListAction(id); a != nil {
		return a
	}
	if a := m.autoAction(id); a != nil {
		return a
	}
	if !isUpdatesAction(id) || m.sys.updatesList() == nil {
		return nil
	}
	return func() tea.Cmd { return m.askUpdatesAction(id) }
}

// installable are the updates the package manager can install now, all or only the security ones.
func (p *updatesPage) installable(securityOnly bool) []pkgmgr.Update {
	var out []pkgmgr.Update
	for _, u := range p.ov.Updates {
		if !u.Held && (u.Security || !securityOnly) {
			out = append(out, u)
		}
	}
	return out
}

// askUpdatesAction asks for the action. The packages come from the page as it was read; the root command reads
// them again and refuses anything that is no longer a security update.
func (m *Model) askUpdatesAction(id kittui.ActionID) tea.Cmd {
	t, p := m.text, &m.sys.upd
	then := func(bool) tea.Cmd { return m.readUpdates() }
	wait := t.Lookup(textWaitUnbounded)
	if lw := pkgmgr.LockWaitFor(p.ov.Backend); lw > 0 {
		wait = t.Lookup(textWaitBounded, int(lw.Minutes()))
	}
	if id == actUpdatesRefresh {
		m.askHost(hostAsk{id: hostchange.ActionPackagesRefresh, live: true, question: t.Lookup(textAskUpdRefresh),
			final: t.Lookup(textWhatUpdRefresh) + " " + wait, then: then}, nil)
		return nil
	}
	if p.noList != "" {
		m.warn(t.Lookup(textUpdNoList, p.noList))
		return nil
	}
	security := id == actUpdatesSecurity
	list := p.installable(security)
	if len(list) == 0 {
		m.warn(t.Lookup(textUpdNothing))
		return nil
	}
	a := hostAsk{id: hostchange.ActionPackagesUpgrade, live: true, question: t.Lookup(textAskUpdAll),
		final: t.Lookup(textWhatUpdAll) + " " + wait, then: then}
	if security {
		a.id, a.question, a.final = hostchange.ActionPackagesUpgradeSecurity, t.Lookup(textAskUpdSecurity), t.Lookup(textWhatUpdSecurity)+" "+wait
		for _, u := range list {
			a.args = append(a.args, u.Package)
		}
	}
	for i, u := range list {
		if i == maxUpdateLines {
			a.lead = append(a.lead, kittui.DialogLine{Text: t.Lookup(textUpdMore, len(list)-maxUpdateLines), Style: kittui.StyleHint})
			break
		}
		a.lead = append(a.lead, kittui.DialogLine{Prefix: "- ", Text: fmt.Sprintf("%s  %s -> %s", u.Package, orNone(t, u.Installed), orNone(t, u.Available))})
	}
	m.askHost(a, nil)
	return nil
}

// updatesHints are the keys of the actions of the updates page: only the refresh while a package list is not loaded.
func (p *updatesPage) updatesHints() []kittui.Hint {
	refresh := kittui.Hint{Action: actUpdatesRefresh, Label: textKeyUpdRefresh, Priority: 3}
	if p.noList != "" {
		return []kittui.Hint{refresh}
	}
	return []kittui.Hint{refresh,
		{Action: actUpdatesInstall, Label: textKeyUpdInstall, Priority: 3},
		{Action: actUpdatesSecurity, Label: textKeyUpdSecurity, Priority: 3}}
}

// updatesButtons are the buttons of the updates page.
func (m *Model) updatesButtons() []kittui.Hint {
	var out []kittui.Hint
	if m.sys.updatesList() != nil {
		out = m.sys.upd.updatesHints()
	}
	if m.sys.updatesList() != nil && m.sys.upd.restartPackages() {
		out = append(out, pageButton(actRebootList, textKeyRebootList))
	}
	return append(append(out, m.rebootButtons()...), m.autoButtons()...)
}
