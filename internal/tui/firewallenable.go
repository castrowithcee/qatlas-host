package tui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// Turning on the firewall of the system, ufw or firewalld, is offered by the first setup and, where no firewall leads
// the host, by the Firewall page.

// enableAsk fills the question of firewall.enable: name is the firewall, ports are those of SSH, which stay open.
func (m *Model) enableAsk(ask *hostAsk, name, ports string) {
	t := m.text
	ask.question, ask.revertAfter = t.Lookup(textAskFsFirewall, name), sshRevertAfter
	ask.lead = []kittui.DialogLine{{Text: t.Lookup(textAskFsFwWhat, name, ports)}}
	if name == string(firewall.KindFirewalld) {
		ask.lead = append(ask.lead, kittui.DialogLine{Text: t.Lookup(textAskFsFwDocker), Style: kittui.StyleWarn})
	}
	ask.lead = append(ask.lead, kittui.DialogLine{Text: t.Lookup(textAskFsFwBack, sshRevertAfter), Style: kittui.StyleWarn})
	ask.doneBack = func(string) string { return t.Lookup(textFsFwDone, sshRevertAfter) }
}

// sshPortsRead are the ports of the SSH server in the report of the Firewall page.
func (m *Model) sshPortsRead() string {
	var out []string
	for _, p := range m.sec.fw.rep.Ports {
		if n := strconv.Itoa(p.Port); p.Service == "sshd" && p.Protocol == "tcp" && (len(out) == 0 || out[len(out)-1] != n) {
			out = append(out, n)
		}
	}
	return strings.Join(out, ", ")
}

// enableOffered says no firewall leads the host, qhost can turn one on and the port of SSH is known.
func (m *Model) enableOffered() bool {
	return m.sec.fw.read && m.sec.fw.rep.Kind == firewall.KindNone && m.sec.fw.rep.CanEnable != "" && m.sshPortsRead() != ""
}

func (m *Model) askEnableFirewall() tea.Cmd {
	ask := hostAsk{id: hostchange.ActionFirewallEnable,
		then: func(ok bool) tea.Cmd { return tea.Batch(m.firewallDone(ok), m.readRevert()) }}
	m.enableAsk(&ask, m.sec.fw.rep.CanEnable, m.sshPortsRead())
	m.askHost(ask, nil)
	return nil
}
