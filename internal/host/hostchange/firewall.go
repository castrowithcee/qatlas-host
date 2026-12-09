package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// The firewall actions open and close one port in the firewall that qhost leads, as root. Opening needs a reason,
// which becomes the comment of the rule, so that anyone who reads the firewall later sees why the port is open.
// After every change, also an undo, qhost writes the list of open ports to hostfirewall.PortsFile for the deploy
// instances and, while the firewall for containers is on (firewall_containers.go), writes its block again and reloads
// ufw. The port of the SSH server is never closed.
const (
	// ActionFirewallOpen is "firewall.open <port> <tcp|udp> <reason>".
	ActionFirewallOpen = "firewall.open"
	// ActionFirewallClose is "firewall.close <port> <tcp|udp>".
	ActionFirewallClose = "firewall.close"
)

// MaxFirewallReason is the longest reason in characters.
const MaxFirewallReason = 120

// firewallDir is the folder of hostfirewall.PortsFile. qhost does not create it: setting up the deploy service does.
const firewallDir = "/etc/qhost-deploy"

// portFirewall is what the actions need of the firewall that qhost leads. ufw is the only one so far; another
// firewall adds its own implementation and its case in FirewallHost.backend.
type portFirewall interface {
	// openCommand opens the port for everyone; an empty reason makes a rule without comment.
	openCommand(port int, proto, reason string) Command
	// closeCommand deletes the rule that openCommand made.
	closeCommand(port int, proto string) Command
	// openPorts lists the single ports the firewall opens for everyone, with their reasons.
	openPorts() ([]hostfirewall.OpenPort, error)
}

// FirewallHost names what the firewall actions read as root. Tests point it at an invented host.
type FirewallHost struct {
	// Root is put in front of the file paths the actions write; empty is the real root.
	Root string
	// Env reads the firewall: which one leads the host and its rules.
	Env hostfirewall.Env
	// SSHPorts returns the ports the SSH server listens on.
	SSHPorts func(ctx context.Context) ([]int, error)
}

// DefaultFirewallHost is the real host.
func DefaultFirewallHost() FirewallHost {
	return FirewallHost{Env: hostfirewall.SystemEnv(), SSHPorts: func(ctx context.Context) ([]int, error) {
		e, err := hostadmin.ReadSSHEffective(ctx)
		return e.Ports, err
	}}
}

// RegisterFirewallActions adds the firewall actions, reading the host through h.
func RegisterFirewallActions(r *Registry, h FirewallHost) error {
	if err := r.Register(Definition{ID: ActionFirewallOpen, Plan: h.planOpen, Inverse: h.inverse(true)}); err != nil {
		return err
	}
	if err := r.Register(Definition{ID: ActionFirewallClose, Plan: h.planClose, Inverse: h.inverse(false)}); err != nil {
		return err
	}
	return r.Register(Definition{ID: ActionFirewallContainers, Plan: h.planContainers, Inverse: h.inverseContainers})
}

// firewallState is the journaled state: the port, the reason it carries and the list file before the change, and the
// files of the block of the firewall for containers before the change while it is on.
type firewallState struct {
	Port     int         `json:"port"`
	Protocol string      `json:"protocol"`
	Reason   string      `json:"reason,omitempty"`
	File     fileState   `json:"file"`
	Rules    []fileState `json:"rules,omitempty"`
}

func (h FirewallHost) listPath() string { return h.Root + hostfirewall.PortsFile }

func parseFirewallPort(port, proto string) (int, string, error) {
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
		return 0, "", Argf("%q is not a port: use a number from 1 to 65535", port)
	}
	if proto != "tcp" && proto != "udp" {
		return 0, "", Argf("%q is not a protocol: use tcp or udp", proto)
	}
	return n, proto, nil
}

// checkFirewallReason trims the reason and refuses one that is empty, long, not printable or starting with a dash.
// It is one argument of a program, never part of a shell line, and the limits keep the comment of the rule readable.
func checkFirewallReason(s string) (string, error) {
	return checkReason(s, "a reason is required: say why this port must be open, for example 'web server of the demo shop'")
}

