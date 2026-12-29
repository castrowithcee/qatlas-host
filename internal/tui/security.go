package tui

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// areaSecurity holds what protects the host from the outside: the assessment, SSH (how people may log in, and the
// button that allows keys only), the firewall and the unusual activity the security watch found. It stands between Host
// and Network.
const areaSecurity kittui.AreaID = "security"

// sshRevertAfter is the time to log in anew and confirm before the root helper takes the hardening back.
const sshRevertAfter = "10m"

// securityPage is a page of the area: its tab ID.
type securityPage string

const (
	secSSH       securityPage = "ssh"
	secFirewall  securityPage = "firewall"
	secAnomalies securityPage = "anomalies"
)

// securityTabs are the pages of the area.
func securityTabs() []kittui.Tab {
	return []kittui.Tab{{ID: kittui.TabID(secAssess), Title: textPageAssess}, {ID: kittui.TabID(secSSH), Title: textPageSSH},
		{ID: kittui.TabID(secFirewall), Title: textPageFirewall, Sections: fwSections()}, {ID: kittui.TabID(secAnomalies), Title: textPageAnomalies},
		{ID: kittui.TabID(secSetup), Title: textPageFirstSetup}}
}

// securityState is what the area holds: the page shown, the settings read as root, once read, and the firewall.
type securityState struct {
	page    securityPage
	eff     hostadmin.SSHEffective
	read    bool
	reading bool
	fw      firewallState
	as      assessState
	an      anomalyState
	bn      banState
	// fwSec is the section of the Firewall tab shown; empty is the first.
	fwSec kittui.NavSectionID
	port  sshPortState
	setup setupState
	// sshScroll scrolls the page SSH.
	sshScroll *kittui.ScrollArea
}

// securityTab is the page of an entry of the sidebar; an unknown tab leaves the page shown.
func (m *Model) securityTab(tab kittui.TabID) securityPage {
	if p := securityPage(tab); p == secAssess || p == secSSH || p == secFirewall || p == secAnomalies || p == secSetup {
		return p
	}
	return m.sec.page
}

// selectSecurityTab shows the page of an entry of the sidebar and starts what it reads on its own.
func (m *Model) selectSecurityTab(tab kittui.TabID) tea.Cmd {
	m.sec.page = m.securityTab(tab)
	m.setZone(kittui.ZoneSidebar)
	return m.showSecurity()
}

// readSecurity reads the page shown again, as on R.
func (m *Model) readSecurity() tea.Cmd {
	switch m.sec.page {
	case secAssess:
		return m.reloadAssess()
	case secFirewall:
		if m.bansShown() {
			return m.readBans()
		}
		return m.reloadFirewall()
	case secAnomalies:
		return m.readAnomalies()
	case secSetup:
		return m.readFirstSetup()
	}
	return m.readSSH()
}

// showSecurity reads the settings when the area opens. Reading needs root: an interface that runs as root reads on its
// own (once a way to run commands is there), any other waits for R, which asks for the sudo password.
func (m *Model) showSecurity() tea.Cmd {
	switch {
	case m.sec.page == secAssess:
		return m.showAssess()
	case m.sec.page == secFirewall:
		return m.showFirewall()
	case m.sec.page == secAnomalies:
		return m.showAnomalies()
	case m.sec.page == secSetup:
		if m.sec.setup.read {
			return nil
		}
		return m.readFirstSetup()
	case m.euid() == 0 && m.root.run != nil && !m.sec.read:
		return m.readSSH()
	}
	return nil
}

