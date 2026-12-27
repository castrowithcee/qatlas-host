package tui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

// The SSH port is moved in steps the page leads through, so that nobody needs to know the action IDs: n opens the form
// (which opens the port in ufw, where qhost leads it, and lets SSH listen on both ports for a trial), then n confirms
// the waiting change with the confirmation of the Overview, then n finishes (SSH on the new port only, the old port
// closed in the firewall). The finish is offered only once the confirmation is there and this login came in on the new port;
// the actions refuse in every other case, and their refusal is shown.

const formSSHPort formKind = 914

const fieldSSHPort = "port"

// sshPortState is what `host ssh` told about the port.
type sshPortState struct {
	ports     []int
	changed   bool
	suggested int
	// fwLeads says that ufw or firewalld leads, where qhost opens and closes the ports.
	fwLeads   bool
	loginPort int
	// trialID and trial are the change of ssh.port that waits for its confirmation and its new port, from the journal.
	trialID string
	// trialUnfinished and closeUnfinished say that the change does not stand, so that it cannot be confirmed.
	trialUnfinished, closeUnfinished bool
	trial                            int
	// external is who can reach SSH from the network (everyone, vpn or empty), network the network of the VPN of this host
	// (empty without a VPN) and closeID the closing of SSH that waits for its confirmation.
	external, network, closeID string
}

type sshPortStep int

const (
	portIdle       sshPortStep = iota // one port: a change may start
	portWaiting                       // both ports listen and the change of ssh.port waits for its confirmation
	portConfirmed                     // both ports listen, confirmed, and this login is on one of them
	portElsewhere                     // several ports and none of the above
	portUnfinished                    // the change of ssh.port does not stand and waits to be taken back
)

// portStep is the step the move is in.
func (m *Model) portStep() sshPortStep {
	p := m.sec.port
	switch {
	case p.trialUnfinished && m.portOrder() != nil:
		return portUnfinished
	case len(p.ports) < 2:
		return portIdle
	case p.trialID != "" && m.portOrder() != nil:
		return portWaiting
	case m.orders != nil && slices.Contains(p.ports, p.loginPort):
		return portConfirmed
	}
	return portElsewhere
}

// portOrder is the order that takes the waiting change of ssh.port back. It is gone, so the change no longer waits,
// once a confirmation or the root helper removed it, even before the page is read again.
func (m *Model) portOrder() *roothelper.OpenOrder {
	i := slices.IndexFunc(m.rev.list, func(o roothelper.OpenOrder) bool { return o.ID == m.sec.port.trialID })
	if i < 0 {
		return nil
	}
	return &m.rev.list[i]
}

// sshPortOffered says the key n has a step to offer; the page was read, which needs root.
func (m *Model) sshPortOffered() bool {
	return m.sec.page == secSSH && m.sec.read && m.portStep() != portElsewhere
}

func (m *Model) sshPortLabel() kittui.TextID {
	switch m.portStep() {
	case portWaiting:
		return textKeySSHConfirm
	case portUnfinished:
		return textKeySSHJournal
	case portConfirmed:
		return textKeySSHFinish
	}
	return textKeySSHPort
}

// sshPortAction is the step of n.
func (m *Model) sshPortAction() tea.Cmd {
	switch m.portStep() {
	case portWaiting:
		return m.revertOpen(m.sec.port.trialID)
	case portUnfinished:
		return m.openTab(areaHost, kittui.TabID(pageChanges))
	case portConfirmed:
		return m.askSSHFinish()
	}
	suggested := ""
	if m.sec.port.suggested > 0 {
		suggested = strconv.Itoa(m.sec.port.suggested)
	}
	f := m.newSettingsForm(formSSHPort, textTitleSSHPort, []kittui.FormField{textField(fieldSSHPort, textFieldSSHPort, textHintSSHPort, suggested)})
	if f != nil {
		lead := textLeadSSHPortForeig
		if m.sec.port.fwLeads {
			lead = textLeadSSHPortUFW
		}
		f.form.SetLead(lead)
	}
	return m.openForm(f)
}

func (m *Model) submitSSHPort(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t := m.text
	port := strings.TrimSpace(v[fieldSSHPort].Text)
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
		f.problems(m.bad(fieldSSHPort, textProblemSSHPort))
		return nil
	}
	move := hostAsk{id: hostchange.ActionSSHPort, args: []string{port}, question: t.Lookup(textAskSSHPort, port), revertAfter: sshRevertAfter,
		doneBack: func(id string) string { return t.Lookup(textHostDoneBackPort, id, sshRevertAfter, port) },
		then:     func(bool) tea.Cmd { return tea.Batch(m.readSSH(), m.readRevert()) }}
	move.lead = []kittui.DialogLine{{Text: t.Lookup(textAskSSHPortBack, port, sshRevertAfter), Style: kittui.StyleWarn}}
	ask := move
	if m.sec.port.fwLeads {
		plan, refusal := m.planHost(move)
		if refusal != "" {
			f.problems(kittui.FormProblem{Field: fieldSSHPort, Cause: refusal, NextStep: t.Lookup(textFormFix)})
			return nil
		}
		ask = hostAsk{id: hostchange.ActionFirewallOpen, args: []string{port, "tcp", hostchange.SSHPortReason}, question: t.Lookup(textAskSSHPortOpen, port), next: &move,
			lead: []kittui.DialogLine{{Text: t.Lookup(textAskSSHPortThen)}}}
		for _, c := range plan.commands {
			ask.lead = append(ask.lead, kittui.DialogLine{Prefix: "$ ", Text: c, Style: kittui.StyleHint})
		}
		ask.lead = append(ask.lead, move.lead...)
	}
	// The action checks the port; its refusal belongs to the field.
	if _, refusal := m.planHost(ask); refusal != "" {
		f.problems(kittui.FormProblem{Field: fieldSSHPort, Cause: refusal, NextStep: t.Lookup(textFormFix)})
		return nil
	}
	if m.askHost(ask, f) {
		m.dropForm()
	}
	return nil
}