// checkReason is the check of checkFirewallReason with the sentence for a missing reason.
func checkReason(s, missing string) (string, error) {
	s = trimSpaceASCII(s)
	switch {
	case s == "":
		return "", Argf("%s", missing)
	case !utf8.ValidString(s) || utf8.RuneCountInString(s) > MaxFirewallReason:
		return "", Argf("the reason must be valid text of at most %d characters", MaxFirewallReason)
	case s[0] == '-':
		return "", Argf("the reason must not start with a dash")
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return "", Argf("the reason must be one line of printable characters, without a line break or tab")
		}
	}
	return s, nil
}

func trimSpaceASCII(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t' || s[0] == '\n' || s[0] == '\r') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t' || s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}

func (h FirewallHost) planOpen(args []string, _ []byte) (Plan, error) {
	if len(args) != 3 {
		return Plan{}, Argf("%s needs a port, a protocol (tcp or udp) and a reason", ActionFirewallOpen)
	}
	port, proto, err := parseFirewallPort(args[0], args[1])
	if err != nil {
		return Plan{}, err
	}
	reason, err := checkFirewallReason(args[2])
	if err != nil {
		return Plan{}, err
	}
	sentence := fmt.Sprintf("Open port %d (%s) in the firewall for everyone. qhost runs ufw allow with the comment %q, so that the "+
		"firewall itself says why the port is open, and then writes the list of open ports to %s. Whatever listens on this port "+
		"can be reached from the internet afterwards. Undo closes the port again.", port, proto, reason, hostfirewall.PortsFile)
	return h.withBlock(h.plan(sentence, true, &firewallState{Port: port, Protocol: proto, Reason: reason})), nil
}

func (h FirewallHost) planClose(args []string, _ []byte) (Plan, error) {
	if len(args) != 2 {
		return Plan{}, Argf("%s needs a port and a protocol (tcp or udp)", ActionFirewallClose)
	}
	port, proto, err := parseFirewallPort(args[0], args[1])
	if err != nil {
		return Plan{}, err
	}
	sentence := fmt.Sprintf("Close port %d (%s) in the firewall: qhost deletes the ufw rule that lets everyone in on it, and then "+
		"writes the list of open ports to %s. Whatever listens on this port can no longer be reached from the internet. The port of "+
		"the SSH server is never closed. Undo opens the port again with the same reason.", port, proto, hostfirewall.PortsFile)
	return h.withBlock(h.plan(sentence, false, &firewallState{Port: port, Protocol: proto})), nil
}

// inverse builds the undo of an open (wasOpen true: close the port) or of a close (open it again).
func (h FirewallHost) inverse(wasOpen bool) func(json.RawMessage) (Plan, error) {
	return func(prev json.RawMessage) (Plan, error) {
		var st firewallState
		if err := decodeState(prev, &st); err != nil {
			return Plan{}, err
		}
		if _, _, err := parseFirewallPort(strconv.Itoa(st.Port), st.Protocol); err != nil {
			return Plan{}, fmt.Errorf("the recorded port cannot be restored: %w", err)
		}
		if st.Reason != "" {
			if _, err := checkFirewallReason(st.Reason); err != nil {
				return Plan{}, fmt.Errorf("the recorded reason cannot be restored: %w", err)
			}
		}
		if err := checkFileState(st.File); err != nil || st.File.Path != h.listPath() {
			return Plan{}, fmt.Errorf("the recorded state of %s is not usable", hostfirewall.PortsFile)
		}
		if err := h.checkRecordedRules(st.Rules); err != nil {
			return Plan{}, err
		}
		sentence := fmt.Sprintf("Take the change back: close port %d (%s) again and write the list of open ports.", st.Port, st.Protocol)
		if !wasOpen {
			sentence = fmt.Sprintf("Take the change back: open port %d (%s) again with its reason and write the list of open ports.", st.Port, st.Protocol)
		}
		p := h.plan(sentence, !wasOpen, &st)
		// If the undo is the way back from a failed change, nothing resolves the list: the recorded files come back.
		list, err := restoreCommand(st.File)
		if err != nil {
			return Plan{}, err
		}
		p.Commands = []Command{p.Commands[0], list}
		if len(st.Rules) > 0 {
			rules, err := restoreRules(st.Rules)
			if err != nil {
				return Plan{}, err
			}
			p.Commands = append(p.Commands, rules...)
		}
		p.Seal = nil
		return p, nil
	}
}

