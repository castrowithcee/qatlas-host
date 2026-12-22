package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// Under firewalld the SSH actions of the VPN change the default zone, whose rules hold for the interface of the VPN, in
// the running firewall and in the permanent configuration. Closing adds a rich rule for the network of the VPN and then
// removes the SSH port and the service ssh; opening adds the port and then removes the rich rule. firewalld has no
// comment per rule, so the reason SSHCloseReason of the port in hostfirewall.ReasonsFile says that qhost made the rule.

// sshPartZone is the one part of the change under firewalld.
const sshPartZone = "ssh-zone"

// sshZoneState is the journaled state: whether it was a closing, the rich rule, the configurations each of the three
// entries changed in, and the files before the change.
type sshZoneState struct {
	Close   bool          `json:"close"`
	CIDR    string        `json:"cidr"`
	Rule    []string      `json:"rule,omitempty"`
	Port    []string      `json:"port,omitempty"`
	Service []string      `json:"service,omitempty"`
	Files   firewallState `json:"files"`
}

func (s sshZoneState) rule() fromRule {
	return fromRule{CIDR: s.CIDR, Port: s.Files.Port, Protocol: "tcp"}
}

// commands change the zone: what lets a login in is added before anything is removed. undo turns the change round.
func (s sshZoneState) commands(undo bool) []Command {
	zone := s.Files.Zone
	entry := func(layers []string, open bool, kind, spec string) (cmds []Command) {
		for _, l := range layers {
			cmds = append(cmds, firewalldCommand(zone, l, open, kind, spec))
		}
		return cmds
	}
	closing := s.Close != undo
	port := strconv.Itoa(s.Files.Port) + "/tcp"
	rule := richRuleCommands(zone, s.Rule, closing, s.rule())
	world := append(entry(s.Port, !closing, "port", port), entry(s.Service, !closing, "service", firewalldSSH)...)
	if closing {
		return append(rule, world...)
	}
	return append(world, rule...)
}

// fileCommands write the list of open ports, the reasons and the table of the firewall for containers.
func (h FirewallHost) fileCommands(c *firewallChange, list []byte) []Command {
	in, _ := json.Marshal(writeInput{Content: list})
	cmds := []Command{{Argv: []string{stepFileWrite, h.listPath()}, Builtin: true, Secret: in, SecretLabel: contentLabel}}
	if c.want == nil || c.wantReasons != nil {
		cmds = append(cmds, c.reasonsCommand())
	}
	if c.wantTable != nil {
		cmds = append(cmds, h.tableCommands(c.wantTable)...)
	}
	return cmds
}

// zonePart is the change for the port under firewalld.
func (c *sshExternal) zonePart(port int) Plan {
	fw := c.h.Firewall
	st := &sshZoneState{Close: c.closing, CIDR: c.network, Files: firewallState{Port: port, Protocol: "tcp", Firewall: fwFirewalld, SSH: true,
		firewalldState: firewalldState{Zone: zonePlaceholder}}}
	files := &firewallChange{h: fw, open: !c.closing, st: &st.Files}
	preview := *st
	both := []string{layerRuntime, layerPermanent}
	preview.Rule, preview.Port = both, both
	commands := func(s sshZoneState, list []byte) []Command {
		return append(s.commands(false), fw.fileCommands(files, list)...)
	}
	return Plan{
		Commands: commands(preview, hostfirewall.PortsFileContent(nil, false)),
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if err := c.captureZone(ctx, st, files); err != nil {
				return nil, err
			}
			files.recordWrites(ctx)
			return json.Marshal(st)
		},
		Resolve: func(context.Context) ([]Command, error) { return commands(*st, files.want), nil },
		Seal: func(ctx context.Context) (json.RawMessage, error) {
			if _, err := files.plan("").Seal(ctx); err != nil {
				return nil, err
			}
			return json.Marshal(st)
		},
		Check: func(ctx context.Context) error {
			if err := fw.checkZone(ctx, *st, false); err != nil {
				return err
			}
			if got, err := os.ReadFile(fw.listPath()); err != nil || string(got) != string(files.want) {
				return fmt.Errorf("%s does not hold the list of open ports after the change", hostfirewall.PortsFile)
			}
			if files.wantReasons != nil {
				if got, err := os.ReadFile(fw.reasonsPath()); err != nil || string(got) != string(files.wantReasons) {
					return fmt.Errorf("%s does not hold the reasons after the change", hostfirewall.ReasonsFile)
				}
			}
			if files.wantTable != nil {
				return fw.checkTable(ctx, files.wantTable)
			}
			return nil
		},
	}
}

