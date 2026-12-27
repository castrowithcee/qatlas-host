package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// SSH from outside, on the page SSH: where the host is part of the VPN, the page shows whether everyone or only the
// network of the VPN can reach SSH, and O closes it or opens it again. SSH stays open to everyone until a person
// closes it; closing runs with a deadline, so a closing that nobody confirms from a new login through the VPN is
// taken back. The page never offers the closing on its own to anything but this key.

const (
	actSSHVPN = kittui.ActionID("sshvpn")
	onSSH     = string(areaSecurity) + "/" + string(secSSH)
)

func sshVPNKeys() []kittui.Action {
	return []kittui.Action{act(actSSHVPN, kittui.LevelLetter, textKeySSHVPNClose, "O")}
}

// sshVPNOffered says the key is offered: the page was read, the host is part of a VPN and qhost knows who can reach SSH.
func (m *Model) sshVPNOffered() bool {
	p := m.sec.port
	return m.sec.page == secSSH && m.sec.read && p.network != "" && (p.external == string(hostchange.SSHExternalEveryone) || p.external == string(hostchange.SSHExternalVPN))
}

func (m *Model) sshVPNClosed() bool { return m.sec.port.external == string(hostchange.SSHExternalVPN) }

func (m *Model) sshVPNLabel() kittui.TextID {
	if m.sshVPNClosed() {
		return textKeySSHVPNOpen
	}
	return textKeySSHVPNClose
}

// closeOrder is the order that takes the waiting closing back, nil once it is confirmed or gone.
func (m *Model) closeOrder() *roothelper.OpenOrder {
	id := m.sec.port.closeID
	i := slices.IndexFunc(m.rev.list, func(o roothelper.OpenOrder) bool { return id != "" && o.ID == id })
	if i < 0 {
		return nil
	}
	return &m.rev.list[i]
}

// sshVPNAction asks for the closing or the opening, whichever the page offers.
func (m *Model) sshVPNAction() tea.Cmd {
	t, p := m.text, m.sec.port
	then := func(bool) tea.Cmd { return tea.Batch(m.readSSH(), m.readRevert()) }
	if m.sshVPNClosed() {
		m.askHost(hostAsk{id: hostchange.ActionSSHOpenExternal, args: []string{p.network}, question: t.Lookup(textAskSSHVPNOpen), then: then,
			lead: []kittui.DialogLine{{Text: t.Lookup(textAskSSHVPNOpenWhat, p.network)}}}, nil)
		return nil
	}
	ask := hostAsk{id: hostchange.ActionSSHCloseExternal, args: []string{p.network}, question: t.Lookup(textAskSSHVPNClose, p.network),
		revertAfter: sshRevertAfter, then: then,
		doneBack: func(id string) string { return t.Lookup(textHostDoneBackSSHVPN, id, sshRevertAfter) }}
	ask.lead = []kittui.DialogLine{{Text: t.Lookup(textAskSSHVPNCloseWhat, p.network)},
		{Text: t.Lookup(textAskSSHVPNLockout), Style: kittui.StyleWarn},
		{Text: t.Lookup(textAskSSHVPNBack, sshRevertAfter), Style: kittui.StyleWarn}}
	m.askHost(ask, nil)
	return nil
}

// sshVPNLines is the section of the page about who can reach SSH; empty on a host without a VPN.
func (m *Model) sshVPNLines(width int) []string {
	t, p := m.text, m.sec.port
	if p.network == "" {
		return nil
	}
	state, body, style, args := textSecVPNStUnknown, textSecVPNUnknown, kittui.StyleHint, []any(nil)
	switch {
	case m.closeOrder() != nil && p.closeUnfinished:
		state, body = textSecUnfinished, ""
	case m.closeOrder() != nil && m.sshVPNClosed():
		state, body = textSecVPNStWaiting, ""
	case m.sshVPNClosed():
		state, body, style = textSecVPNStVPN, textSecVPNClosed, kittui.StyleText
	case p.external == string(hostchange.SSHExternalEveryone):
		state, body, args = textSecVPNStEveryone, textSecVPNEveryone, []any{sshRevertAfter}
	}
	lines := m.framed(t.Lookup(textSecVPNTitle), t.Lookup(state), width, 0, func(w int) []string {
		return m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textSecVPNNetwork, p.network), w)
	})
	if body == "" { // a card says it
		return lines
	}
	return append(append(lines, ""), m.wrapped(detailMargin, style, t.Lookup(body, args...), width)...)
}

// sshVPNCards is the closing of SSH that waits for its confirmation or did not finish.
func (m *Model) sshVPNCards() []tuiparts.Card {
	t, p, o := m.text, m.sec.port, m.closeOrder()
	if p.network == "" || o == nil {
		return nil
	}
	card := tuiparts.Card{ID: "ssh.vpn", Kind: kittui.NoticeWarning}
	left := m.revertLeft(*o)
	switch {
	case p.closeUnfinished:
		card.Kind, card.Title, card.Text = kittui.NoticeError, t.Lookup(textCardVPNBad), m.unfinishedText(o.At)
	case !m.sshVPNClosed():
		return nil
	case left == "":
		card.Title, card.Text = t.Lookup(textCardVPNLate), t.Lookup(textCardVPNLateDo)
	default:
		card.Title, card.Text = t.Lookup(textCardVPNWait), t.Lookup(textSecPortLeft, left)+"\n"+t.Lookup(textCardVPNWaitDo)
	}
	return []tuiparts.Card{card}
}

// sshPageLines are the sections of the page below the settings: the port and, on a host with a VPN, who reaches SSH.
func (m *Model) sshPageLines(width int) []string {
	lines := m.sshPortLines(width)
	if vpn := m.sshVPNLines(width); len(vpn) > 0 {
		lines = append(append(lines, ""), vpn...)
	}
	return lines
}