// readSSH reads the settings the SSH server uses with `host ssh`.
func (m *Model) readSSH() tea.Cmd {
	s := &m.sec
	if s.reading {
		return nil
	}
	s.reading = true
	return m.runHost(HostRequest{Args: []string{"host", "ssh", "--output", "json"}}, func(out []byte, err error) tea.Cmd {
		s.reading = false
		var v struct {
			Password string   `json:"password_authentication"`
			Kbd      string   `json:"kbd_interactive_authentication"`
			Root     string   `json:"permit_root_login"`
			Pubkey   string   `json:"pubkey_authentication"`
			Ports    []string `json:"ports"`
			Changed  bool     `json:"port_changed"`
			Suggest  int      `json:"suggested_port"`
			Leads    string   `json:"firewall_leads"`
			Login    int      `json:"login_port"`
			TrialID  string   `json:"port_trial_id"`
			Trial    int      `json:"port_trial"`
			TrialBad bool     `json:"port_trial_unfinished"`
			External string   `json:"ssh_external"`
			Network  string   `json:"vpn_network"`
			CloseID  string   `json:"ssh_close_id"`
			CloseBad bool     `json:"ssh_close_unfinished"`
		}
		if err != nil || json.Unmarshal(bytes.TrimSpace(out), &v) != nil {
			m.hostFailed(out, err, false)
			return nil
		}
		s.eff = hostadmin.SSHEffective{PasswordAuthentication: v.Password, KbdInteractiveAuthentication: v.Kbd,
			PermitRootLogin: v.Root, PubkeyAuthentication: v.Pubkey}
		s.port = sshPortState{changed: v.Changed, suggested: v.Suggest, fwLeads: v.Leads != "", loginPort: v.Login, trialID: v.TrialID, trial: v.Trial, trialUnfinished: v.TrialBad, closeUnfinished: v.CloseBad,
			external: v.External, network: v.Network, closeID: v.CloseID}
		for _, p := range v.Ports {
			if n, err := strconv.Atoi(p); err == nil {
				s.port.ports = append(s.port.ports, n)
			}
		}
		s.read = true
		return m.readRevert()
	})
}

// sshHardenable says whether the button is offered: not once the settings were read and are hardened already.
func (m *Model) sshHardenable() bool {
	return m.sec.page == secSSH && !(m.sec.read && m.sec.eff.Hardened())
}

// securityView draws the page shown.
func (m *Model) securityView(width, height int) string {
	switch m.sec.page {
	case secAssess:
		return m.assessView(width, height)
	case secFirewall:
		return m.firewallView(width, height)
	case secAnomalies:
		return m.anomaliesView(width, height)
	case secSetup:
		return m.fsView(width, height)
	}
	return m.cardsText(&m.sec.sshScroll, m.sshCards(), width, height, m.sshLines)
}

// sshCards are the cards of the page SSH: the settings are not read, and the steps of a change that wait.
func (m *Model) sshCards() []tuiparts.Card {
	switch s := m.sec; {
	case s.read:
		return append(m.sshPortCards(), m.sshVPNCards()...)
	case m.euid() != 0 && !s.reading:
		return []tuiparts.Card{{ID: "ssh.unread", Kind: kittui.NoticeInfo, Title: m.text.Lookup(textCardSSHRead), Text: m.text.Lookup(textCardSSHReadDo), Button: reloadButton()}}
	}
	return nil
}

// sshLines are the settings of SSH, what the hardening does, the port and who reaches SSH.
func (m *Model) sshLines(width int) []string {
	t, s := m.text, m.sec
	state, style := t.Lookup(textSecNotRead), kittui.StyleWarn
	switch {
	case s.reading:
		state = t.Lookup(textSecReading)
	case s.read:
		state = ""
	}
	if s.read && s.eff.Hardened() {
		style = kittui.StyleText
	}
	rows := []struct {
		label kittui.TextID
		value string
	}{
		{textSecPassword, s.eff.PasswordAuthentication}, {textSecKbd, s.eff.KbdInteractiveAuthentication},
		{textSecRoot, s.eff.PermitRootLogin}, {textSecPubkey, s.eff.PubkeyAuthentication},
	}
	lines := m.framed(t.Lookup(textPageSSH), state, width, 0, func(w int) []string {
		var out []string
		for _, r := range rows {
			value := r.value
			if !s.read {
				value = t.Lookup(textNoValue)
			}
			out = append(out, strings.Repeat(" ", detailIndent)+kittui.Escape(t.Lookup(r.label))+": "+m.styles.Render(style, kittui.Escape(value)))
		}
		return out
	})
	explain := m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textSecExplain, sshRevertAfter), width)
	if s.read {
		lines = append(append(lines, ""), m.sshPageLines(width)...)
	}
	return append(append(lines, ""), explain...)
}

