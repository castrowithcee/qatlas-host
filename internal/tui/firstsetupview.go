package tui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// fsView draws the steps with what is done and, below them, the next step in a few sentences.
func (m *Model) fsView(width, height int) string {
	t, s := m.text, &m.sec.setup
	phase, acts := m.fsNext()
	var lines []string
	if s.read {
		lines = append(m.fsRows(width), "")
	}
	lines = append(lines, m.heading(textFsNext, width))
	for i, text := range m.fsTexts(phase, acts) {
		style := kittui.StyleText
		if i > 0 {
			style = kittui.StyleHint
		}
		lines = append(append(lines, ""), m.wrapped(detailMargin, style, text, width)...)
	}
	if phase == setupPortLogin || phase == setupDone && s.st.Port == firstsetup.PortDefault {
		lines = append(append(lines, ""), m.wrapped(detailMargin, kittui.StyleWarn, t.Lookup(textSecPortProvider), width)...)
	}
	return strings.Join(lines[:min(len(lines), height)], "\n")
}

// fsRows are the steps of the setup, each with whether it is done.
func (m *Model) fsRows(width int) []string {
	t, s := m.text, &m.sec.setup
	st := s.st
	ports := make([]string, len(st.Ports))
	for i, p := range st.Ports {
		ports[i] = strconv.Itoa(p)
	}
	port := strings.Join(ports, ", ")
	if st.Port == firstsetup.PortTrial {
		port += " (" + t.Lookup(textSecPortTrial) + ")"
	}
	admin := t.Lookup(textFsOpen)
	if st.Admin != "" {
		admin = st.Admin
	}
	rows := []struct {
		label kittui.TextID
		value string
		done  bool
	}{
		{textFsRowAdmin, admin, st.Admin != ""},
		{textFsRowTest, m.doneText(s.tested || st.Hardened), s.tested || st.Hardened},
		{textFsRowHarden, m.doneText(st.Hardened), st.Hardened},
		{textFsRowRoot, m.doneText(st.RootLocked), st.RootLocked},
		{textFsRowPort, port, true},
	}
	return m.framed(t.Lookup(textPageFirstSetup), "", width, 0, func(int) []string {
		var out []string
		for _, r := range rows {
			style := kittui.StyleText
			if !r.done {
				style = kittui.StyleWarn
			}
			out = append(out, strings.Repeat(" ", detailIndent)+kittui.Escape(t.Lookup(r.label))+": "+m.styles.Render(style, kittui.Escape(r.value)))
		}
		return out
	})
}

func (m *Model) doneText(done bool) string {
	if done {
		return m.text.Lookup(textFsDone)
	}
	return m.text.Lookup(textFsOpen)
}

// fsTexts are the sentences of the next step: what it does, then what follows.
func (m *Model) fsTexts(phase setupPhase, acts []firstsetup.Action) []string {
	t, st := m.text, m.sec.setup.st
	switch phase {
	case setupOff:
		return []string{t.Lookup(textFsOff)}
	case setupReading:
		return []string{t.Lookup(textSecReading)}
	case setupFailed:
		return []string{t.Lookup(textFsFailed, m.sec.setup.err)}
	case setupAdmin:
		return []string{t.Lookup(textFsAdmin), t.Lookup(textFsAdminThen)}
	case setupWait:
		return []string{t.Lookup(textFsWait, st.Admin), t.Lookup(textFsWaitPassword, st.Admin)}
	case setupContinue:
		return []string{t.Lookup(textFsContinue, st.Admin), t.Lookup(textFsContinueThen)}
	case setupStep:
		return m.fsStepTexts(acts[0])
	case setupPortLogin:
		return []string{t.Lookup(textFsPortLogin, st.NewPort, st.Admin), t.Lookup(textFsPortLoginThen)}
	case setupPortConfirm:
		return []string{t.Lookup(textFsPortConfirm, st.NewPort), t.Lookup(textFsPortThen)}
	}
	if st.Port == firstsetup.PortDefault {
		return []string{t.Lookup(textFsComplete, st.Admin), t.Lookup(textFsPortOffer)}
	}
	return []string{t.Lookup(textFsComplete, st.Admin), t.Lookup(textFsNothing)}
}

func (m *Model) fsStepTexts(a firstsetup.Action) []string {
	t := m.text
	switch a.ID {
	case hostchange.ActionSSHHarden:
		return []string{t.Lookup(textFsHarden), t.Lookup(textFsHardenThen)}
	case hostchange.ActionUserLock:
		return []string{t.Lookup(textFsRoot), t.Lookup(textFsRootThen, m.sec.setup.st.Admin)}
	}
	port := m.sec.setup.st.NewPort
	return []string{t.Lookup(textFsFinish, port), t.Lookup(textAskSSHFinishWhat, strconv.Itoa(port))}
}

// fsKey is the label of the key that runs the next step; empty where this session has none to run.
func (m *Model) fsKey() kittui.TextID {
	phase, acts := m.fsNext()
	switch phase {
	case setupAdmin:
		return textKeyFsAdmin
	case setupStep:
		switch acts[0].ID {
		case hostchange.ActionSSHHarden:
			return textKeySSHHarden
		case hostchange.ActionUserLock:
			return textKeyFsRoot
		}
		return textKeySSHFinish
	case setupPortConfirm:
		return textKeySSHConfirm
	case setupDone:
		if m.sec.setup.st.Port == firstsetup.PortDefault {
			return textKeySSHPort
		}
	}
	return ""
}

func (m *Model) fsHints() []kittui.Hint {
	if l := m.fsKey(); l != "" {
		return []kittui.Hint{{Action: actEnter, Label: l, Priority: 3}}
	}
	return nil
}

func (m *Model) fsBarActions() []kittui.BarAction {
	if l := m.fsKey(); l != "" {
		return []kittui.BarAction{barButton(actEnter, l)}
	}
	return nil
}

// fsAction is enter on the page: the next step, where this session has one to run.
func (m *Model) fsAction(id kittui.ActionID) func() tea.Cmd {
	if id != actEnter || m.fsKey() == "" {
		return nil
	}
	return m.fsRun
}