// captureZone chooses the configurations each entry changes in and records the files.
func (c *sshExternal) captureZone(ctx context.Context, st *sshZoneState, files *firewallChange) error {
	fw, port := c.h.Firewall, st.Files.Port
	for _, d := range []string{firewallDir, reasonsDir} {
		if _, err := os.Stat(fw.Root + d); err != nil {
			return Refusef("%s does not exist; qhost does not create it", d)
		}
	}
	zone, err := hostfirewall.FirewalldDefaultZone(ctx, fw.Env)
	if err != nil {
		return Refusef("the default zone of firewalld cannot be read: %v", err)
	}
	st.Files.Zone = zone
	ports, err := fw.firewalldPorts(ctx, zone)
	if err != nil {
		return Refusef("the rules of the firewall cannot be read: %v", err)
	}
	services, err := fw.firewalldServices(ctx, zone)
	if err != nil {
		return Refusef("the rules of the firewall cannot be read: %v", err)
	}
	if st.Rule, err = fw.richRuleLayers(ctx, zone, st.rule(), !c.closing); err != nil {
		return Refusef("the rules of the firewall cannot be read: %v", err)
	}
	removeService := c.closing && onlyPort(ctx, fw.Env, port)
	st.Port, st.Service = nil, nil
	for _, l := range []string{layerRuntime, layerPermanent} {
		if covers(ports[l], port) == c.closing {
			st.Port = append(st.Port, l)
		}
		if removeService && slices.Contains(services[l], firewalldSSH) {
			st.Service = append(st.Service, l)
		}
	}
	reasons, _, err := hostfirewall.ReadReasons(fw.Env.FS)
	if err != nil {
		return Refusef("%v; qhost leaves it as it is", err)
	}
	want := SSHPortReason
	if c.closing {
		want = SSHCloseReason
	}
	st.Files.Reason = want
	// The list of open ports is made from the running ports without any range or entry that held the SSH port.
	running := ports[layerRuntime]
	if c.closing {
		running = withoutPort(running, port)
	}
	st.Files.Layers = []string{layerRuntime, layerPermanent}
	return files.firewalldFiles(running, reasons, hostfirewall.ReasonOf(reasons, "tcp", port), want)
}

// withoutPort is the list of ports after firewalld removed the TCP port: a range around it splits.
func withoutPort(ports []string, port int) []string {
	var out []string
	for _, p := range ports {
		span, proto, _ := strings.Cut(p, "/")
		lo, hi, ranged := strings.Cut(span, "-")
		a, errA := strconv.Atoi(lo)
		b, errB := strconv.Atoi(hi)
		if !ranged || proto != "tcp" || errA != nil || errB != nil || port < a || port > b {
			if p != strconv.Itoa(port)+"/tcp" {
				out = append(out, p)
			}
			continue
		}
		for _, r := range [][2]int{{a, port - 1}, {port + 1, b}} {
			switch {
			case r[0] == r[1]:
				out = append(out, fmt.Sprintf("%d/tcp", r[0]))
			case r[0] < r[1]:
				out = append(out, fmt.Sprintf("%d-%d/tcp", r[0], r[1]))
			}
		}
	}
	return out
}

// checkZone wants the entries in the configurations they changed in as after the change, or as before it for an undo.
func (h FirewallHost) checkZone(ctx context.Context, s sshZoneState, undone bool) error {
	zone, port := s.Files.Zone, s.Files.Port
	ports, err := h.firewalldPorts(ctx, zone)
	if err != nil {
		return err
	}
	services, err := h.firewalldServices(ctx, zone)
	if err != nil {
		return err
	}
	rules, err := h.richRuleLayers(ctx, zone, s.rule(), true)
	if err != nil {
		return err
	}
	closed := s.Close != undone
	for _, l := range []string{layerRuntime, layerPermanent} {
		if slices.Contains(s.Rule, l) && slices.Contains(rules, l) != closed ||
			slices.Contains(s.Port, l) && covers(ports[l], port) == closed ||
			slices.Contains(s.Service, l) && slices.Contains(services[l], firewalldSSH) == closed {
			return fmt.Errorf("the %s configuration of the zone %s of firewalld does not have SSH on port %d as it should be after the change", l, zone, port)
		}
	}
	return nil
}

