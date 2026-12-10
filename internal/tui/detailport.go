package tui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// A stack that publishes a port the firewall does not let through, while the firewall also decides for containers,
// shows the port in its detail and in the overview. One key opens the form of the root action firewall.open with the
// port filled in; the reason is the person's, as everywhere the action is asked.

const formStackPort formKind = 921

// fieldStackPort is the port field of the form; the reason field is the one of the Firewall page.
const fieldStackPort = "port"

// blockedPortsOf are the ports of the stack the firewall blocks; nil when it blocks none or the row is unknown.
func (m *Model) blockedPortsOf(stack string) []int {
	if r, ok := m.rows[m.chosen]; ok && r.name == stack {
		return r.blocked
	}
	return nil
}

// warningWord is the word of a warning in the overview; a blocked port names the first port and how many more there are.
func (m *Model) warningWord(r stackRow, reason kittui.TextID) string {
	if reason != textOvReasonBlockedPort {
		return m.text.Lookup(reason)
	}
	ports := strconv.Itoa(r.blocked[0])
	if n := len(r.blocked) - 1; n > 0 {
		ports += m.text.Lookup(textOvMorePorts, n)
	}
	return m.text.Lookup(reason, ports)
}

// findingSections are the marks above the panels that ask for an action: missing data directories and blocked ports.
func (m *Model) findingSections(r stackRow, width int) []string {
	return append(m.dataDirSection(r.name, width), m.blockedPortSection(r, width)...)
}

// blockedPortSection is the finding in the detail: the ports and how to open them.
func (m *Model) blockedPortSection(r stackRow, width int) []string {
	if len(r.blocked) == 0 {
		return nil
	}
	t := m.text
	return m.framed(t.Lookup(textDetailBlockedPorts), "", width, 0, func(width int) []string {
		var lines []string
		for _, n := range r.blocked {
			lines = append(lines, m.line(detailIndent, kittui.StyleWarn, t.Lookup(textBlockedPortLine, n), width))
		}
		return append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textBlockedPortHint), width)...)
	})
}

// openStackPortForm opens the form that opens one blocked port of the stack of the detail.
func (m *Model) openStackPortForm() tea.Cmd {
	stack, ok := m.detailStack()
	if !ok || m.detailBusy() {
		return nil
	}
	ports := m.blockedPortsOf(stack)
	if len(ports) == 0 {
		return nil
	}
	choices := make([]kittui.Choice, len(ports))
	for i, n := range ports {
		choices[i] = kittui.Choice{ID: kittui.ChoiceID(strconv.Itoa(n)), Label: dataLabel(strconv.Itoa(n) + "/tcp")}
	}
	f := m.newSettingsForm(formStackPort, textTitleStackPort, []kittui.FormField{
		{ID: fieldStackPort, Kind: kittui.FieldChoice, Label: textFieldFwPort, Hint: textHintStackPort, Choices: choices},
		textField(fieldFwReason, textFieldFwReason, textHintFwReason, ""),
	})
	if f != nil {
		f.form.SetLead(textLeadStackPort)
	}
	return m.openForm(f)
}

// submitStackPort turns the form into the question of firewall.open; the action checks the reason, and its refusal
// belongs to the field.
func (m *Model) submitStackPort(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	port, reason := string(v[fieldStackPort].Choice), strings.TrimSpace(v[fieldFwReason].Text)
	a := hostAsk{id: hostchange.ActionFirewallOpen, args: []string{port, "tcp", reason}, question: m.text.Lookup(textAskStackPort, port, reason),
		then: func(bool) tea.Cmd { return m.reloadNow() }}
	if _, refusal := m.planHost(a); refusal != "" {
		f.problems(kittui.FormProblem{Field: fieldFwReason, Cause: refusal, NextStep: m.text.Lookup(textFormFix)})
		return nil
	}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}
