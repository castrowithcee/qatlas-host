package hostchange

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The from-actions open and close one port of the firewall for the senders in one network only, as root, for a service
// on the host that a container of that network (the reverse proxy) must reach. Like firewall.open they need a reason,
// which becomes the comment of the ufw rule, and the port of the SSH server is never closed. The list of ports that
// are open for everyone (hostfirewall.PortsFile) does not change: a rule for one network is not a port for everyone.
const (
	// ActionFirewallOpenFrom is "firewall.open-from <cidr> <port> <tcp|udp> <reason>".
	ActionFirewallOpenFrom = "firewall.open-from"
	// ActionFirewallCloseFrom is "firewall.close-from <cidr> <port> <tcp|udp>".
	ActionFirewallCloseFrom = "firewall.close-from"
)

// fromRule is one allow rule of ufw for one source network.
type fromRule struct {
	CIDR     string `json:"cidr"`
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
	Reason   string `json:"reason,omitempty"`
	// SSH lets the closing of the rule touch the port of the SSH server; see firewallState.SSH.
	SSH bool `json:"ssh,omitempty"`
}

// RegisterFirewallFromActions adds the from-actions, reading the host through h.
func RegisterFirewallFromActions(r *Registry, h FirewallHost) error {
	if err := r.Register(Definition{ID: ActionFirewallOpenFrom, Plan: h.planOpenFrom, Inverse: h.inverseFrom(true), CutOff: cutOff(h.cutOffFrom(true))}); err != nil {
		return err
	}
	return r.Register(Definition{ID: ActionFirewallCloseFrom, Plan: h.planCloseFrom, Inverse: h.inverseFrom(false), CutOff: cutOff(h.cutOffFrom(false))})
}

// parseFromRule validates the network, the port and the protocol. The network must be written the way Go prints it
// (no host bits, no leading zeros) and must not be every address.
func parseFromRule(cidr, port, proto string) (fromRule, error) {
	p, err := netip.ParsePrefix(cidr)
	if err != nil || !p.Addr().Is4() || p != p.Masked() || p.String() != cidr || p.Bits() < 8 {
		return fromRule{}, Argf("%q is not a network: use an IPv4 network such as 10.20.30.0/24, with no host bits set and a prefix of at least 8", cidr)
	}
	n, pr, err := parseFirewallPort(port, proto)
	if err != nil {
		return fromRule{}, err
	}
	return fromRule{CIDR: cidr, Port: n, Protocol: pr}, nil
}

func fromAllowCommand(r fromRule) Command {
	argv := []string{"ufw", "allow", "from", r.CIDR, "to", "any", "port", strconv.Itoa(r.Port), "proto", r.Protocol}
	if r.Reason != "" {
		argv = append(argv, "comment", r.Reason)
	}
	return Command{Argv: argv}
}

// fromDeleteCommand needs --force for the same reason as closeCommand.
func fromDeleteCommand(r fromRule) Command {
	return Command{Argv: []string{"ufw", "--force", "delete", "allow", "from", r.CIDR, "to", "any", "port", strconv.Itoa(r.Port), "proto", r.Protocol}}
}

