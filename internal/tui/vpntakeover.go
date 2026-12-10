package tui

import (
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/vpndetect"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// The VPNs of the host that qhost does not lead: the WireGuard it found, which it can take over where the
// configuration fits its model, and Headscale, which it only shows. NetBird and Tailscale have their own panels.
// Reading changes nothing and never holds a private key; the take-over runs as root through the question of a host
// change, with the checks of the action.

// formVPNTakeOver is the form of the take-over of a WireGuard; it reuses fieldVPNDNS and fieldVPNPick.
const formVPNTakeOver formKind = 951

// actVPNTakeOver is the key of the tab that takes over a WireGuard that is there already.
const actVPNTakeOver kittui.ActionID = "vpntakeover"

func vpnTakeOverKeys() []kittui.Action {
	return []kittui.Action{act(actVPNTakeOver, kittui.LevelLetter, textKeyVPNTakeOver, "W")}
}

// foreignWireGuards are the WireGuard interfaces and configurations that qhost does not lead.
func (s vpnRead) foreignWireGuards() []vpndetect.WireGuard {
	var out []vpndetect.WireGuard
	for _, w := range s.detected.WireGuard {
		if !w.Led {
			out = append(out, w)
		}
	}
	return out
}

// takeOverCandidates are the ones qhost can take over; a host that has a hub or a membership takes over nothing.
func (s vpnRead) takeOverCandidates() []vpndetect.WireGuard {
	var out []vpndetect.WireGuard
	if s.hub != nil || s.membership != nil {
		return out
	}
	for _, w := range s.foreignWireGuards() {
		if w.Takeover != nil {
			out = append(out, w)
		}
	}
	return out
}

// headscales are the Headscale servers found; NetBird and Tailscale are shown by their own panels.
func (s vpnRead) headscales() []vpndetect.Other {
	var out []vpndetect.Other
	for _, o := range s.detected.Others {
		if o.Kind == "headscale" {
			out = append(out, o)
		}
	}
	return out
}

// vpnFoundPanel lists what was found, or nothing.
func (m *Model) vpnFoundPanel(width int) []string {
	t, s := m.text, m.ts.vpn.st
	wgs, hs := s.foreignWireGuards(), s.headscales()
	if !m.ts.vpn.loaded || len(wgs)+len(hs) == 0 {
		return nil
	}
	return m.framed(t.Lookup(textVPNFound), t.Lookup(textVPNFoundNote), width, 0, func(w int) []string {
		out := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textVPNFoundLead), w)
		for _, wg := range wgs {
			out = append(append(out, ""), m.vpnFoundWireGuard(wg, w)...)
		}
		for _, o := range hs {
			state := textVPNStDown
			if o.State == "running" {
				state = textVPNStRunning
			}
			out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textVPNFoundHeadscale, t.Lookup(state)), w)...)
		}
		if !s.detected.Root {
			out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textVPNFoundNoRoot), w)...)
		}
		return out
	})
}

func (m *Model) vpnFoundWireGuard(wg vpndetect.WireGuard, w int) []string {
	t := m.text
	state := t.Lookup(textVPNIfaceUp)
	if !wg.Up {
		state = t.Lookup(textVPNFoundDown)
	}
	head := []string{state}
	if wg.Role != "" {
		head = append(head, t.Lookup(vpnRoleTexts[wg.Role]))
	}
	if wg.ListenPort > 0 {
		head = append(head, t.Lookup(textVPNPort)+" "+strconv.Itoa(wg.ListenPort))
	}
	addrs := make([]string, len(wg.Addresses))
	for i, a := range wg.Addresses {
		addrs[i] = a.String()
	}
	out := m.wrapped(detailIndent, kittui.StyleText, wg.Name+" ("+strings.Join(head, ", ")+")  "+strings.Join(addrs, ", "), w)
	switch {
	case wg.Takeover != nil:
		out = append(out, m.wrapped(detailIndent+2, kittui.StyleActive, t.Lookup(textVPNFoundFits), w)...)
	case wg.Reason != "":
		out = append(out, m.wrapped(detailIndent+2, kittui.StyleHint, t.Lookup(textVPNFoundNoFit, wg.Reason), w)...)
	case wg.Problem != "" && m.ts.vpn.st.detected.Root:
		out = append(out, m.wrapped(detailIndent+2, kittui.StyleWarn, wg.Problem, w)...)
	}
	for _, p := range wg.Peers {
		out = append(out, m.wrapped(detailIndent+2, kittui.StyleText, m.vpnFoundPeer(p), w)...)
	}
	return out
}

