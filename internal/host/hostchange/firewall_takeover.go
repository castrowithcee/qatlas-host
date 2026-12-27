package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// The takeover moves the firewall from nftables, iptables or Plesk into ufw in two steps that a person confirms one
// by one. Setup turns ufw on with the ports the other firewall lets in, while the other stays on, so a connection
// must pass both. Turning the other off deletes its rules for incoming connections; it runs only with a deadline, so
// the root helper puts the other back unless a new login confirms the change. Neither step guesses: a rule that has
// no equal in ufw, or a port of the SSH server that ufw would not let in, refuses the step before anything changes.
const (
	// ActionFirewallTakeoverSetup is "firewall.takeover-setup <nftables|iptables|plesk> [panel-stops-leading] <port>/<tcp|udp>...".
	ActionFirewallTakeoverSetup = "firewall.takeover-setup"
	// ActionFirewallTakeoverOff is "firewall.takeover-other-off <nftables|iptables|plesk> [panel-stops-leading]".
	ActionFirewallTakeoverOff = "firewall.takeover-other-off"
)

// The files of ufw that setting it up changes. ufw.conf holds whether ufw is on, which turning it off writes again.
var ufwFiles = []string{"/etc/ufw/user.rules", "/etc/ufw/user6.rules", "/etc/ufw/ufw.conf"}

// TakeoverHost is what the takeover reads as root. Read maps the rules of the other firewall; nil is
// hostfirewall.ReadTakeover. Tests point both at an invented host.
type TakeoverHost struct {
	FirewallHost
	Read func(ctx context.Context, env hostfirewall.Env, kind string) hostfirewall.Takeover
	// SameNetwork says whether this process sees the network of the host; nil compares the network namespace with
	// that of process 1.
	SameNetwork func() bool
}

// RegisterFirewallTakeoverActions adds the two steps of the takeover, reading the host through h.
func RegisterFirewallTakeoverActions(r *Registry, h TakeoverHost) error {
	if err := r.Register(Definition{ID: ActionFirewallTakeoverSetup, Plan: h.planSetup, Inverse: h.inverseSetup, CutOff: cutOff(h.cutOffSetup)}); err != nil {
		return err
	}
	return r.Register(Definition{ID: ActionFirewallTakeoverOff, Plan: h.planOff, Inverse: h.inverseOff, CutOff: cutOff(h.sealOff)})
}

// unitState is how systemctl reports a unit: is-enabled and is-active.
type unitState struct {
	Enabled string `json:"enabled"`
	Active  string `json:"active"`
}

// takeoverSetupState is the journaled state of the setup: the rules of the other firewall as read, the units of
// the firewalls, the files of ufw and the defaults of the kernel firewall that turning ufw off resets.
type takeoverSetupState struct {
	Kind     string                       `json:"kind"`
	Allows   []string                     `json:"allows"`
	Sources  hostfirewall.TakeoverSources `json:"sources"`
	Units    map[string]unitState         `json:"units"`
	Files    []fileState                  `json:"files"`
	Policies []hostfirewall.Policy        `json:"policies,omitempty"`
}

// takeoverKind reads the firewall to take over and, for Plesk, the confirmation that the panel no longer leads it,
// and returns the arguments after them.
func takeoverKind(action string, args []string) (string, []string, error) {
	if len(args) == 0 {
		return "", nil, Argf("%s needs the firewall to take over: nftables, iptables or plesk", action)
	}
	switch args[0] {
	case hostfirewall.TakeoverNftables, hostfirewall.TakeoverIptables:
		return args[0], args[1:], nil
	case hostfirewall.TakeoverPlesk:
		if len(args) < 2 || args[1] != hostfirewall.TakeoverPanelWord {
			return "", nil, Argf("Plesk leads this firewall: confirm with %s after plesk that Plesk no longer leads it after the takeover",
				hostfirewall.TakeoverPanelWord)
		}
		return args[0], args[2:], nil
	}
	return "", nil, Argf("%q is not a firewall qhost takes over: use nftables, iptables or plesk", args[0])
}