// readFromRules reads the allow rules of ufw that hold for one source network and any destination.
func (h FirewallHost) readFromRules() ([]fromRule, error) {
	var out []fromRule
	data, err := fs.ReadFile(h.Env.FS, "etc/ufw/user.rules")
	if err != nil {
		return nil, fmt.Errorf("read /etc/ufw/user.rules: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "### tuple ### ")
		if !ok {
			continue
		}
		rest, comment, _ := strings.Cut(rest, " comment=")
		// action proto dport dst sport src direction
		f := strings.Fields(rest)
		if len(f) < 7 {
			continue
		}
		port, err := strconv.Atoi(f[2])
		if f[0] != "allow" || err != nil || f[3] != "0.0.0.0/0" || f[4] != "any" || f[6] != "in" || f[5] == "0.0.0.0/0" {
			continue
		}
		r := fromRule{CIDR: f[5], Port: port, Protocol: f[1]}
		if b, err := hex.DecodeString(strings.TrimSpace(comment)); err == nil && utf8.Valid(b) {
			r.Reason = string(b)
		}
		out = append(out, r)
	}
	return out, nil
}

// findFromRule returns the rule for the same network, port and protocol.
func findFromRule(rules []fromRule, want fromRule) (fromRule, bool) {
	for _, r := range rules {
		if r.CIDR == want.CIDR && r.Port == want.Port && r.Protocol == want.Protocol {
			return r, true
		}
	}
	return fromRule{}, false
}

func (h FirewallHost) planOpenFrom(args []string, _ []byte) (Plan, error) {
	if len(args) != 4 {
		return Plan{}, Argf("%s needs a network, a port, a protocol (tcp or udp) and a reason", ActionFirewallOpenFrom)
	}
	r, err := parseFromRule(args[0], args[1], args[2])
	if err != nil {
		return Plan{}, err
	}
	if r.Reason, err = checkFirewallReason(args[3]); err != nil {
		return Plan{}, err
	}
	return h.fromPlan(fmt.Sprintf("Open port %d (%s) in the firewall for the network %s only. qhost runs ufw allow from that network with "+
		"the comment %q, so that the firewall itself says why. Nothing else is let in on this port, and the list of ports open for "+
		"everyone does not change. Undo deletes the rule again.", r.Port, r.Protocol, r.CIDR, r.Reason), true, r), nil
}

func (h FirewallHost) planCloseFrom(args []string, _ []byte) (Plan, error) {
	if len(args) != 3 {
		return Plan{}, Argf("%s needs a network, a port and a protocol (tcp or udp)", ActionFirewallCloseFrom)
	}
	r, err := parseFromRule(args[0], args[1], args[2])
	if err != nil {
		return Plan{}, err
	}
	return h.fromPlan(fmt.Sprintf("Close port %d (%s) for the network %s: qhost deletes the ufw rule that lets that network in on it. The port of "+
		"the SSH server is never closed. Undo opens it again with the same reason.", r.Port, r.Protocol, r.CIDR), false, r), nil
}

func (h FirewallHost) inverseFrom(wasOpen bool) func(json.RawMessage) (Plan, error) {
	return func(prev json.RawMessage) (Plan, error) {
		var r fromRule
		if err := decodeState(prev, &r); err != nil {
			return Plan{}, err
		}
		if err := checkFromRule(r); err != nil {
			return Plan{}, fmt.Errorf("the recorded rule cannot be restored: %w", err)
		}
		sentence := fmt.Sprintf("Take the change back: delete the rule for %s on port %d (%s) again.", r.CIDR, r.Port, r.Protocol)
		if !wasOpen {
			sentence = fmt.Sprintf("Take the change back: open port %d (%s) for %s again with its reason.", r.Port, r.Protocol, r.CIDR)
		}
		return h.fromPlan(sentence, !wasOpen, r), nil
	}
}

// madeFromRule says that ufw has the recorded rule with its reason. Where the rules cannot be read it counts as made.
func (h FirewallHost) madeFromRule(state json.RawMessage) (bool, error) {
	var want fromRule
	if err := decodeState(state, &want); err != nil {
		return false, err
	}
	rules, err := h.readFromRules()
	if err != nil {
		return true, nil
	}
	got, found := findFromRule(rules, want)
	return found && got.Reason == want.Reason, nil
}

// checkFromRule validates a rule read back from the journal.
func checkFromRule(r fromRule) error {
	if _, err := parseFromRule(r.CIDR, strconv.Itoa(r.Port), r.Protocol); err != nil {
		return err
	}
	if r.Reason != "" {
		_, err := checkFirewallReason(r.Reason)
		return err
	}
	return nil
}

// fromPlan is one opening or closing of rule r. Capture refuses what must not happen and records the rule with the
// reason it has now; Check reads the rules again.
func (h FirewallHost) fromPlan(sentence string, open bool, r fromRule) Plan {
	cmd := fromDeleteCommand(r)
	if open {
		cmd = fromAllowCommand(r)
	}
	return Plan{
		Sentence: sentence,
		Commands: []Command{cmd},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			cur, err := h.captureFrom(ctx, open, &r)
			if err != nil {
				return nil, err
			}
			return json.Marshal(cur)
		},
		Check: func(ctx context.Context) error { return h.checkFrom(ctx, open, r) },
	}
}

// captureFrom makes the refusals of an opening (the rule is there already) or a closing (there is none, or the port is
// the SSH port) and fills in the reason of the rule that is closed.
func (h FirewallHost) captureFrom(ctx context.Context, open bool, r *fromRule) (fromRule, error) {
	if err := h.ufwLeads(ctx); err != nil {
		return fromRule{}, err
	}
	rules, err := h.readFromRules()
	if err != nil {
		return fromRule{}, Refusef("the rules of the firewall cannot be read: %v", err)
	}
	cur, found := findFromRule(rules, *r)
	switch {
	case open && found:
		return fromRule{}, Refusef("port %d (%s) is already open for %s; its reason is %q", r.Port, r.Protocol, r.CIDR, cur.Reason)
	case !open && !found:
		return fromRule{}, Refusef("nothing to close: ufw has no rule that opens port %d (%s) for %s", r.Port, r.Protocol, r.CIDR)
	case !open:
		if err := h.refuseSSHPort(ctx, r.Port); err != nil && !r.SSH {
			return fromRule{}, err
		}
		r.Reason = cur.Reason
	}
	return *r, nil
}

func (h FirewallHost) checkFrom(ctx context.Context, open bool, r fromRule) error {
	if err := h.ufwLeads(ctx); err != nil {
		return err
	}
	rules, err := h.readFromRules()
	if err != nil {
		return err
	}
	cur, found := findFromRule(rules, r)
	switch {
	case open && (!found || cur.Reason != r.Reason):
		return fmt.Errorf("ufw does not show port %d (%s) open for %s with its reason after the change", r.Port, r.Protocol, r.CIDR)
	case !open && found:
		return errors.New("ufw still has the rule for " + r.CIDR + " after the change")
	}
	return nil
}