// firewallChange is one opening or closing of st's port, planned. Capture refuses what must not happen and reads the
// list of open ports; Resolve puts the list as it will be after the change into the commands, so that an undo writes the
// current list and not a stale copy.
type firewallChange struct {
	h    FirewallHost
	open bool
	st   *firewallState
	want []byte
}

func (h FirewallHost) plan(sentence string, open bool, st *firewallState) Plan {
	c := &firewallChange{h: h, open: open, st: st}
	return Plan{
		Sentence: sentence,
		Commands: c.commands(hostfirewall.PortsFileContent(nil)),
		Capture:  c.capture,
		Resolve:  func(context.Context) ([]Command, error) { return c.commands(c.want), nil },
		Seal: func(context.Context) (json.RawMessage, error) {
			after, err := resultOf(h.listPath())
			if err != nil {
				return nil, err
			}
			st.File.After = &after
			return json.Marshal(st)
		},
		Check: c.check,
	}
}

// withBlock names in the preview and the sentence what Resolve adds while the firewall for containers is on: the block
// is written again and ufw reloaded. Without the block the plan stays as it is.
func (h FirewallHost) withBlock(p Plan) Plan {
	if _, on, err := h.readBlockFiles(); err != nil || !on {
		return p
	}
	p.Sentence += " The firewall for containers is on, so qhost also writes its rules for the chain " + dockerUserChain +
		" into the files of ufw again and reloads ufw."
	p.Commands = append(p.Commands, h.blockCommands(blockWrite)...)
	return p
}

func (c *firewallChange) commands(content []byte) []Command {
	be := ufwPorts{c.h.Env}
	in, _ := json.Marshal(writeInput{Content: content})
	cmd := be.closeCommand(c.st.Port, c.st.Protocol)
	if c.open {
		cmd = be.openCommand(c.st.Port, c.st.Protocol, c.st.Reason)
	}
	cmds := []Command{cmd, {Argv: []string{stepFileWrite, c.h.listPath()}, Builtin: true, Secret: in, SecretLabel: contentLabel}}
	if len(c.st.Rules) > 0 {
		cmds = append(cmds, c.h.blockCommands(blockWrite)...)
	}
	return cmds
}

func (c *firewallChange) indexIn(ports []hostfirewall.OpenPort) int {
	return slices.IndexFunc(ports, func(p hostfirewall.OpenPort) bool { return p.Port == c.st.Port && p.Protocol == c.st.Protocol })
}

