package stationtui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// releaseMsg names the newer stable release; updatedMsg is the end of its installation.
type (
	releaseMsg string
	updatedMsg struct{ err error }
)

// checkRelease looks for a newer release once in the background. Without an answer the interface says nothing.
func (m *model) checkRelease() tea.Cmd {
	if m.SelfUpdate == nil || !m.prefs.ReleaseCheck {
		return nil
	}
	ctx, newer := m.ctx, m.SelfUpdate.Newer
	return func() tea.Msg { return releaseMsg(newer(ctx)) }
}

// headerVersion is the running version beside the product name, and the step to the newer release once one is known.
func (m *model) headerVersion() kittui.HeaderVersion {
	v := kittui.HeaderVersion{Running: m.Version}
	if m.updateOffered() {
		v.Newer, v.Action = m.latest, kittui.ActionUpdate
	}
	return v
}

func (m *model) updateOffered() bool { return m.latest != "" && m.prefs.ReleaseCheck }

// askUpdate asks to install the newer release. The command gets the terminal, where sudo asks for the password.
func (m *model) askUpdate() {
	if !m.updateOffered() || m.busy != "" {
		return
	}
	cmd, line, err := m.SelfUpdate.Command()
	if err != nil {
		m.failed(err)
		return
	}
	m.openDialog(kittui.DialogSpec{Title: textTitleUpdate, Question: m.text.Lookup(textAskUpdate, m.Version, m.latest),
		Consequence: m.text.Lookup(textWhatUpdate), Details: []kittui.DialogLine{{Prefix: "$ ", Text: line, Style: kittui.StyleHint}},
		Answers: []kittui.Answer{{Action: tuiparts.ActYes, Label: textAnswerUpdate}, {Action: tuiparts.ActNo, Label: tuiparts.TextAnswerCancel}},
		Default: tuiparts.ActNo, CloseOutside: tuiparts.ActNo}, func(answer kittui.ActionID) (tea.Cmd, bool) {
		if answer != tuiparts.ActYes {
			return nil, true
		}
		m.busy = textBusyUpdate
		return m.exec(cmd, func(err error) tea.Msg { return updatedMsg{err: err} }), true
	})
}

// takeUpdated says how the installation ended. This program keeps running as the release before.
func (m *model) takeUpdated(err error) {
	m.busy = ""
	if err != nil {
		m.msgs.Report(m.now(), "update", kittui.MessageError, m.text.Lookup(kittui.TextError, m.text.Lookup(textUpdateFailed, err.Error())))
		return
	}
	m.msgs.Settle("update")
	m.latest = ""
	m.say(kittui.MessageResult, m.text.Lookup(textUpdated))
}
