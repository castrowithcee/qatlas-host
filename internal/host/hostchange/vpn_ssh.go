package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// The SSH actions of the VPN let SSH reach the host from the network of the VPN only, and open it for everyone again.
// Closing adds a ufw rule (firewall_from.go) for the network of the VPN on the port of the SSH server, with a reason, and then
// deletes the rule that lets everyone in on that port; opening does the same the other way round, so that there is
// always a rule that lets a login in. The port is the one sshd reports, and the network comes from the state of the VPN
// (vpnhub.StatePath): the argument must equal it. Where firewalld leads, vpn_ssh_firewalld.go does the same in its
// default zone. Closing runs only with a deadline and is confirmed only from a login through the VPN.
const (
	// ActionSSHCloseExternal is "ssh.close-external <network>", the network being that of the VPN of this host.
	ActionSSHCloseExternal = "ssh.close-external"
	// ActionSSHOpenExternal is "ssh.open-external <network>", the network of the rule that closing made.
	ActionSSHOpenExternal = "ssh.open-external"

	// SSHCloseRevertAfter is the deadline of ssh.close-external unless --revert-after sets another.
	SSHCloseRevertAfter = 10 * time.Minute
	// SSHCloseReason is the comment of the rule for the network of the VPN.
	SSHCloseReason = "SSH from the VPN only"

	sshPartVPNAdd      = "ssh-vpn-rule-add"
	sshPartVPNDelete   = "ssh-vpn-rule-delete"
	sshPartWorldOpen   = "ssh-world-open"
	sshPartWorldClose  = "ssh-world-close"
	sshPortPlaceholder = "SSH_PORT"
)

// SSHCloseExternalNote is what a person must know before SSH is closed to the outside, in both languages.
var SSHCloseExternalNote = hostservices.Note{
	EN: "If the VPN stops working, nobody can log in to this host over the network any more: only the console of your provider gets you back in. " +
		"qhost therefore takes the change back after its deadline (10 minutes, or the time you choose) unless you confirm it. To confirm, " +
		"open a new SSH login through the VPN and run 'sudo qhost host confirm <journal id>' there; a login from outside the VPN cannot confirm. " +
		"Opening SSH again is always possible and has no deadline.",
	DE: "Fällt das VPN aus, kann sich niemand mehr über das Netzwerk an diesem Host anmelden: Nur die Konsole deines Anbieters bringt dich dann wieder hinein. " +
		"qhost nimmt die Änderung deshalb nach ihrer Frist (10 Minuten oder die Zeit, die du wählst) zurück, wenn du sie nicht bestätigst. Öffne zum Bestätigen " +
		"eine neue SSH-Anmeldung über das VPN und führe dort 'sudo qhost host confirm <Journal-ID>' aus. Eine Anmeldung von außerhalb des VPN kann nicht bestätigen. " +
		"SSH wieder zu öffnen ist jederzeit möglich und hat keine Frist.",
}

// RegisterSSHExternalActions adds the two actions, reading the host through h.
func RegisterSSHExternalActions(r *Registry, h VPNHost) error {
	if err := r.Register(Definition{ID: ActionSSHCloseExternal, Plan: h.planSSHExternal(true), Inverse: h.inverseSSHExternal(true),
		CutOff: cutOff(h.cutOffSSHExternal)}); err != nil {
		return err
	}
	return r.Register(Definition{ID: ActionSSHOpenExternal, Plan: h.planSSHExternal(false), Inverse: h.inverseSSHExternal(false),
		CutOff: cutOff(h.cutOffSSHExternal)})
}

// SSHExternalNetwork is the network of the VPN of this host, from its state: that of the hub, or the network of the
// membership. It refuses a host that is neither.
func SSHExternalNetwork(st vpnhub.State) (netip.Prefix, error) {
	var p netip.Prefix
	var err error
	switch {
	case st.Hub != nil:
		p, err = netip.ParsePrefix(st.Hub.Network)
	case st.Membership != nil:
		p, err = netip.ParsePrefix(st.Membership.Address)
		p = p.Masked()
	default:
		return netip.Prefix{}, Refusef("this host is neither the hub nor a member of your own WireGuard network, so SSH stays open; set up or join the VPN first (qhost help vpn-hub)")
	}
	if err != nil || !p.IsValid() {
		return netip.Prefix{}, Refusef("%s holds a network that is not valid", vpnhub.StatePath)
	}
	return p, nil
}