// inverseSSHZone builds the undo of the part from its recorded state.
func (h FirewallHost) inverseSSHZone(data json.RawMessage) (Plan, error) {
	var st sshZoneState
	if err := decodeState(data, &st); err != nil {
		return Plan{}, err
	}
	bad := errors.New("the recorded state of firewalld is not usable")
	for _, layers := range [][]string{st.Rule, st.Port, st.Service} {
		if len(layers) > 0 && !validLayers(layers) {
			return Plan{}, bad
		}
	}
	if _, err := parseFromRule(st.CIDR, strconv.Itoa(st.Files.Port), "tcp"); err != nil || st.Files.Firewall != fwFirewalld {
		return Plan{}, bad
	}
	if err := h.checkRecorded(st.Files); err != nil {
		return Plan{}, err
	}
	cmds := st.commands(true)
	for _, f := range []*fileState{&st.Files.File, st.Files.Reasons} {
		if f == nil {
			continue
		}
		c, err := restoreCommand(*f)
		if err != nil {
			return Plan{}, err
		}
		cmds = append(cmds, c)
	}
	table, err := h.restoreTable(st.Files.Table)
	if err != nil {
		return Plan{}, err
	}
	return Plan{Commands: append(cmds, table...), Check: func(ctx context.Context) error { return h.checkZone(ctx, st, true) }}, nil
}

// guardZone is the part of guard that firewalld answers.
func (c *sshExternal) guardZone(ctx context.Context, port int) error {
	fw := c.h.Firewall
	zone, err := hostfirewall.FirewalldDefaultZone(ctx, fw.Env)
	if err != nil {
		return Refusef("the default zone of firewalld cannot be read: %v", err)
	}
	network, err := netip.ParsePrefix(c.network)
	if err != nil {
		return Refusef("%s is not a network", c.network)
	}
	zs, err := fw.readZoneSSH(ctx, zone, port, network.String())
	if err != nil {
		return Refusef("the rules of the firewall cannot be read: %v", err)
	}
	if !c.closing {
		switch {
		case !zs.ours:
			return Refusef("firewalld has no rule of qhost for %s on port %d (tcp): qhost did not close SSH to the outside, so there is nothing to open", c.network, port)
		case zs.open == 2:
			return Refusef("port %d (tcp) is open to everyone in the zone %s of firewalld already, so there is nothing to open", port, zone)
		}
		return nil
	}
	if zs.open == 0 {
		return Refusef("the zone %s of firewalld does not let everyone in on port %d (tcp), the port of the SSH server, so there is nothing to close: "+
			"SSH is closed to the outside already, or another rule lets it in", zone, port)
	}
	if err := fw.vpnZoneRefusal(ctx, zone, network); err != nil {
		return err
	}
	ways, err := fw.sshOtherWays(ctx, zone, port, network)
	switch {
	case err != nil:
		return Refusef("the rules of the firewall cannot be read: %v", err)
	case len(ways) > 0:
		return Refusef("SSH can also come in another way, so closing it would not leave SSH open only through the VPN; qhost leaves it as it is. "+
			"Take this away first: %s", strings.Join(ways, "; "))
	}
	return nil
}

// zoneSSH is what the default zone says about SSH: in how many of the two configurations it lets everyone in, and
// whether the rule for the network of the VPN stands with the reason qhost gave it.
type zoneSSH struct {
	open int
	ours bool
}

func (h FirewallHost) readZoneSSH(ctx context.Context, zone string, port int, network string) (zoneSSH, error) {
	var out zoneSSH
	ports, err := h.firewalldPorts(ctx, zone)
	if err != nil {
		return out, err
	}
	services, err := h.firewalldServices(ctx, zone)
	if err != nil {
		return out, err
	}
	byService := onlyPort(ctx, h.Env, port)
	for _, l := range []string{layerRuntime, layerPermanent} {
		if covers(ports[l], port) || byService && slices.Contains(services[l], firewalldSSH) {
			out.open++
		}
	}
	reasons, _, err := hostfirewall.ReadReasons(h.Env.FS)
	if err != nil || hostfirewall.ReasonOf(reasons, "tcp", port) != SSHCloseReason {
		return out, err
	}
	rules, err := h.richRuleLayers(ctx, zone, fromRule{CIDR: network, Port: port, Protocol: "tcp"}, true)
	out.ours = len(rules) > 0
	return out, err
}

// closeZoneNetwork is the network of the rich rule of qhost on the SSH port, for a host whose VPN is gone.
func (h FirewallHost) closeZoneNetwork(ctx context.Context, zone string, port int) string {
	rules, err := hostfirewall.FirewalldRichRules(ctx, h.Env, zone, false)
	if err != nil {
		return ""
	}
	for _, r := range rules {
		m := ruleSource.FindStringSubmatch(r)
		if m != nil && r == richRuleOf(fromRule{CIDR: m[1], Port: port, Protocol: "tcp"}) {
			return m[1]
		}
	}
	return ""
}
