package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/releasehint"
)

// Before a recipe, a collection or a profile with recipes is installed, the interface names a newer release of qhost
// and offers to update first: a fix to a recipe comes with a release only.

// releaseHintMsg answers the one lookup before an installation.
type releaseHintMsg struct {
	latest  string
	err     error
	install func() tea.Cmd
	drop    func()
}

// installsRecipe reports whether the change installs a tool of a recipe or hands one to qhost.
func installsRecipe(a hostAsk) bool {
	return a.id == hostchange.ActionRecipeInstall || a.id == hostchange.ActionRecipeTakeOver
}

// beforeInstall runs install, after the question about a newer release where there is one. drop, which may be nil,
// overwrites what install holds when it never runs.
func (m *Model) beforeInstall(install func() tea.Cmd, drop func()) tea.Cmd {
	if drop == nil {
		drop = func() {}
	}
	switch {
	case !m.releaseWanted():
		return install()
	case m.rel.checked:
		return m.offerUpdate(m.rel.latest, install, drop)
	case m.rel.asking:
		drop()
		m.warn(m.text.Lookup(textActionBusy))
		return nil
	}
	m.rel.asking = true
	m.result = m.text.Lookup(textSelfUpdateChecking)
	ctx, check := m.ctx, m.selfCheck
	return func() tea.Msg {
		latest, err := releasehint.Lookup(ctx, func(ctx context.Context) (string, bool, error) {
			st, err := check(ctx)
			return st.Latest, st.Available, err
		})
		return releaseHintMsg{latest, err, install, drop}
	}
}

// step goes on with the installation unless the person has opened something else meanwhile.
func (h releaseHintMsg) step(m *Model) tea.Cmd {
	m.rel.asking, m.result = false, ""
	if h.err == nil {
		m.rel.checked = true
		if h.latest != "" {
			m.rel.latest = h.latest
		}
	}
	if m.modal != nil || m.set.form != nil || m.busy() || m.settingsBusy() {
		h.drop()
		m.warn(m.text.Lookup(textActionBusy))
		return nil
	}
	return m.offerUpdate(h.latest, h.install, h.drop)
}

// offerUpdate asks to update first, to install anyway or to cancel; without a newer release it installs.
func (m *Model) offerUpdate(latest string, install func() tea.Cmd, drop func()) tea.Cmd {
	// The release this session has installed already is the one that runs the installation.
	if latest == "" || latest == m.updatedTo {
		return install()
	}
	t := m.text
	dialog, err := m.newDialog(kittui.DialogSpec{Title: textTitleReleaseHint, Question: t.Lookup(textAskReleaseHint, kittui.Escape(latest)),
		Consequence: t.Lookup(textWhatReleaseHint),
		Answers: []kittui.Answer{{Action: actYes, Label: textAnswerUpdateFirst}, {Action: actInstallAnyway, Label: textAnswerInstallAnyway},
			{Action: actNo, Label: textAnswerCancel}},
		Default: actNo, Keys: kittui.DialogKeys{Enter: actEnter}})
	if err != nil {
		drop()
		m.failure = t.Lookup(kittui.TextError, err.Error())
		return nil
	}
	m.modal = &modal{kind: modalAsk, screen: titleScreen(textTitleReleaseHint), dialog: dialog,
		on: map[kittui.ActionID]func() tea.Cmd{
			actYes:           func() tea.Cmd { drop(); return m.beginSelfUpdate() },
			actInstallAnyway: install,
			actNo:            func() tea.Cmd { drop(); return nil },
		}}
	return nil
}