func kindLabel(kind string) string {
	if kind == hostfirewall.TakeoverPlesk {
		return "Plesk"
	}
	return kind
}

// panelSentence tells a person who takes over from Plesk what that means for Plesk.
func panelSentence(kind string) string {
	if kind != hostfirewall.TakeoverPlesk {
		return ""
	}
	return " Plesk leads this firewall now; after the takeover it no longer does: qhost leads it through ufw, and the firewall " +
		"of Plesk must not be used any more, because what it sets up would come on top of ufw."
}

func (h TakeoverHost) planSetup(args []string, _ []byte) (Plan, error) {
	kind, rest, err := takeoverKind(ActionFirewallTakeoverSetup, args)
	if err != nil {
		return Plan{}, err
	}
	if len(rest) == 0 {
		return Plan{}, Argf("%s needs the ports to let in, as sudo qhost host firewall lists them for the takeover, such as 22/tcp", ActionFirewallTakeoverSetup)
	}
	for i, a := range rest {
		if _, ok := hostfirewall.ParseAllow(a); !ok || slices.Contains(rest[:i], a) {
			return Plan{}, Argf("%q is not a port to let in once: use <port>/<tcp|udp> or <first>:<last>/<tcp|udp>, each once", a)
		}
	}
	c := &takeoverSetup{h: h, kind: kind, allows: rest}
	label := kindLabel(kind)
	sentence := fmt.Sprintf("Take the firewall over from %s into ufw, step 1 of 2: qhost turns ufw on and lets in the ports that %s lets in "+
		"now, each for everyone over IPv4 and IPv6 with the comment %q: %s. Before it changes anything it reads the rules of %s again and "+
		"refuses if they no longer match these ports, if a rule cannot be taken over without guessing, or if the port of the SSH server "+
		"is not among them. %s stays on, so until step 2 a connection must pass both firewalls. Like every ufw, ufw also lets in answers "+
		"to connections of this host, ping and address assignment (DHCP), and blocks traffic this host passes on to other machines unless "+
		"Docker handles it. Undo turns ufw off and puts its files and the defaults of the kernel firewall back as they were.%s",
		label, label, hostfirewall.TakeoverComment(kind), strings.Join(rest, ", "), label, label, panelSentence(kind))
	return Plan{
		Sentence:     sentence,
		Commands:     c.commands(true),
		PartialSteps: true,
		Capture:      c.capture,
		Resolve:      func(context.Context) ([]Command, error) { return c.commands(c.needUnit), nil },
		Seal:         c.seal,
		Check:        c.check,
	}, nil
}

// takeoverSetup is one setup, planned. needUnit says that ufw.service must be made to start at boot and now.
type takeoverSetup struct {
	h        TakeoverHost
	kind     string
	allows   []string
	needUnit bool
	st       *takeoverSetupState
}

func (c *takeoverSetup) commands(unit bool) []Command {
	var out []Command
	for _, a := range c.allows {
		out = append(out, Command{Argv: []string{"ufw", "allow", a, "comment", hostfirewall.TakeoverComment(c.kind)}})
	}
	out = append(out, Command{Argv: []string{"ufw", "--force", "enable"}})
	if unit {
		out = append(out, Command{Argv: []string{"systemctl", "enable", "--now", "ufw.service"}})
	}
	return out
}

// FirewallUnits are the services that set the rules of a firewall qhost knows.
func FirewallUnits() []string {
	return []string{"ufw.service", "nftables.service", "netfilter-persistent.service", "iptables.service", "ip6tables.service",
		"psa-firewall.service", "firewalld.service"}
}

