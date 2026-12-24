package tui

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// The hub side of the tab VPN: the members and open invitations, a new invitation, the answer of a new host and the
// removal of a member. Each change runs as root through the question of a host change; the texts pasted go to the
// parsers of vpnhub unchanged.

const (
	// formVPNInvite, formVPNAccept and formVPNRemove are the forms of the hub; formVPNJoin is the form of a new host and
	// formVPNCopy picks the invitation to copy.
	formVPNInvite formKind = 930
	formVPNAccept formKind = 931
	formVPNRemove formKind = 932
	formVPNJoin   formKind = 933
	formVPNCopy   formKind = 934

	fieldVPNName       = "name"
	fieldVPNAnswer     = "answer"
	fieldVPNInvitation = "invitation"
	fieldVPNPick       = "pick"
)

// Keys of the tab, free on every other page: join a hub, take an answer, remove a member.
const (
	actVPNJoin         kittui.ActionID = "vpnjoin"
	actVPNAccept       kittui.ActionID = "vpnaccept"
	actVPNMemberRemove kittui.ActionID = "vpnmemberremove"
)

const onVPN = string(areaNetwork) + "/" + string(netVPN)

func vpnKeys() []kittui.Action {
	return append(vpnMoveKeys(), []kittui.Action{act(actVPNJoin, kittui.LevelLetter, textKeyVPNJoin, "J"), act(actVPNAccept, kittui.LevelLetter, textKeyVPNAccept, "A"),
		act(actVPNMemberRemove, kittui.LevelLetter, textKeyVPNMemberRemove, "x"), act(actVPNDevice, kittui.LevelLetter, textKeyVPNDevice, "D")}...)
}

// openInvites are the invitations that can still be answered.
func (s vpnRead) openInvites() []vpnhub.Invite {
	var out []vpnhub.Invite
	for _, i := range s.invites {
		if time.Now().Before(i.Expires) {
			out = append(out, i)
		}
	}
	return out
}

// invitationText is the text to paste on the new host for the invitation i.
func (s vpnRead) invitationText(i vpnhub.Invite) string {
	inv, _ := vpnhub.State{Hub: s.hub, Invites: []vpnhub.Invite{i}}.Invitation(i.Name)
	return inv.String()
}

// vpnMemberAction runs the keys of the members: invite, join, take an answer, remove and copy.
func (m *Model) vpnMemberAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	st := m.ts.vpn.st
	switch {
	case id == actAdd && st.hub != nil:
		return m.openForm(m.vpnInviteForm()), true
	case id == actVPNJoin && st.hub == nil && st.membership == nil:
		return m.openForm(m.vpnJoinForm()), true
	case id == actVPNTakeOver:
		return m.vpnTakeOver()
	case id == actVPNAccept && st.hub != nil:
		return m.openForm(m.vpnAcceptForm()), true
	case id == actVPNDevice && st.hub != nil:
		return m.openForm(m.vpnDeviceForm()), true
	case id == actVPNMemberRemove && st.hub != nil:
		return m.openForm(m.vpnPickForm(formVPNRemove)), true
	case id == actCopy:
		return m.vpnCopy()
	}
	return nil, false
}

func (m *Model) vpnHubHints() []kittui.Hint {
	s := m.ts.vpn.st
	h := []kittui.Hint{{Action: actAdd, Label: textKeyVPNInvite, Priority: 3}, {Action: actVPNAccept, Label: textKeyVPNAccept, Priority: 3},
		{Action: actVPNDevice, Label: textKeyVPNDevice, Priority: 3}}
	if len(s.members)+len(s.invites) > 0 {
		h = append(h, kittui.Hint{Action: actVPNMemberRemove, Label: textKeyVPNMemberRemove, Priority: 4})
	}
	if len(s.openInvites()) > 0 {
		h = append(h, kittui.Hint{Action: actCopy, Label: textKeyVPNCopyInvite, Priority: 3})
	}
	h = append(h, kittui.Hint{Action: actVPNMove, Label: textKeyVPNMove, Priority: 4}, kittui.Hint{Action: actVPNDNS, Label: textKeyVPNDNS, Priority: 4})
	return append(h, kittui.Hint{Action: actRemove, Label: textKeyVPNRemove, Priority: 4, Button: kittui.ButtonDanger})
}

// vpnMembersPanel lists the members with their last contact and the invitations with the text to copy.
func (m *Model) vpnMembersPanel(width int) []string {
	t, s := m.text, m.ts.vpn.st
	note := ""
	if len(s.members)+len(s.invites) > 0 {
		note = t.Lookup(textVPNMembersCount, len(s.members), len(s.openInvites()))
	}
	return m.framed(t.Lookup(textVPNMembers), note, width, 0, func(w int) []string {
		if len(s.members)+len(s.invites) == 0 {
			return m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textVPNMembersNone), w)
		}
		var out []string
		for _, mb := range s.members {
			row := t.Lookup(textVPNMemberRow, kittui.Escape(mb.Name), mb.Address, mb.Joined.Local().Format("2006-01-02"), m.vpnLastContact(mb))
			if mb.Device {
				reach := textVPNDeviceReachVPN
				if mb.Internet {
					reach = textVPNDeviceReachNet
				}
				row = t.Lookup(textVPNDeviceRow, kittui.Escape(mb.Name), mb.Address, t.Lookup(reach), mb.Joined.Local().Format("2006-01-02"), m.vpnLastContact(mb))
			}
			out = append(out, m.wrapped(detailIndent, kittui.StyleText, row, w)...)
		}
		for _, i := range s.invites {
			if !time.Now().Before(i.Expires) {
				out = append(out, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textVPNInviteExpired, kittui.Escape(i.Name), i.Address), w)...)
				continue
			}
			row := t.Lookup(textVPNInviteRow, kittui.Escape(i.Name), i.Address, i.Expires.Local().Format("2006-01-02 15:04"))
			out = append(out, m.wrapped(detailIndent, kittui.StyleText, row, w)...)
			out = append(out, m.wrapped(detailIndent+2, kittui.StyleActive, s.invitationText(i), w)...)
		}
		if len(s.members) > 0 && s.seen == nil {
			out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textVPNNeedsRoot), w)...)
		}
		return out
	})
}

