package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// Where ufw leads, firewall.reason-set gives the rule of an open port another comment and writes the list of open ports.
// ufw changes the comment of a rule that is there and adds the rule where it is not, so the change and its undo refuse a
// port that ufw does not open with a rule of its own for each address family: a reason never opens a port.

// ufwReasons says the reason of a port is the comment of its ufw rule here. Like leading, it reads what every user may
// read, and nothing from a host without file system.
func (h FirewallHost) ufwReasons() bool {
	return h.Env.FS != nil && !hostfirewall.PleskLeads(h.Env.FS) && hostfirewall.UFWEnabled(context.Background(), h.Env)
}

func (h FirewallHost) planReasonUFW(port int, proto, reason string) Plan {
	c := &firewallChange{h: h, open: true, st: &firewallState{Port: port, Protocol: proto, Reason: reason, Firewall: fwUFW, ReasonOnly: true}}
	return c.plan(fmt.Sprintf("Give port %d (%s) the reason %q in the firewall. The port is open already and stays so: qhost runs ufw allow for the "+
		"rule that is there, which changes its comment only, and then writes the list of open ports to %s. Undo puts the reason from before back.",
		port, proto, reason, hostfirewall.PortsFile))
}

// ufwReasonState tells the state of planReasonUFW from that of the file of reasons.
func ufwReasonState(prev json.RawMessage) bool {
	var kind struct {
		ReasonOnly bool `json:"reason_only"`
	}
	return json.Unmarshal(prev, &kind) == nil && kind.ReasonOnly
}

// cutOffReasonSet completes the state of a firewall.reason-set that did not finish. Under ufw the comment is to the undo
// what the rule is to that of an opening.
func (h FirewallHost) cutOffReasonSet(ctx context.Context, prev json.RawMessage) (json.RawMessage, error) {
	if ufwReasonState(prev) {
		return cutOff(h.cutOffPort(true))(ctx, prev)
	}
	return cutOff(cutOffReason)(ctx, prev)
}

// inverseReasonUFW is the undo of planReasonUFW; ok is false for a state of the file of reasons.
func (h FirewallHost) inverseReasonUFW(prev json.RawMessage) (plan Plan, ok bool, err error) {
	if !ufwReasonState(prev) {
		return Plan{}, false, nil
	}
	var st firewallState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, true, err
	}
	before := st.Kept
	st.Kept = ""
	if err := h.checkRecorded(st); err != nil {
		return Plan{}, true, err
	}
	if st.PortBack {
		plan, err := h.portBack(st)
		return plan, true, err
	}
	if before != "" {
		if _, err := checkFirewallReason(before); err != nil {
			return Plan{}, true, fmt.Errorf("the recorded reason cannot be restored: %w", err)
		}
	}
	st.Reason = before
	list, err := restoreCommand(st.File)
	if err != nil {
		return Plan{}, true, err
	}
	c := &firewallChange{h: h, open: true, st: &st}
	plan = c.plan(fmt.Sprintf("Take the change back: give port %d (%s) its reason from before, %q, and write the list of open ports.", st.Port, st.Protocol, before))
	// If the undo is the way back from a failed change, nothing resolves the list: the recorded file comes back.
	plan.Commands, plan.Seal = append(c.portCommands(), list), nil
	return plan, true, nil
}

// applyReason refuses a port without a plain rule and returns the list with the new reason. at is its place in ports.
func (c *firewallChange) applyReason(ports []hostfirewall.OpenPort, at int) ([]hostfirewall.OpenPort, error) {
	st := c.st
	layers, err := hostfirewall.UFWLayers(c.h.Env.FS)
	if err != nil {
		return nil, Refusef("the rules of the firewall cannot be read: %v", err)
	}
	own := func(l hostfirewall.OpeningLayer) bool {
		return slices.ContainsFunc(l.Openings, func(o hostfirewall.Opening) bool {
			return o.By == "" && !o.Scoped && !o.Blocks && o.Protocol == st.Protocol && o.Low == st.Port && o.High == st.Port
		})
	}
	for _, l := range layers {
		if at < 0 || !own(l) {
			return nil, Refusef("ufw has no rule of its own that opens port %d (%s) for everyone over %s, so there is no comment to change", st.Port, st.Protocol, l.Name)
		}
	}
	st.Kept, ports[at].Reason = ports[at].Reason, st.Reason
	return ports, nil
}
