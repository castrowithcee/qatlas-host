package tui

import (
	"fmt"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// With a firewall that qhost does not lead there is no rule comment to hold the reason of an open port, so the page
// offers a form that saves the reason in a file of qhost, through the action firewall.reason-set.

const fieldFwReasonPort = "reasonport"

// reasonPorts are the ports of the report a reason can be given for: one per port and protocol, not blocked and
// not reachable from the host itself only.
func (m *Model) reasonPorts() []firewall.Port {
	var out []firewall.Port
	seen := map[string]bool{}
	for _, p := range m.sec.fw.rep.Ports {
		key := fmt.Sprintf("%d/%s", p.Port, p.Protocol)
		if seen[key] || p.Reach == firewall.ReachBlocked || p.Reach == firewall.ReachLocal {
			continue
		}
		seen[key] = true
		out = append(out, p)
	}
	return out
}

// reasonsKept says the firewall read is one that qhost only assesses or another tool leads, and it has ports.
func (m *Model) reasonsKept() bool {
	r := m.sec.fw.rep
	return m.sec.fw.read && (r.Control == firewall.ControlAssessOnly || r.Control == firewall.ControlForeign) && len(m.reasonPorts()) > 0
}

func (m *Model) firewallReasonForm() *settingsForm {
	var choices []kittui.Choice
	for _, p := range m.reasonPorts() {
		id := fmt.Sprintf("%d/%s", p.Port, p.Protocol)
		label := id
		if p.Reason != "" {
			label += ": " + p.Reason
		}
		choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(id), Label: dataLabel(label)})
	}
	f := m.newSettingsForm(formFwReason, textTitleFwReason, []kittui.FormField{
		{ID: fieldFwReasonPort, Kind: kittui.FieldChoice, Label: textFieldFwReasonPort, Hint: textHintFwReasonPort, Choices: choices},
		textField(fieldFwReason, textFieldFwReason, textHintFwReason, ""),
	})
	if f != nil {
		f.form.SetLead(textLeadFwReason)
	}
	return f
}

func (m *Model) submitFirewallReason(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	port, proto, _ := strings.Cut(string(v[fieldFwReasonPort].Choice), "/")
	reason := strings.TrimSpace(v[fieldFwReason].Text)
	a := hostAsk{id: hostchange.ActionFirewallReasonSet, args: []string{port, proto, reason},
		question: m.text.Lookup(textAskFwReason, port, proto, reason)}
	// The action checks the reason; its refusal belongs to the field.
	if _, refusal := m.planHost(a); refusal != "" {
		f.problems(kittui.FormProblem{Field: fieldFwReason, Cause: refusal, NextStep: m.text.Lookup(textFormFix)})
		return nil
	}
	a.then = m.firewallDone
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}