func (c *takeoverSetup) capture(ctx context.Context) (json.RawMessage, error) {
	h := c.h
	if err := h.refuseLeader(ctx, c.kind); err != nil {
		return nil, err
	}
	if err := h.refuseUFWState(ctx); err != nil {
		return nil, err
	}
	t, err := h.takeover(ctx, c.kind)
	if err != nil {
		return nil, err
	}
	got := make([]string, len(t.Allows))
	for i, a := range t.Allows {
		got[i] = a.String()
	}
	if !slices.Equal(sortedCopy(got), sortedCopy(c.allows)) {
		return nil, Refusef("the rules of %s let in %s now, not %s; look at them again with sudo qhost host firewall",
			kindLabel(c.kind), orNoPort(got), strings.Join(c.allows, ", "))
	}
	if err := h.refuseSSHOutside(ctx, func(p int) bool {
		return slices.ContainsFunc(t.Allows, func(a hostfirewall.Allow) bool { return a.Covers("tcp", p) })
	}); err != nil {
		return nil, err
	}
	c.st = &takeoverSetupState{Kind: c.kind, Allows: c.allows, Sources: t.Sources, Policies: t.Policies, Units: map[string]unitState{}}
	for _, u := range FirewallUnits() {
		c.st.Units[u] = h.unit(ctx, u)
	}
	u := c.st.Units["ufw.service"]
	c.needUnit = u.Enabled != "enabled" || u.Active != "active"
	for _, p := range ufwFiles {
		st, err := captureFile(h.Root + p)
		if err != nil {
			return nil, err
		}
		c.st.Files = append(c.st.Files, st)
	}
	return json.Marshal(c.st)
}

// seal records the rule files as ufw wrote them, so that an undo restores them only while unchanged since. ufw.conf
// is left without, because turning ufw off writes it before the undo puts it back.
func (c *takeoverSetup) seal(context.Context) (json.RawMessage, error) {
	for i := range c.st.Files {
		if strings.HasSuffix(c.st.Files[i].Path, ".rules") {
			after, err := resultOf(c.st.Files[i].Path)
			if err != nil {
				return nil, err
			}
			c.st.Files[i].After = &after
		}
	}
	return json.Marshal(c.st)
}

func (c *takeoverSetup) check(ctx context.Context) error {
	if !hostfirewall.UFWEnabled(ctx, c.h.Env) {
		return errors.New("ufw is not on after the change")
	}
	rules, err := hostfirewall.ReadUFWRules(c.h.Env.FS)
	if err != nil {
		return err
	}
	for _, s := range c.allows {
		a, _ := hostfirewall.ParseAllow(s)
		if !slices.Contains(rules, hostfirewall.UFWRule{Protocol: a.Protocol, Low: a.Low, High: a.High, Reason: hostfirewall.TakeoverComment(c.kind), Everyone: true}) {
			return fmt.Errorf("ufw does not let in %s with its comment after the change", s)
		}
	}
	return nil
}

// refuseLeader refuses a takeover from a firewall that does not lead the host, and while firewalld runs.
func (h TakeoverHost) refuseLeader(ctx context.Context, kind string) error {
	plesk := hostfirewall.PleskLeads(h.Env.FS)
	switch {
	case plesk && kind != hostfirewall.TakeoverPlesk:
		return Refusef("Plesk leads the firewall of this host; take it over as plesk, with %s", hostfirewall.TakeoverPanelWord)
	case !plesk && kind == hostfirewall.TakeoverPlesk:
		return Refusef("Plesk does not lead the firewall of this host; take it over as nftables or iptables")
	case hostfirewall.ServiceActive(ctx, h.Env, "firewalld"):
		return Refusef("firewalld is on; qhost does not take it over")
	}
	return nil
}