// sshExternal is one run of an action: Capture reads the host and builds the parts, which then work like the parts of a
// recipe.
type sshExternal struct {
	h       VPNHost
	closing bool
	network string
	// firewalld says the plan is for firewalld and not for ufw.
	firewalld bool
	comp      *composed
}

func (h VPNHost) planSSHExternal(closing bool) func([]string, []byte) (Plan, error) {
	id := ActionSSHCloseExternal
	if !closing {
		id = ActionSSHOpenExternal
	}
	return func(args []string, _ []byte) (Plan, error) {
		if len(args) != 1 {
			return Plan{}, Argf("%s needs the network of the VPN, for example %s", id, vpnhub.DefaultNetwork)
		}
		if _, err := parseFromRule(args[0], "22", "tcp"); err != nil {
			return Plan{}, err
		}
		c := &sshExternal{h: h, closing: closing, network: args[0], firewalld: h.Firewall.leading() == fwFirewalld, comp: &composed{}}
		parts := c.parts(22)
		var cmds []Command
		for _, p := range parts {
			cmds = append(cmds, p.plan.Commands...)
		}
		plan := Plan{
			Sentence: c.sentence(), Commands: previewPort(cmds), PartialSteps: true,
			Capture: c.capture, Resolve: c.comp.resolve, Check: c.check,
			Seal: func(ctx context.Context) (json.RawMessage, error) {
				return c.comp.each(ctx, func(p Plan) func(context.Context) (json.RawMessage, error) { return p.Seal })
			},
		}
		if closing {
			plan.RevertAfter, plan.NeedsRevertAfter = SSHCloseRevertAfter, true
		}
		return plan, nil
	}
}

// previewPort names the port of the SSH server in the preview, where it is not read yet.
func previewPort(cmds []Command) []Command {
	out := make([]Command, len(cmds))
	for i, c := range cmds {
		out[i] = c
		if c.Builtin {
			continue
		}
		out[i].Argv = slices.Clone(c.Argv)
		for j, a := range out[i].Argv {
			// The arguments of firewall-cmd hold the port inside them.
			a = strings.ReplaceAll(a, `port="22"`, `port="`+sshPortPlaceholder+`"`)
			a = strings.ReplaceAll(a, "-port=22/tcp", "-port="+sshPortPlaceholder+"/tcp")
			out[i].Argv[j] = a
			switch a {
			case "22":
				out[i].Argv[j] = sshPortPlaceholder
			case "22/tcp":
				out[i].Argv[j] = sshPortPlaceholder + "/tcp"
			}
		}
	}
	return out
}

func (c *sshExternal) sentence() string {
	if c.firewalld {
		return c.zoneSentence()
	}
	if !c.closing {
		return fmt.Sprintf("Open SSH to everyone again: qhost adds the ufw rule that lets everyone in on the port of the SSH server, with the "+
			"reason %q, and then deletes the rule that lets only the network %s in, and writes the list of open ports. Nothing waits for a "+
			"confirmation and there is no deadline. Undo closes SSH to the outside again.", SSHPortReason, c.network)
	}
	return fmt.Sprintf("Close SSH to the outside, so that only the network of your VPN (%s) can reach the SSH server. qhost adds a ufw rule "+
		"that lets that network in on the port of the SSH server, with the comment %q, and then deletes the rule that lets everyone in on "+
		"it, and writes the list of open ports. Logins that are open stay open. %s Undo opens SSH to everyone again.",
		c.network, SSHCloseReason, SSHCloseExternalNote.EN)
}