// securityHints are the keys of the area: the hardening, while it is offered.
func (m *Model) securityHints() []kittui.Hint {
	switch m.sec.page {
	case secAssess:
		return m.assessHints()
	case secFirewall:
		return m.firewallHints()
	case secSetup:
		return m.fsHints()
	}
	var hints []kittui.Hint
	if m.sshHardenable() {
		hints = append(hints, kittui.Hint{Action: actEdit, Label: textKeySSHHarden, Priority: 3})
	}
	if m.sshPortOffered() {
		hints = append(hints, kittui.Hint{Action: actAdd, Label: m.sshPortLabel(), Priority: 3})
	}
	if m.sshVPNOffered() {
		hints = append(hints, kittui.Hint{Action: actSSHVPN, Label: m.sshVPNLabel(), Priority: 3})
	}
	return hints
}

func (m *Model) securityFooter(common []kittui.Hint) []kittui.Hint {
	if m.sec.page == secAnomalies {
		return m.anomaliesFooter(common)
	}
	if m.bansShown() {
		return m.bansFooter(common)
	}
	hints := append(m.securityHints(), common...)
	if m.sec.page != secAssess {
		hints = append(hints, scrollHints()...)
	}
	return hints
}

func (m *Model) securityButtons() []kittui.Hint {
	switch m.sec.page {
	case secAssess:
		return m.assessHints()
	case secAnomalies:
		var out []kittui.Hint
		for _, h := range m.anomalyHints() {
			out = append(out, pageButton(h.Action, h.Label))
		}
		return out
	case secFirewall:
		return m.firewallHints()
	case secSetup:
		return m.fsHints()
	}
	var out []kittui.Hint
	if m.sshHardenable() {
		out = append(out, pageButton(actEdit, textKeySSHHarden))
	}
	if m.sshPortOffered() {
		out = append(out, pageButton(actAdd, m.sshPortLabel()))
	}
	if m.sshVPNOffered() {
		out = append(out, pageButton(actSSHVPN, m.sshVPNLabel()))
	}
	return out
}

// securityAction is e in the area, the hardening; nil for another key.
func (m *Model) securityAction(id kittui.ActionID) func() tea.Cmd {
	switch m.sec.page {
	case secAssess:
		return m.assessAction(id)
	case secAnomalies:
		return m.anomalyAction(id)
	case secFirewall:
		return m.firewallAction(id)
	case secSetup:
		return m.fsAction(id)
	}
	if id == actAdd && m.sshPortOffered() {
		return m.sshPortAction
	}
	if id == actSSHVPN && m.sshVPNOffered() {
		return m.sshVPNAction
	}
	if id != actEdit || !m.sshHardenable() {
		return nil
	}
	return m.askSSHHarden
}

// sshHardenLead names the file the hardening writes and its settings.
func (m *Model) sshHardenLead() []kittui.DialogLine {
	lead := []kittui.DialogLine{{Text: m.text.Lookup(textAskSSHFile, hostchange.SSHDropIn)}}
	for _, l := range []string{"PasswordAuthentication no", "KbdInteractiveAuthentication no", "PermitRootLogin no", "PubkeyAuthentication yes"} {
		lead = append(lead, kittui.DialogLine{Prefix: "  ", Text: l, Style: kittui.StyleHint})
	}
	return lead
}

// askSSHHarden asks to harden SSH. The question says what is written and that the change is taken back unless a new
// login confirms it, since a wrong key setup would lock everyone out.
func (m *Model) askSSHHarden() tea.Cmd {
	t := m.text
	lead := append(m.sshHardenLead(), kittui.DialogLine{Text: t.Lookup(textAskSSHBack, sshRevertAfter), Style: kittui.StyleWarn})
	m.askHost(hostAsk{id: hostchange.ActionSSHHarden, question: t.Lookup(textAskSSH), lead: lead, revertAfter: sshRevertAfter,
		then: func(bool) tea.Cmd { return tea.Batch(m.readSSH(), m.readRevert()) }}, nil)
	return nil
}
