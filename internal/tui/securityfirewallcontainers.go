package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// The Firewall page shows whether ufw also decides for the ports of containers, and offers to turn that on: e asks the
// root action firewall.containers, as opening a port asks firewall.open.

// containersOffered says the firewall for containers can be turned on here: it is off, Docker writes its rules with
// iptables, and qhost leads ufw.
func (m *Model) containersOffered() bool {
	r := m.sec.fw.rep
	return m.firewallLed() && r.Kind == firewall.KindUFW && r.ContainerFirewall == firewall.ContainersOff && r.DockerBackend == firewall.DockerIptables
}

// containersState is the value of the row for the firewall for containers; empty without a rootful Docker.
func (m *Model) containersState() string {
	r := m.sec.fw.rep
	switch {
	case r.ContainerFirewall == "":
		return ""
	case r.ContainerFirewall == firewall.ContainersUnmanaged:
		return m.text.Lookup(textFwContainersPrefix + kittui.TextID(r.ContainerFirewall))
	case r.DockerBackend == firewall.DockerNftables || r.DockerBackend == firewall.DockerOff:
		return m.text.Lookup(textFwContainersPrefix + kittui.TextID("cannot"))
	}
	return m.text.Lookup(textFwContainersPrefix + kittui.TextID(r.ContainerFirewall))
}

// containersLines explain the row: why it cannot be turned on, or what turning it on does.
func (m *Model) containersLines(width int) []string {
	t, r := m.text, m.sec.fw.rep
	switch {
	case r.ContainerFirewall == "" || r.ContainerFirewall == firewall.ContainersUnmanaged:
		return nil
	case r.DockerBackend == firewall.DockerNftables:
		return m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textFwContainersNftables), width)
	case r.DockerBackend == firewall.DockerOff:
		return m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textFwContainersDockerOff), width)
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
	t := m.text
	m.askHost(hostAsk{id: hostchange.ActionFirewallContainers, question: t.Lookup(textAskFwContainers), then: m.firewallDone}, nil)
	return nil
}
