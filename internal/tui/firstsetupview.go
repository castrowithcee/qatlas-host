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
	for i, text := range append(m.fsTexts(phase, acts), m.fsFileTexts(phase)...) {
		style := kittui.StyleText
		if i > 0 {
			style = kittui.StyleHint
		}
		lines = append(append(lines, ""), m.wrapped(detailMargin, style, text, width)...)
	}
	if phase == setupPortLogin || phase == setupOffer && m.fsOffered() == firstsetup.StepPort {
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
	rows := []fsRow{
		{textFsRowAdmin, admin, st.Admin != ""},
		{textFsRowTest, m.doneText(s.tested || st.Hardened), s.tested || st.Hardened},
		{textFsRowHarden, m.doneText(st.Hardened), st.Hardened},
		{textFsRowRoot, m.doneText(st.RootLocked), st.RootLocked},
		{textFsRowPort, port, true},
	}
	if st.Complete() {
		rows = append(rows, m.fsOptionalRows()...)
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

// fsRow is one line of the list of steps.
type fsRow struct {
	label kittui.TextID
	value string
	done  bool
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
	case setupFirewallConfirm:
		return []string{t.Lookup(textFsFwConfirm, m.fsSSHPorts()), t.Lookup(textFsFwConfirmThen)}
	case setupOffer:
		return m.fsOfferTexts(acts)
	}
	return m.fsSummary()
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
	case setupFirewallConfirm:
		return textKeyFsFwConfirm
	case setupOffer:
		return m.fsOfferKey(len(acts) > 0)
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
	}
	return ""
}

// fsFileKey says the page takes a setup file now.
func (m *Model) fsFileKey() bool {
	p, _ := m.fsNext()
	return m.fsFileOK(p)
}

// fsProfileKey says the page offers the shipped profiles now.
func (m *Model) fsProfileKey() bool {
	p, _ := m.fsNext()
	return m.fsProfileOK(p)
}

// fsSkippable says the page offers an optional step, which s leaves for later.
func (m *Model) fsSkippable() bool {
	p, _ := m.fsNext()
	return p == setupOffer
}

func (m *Model) fsHints() []kittui.Hint {
	var hints []kittui.Hint
	if l := m.fsKey(); l != "" {
		hints = append(hints, kittui.Hint{Action: actEnter, Label: l, Priority: 3})
	}
	if m.fsSkippable() {
		hints = append(hints, kittui.Hint{Action: actSkip, Label: textKeySkip, Priority: 3})
	}
	if m.fsFileKey() {
		hints = append(hints, kittui.Hint{Action: actFsFile, Label: textKeyFsFile, Priority: 4})
	}
	if m.fsProfileKey() {
		hints = append(hints, kittui.Hint{Action: actFsProfile, Label: textKeyFsProfile, Priority: 4})
	}
	return hints
}

func (m *Model) fsBarActions() []kittui.BarAction {
	var out []kittui.BarAction
	if l := m.fsKey(); l != "" {
		out = append(out, barButton(actEnter, l))
	}
	if m.fsSkippable() {
		out = append(out, barButton(actSkip, textKeySkip))
	}
	if m.fsFileKey() {
		out = append(out, barButton(actFsFile, textKeyFsFile))
	}
	if m.fsProfileKey() {
		out = append(out, barButton(actFsProfile, textKeyFsProfile))
	}
	return out
}

// fsAction is a key on the page: enter runs the next step where this session has one, s leaves an optional one, p
// asks for a setup file, P for a shipped profile.
func (m *Model) fsAction(id kittui.ActionID) func() tea.Cmd {
	switch {
	case id == actEnter && m.fsKey() != "":
		return m.fsRun
	case id == actSkip && m.fsSkippable():
		return m.fsSkip
	case id == actFsFile && m.fsFileKey():
		return m.fsFileForm
	case id == actFsProfile && m.fsProfileKey():
		return m.fsProfileForm
	}
	return nil
}