func (c *sshExternal) zoneSentence() string {
	if !c.closing {
		return fmt.Sprintf("Open SSH to everyone again: qhost adds the port of the SSH server to the default zone of firewalld and then removes "+
			"the rich rule that lets only the network %s in, in the running firewall and in the permanent configuration, saves the reason %q "+
			"and writes the list of open ports. Nothing waits for a confirmation and there is no deadline. Undo closes SSH to the outside again.",
			c.network, SSHPortReason)
	}
	return fmt.Sprintf("Close SSH to the outside, so that only the network of your VPN (%s) can reach the SSH server. qhost adds a rich rule to "+
		"the default zone of firewalld that lets that network in on the port of the SSH server, and then removes that port and the service ssh "+
		"from the zone, in the running firewall and in the permanent configuration, saves the reason %q and writes the list of open ports. "+
		"Logins that are open stay open. %s Undo opens SSH to everyone again.", c.network, SSHCloseReason, SSHCloseExternalNote.EN)
}

// parts are the rules of the change for the port, in the order they run: the rule that lets a login in comes first.
func (c *sshExternal) parts(port int) []recipePart {
	if c.firewalld {
		return []recipePart{{sshPartZone, c.zonePart(port)}}
	}
	fw := c.h.Firewall
	rule := fromRule{CIDR: c.network, Port: port, Protocol: "tcp", SSH: true}
	world := &firewallState{Port: port, Protocol: "tcp", SSH: true}
	if c.closing {
		rule.Reason = SSHCloseReason
		return []recipePart{{sshPartVPNAdd, fw.fromPlan("", true, rule)}, {sshPartWorldClose, fw.withBlock(fw.ufwPortPlan(false, world))}}
	}
	world.Reason = SSHPortReason
	return []recipePart{{sshPartWorldOpen, fw.withBlock(fw.ufwPortPlan(true, world))}, {sshPartVPNDelete, fw.fromPlan("", false, rule)}}
}

// capture refuses what must not happen, then captures every part for the port that sshd reports.
func (c *sshExternal) capture(ctx context.Context) (json.RawMessage, error) {
	port, err := c.guard(ctx)
	if err != nil {
		return nil, err
	}
	parts := c.parts(port)
	c.comp.parts, c.comp.states = parts, make([]recipePartState, len(parts))
	for i, p := range parts {
		c.comp.states[i].Kind = p.kind
	}
	return c.comp.each(ctx, func(p Plan) func(context.Context) (json.RawMessage, error) { return p.Capture })
}

func (c *sshExternal) check(ctx context.Context) error {
	for _, p := range c.comp.parts {
		if err := p.plan.Check(ctx); err != nil {
			return err
		}
	}
	return nil
}

// guard returns the port of the SSH server after it made sure the change fits this host.
func (c *sshExternal) guard(ctx context.Context) (int, error) {
	fw := c.h.Firewall
	leads := fw.ufwLeads
	if c.firewalld {
		leads = fw.firewalldLeads
	}
	if err := leads(ctx); err != nil {
		return 0, Refusef("%v, so SSH stays as it is", err)
	}
	ports, err := fw.SSHPorts(ctx)
	switch {
	case err != nil || len(ports) == 0:
		return 0, Refusef("qhost cannot read the port of the SSH server (sshd -T), so it does not change who may reach it")
	case len(ports) > 1:
		return 0, Refusef("SSH listens on the ports %v; qhost changes who may reach SSH on a single port only. If a change of the port waits, confirm it and finish it first", ports)
	}
	port := ports[0]
	if c.closing {
		if err := c.checkVPN(); err != nil {
			return 0, err
		}
	}
	if c.firewalld {
		return port, c.guardZone(ctx, port)
	}
	return port, c.guardUFW(port)
}

// guardUFW is the part of guard that ufw answers.
func (c *sshExternal) guardUFW(port int) error {
	fw := c.h.Firewall
	if c.closing {
		open, err := ufwPorts{fw.Env}.openPorts()
		if err != nil {
			return Refusef("the rules of the firewall cannot be read: %v", err)
		}
		if !slices.ContainsFunc(open, func(o hostfirewall.OpenPort) bool { return o.Port == port && o.Protocol == "tcp" }) {
			return Refusef("ufw has no rule that lets everyone in on port %d (tcp), the port of the SSH server, so there is nothing to close: SSH is closed to the outside already, or another rule lets it in", port)
		}
		return nil
	}
	rules, err := fw.readFromRules()
	if err != nil {
		return Refusef("the rules of the firewall cannot be read: %v", err)
	}
	rule, found := findFromRule(rules, fromRule{CIDR: c.network, Port: port, Protocol: "tcp"})
	if !found || rule.Reason != SSHCloseReason {
		return Refusef("ufw has no rule %q for %s on port %d (tcp): qhost did not close SSH to the outside, so there is nothing to open", SSHCloseReason, c.network, port)
	}
	return nil
}