var vpnRoleTexts = map[vpnhub.Role]kittui.TextID{
	vpnhub.RoleHub: textVPNRoleHub, vpnhub.RoleMember: textVPNRoleMember, vpnhub.RoleOther: textVPNRoleOther,
}

func (m *Model) vpnFoundPeer(p vpndetect.Peer) string {
	t := m.text
	contact := t.Lookup(textVPNContactNA)
	switch {
	case p.LastContact > 0:
		contact = time.Unix(p.LastContact, 0).Local().Format("2006-01-02 15:04")
	case p.LastContact == 0:
		contact = t.Lookup(textVPNContactNever)
	}
	allowed := make([]string, len(p.AllowedIPs))
	for i, a := range p.AllowedIPs {
		allowed[i] = a.String()
	}
	row := t.Lookup(textVPNFoundPeer, p.PublicKey, strings.Join(allowed, ", "), contact)
	if p.Endpoint != "" {
		row += t.Lookup(textVPNFoundEndpoint, p.Endpoint)
	}
	return row
}

// vpnTakeOver runs the key: with one member to take over it asks at once, else the form asks which and, for a hub,
// the DNS name.
func (m *Model) vpnTakeOver() (tea.Cmd, bool) {
	c := m.ts.vpn.st.takeOverCandidates()
	switch {
	case len(c) == 0:
		return nil, false
	case len(c) == 1 && c[0].Takeover.Role != vpnhub.RoleHub:
		m.askTakeOver(c[0], "", nil)
		return nil, true
	}
	return m.openForm(m.vpnTakeOverForm(c)), true
}

func (m *Model) vpnTakeOverForm(c []vpndetect.WireGuard) *settingsForm {
	t := m.text
	var fields []kittui.FormField
	if len(c) > 1 {
		var choices []kittui.Choice
		for _, w := range c {
			choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(w.Name), Text: t.Lookup(textVPNPickTakeOver, w.Name, t.Lookup(vpnRoleTexts[w.Takeover.Role]), w.Takeover.Address.String())})
		}
		fields = append(fields, kittui.FormField{ID: fieldVPNPick, Kind: kittui.FieldChoice, Label: textFieldVPNTakeOver, Choices: choices})
	}
	fields = append(fields, textField(fieldVPNDNS, textFieldVPNDNS, textHintVPNTakeOverDNS, ""))
	f := m.newSettingsForm(formVPNTakeOver, textTitleVPNTakeOver, fields)
	if f != nil {
		f.form.SetLead(textLeadVPNTakeOver)
	}
	return f
}

// submitVPNTakeOver checks the choice and the DNS name the way the command does, each problem at its field.
func (m *Model) submitVPNTakeOver(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	c := m.ts.vpn.st.takeOverCandidates()
	name, dns := string(v[fieldVPNPick].Choice), strings.TrimSpace(v[fieldVPNDNS].Text)
	if len(c) == 1 {
		name = c[0].Name
	}
	problem := func(err string) tea.Cmd {
		f.problems(kittui.FormProblem{Field: fieldVPNDNS, Cause: err, NextStep: m.text.Lookup(textFormFix)})
		return nil
	}
	for _, w := range c {
		if w.Name != name {
			continue
		}
		switch {
		case w.Takeover.Role != vpnhub.RoleHub && dns != "":
			return problem(m.text.Lookup(textVPNTakeOverNoDNS, w.Name))
		case w.Takeover.Role == vpnhub.RoleHub:
			if _, err := vpnhub.CheckDNSName(dns); err != nil {
				return problem(err.Error())
			}
		}
		if m.askTakeOver(w, dns, f) {
			m.dropForm()
		}
		return nil
	}
	f.problem(m.text.Lookup(textVPNTakeOverGone, name), m.text.Lookup(textFormFix))
	return nil
}

// askTakeOver asks for the take-over of w; dns is for a hub only.
func (m *Model) askTakeOver(w vpndetect.WireGuard, dns string, f *settingsForm) bool {
	t, tk := m.text, w.Takeover
	var question string
	if tk.Role == vpnhub.RoleHub {
		question = t.Lookup(textAskVPNTakeOverHub, w.Name, kittui.Escape(dns), tk.Address.Addr().String(), strconv.Itoa(tk.Port), strconv.Itoa(len(tk.Members)))
	} else {
		question = t.Lookup(textAskVPNTakeOverMember, w.Name, kittui.Escape(tk.HubDNSName), tk.Address.Addr().String())
	}
	return m.askHost(hostAsk{id: hostchange.ActionVPNTakeOver, args: hostchange.VPNTakeOverArgs(w.Name, *tk, dns), question: question,
		then: func(bool) tea.Cmd { return m.readVPN() }}, f)
}
