package hostchange

import (
	"context"
	"encoding/json"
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

// SSHExternalState reads who can reach SSH and the network of the VPN of this host. Without a VPN state file the network
// is that of the rule "SSH from the VPN only" on the SSH port, empty when there is none. It reads the rules of ufw, so it
// needs root, and changes nothing.
func (h VPNHost) SSHExternalState(ctx context.Context) (SSHExternal, string) {
	network := h.vpnNetwork()
	fw := h.Firewall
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
	if network != "" && slices.ContainsFunc(open, func(o hostfirewall.OpenPort) bool { return o.Port == port && o.Protocol == "tcp" }) {
		return SSHExternalEveryone, network
	}
	rules, err := fw.readFromRules()
	if err != nil {
		return SSHExternalUnknown, network
	}
	if network == "" {
		if network = closeRuleNetwork(rules, port); network == "" {
			return SSHExternalUnknown, ""
		}
	}
	if r, ok := findFromRule(rules, fromRule{CIDR: network, Port: port, Protocol: "tcp"}); ok && r.Reason == SSHCloseReason {
		return SSHExternalVPN, network
	}
	return SSHExternalUnknown, network
}

// vpnNetwork is the network of the VPN of this host from its state file, empty when the host is no part of a VPN.
func (h VPNHost) vpnNetwork() string {
	st, err := vpnhub.Read(h.statePath())
	if err != nil {
		return ""
	}
	prefix, err := SSHExternalNetwork(st)
	if err != nil {
		return ""
	}
	return prefix.String()
}

// closeRuleNetwork is the network of the rule "SSH from the VPN only" on the SSH port, empty when there is none.
func closeRuleNetwork(rules []fromRule, port int) string {
	i := slices.IndexFunc(rules, func(r fromRule) bool { return r.Port == port && r.Protocol == "tcp" && r.Reason == SSHCloseReason })
	if i < 0 {
		return ""
	}
	return rules[i].CIDR
}

// refuseWhileSSHViaVPN refuses taking the VPN of this host down while SSH is open only through it: nobody could log in
// over the network any more. It reads the rules of ufw, so it runs in a Capture.
func (h VPNHost) refuseWhileSSHViaVPN(ctx context.Context) error {
	if st, network := h.SSHExternalState(ctx); st == SSHExternalVPN {
		return Refusef("SSH on this host is open only through the VPN (network %s), so taking the VPN down would leave no way to log in over "+
			"the network. Open SSH to everyone again first with 'sudo qhost vpn ssh open --network %s' (qhost help vpn-ssh), then try again", network, network)
	}
	return nil
}

// inverseGuarded is the undo of a change that sets the VPN of this host up: it refuses while SSH is open only through the VPN.
func (h VPNHost) inverseGuarded(prev json.RawMessage) (Plan, error) {
	plan, err := h.inverse(prev)
	if err != nil {
		return plan, err
	}
	plan.Capture = func(ctx context.Context) (json.RawMessage, error) { return nil, h.refuseWhileSSHViaVPN(ctx) }
	return plan, nil
}

// SSHCloseTrial is the closing of SSH to the outside in entries that still waits for its confirmation or its deadline.
func SSHCloseTrial(entries []Entry) (Entry, bool) {
	i := slices.IndexFunc(entries, func(e Entry) bool { return e.Action == ActionSSHCloseExternal && e.RevertOpen() })
	if i < 0 {
		return Entry{}, false
	}
	return entries[i], true
}