// checkVPN refuses unless this host is on the VPN, the argument is its network and the interface is up.
func (c *sshExternal) checkVPN() error {
	st, err := vpnhub.Read(c.h.statePath())
	if err != nil {
		return Refusef("%v", err)
	}
	n, err := SSHExternalNetwork(st)
	switch {
	case err != nil:
		return err
	case n.String() != c.network:
		return Refusef("the network of the VPN of this host is %s, not %s; qhost lets SSH in from that network only", n, c.network)
	}
	if _, err := os.Stat(vpnPath("/sys/class/net/" + vpnhub.Interface)); err != nil {
		return Refusef("the VPN interface %s does not exist, so the VPN is down and closing SSH would lock everyone out; start the VPN first", vpnhub.Interface)
	}
	return nil
}

// inverseSSHExternal builds the undo from the journal: the inverse of every part, last part first.
func (h VPNHost) inverseSSHExternal(closing bool) func(json.RawMessage) (Plan, error) {
	return func(prev json.RawMessage) (Plan, error) {
		var js recipeJournalState
		if err := decodeState(prev, &js); err != nil {
			return Plan{}, err
		}
		sentence := "Take the closing of SSH back: let everyone in on the port of the SSH server again and delete the rule for the network of the VPN."
		if !closing {
			sentence = "Take the opening of SSH back: close SSH to the outside again, so that only the network of the VPN is let in."
		}
		plan := Plan{Sentence: sentence, PartialSteps: true}
		var checks []func(context.Context) error
		for i := len(js.Parts) - 1; i >= 0; i-- {
			p, err := h.inverseSSHPart(js.Parts[i])
			if err != nil {
				return Plan{}, err
			}
			plan.Commands = append(plan.Commands, p.Commands...)
			if p.Check != nil {
				checks = append(checks, p.Check)
			}
		}
		plan.Check = func(ctx context.Context) error {
			for _, c := range checks {
				if err := c(ctx); err != nil {
					return err
				}
			}
			return nil
		}
		return plan, nil
	}
}

// cutOffSSHExternal completes the state of a change that did not finish. A rule for the network of the VPN that the change
// did not make drops out; adding a rule that is there and deleting one that is not are no error in ufw and firewalld.
func (h VPNHost) cutOffSSHExternal(_ context.Context, js *recipeJournalState) error {
	var parts []recipePartState
	for _, p := range js.Parts {
		var err error
		stands := true
		switch p.Kind {
		case sshPartVPNAdd:
			stands, err = h.Firewall.madeFromRule(p.State)
		case sshPartWorldOpen, sshPartWorldClose:
			p.State, err = settlePart(p.State, (*firewallState).settleFiles)
		case sshPartZone:
			p.State, err = settlePart(p.State, func(st *sshZoneState) error { return st.Files.settleFiles() })
		}
		if err != nil {
			return err
		}
		if stands {
			parts = append(parts, p)
		}
	}
	js.Parts = parts
	return nil
}

func settlePart[T any](state json.RawMessage, settle func(*T) error) (json.RawMessage, error) {
	return cutOff(func(_ context.Context, st *T) error { return settle(st) })(context.Background(), state)
}

func (h VPNHost) inverseSSHPart(ps recipePartState) (Plan, error) {
	switch ps.Kind {
	case sshPartVPNAdd:
		return h.Firewall.inverseFrom(true)(ps.State)
	case sshPartVPNDelete:
		return h.Firewall.inverseFrom(false)(ps.State)
	case sshPartWorldOpen:
		return h.Firewall.inverse(true)(ps.State)
	case sshPartWorldClose:
		return h.Firewall.inverse(false)(ps.State)
	case sshPartZone:
		return h.Firewall.inverseSSHZone(ps.State)
	}
	return Plan{}, fmt.Errorf("the recorded part %q is not known", ps.Kind)
}
