package tui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// The member side of the tab VPN: a host without a hub joins one with the invitation pasted from the hub, and a host
// that joined shows its membership and the answer for the hub. The invitation and the answer hold only public values.

// vpnMemberPanel is the panel of a host that is a member of a hub.
func (m *Model) vpnMemberPanel(width int) []string {
	t, s := m.text, m.ts.vpn.st
	mb := s.membership
	state, body := textVPNStDown, textVPNMemberDown
	if s.unitActive && s.ifaceUp {
		state, body = textVPNStRunning, textVPNMemberRunning
	}
	return m.framed(t.Lookup(textVPNMember), t.Lookup(state), width, 0, func(w int) []string {
		out := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(body), w)
		iface := t.Lookup(textVPNIfaceMissing)
		if s.ifaceUp {
			iface = t.Lookup(textVPNIfaceUp)
		}
		rows := []string{t.Lookup(textVPNHubName) + ": " + kittui.Escape(mb.HubDNSName) + ":" + strconv.Itoa(mb.HubPort),
			t.Lookup(textVPNOwnAddress) + ": " + mb.Address, t.Lookup(textVPNInterface) + ": " + mb.Interface + " (" + iface + ")"}
		out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleText, strings.Join(rows, "\n"), w)...)
		if mb.TakenOver() {
			out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textVPNTakenOver), w)...)
		} else {
			out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textVPNAnswerLead), w)...)
			out = append(out, m.wrapped(detailIndent+2, kittui.StyleActive, mb.Answer().String(), w)...)
		}
		return append(append(out, ""), m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textVPNLeave), w)...)
	})
}

func (m *Model) vpnJoinForm() *settingsForm {
	f := m.newSettingsForm(formVPNJoin, textTitleVPNJoin, []kittui.FormField{textField(fieldVPNInvitation, textFieldVPNInvitation, textHintVPNInvitation, "")})
	if f != nil {
		f.form.SetLead(textLeadVPNJoin)
	}
	return f
}

// submitVPNJoin checks the pasted invitation with the parser of the action, then asks for the join; WireGuard is
// installed first, in the same question, where it is missing.
func (m *Model) submitVPNJoin(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t, text := m.text, v[fieldVPNInvitation].Text
	inv, err := vpnhub.ParseInvitation(text)
	if err != nil {
		f.problems(kittui.FormProblem{Field: fieldVPNInvitation, Cause: err.Error(), NextStep: t.Lookup(textFormFix)})
		return nil
	}
	hub := kittui.Escape(inv.Endpoint())
	join := hostAsk{id: hostchange.ActionVPNJoin, args: []string{text}, then: func(bool) tea.Cmd { return m.readVPN() },
		question: t.Lookup(textAskVPNJoin, hub, inv.Address.Addr().String())}
	return m.askWithWireGuard(f, join, t.Lookup(textAskVPNJoinWG, hub, inv.Address.Addr().String()))
}

// vpnCopy copies the text for the other host: the answer of a member, or the open invitation of the hub, which a form
// picks where there are several.
func (m *Model) vpnCopy() (tea.Cmd, bool) {
	s := m.ts.vpn.st
	switch open := s.openInvites(); {
	case s.hub == nil && s.membership != nil && !s.membership.TakenOver():
		return m.copied(s.membership.Answer().String()), true
	case s.hub != nil && len(open) == 1:
		return m.copied(s.invitationText(open[0])), true
	case s.hub != nil && len(open) > 1:
		return m.openForm(m.vpnPickForm(formVPNCopy)), true
	}
	return nil, false
}

func (m *Model) copyInvitation(name string) tea.Cmd {
	m.dropForm()
	s := m.ts.vpn.st
	for _, i := range s.openInvites() {
		if i.Name == name {
			return m.copied(s.invitationText(i))
		}
	}
	return nil
}

// copied hands text to the clipboard through the terminal.
func (m *Model) copied(text string) tea.Cmd {
	m.result = m.text.Lookup(kittui.TextCopyHandedOver)
	return tea.SetClipboard(text)
}