// askSSHFinish asks to let SSH listen on this login's port only; where qhost leads the firewall it then closes the old port.
func (m *Model) askSSHFinish() tea.Cmd {
	t, p := m.text, m.sec.port
	port := strconv.Itoa(p.loginPort)
	var old []string
	for _, o := range p.ports {
		if o != p.loginPort {
			old = append(old, strconv.Itoa(o))
		}
	}
	finish := hostAsk{id: hostchange.ActionSSHPortFinish, args: []string{port}, question: t.Lookup(textAskSSHFinish, port),
		then: func(bool) tea.Cmd { return m.readSSH() }}
	finish.lead = []kittui.DialogLine{{Text: t.Lookup(textAskSSHFinishWhat, port)}}
	switch {
	case p.fwLeads && len(old) == 1:
		finish.next = &hostAsk{id: hostchange.ActionFirewallClose, args: []string{old[0], "tcp"}, danger: true, question: t.Lookup(textAskSSHClose, old[0]),
			then: func(bool) tea.Cmd { return m.readSSH() }}
		finish.lead = append(finish.lead, kittui.DialogLine{Text: t.Lookup(textAskSSHFinishUFW, old[0]), Style: kittui.StyleWarn})
	default:
		finish.lead = append(finish.lead, kittui.DialogLine{Text: t.Lookup(textAskSSHFinishOther), Style: kittui.StyleWarn})
	}
	m.askHost(finish, nil)
	return nil
}

// sshPortLines is the section of the page about the port: where SSH listens, what to do next and what to know first.
func (m *Model) sshPortLines(width int) []string {
	t, p := m.text, m.sec.port
	step := m.portStep()
	state := ""
	switch step {
	case portIdle:
	case portUnfinished:
		state = t.Lookup(textSecUnfinished)
	default:
		state = t.Lookup(textSecPortTrial)
	}
	ports := make([]string, len(p.ports))
	for i, n := range p.ports {
		ports[i] = strconv.Itoa(n)
	}
	lines := m.framed(t.Lookup(textSecPortTitle), state, width, 0, func(w int) []string {
		return []string{strings.Repeat(" ", detailIndent) + kittui.Escape(t.Lookup(textSecPortListens)) + ": " + kittui.Escape(strings.Join(ports, ", "))}
	})
	hint := func(text string, style kittui.TextStyle) {
		lines = append(append(lines, ""), m.wrapped(detailMargin, style, text, width)...)
	}
	switch step {
	case portIdle:
		if p.suggested > 0 {
			hint(t.Lookup(textSecPortSuggest, p.suggested), kittui.StyleText)
		}
		hint(t.Lookup(textSecPortIdle, sshRevertAfter), kittui.StyleHint)
	case portWaiting:
		if left := m.revertLeft(*m.portOrder()); left == "" {
			hint(t.Lookup(textSecPortLate), kittui.StyleWarn)
		} else {
			hint(t.Lookup(textSecPortLeft, left), kittui.StyleWarn)
		}
		hint(t.Lookup(textSecPortWaiting, strconv.Itoa(p.trial), p.trialID), kittui.StyleText)
	case portUnfinished:
		hint(m.unfinishedText(m.portOrder().At), kittui.StyleWarn)
	case portConfirmed:
		hint(t.Lookup(textSecPortConfirmed, strconv.Itoa(p.loginPort)), kittui.StyleText)
	default:
		hint(t.Lookup(textSecPortElsewhere), kittui.StyleHint)
	}
	if step != portConfirmed && step != portUnfinished {
		hint(t.Lookup(textSecPortProvider), kittui.StyleWarn)
		if !p.fwLeads {
			hint(t.Lookup(textSecPortForeignFW), kittui.StyleWarn)
		}
	}
	return lines
}

// submitSecurityForm submits the forms of Security: the reason of an accepted finding, the new port of SSH and the forms of
// the first setup.
func (m *Model) submitSecurityForm(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	switch f.kind {
	case formSSHPort:
		return m.submitSSHPort(f, v)
	case formFsAdmin:
		return m.submitFsAdmin(f, v)
	case formFsPort:
		return m.submitFsPort(f, v)
	case formFsAreas:
		return m.submitFsAreas(f, v)
	case formFsFile:
		return m.submitFsFile(f, v)
	case formFsFilePassword:
		return m.submitFsFilePassword(f, v)
	case formFsProfile:
		return m.submitFsProfile(f, v)
	case formSecurityClear:
		return m.submitSecurityClear(f, v)
	}
	return m.submitAssessReason(f, v)
}
