package tui

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// The Firewall page opens and closes single ports in ufw: n opens the form that opens a port with its reason, d the
// form that closes one. Both end in the question of a root action, as every change of the host does.

const (
	formFwOpen  formKind = formLogsFilter + 1
	formFwClose formKind = formFwOpen + 1
	// formFwReason is the form of a firewall that qhost does not lead, see securityfirewallreason.go.
	formFwReason formKind = formFwClose + 1
)

const (
	fieldFwPort   = "port"
	fieldFwProto  = "protocol"
	fieldFwReason = "reason"
	fieldFwClose  = "close"
)

// firewallLed says qhost leads the firewall it read: ufw or firewalld, and qhost may change it.
func (m *Model) firewallLed() bool {
	r := m.sec.fw.rep
	return m.sec.fw.read && (r.Kind == firewall.KindUFW || r.Kind == firewall.KindFirewalld) && r.Control == firewall.ControlCanLead
}

// firewallLead is the lead of the form that opens or closes a port, in the words of the firewall that qhost leads.
func (m *Model) firewallLead(ufw, firewalld kittui.TextID) kittui.TextID {
	if m.sec.fw.rep.Kind == firewall.KindFirewalld {
		return firewalld
	}
	return ufw
}

// closablePorts are the ports of the report the firewall lets through for a host program or without any, one per
// port and protocol. The SSH port is left out: qhost never closes it.
func (m *Model) closablePorts() []firewall.Port {
	var out []firewall.Port
	seen := map[string]bool{}
	for _, p := range m.sec.fw.rep.Ports {
		key := fmt.Sprintf("%d/%s", p.Port, p.Protocol)
		if p.Origin == firewall.OriginContainer || p.Service == "sshd" || seen[key] || p.Reach != firewall.ReachOpen && p.Reason == "" {
			continue
		}
		seen[key] = true
		out = append(out, p)
	}
	return out
}

func (m *Model) firewallHints() []kittui.Hint {
	if m.sec.page != secFirewall {
		return nil
	}
	if m.bansShown() {
		return m.bansHints()
	}
	var hints []kittui.Hint
	if m.takeoverOffered() {
		hints = append(hints, kittui.Hint{Action: actAdd, Label: textKeyFwTakeover, Priority: 3})
	}
	if m.reasonsKept() {
		return append(hints, kittui.Hint{Action: actEdit, Label: textKeyFwReason, Priority: 3})
	}
	if m.enableOffered() {
		return append(hints, kittui.Hint{Action: actAdd, Label: textKeyFsFirewall, Priority: 3})
	}
	if !m.firewallLed() {
		return hints
	}
	hints = append(hints, kittui.Hint{Action: actAdd, Label: textKeyFwOpen, Priority: 3})
	if len(m.closablePorts()) > 0 {
		hints = append(hints, kittui.Hint{Action: actRemove, Label: textKeyFwClose, Priority: 3})
	}
	if m.containersOffered() {
		hints = append(hints, kittui.Hint{Action: actEdit, Label: textKeyFwContainers, Priority: 3})
	}
	return hints
}

func (m *Model) firewallBarActions() []kittui.BarAction {
	var out []kittui.BarAction
	for _, h := range m.firewallHints() {
		out = append(out, barButton(h.Action, h.Label))
	}
	return out
}

// firewallAction is the action of a key on the Firewall page; nil for a key that is none there.
func (m *Model) firewallAction(id kittui.ActionID) func() tea.Cmd {
	if m.bansShown() {
		return m.bansAction(id)
	}
	if id == actAdd && m.takeoverOffered() {
		return m.askTakeoverSetup
	}
	if id == actAdd && m.enableOffered() {
		return m.askEnableFirewall
	}
	if id == actEdit && m.reasonsKept() {
		return func() tea.Cmd { return m.openForm(m.firewallReasonForm()) }
	}
	if !m.firewallLed() {
		return nil
	}
	switch id {
	case actAdd:
		return func() tea.Cmd { return m.openForm(m.firewallOpenForm()) }
	case actRemove:
		if len(m.closablePorts()) > 0 {
			return func() tea.Cmd { return m.openForm(m.firewallCloseForm()) }
		}
	case actEdit:
		if m.containersOffered() {
			return m.askContainers
		}
	}
	return nil
}

func (m *Model) firewallOpenForm() *settingsForm {
	f := m.newSettingsForm(formFwOpen, textTitleFwOpen, []kittui.FormField{
		textField(fieldFwPort, textFieldFwPort, textHintFwPort, ""),
		{ID: fieldFwProto, Kind: kittui.FieldChoice, Label: textFieldFwProto, Hint: textHintFwProto,
			Choices: []kittui.Choice{choice("tcp", textFwTCP), choice("udp", textFwUDP)}},
		textField(fieldFwReason, textFieldFwReason, textHintFwReason, ""),
	})
	if f != nil {
		f.form.SetLead(m.firewallLead(textLeadFwOpen, textLeadFwOpenFirewalld))
	}
	return f
}

func (m *Model) firewallCloseForm() *settingsForm {
	var choices []kittui.Choice
	for _, p := range m.closablePorts() {
		label := fmt.Sprintf("%d/%s", p.Port, p.Protocol)
		if p.Reason != "" {
			label += ": " + p.Reason
		}
		choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(fmt.Sprintf("%d/%s", p.Port, p.Protocol)), Label: dataLabel(label)})
	}
	f := m.newSettingsForm(formFwClose, textTitleFwClose, []kittui.FormField{
		{ID: fieldFwClose, Kind: kittui.FieldChoice, Label: textFieldFwClose, Hint: textHintFwClose, Choices: choices},
	})
	if f != nil {
		f.form.SetLead(m.firewallLead(textLeadFwClose, textLeadFwCloseFirewalld))
	}
	return f
}

// firewallDone reads the firewall again with the rules after a change, as root: the page shows the new state.
func (m *Model) firewallDone(bool) tea.Cmd {
	return m.runHost(HostRequest{Args: firewallArgs}, func(out []byte, err error) tea.Cmd {
		r := sudoRun{out: out}
		if err == nil {
			m.setFirewallRead(r)
		}
		return nil
	})
}

func (m *Model) submitFirewall(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t := m.text
	var a hostAsk
	switch f.kind {
	case formFwOpen:
		port, proto, reason := strings.TrimSpace(v[fieldFwPort].Text), string(v[fieldFwProto].Choice), strings.TrimSpace(v[fieldFwReason].Text)
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			f.problems(m.bad(fieldFwPort, textProblemFwPort))
			return nil
		}
		a = hostAsk{id: hostchange.ActionFirewallOpen, args: []string{port, proto, reason}, question: t.Lookup(textAskFwOpen, port, proto, string(m.sec.fw.rep.Kind), reason)}
		// The action checks the reason; its refusal belongs to the field.
		if _, refusal := m.planHost(a); refusal != "" {
			f.problems(kittui.FormProblem{Field: fieldFwReason, Cause: refusal, NextStep: t.Lookup(textFormFix)})
			return nil
		}
	case formFwReason:
		return m.submitFirewallReason(f, v)
	case formStackPort, formStackExport, formStackExportKey, formStackImport:
		return m.submitStackFileForm(f, v)
	default:
		port, proto, _ := strings.Cut(string(v[fieldFwClose].Choice), "/")
		a = hostAsk{id: hostchange.ActionFirewallClose, args: []string{port, proto}, danger: true, question: t.Lookup(textAskFwClose, port, proto, string(m.sec.fw.rep.Kind))}
	}
	a.then = m.firewallDone
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}
