package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// takeoverOffState is the journaled state of turning the other firewall off: what it deletes with what puts it back,
// the units it keeps from starting at boot and the rules as read. Removed says, once the commands ran, which rule of
// iptables is gone; nil means not known, and the undo then puts every one back.
type takeoverOffState struct {
	Kind    string                       `json:"kind"`
	Remove  []hostfirewall.Removal       `json:"remove"`
	Removed []bool                       `json:"removed,omitempty"`
	Units   []string                     `json:"units,omitempty"`
	Sources hostfirewall.TakeoverSources `json:"sources"`
}

// bootUnits are the services that load the rules of a firewall at boot, where the host has them.
func bootUnits(kind string) []string {
	switch kind {
	case hostfirewall.TakeoverNftables:
		return []string{"nftables.service"}
	case hostfirewall.TakeoverPlesk:
		return []string{"netfilter-persistent.service", "iptables.service", "ip6tables.service", "psa-firewall.service"}
	}
	return []string{"netfilter-persistent.service", "iptables.service", "ip6tables.service"}
}

func (h TakeoverHost) planOff(args []string, _ []byte) (Plan, error) {
	kind, rest, err := takeoverKind(ActionFirewallTakeoverOff, args)
	if err != nil {
		return Plan{}, err
	}
	if len(rest) > 0 {
		return Plan{}, Argf("%s takes the firewall to turn off and, for plesk, %s, and nothing else", ActionFirewallTakeoverOff, hostfirewall.TakeoverPanelWord)
	}
	what := "the chains of nftables that check incoming connections"
	if kind != hostfirewall.TakeoverNftables {
		what = "the iptables and ip6tables rules for incoming connections that are not those of ufw (the rules of fail2ban and CrowdSec stay)"
	}
	label := kindLabel(kind)
	sentence := fmt.Sprintf("Turn %s off, step 2 of 2 of taking the firewall over into ufw: qhost deletes %s and keeps %s from loading its "+
		"rules again at the next start (the services are not stopped now, because stopping them would also empty the rules of ufw and Docker). "+
		"From then on ufw alone decides which connections come in, with the rules step 1 set up. qhost refuses if ufw is not on with those "+
		"rules or does not let in the port of the SSH server. The change runs only with a deadline (--revert-after): unless a login that "+
		"begins after it confirms it in time, the root helper puts %s back as it was. Undo puts it back too, and ufw stays on.%s",
		label, what, joinUnits(bootUnits(kind)), label, panelSentence(kind))
	c := &takeoverOff{h: h, kind: kind}
	return Plan{
		Sentence:         sentence,
		Commands:         offPreview(kind),
		PartialSteps:     true,
		NeedsRevertAfter: true,
		Capture:          c.capture,
		Resolve:          func(context.Context) ([]Command, error) { return c.commands(), nil },
		Seal:             c.seal,
		Check:            c.check,
	}, nil
}

func joinUnits(units []string) string {
	if len(units) == 1 {
		return units[0]
	}
	return strings.Join(units, ", ") + " where they start at boot"
}

// offPreview names the commands before the rules are read: which chains and rules they delete is known only then.
func offPreview(kind string) []Command {
	var out []Command
	if kind == hostfirewall.TakeoverNftables {
		out = append(out, Command{Argv: []string{"nft", "flush chain <family> <table> <chain>; delete chain <family> <table> <chain>"}})
	} else {
		out = append(out, Command{Argv: []string{"iptables", "-D", "INPUT", "<rule>"}}, Command{Argv: []string{"ip6tables", "-D", "INPUT", "<rule>"}})
	}
	for _, u := range bootUnits(kind) {
		out = append(out, Command{Argv: []string{"systemctl", "disable", u}})
	}
	return out
}

type takeoverOff struct {
	h    TakeoverHost
	kind string
	st   *takeoverOffState
}

func (c *takeoverOff) commands() []Command {
	var out []Command
	for _, r := range c.st.Remove {
		if r.Program == "nft" {
			chain := r.Family + " " + r.Table + " " + r.Chain
			// One nft call is one transaction, so the chain never stands empty with a default that blocks.
			out = append(out, Command{Argv: []string{"nft", "flush chain " + chain + "; delete chain " + chain}})
			continue
		}
		out = append(out, Command{Argv: append([]string{r.Program, "-D", "INPUT"}, r.Rule...)})
	}
	for _, u := range c.st.Units {
		out = append(out, Command{Argv: []string{"systemctl", "disable", u}})
	}
	return out
}

