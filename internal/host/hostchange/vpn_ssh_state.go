package hostchange

import (
	"context"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// SSHExternal is who can reach the SSH server from the network, as far as the rules of ufw show.
type SSHExternal string

const (
	// SSHExternalUnknown: ufw does not lead, SSH has several ports, or no rule of qhost or for everyone was found.
	SSHExternalUnknown SSHExternal = ""
	// SSHExternalEveryone: a rule lets everyone in on the port of the SSH server.
	SSHExternalEveryone SSHExternal = "everyone"
	// SSHExternalVPN: the rule that qhost made for the network of the VPN stands and none lets everyone in.
	SSHExternalVPN SSHExternal = "vpn"
)

// SSHExternalState reads who can reach SSH and the network of the VPN of this host, empty when the host is no part of a
// VPN. It reads the rules of ufw, so it needs root, and changes nothing.
func (h VPNHost) SSHExternalState(ctx context.Context) (SSHExternal, string) {
	st, err := vpnhub.Read(h.statePath())
	if err != nil {
		return SSHExternalUnknown, ""
	}
	prefix, err := SSHExternalNetwork(st)
	if err != nil {
		return SSHExternalUnknown, ""
	}
	network, fw := prefix.String(), h.Firewall
	if fw.ufwLeads(ctx) != nil || fw.SSHPorts == nil {
		return SSHExternalUnknown, network
	}
	ports, err := fw.SSHPorts(ctx)
	if err != nil || len(ports) != 1 {
		return SSHExternalUnknown, network
	}
	port := ports[0]
	open, err := ufwPorts{fw.Env}.openPorts()
	if err != nil {
		return SSHExternalUnknown, network
	}
	if slices.ContainsFunc(open, func(o hostfirewall.OpenPort) bool { return o.Port == port && o.Protocol == "tcp" }) {
		return SSHExternalEveryone, network
	}
	rules, err := fw.readFromRules()
	if err != nil {
		return SSHExternalUnknown, network
	}
	if r, ok := findFromRule(rules, fromRule{CIDR: network, Port: port, Protocol: "tcp"}); ok && r.Reason == SSHCloseReason {
		return SSHExternalVPN, network
	}
	return SSHExternalUnknown, network
}

// SSHCloseTrial is the closing of SSH to the outside in entries that still waits for its confirmation or its deadline.
func SSHCloseTrial(entries []Entry) (Entry, bool) {
	i := slices.IndexFunc(entries, func(e Entry) bool { return e.Action == ActionSSHCloseExternal && e.RevertOpen() })
	if i < 0 {
		return Entry{}, false
	}
	return entries[i], true
}
