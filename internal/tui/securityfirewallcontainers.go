package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// The Firewall page shows whether ufw, or under firewalld the table of qhost, also decides for the ports of
// containers, and offers to turn that on: e asks the root action firewall.containers, as opening a port asks
// firewall.open.

// containersOffered says the firewall for containers can be turned on here: it is off, Docker writes its rules with
// iptables, and qhost leads ufw or firewalld.
func (m *Model) containersOffered() bool {
	r := m.sec.fw.rep
	return m.firewallLed() && r.ContainerFirewall == firewall.ContainersOff && r.DockerBackend == firewall.DockerIptables
}

// containersText is the text of a state of the row, in the words of the firewall that qhost leads.
func (m *Model) containersText(state string) string {
	if m.sec.fw.rep.Kind == firewall.KindFirewalld {
		return m.text.Lookup(textFwContainersPrefix + "firewalld." + kittui.TextID(state))
	}
	return m.text.Lookup(textFwContainersPrefix + kittui.TextID(state))
}

// containersState is the value of the row for the firewall for containers; empty without a rootful Docker.
func (m *Model) containersState() string {
	r := m.sec.fw.rep
	switch {
	case r.ContainerFirewall == "":
		return ""
	case (r.DockerBackend == firewall.DockerNftables || r.DockerBackend == firewall.DockerOff) &&
		(r.Kind != firewall.KindFirewalld || r.ContainerFirewall == firewall.ContainersOff):
		return m.text.Lookup(textFwContainersPrefix + kittui.TextID("cannot"))
	}
	return m.containersText(r.ContainerFirewall)
}

// containersLines explain the row: why it cannot be turned on, or what turning it on does.
func (m *Model) containersLines(width int) []string {
	t, r := m.text, m.sec.fw.rep
	switch {
	case r.ContainerFirewall == "":
		return nil
	case r.Kind == firewall.KindFirewalld && r.ContainerFirewall == firewall.ContainersForeign:
		return m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textFwContainersForeign), width)
	case r.Kind == firewall.KindFirewalld && r.ContainerFirewall != firewall.ContainersOff:
		return nil
	case r.DockerBackend == firewall.DockerNftables:
		return m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textFwContainersNftables), width)
	case r.DockerBackend == firewall.DockerOff:
		return m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textFwContainersDockerOff), width)
	case m.containersOffered() && r.Kind == firewall.KindFirewalld:
		return m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textFwContainersHowFirewalld), width)
	case m.containersOffered():
		return m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textFwContainersHow), width)
	}
	return nil
}

func (m *Model) containersRow() [][2]string {
	if s := m.containersState(); s != "" {
		return [][2]string{{m.text.Lookup(textFwContainers), s}}
	}
	return nil
}

func (m *Model) askContainers() tea.Cmd {
	t, question := m.text, textAskFwContainers
	if m.sec.fw.rep.Kind == firewall.KindFirewalld {
		question = textAskFwContainersFirewalld
	}
	m.askHost(hostAsk{id: hostchange.ActionFirewallContainers, question: t.Lookup(question), then: m.firewallDone}, nil)
	return nil
}