func (c *takeoverOff) capture(ctx context.Context) (json.RawMessage, error) {
	h := c.h
	if err := h.refuseLeader(ctx, c.kind); err != nil {
		return nil, err
	}
	if !hostfirewall.UFWEnabled(ctx, h.Env) {
		return nil, Refusef("ufw is not on, so step 1 of the takeover is not set up; run %s first", ActionFirewallTakeoverSetup)
	}
	t, err := h.takeover(ctx, c.kind)
	if err != nil {
		return nil, err
	}
	if len(t.Remove) == 0 {
		return nil, Refusef("nothing of %s is left to turn off", kindLabel(c.kind))
	}
	rules, err := hostfirewall.ReadUFWRules(h.Env.FS)
	if err != nil {
		return nil, Refusef("the rules of ufw cannot be read: %v", err)
	}
	for _, a := range t.Allows {
		if !slices.ContainsFunc(rules, func(r hostfirewall.UFWRule) bool { return r.Everyone && ufwCovers(r, a.Protocol, a.Low, a.High) }) {
			return nil, Refusef("ufw does not let in %s, which %s lets in; set up step 1 again with %s", a, kindLabel(c.kind), ActionFirewallTakeoverSetup)
		}
	}
	if err := h.refuseSSHOutside(ctx, func(p int) bool {
		return slices.ContainsFunc(rules, func(r hostfirewall.UFWRule) bool { return r.Everyone && ufwCovers(r, "tcp", p, p) })
	}); err != nil {
		return nil, err
	}
	c.st = &takeoverOffState{Kind: c.kind, Remove: t.Remove, Sources: t.Sources}
	for _, u := range bootUnits(c.kind) {
		if h.unit(ctx, u).Enabled == "enabled" {
			c.st.Units = append(c.st.Units, u)
		}
	}
	return json.Marshal(c.st)
}

func ufwCovers(r hostfirewall.UFWRule, proto string, lo, hi int) bool {
	return (r.Protocol == "" || r.Protocol == proto) && r.Low <= lo && hi <= r.High
}

// seal records which rules of iptables are gone, so that an undo after a step that failed inserts only those. A
// chain of nftables comes back by a script that also holds over a chain that is still there.
func (c *takeoverOff) seal(ctx context.Context) (json.RawMessage, error) {
	if err := c.h.sealOff(ctx, c.st); err != nil {
		return nil, err
	}
	return json.Marshal(c.st)
}

func (h TakeoverHost) sealOff(ctx context.Context, st *takeoverOffState) error {
	now, err := h.read(ctx, st.Kind)
	if err != nil {
		return err
	}
	st.Removed = make([]bool, len(st.Remove))
	for i, r := range st.Remove {
		st.Removed[i] = !slices.ContainsFunc(now.Remove, r.Same)
	}
	return nil
}

func (c *takeoverOff) check(ctx context.Context) error {
	if !hostfirewall.UFWEnabled(ctx, c.h.Env) {
		return errors.New("ufw is not on after the change")
	}
	for i, gone := range c.st.Removed {
		if !gone {
			return fmt.Errorf("%s is still there after the change", removalName(c.st.Remove[i]))
		}
	}
	for _, u := range c.st.Units {
		if c.h.unit(ctx, u).Enabled == "enabled" {
			return fmt.Errorf("%s still starts at boot after the change", u)
		}
	}
	return nil
}

// read reads the rules of the other firewall as they are, whether or not they can be taken over.
func (h TakeoverHost) read(ctx context.Context, kind string) (hostfirewall.Takeover, error) {
	if err := h.hostNetwork(); err != nil {
		return hostfirewall.Takeover{}, err
	}
	read := h.Read
	if read == nil {
		read = hostfirewall.ReadTakeover
	}
	if read == nil {
		return hostfirewall.Takeover{}, Refusef("this program cannot read the rules of the firewall")
	}
	return read(ctx, h.Env, kind), nil
}

func removalName(r hostfirewall.Removal) string {
	if r.Program == "nft" {
		return "the chain " + r.Family + " " + r.Table + " " + r.Chain + " of nftables"
	}
	return "the rule " + strconv.Quote(fmt.Sprint(r.Rule)) + " of " + r.Program
}