func (c *firewallChange) capture(ctx context.Context) (json.RawMessage, error) {
	be, err := c.h.backend(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(c.h.Root + firewallDir); err != nil {
		return nil, Refusef("%s does not exist; qhost does not create it. Set up the deploy service first with 'sudo qhost deploy setup'", firewallDir)
	}
	ports, err := be.openPorts()
	if err != nil {
		return nil, Refusef("the rules of the firewall cannot be read: %v", err)
	}
	if ports, err = c.apply(ctx, ports); err != nil {
		return nil, err
	}
	c.want = hostfirewall.PortsFileContent(sortedPorts(ports))
	// A list of another format or a damaged one is never overwritten.
	if _, _, err := hostfirewall.ReadPortsFile(c.h.listPath()); err != nil {
		return nil, Refusef("%v; qhost leaves it as it is", err)
	}
	if c.st.File, err = captureFile(c.h.listPath()); err != nil {
		return nil, err
	}
	files, on, err := c.h.readBlockFiles()
	if err != nil {
		return nil, err
	}
	c.st.Rules = nil
	if on {
		c.st.Rules = files
	}
	return json.Marshal(c.st)
}

// apply refuses what cannot be done to ports and returns the list as it is after the change.
func (c *firewallChange) apply(ctx context.Context, ports []hostfirewall.OpenPort) ([]hostfirewall.OpenPort, error) {
	st := c.st
	at := c.indexIn(ports)
	switch {
	case c.open && at >= 0:
		return nil, Refusef("port %d (%s) is already open; its reason is %q", st.Port, st.Protocol, ports[at].Reason)
	case c.open:
		return append(ports, hostfirewall.OpenPort{Port: st.Port, Protocol: st.Protocol, Reason: st.Reason}), nil
	case at < 0:
		return nil, Refusef("nothing to close: ufw has no rule that opens port %d (%s) for everyone", st.Port, st.Protocol)
	}
	if err := c.h.refuseSSHPort(ctx, st.Port); err != nil {
		return nil, err
	}
	st.Reason = ports[at].Reason
	return slices.Delete(ports, at, at+1), nil
}

func (c *firewallChange) check(ctx context.Context) error {
	be, err := c.h.backend(ctx)
	if err != nil {
		return err
	}
	ports, err := be.openPorts()
	if err != nil {
		return err
	}
	st, at := c.st, c.indexIn(ports)
	switch {
	case c.open && (at < 0 || ports[at].Reason != st.Reason):
		return fmt.Errorf("ufw does not show port %d (%s) open with its reason after the change", st.Port, st.Protocol)
	case !c.open && at >= 0:
		return fmt.Errorf("ufw still opens port %d (%s) after the change", st.Port, st.Protocol)
	}
	// Without a resolved list, after a restore, only the rules are checked.
	if c.want == nil {
		return nil
	}
	if got, err := os.ReadFile(c.h.listPath()); err != nil || string(got) != string(c.want) {
		return fmt.Errorf("%s does not hold the list of open ports after the change", hostfirewall.PortsFile)
	}
	if len(c.st.Rules) > 0 {
		return c.h.checkBlockFiles()
	}
	return nil
}

// refuseSSHPort refuses to close a port the SSH server listens on. When the ports cannot be read it refuses too,
// because it could not tell.
func (h FirewallHost) refuseSSHPort(ctx context.Context, port int) error {
	ports, err := h.SSHPorts(ctx)
	if err != nil || len(ports) == 0 {
		return Refusef("qhost cannot read the port of the SSH server (sshd -T), so it cannot be sure that port %d is not the one you log in with", port)
	}
	if slices.Contains(ports, port) {
		return Refusef("port %d is the port of the SSH server; closing it would cut off every remote login, so qhost never does that", port)
	}
	return nil
}

// backend returns the firewall that qhost leads, or refuses with the reason it cannot. Only ufw can be led; it counts
// as leading under the same conditions as in the report of qhost host firewall (kind ufw, control can-lead).
func (h FirewallHost) backend(ctx context.Context) (portFirewall, error) {
	switch {
	case hostfirewall.PleskLeads(h.Env.FS):
		return nil, Refusef("another tool (Plesk) leads the firewall of this host; qhost only assesses it and does not change it")
	case hostfirewall.UFWEnabled(ctx, h.Env):
		return ufwPorts{h.Env}, nil
	}
	return nil, Refusef("ufw is not turned on, so qhost does not change the firewall: it opens and closes ports in ufw only, " +
		"and does not touch firewalld, nftables, iptables or a host without a firewall; turn ufw on first if ufw is the firewall you want")
}

func sortedPorts(p []hostfirewall.OpenPort) []hostfirewall.OpenPort {
	slices.SortStableFunc(p, func(a, b hostfirewall.OpenPort) int {
		if a.Port != b.Port {
			return a.Port - b.Port
		}
		switch {
		case a.Protocol < b.Protocol:
			return -1
		case a.Protocol > b.Protocol:
			return 1
		}
		return 0
	})
	return p
}