// refuseUFWState refuses unless ufw is installed, off, without rules of its own and set to filter IPv6 too.
func (h TakeoverHost) refuseUFWState(ctx context.Context) error {
	if _, err := fs.Stat(h.Env.FS, "etc/ufw/ufw.conf"); err != nil {
		return Refusef("ufw is not installed; install the package ufw first")
	}
	if hostfirewall.UFWEnabled(ctx, h.Env) {
		return Refusef("ufw is on already, so there is nothing to take over into it")
	}
	conf, _ := fs.ReadFile(h.Env.FS, "etc/default/ufw")
	settings := strings.Fields(strings.ReplaceAll(string(conf), `"`, ""))
	if !slices.Contains(settings, "IPV6=yes") {
		return Refusef("ufw is set to leave IPv6 alone (IPV6 in /etc/default/ufw is not yes), so the IPv6 rules would be lost; set IPV6=yes first")
	}
	if slices.Contains(settings, "MANAGE_BUILTINS=yes") {
		return Refusef("ufw is set to empty every chain of the kernel firewall when it starts (MANAGE_BUILTINS=yes in /etc/default/ufw), " +
			"which would also remove the rules of Docker and of the other firewall at once; set MANAGE_BUILTINS=no first")
	}
	for _, name := range []string{"etc/ufw/user.rules", "etc/ufw/user6.rules"} {
		if data, _ := fs.ReadFile(h.Env.FS, name); strings.Contains(string(data), "### tuple ###") {
			return Refusef("ufw holds rules already (/%s), which turning it on would add to the taken over ones; delete them first", name)
		}
	}
	return nil
}

// takeover reads the rules of the other firewall and refuses when they cannot be taken over without guessing.
func (h TakeoverHost) takeover(ctx context.Context, kind string) (hostfirewall.Takeover, error) {
	t, err := h.read(ctx, kind)
	if err != nil {
		return t, err
	}
	if !t.Ready() {
		return t, Refusef("qhost does not take the firewall over, because it cannot do so without guessing: %s", strings.Join(t.Blockers(), "; "))
	}
	return t, nil
}

// refuseSSHOutside refuses unless every port of the SSH server is let in.
func (h TakeoverHost) refuseSSHOutside(ctx context.Context, covered func(port int) bool) error {
	ports, err := h.SSHPorts(ctx)
	if err != nil || len(ports) == 0 {
		return Refusef("qhost cannot read the port of the SSH server (sshd -T), so it cannot be sure that ufw lets you log in; nothing was changed")
	}
	for _, p := range ports {
		if !covered(p) {
			return Refusef("ufw would not let in port %d, the port of the SSH server, so every remote login would be cut off; nothing was changed", p)
		}
	}
	return nil
}

// hostNetwork refuses in a process that does not see the network of the host, such as one in a network namespace of
// its own: the rules it read or changed there would not be those of the host.
func (h TakeoverHost) hostNetwork() error {
	same := h.SameNetwork
	if same == nil {
		same = func() bool { return sameNetwork(os.Readlink, net.Interfaces) }
	}
	if !same() {
		return Refusef("this process runs in a network namespace of its own and does not see the firewall of the host, so it does not change it")
	}
	return nil
}

// sameNetwork compares the network namespace with that of process 1. The unit of a revert has no CAP_SYS_PTRACE, so it
// cannot read that of process 1; it then counts as the host's unless netlink shows it nothing but the loopback, which is
// what a network namespace of its own (PrivateNetwork=yes) looks like. Any other failure refuses.
func sameNetwork(readlink func(string) (string, error), interfaces func() ([]net.Interface, error)) bool {
	self, err := readlink("/proc/self/ns/net")
	if err != nil {
		return false
	}
	init, err := readlink("/proc/1/ns/net")
	switch {
	case err == nil:
		return self == init
	case !errors.Is(err, fs.ErrPermission):
		return false
	}
	list, err := interfaces()
	return err == nil && slices.ContainsFunc(list, func(i net.Interface) bool { return i.Flags&net.FlagLoopback == 0 })
}

func (h TakeoverHost) unit(ctx context.Context, name string) unitState {
	ask := func(verb string) string {
		if h.Env.Run == nil {
			return ""
		}
		out, _ := h.Env.Run(ctx, "systemctl", verb, name)
		return strings.TrimSpace(string(out))
	}
	return unitState{Enabled: ask("is-enabled"), Active: ask("is-active")}
}

func orNoPort(s []string) string {
	if len(s) == 0 {
		return "no port"
	}
	return strings.Join(s, ", ")
}