// vpnLastContact is the last handshake of a member: its time, never, or not available without root.
func (m *Model) vpnLastContact(mb vpnhub.Member) string {
	switch n := m.ts.vpn.st.seen[mb.PublicKey]; {
	case m.ts.vpn.st.seen == nil:
		return m.text.Lookup(textVPNContactNA)
	case n > 0:
		return time.Unix(n, 0).Local().Format("2006-01-02 15:04")
	}
	return m.text.Lookup(textVPNContactNever)
}

func (m *Model) vpnInviteForm() *settingsForm {
	f := m.newSettingsForm(formVPNInvite, textTitleVPNInvite, []kittui.FormField{textField(fieldVPNName, textFieldVPNName, textHintVPNName, "")})
	if f != nil {
		f.form.SetLead(textLeadVPNInvite)
	}
	return f
}

func (m *Model) vpnAcceptForm() *settingsForm {
	f := m.newSettingsForm(formVPNAccept, textTitleVPNAccept, []kittui.FormField{textField(fieldVPNAnswer, textFieldVPNAnswer, textHintVPNAnswer, "")})
	if f != nil {
		f.form.SetLead(textLeadVPNAccept)
	}
	return f
}

// vpnPickForm chooses a member or an invitation: to remove, or among the open invitations to copy.
func (m *Model) vpnPickForm(kind formKind) *settingsForm {
	t, s := m.text, m.ts.vpn.st
	var choices []kittui.Choice
	if kind == formVPNRemove {
		for _, mb := range s.members {
			text := t.Lookup(textVPNPickMember, mb.Name, mb.Address)
			if mb.Device {
				text = t.Lookup(textVPNPickDevice, mb.Name, mb.Address)
			}
			choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(mb.Name), Text: text})
		}
	}
	list := s.invites
	if kind == formVPNCopy {
		list = s.openInvites()
	}
	for _, i := range list {
		choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(i.Name), Text: t.Lookup(textVPNPickInvite, i.Name, i.Address)})
	}
	title, label := textTitleVPNRemove, textFieldVPNRemove
	if kind == formVPNCopy {
		title, label = textTitleVPNCopy, textFieldVPNCopy
	}
	return m.newSettingsForm(kind, title, []kittui.FormField{{ID: fieldVPNPick, Kind: kittui.FieldChoice, Label: label, Choices: choices}})
}

// submitVPNHubForm submits the forms of the hub.
func (m *Model) submitVPNHubForm(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t := m.text
	problem := func(field string, err error) tea.Cmd {
		f.problems(kittui.FormProblem{Field: kittui.FieldID(field), Cause: err.Error(), NextStep: t.Lookup(textFormFix)})
		return nil
	}
	ask := hostAsk{then: func(bool) tea.Cmd { return m.readVPN() }}
	switch f.kind {
	case formVPNDevice:
		return m.submitVPNDevice(f, v)
	case formVPNCopy:
		return m.copyInvitation(string(v[fieldVPNPick].Choice))
	case formVPNInvite:
		name := strings.TrimSpace(v[fieldVPNName].Text)
		if err := vpnhub.CheckMemberName(name); err != nil {
			return problem(fieldVPNName, err)
		}
		ask.id, ask.args, ask.question = hostchange.ActionVPNMemberInvite, []string{name}, t.Lookup(textAskVPNInvite, kittui.Escape(name))
	case formVPNAccept:
		a, err := vpnhub.ParseAnswer(v[fieldVPNAnswer].Text)
		if err != nil {
			return problem(fieldVPNAnswer, err)
		}
		ask.id, ask.args, ask.question = hostchange.ActionVPNMemberAdd, []string{v[fieldVPNAnswer].Text}, t.Lookup(textAskVPNAcceptOpen)
		for _, i := range m.ts.vpn.st.invites {
			if i.ID == a.ID {
				ask.question = t.Lookup(textAskVPNAccept, kittui.Escape(i.Name), i.Address)
			}
		}
	default:
		name := string(v[fieldVPNPick].Choice)
		ask.id, ask.args, ask.danger = hostchange.ActionVPNMemberRemove, []string{name}, true
		ask.question = t.Lookup(textAskVPNMemberRemove, kittui.Escape(name))
		if slices.ContainsFunc(m.ts.vpn.st.members, func(mb vpnhub.Member) bool { return mb.Name == name && mb.Device }) {
			ask.question = t.Lookup(textAskVPNDeviceRemove, kittui.Escape(name))
		}
	}
	if m.askHost(ask, f) {
		m.dropForm()
	}
	return nil
}
