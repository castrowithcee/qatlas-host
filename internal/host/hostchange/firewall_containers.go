package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// ActionFirewallContainers turns on the firewall for containers: ufw decides also for the ports that the rootful Docker
// engine publishes, which otherwise pass in front of its rules, or where firewalld leads, the table of qhost
// (firewall_containers_table.go). It takes no argument. The ports Docker publishes when it is turned on are opened in
// the firewall first, so that nothing that runs stops working. Undo turns it off again.
const ActionFirewallContainers = "firewall.containers"

// containerState is the journaled state of turning the firewall for containers on: the files of the block and the list
// of open ports before, the ports it opened, and whether the chain DOCKER-USER exists for IPv6 too. Under firewalld,
// Firewall is fwFirewalld and Table holds the rest; a journal from before firewalld has neither, which is ufw.
type containerState struct {
	Rules    []fileState             `json:"rules"`
	File     fileState               `json:"file"`
	Opened   []hostfirewall.OpenPort `json:"opened,omitempty"`
	IPv6     bool                    `json:"ipv6,omitempty"`
	Firewall string                  `json:"firewall,omitempty"`
	Table    *tableState             `json:"table,omitempty"`
}

func (h FirewallHost) planContainers(args []string, _ []byte) (Plan, error) {
	if len(args) != 0 {
		return Plan{}, Argf("%s takes no argument", ActionFirewallContainers)
	}
	if h.leading() == fwFirewalld {
		return h.planTable(), nil
	}
	c := &containerSetup{h: h}
	sentence := fmt.Sprintf("Let the firewall decide for the ports of containers too. Docker lets connections to the ports its "+
		"containers publish pass in front of the rules of ufw, so today ufw does not protect them. First qhost opens every port "+
		"that Docker publishes now in ufw with the reason %q, so that everything that runs stays reachable, and writes the list "+
		"of open ports to %s. Then it writes rules for the chain DOCKER-USER into %s and %s, which let a new connection reach a "+
		"container only on a port that ufw allows, and reloads ufw. From then on a port that a container newly publishes stays "+
		"closed until you open it, like any other port. Undo removes these rules again and closes the ports opened here.",
		hostfirewall.DockerPortReason, hostfirewall.PortsFile, hostfirewall.AfterRules[0], hostfirewall.AfterRules[1])
	// The preview names a placeholder port, which ufw refuses: a run of this plan without the state its capture reads,
	// as when a failed undo is taken back, stops at the first command and changes nothing.
	c.opened = []hostfirewall.OpenPort{{Protocol: "<protocol>", Reason: hostfirewall.DockerPortReason}}
	preview := c.commands()
	c.opened = nil
	return Plan{
		Sentence: sentence,
		Commands: preview,
		Capture:  c.capture,
		Resolve:  func(context.Context) ([]Command, error) { return c.commands(), nil },
		Seal: func(context.Context) (json.RawMessage, error) {
			after, err := resultOf(h.listPath())
			if err != nil {
				return nil, err
			}
			c.st.File.After = &after
			return json.Marshal(c.st)
		},
		Check: c.check,
		// ufw allow adds a rule for each address family; the undo is safe on any state in between.
		PartialSteps: true,
	}, nil
}

// containerSetup is one turning on, planned. Capture refuses a host where it cannot be done safely and finds the ports
// to open; the commands then follow from that.
type containerSetup struct {
	h      FirewallHost
	st     containerState
	opened []hostfirewall.OpenPort
	want   []byte
}

func (c *containerSetup) commands() []Command {
	var cmds []Command
	for _, p := range c.opened {
		port := "<port>"
		if p.Port > 0 {
			port = fmt.Sprint(p.Port)
		}
		cmds = append(cmds, Command{Argv: []string{"ufw", "allow", port + "/" + p.Protocol, "comment", p.Reason}})
	}
	in, _ := json.Marshal(writeInput{Content: c.want})
	cmds = append(cmds, Command{Argv: []string{stepFileWrite, c.h.listPath()}, Builtin: true, Secret: in, SecretLabel: contentLabel})
	return append(cmds, c.h.blockCommands(blockWrite)...)
}

func (c *containerSetup) capture(ctx context.Context) (json.RawMessage, error) {
	if err := c.h.ufwLeads(ctx); err != nil {
		return nil, err
	}
	if _, err := os.Stat(c.h.Root + firewallDir); err != nil {
		return nil, Refusef("%s does not exist; qhost does not create it. Set up the deploy service first with 'sudo qhost deploy-service setup'", firewallDir)
	}
	if err := refuseDockerBackend(hostfirewall.DockerBackend(c.h.Env.FS)); err != nil {
		return nil, err
	}
	ipv6, err := c.h.refuseForeignChains(ctx)
	if err != nil {
		return nil, err
	}
	c.st.IPv6 = ipv6
	if c.st.Rules, err = c.h.unsetBlockFiles(); err != nil {
		return nil, err
	}
	published, err := c.h.published(ctx, ipv6)
	if err != nil {
		return nil, err
	}
	rules, err := hostfirewall.ReadUFWRules(c.h.Env.FS)
	if err != nil {
		return nil, Refusef("the rules of the firewall cannot be read: %v", err)
	}
	for _, p := range published {
		if !coveredBy(rules, p) {
			c.opened = append(c.opened, p)
		}
	}
	c.st.Opened = c.opened
	c.want = hostfirewall.PortsFileContent(sortedPorts(append(hostfirewall.OpenPorts(rules), c.opened...)), true)
	if _, _, err := hostfirewall.ReadPortsFile(c.h.listPath()); err != nil {
		return nil, Refusef("%v; qhost leaves it as it is", err)
	}
	if c.st.File, err = captureFile(c.h.listPath()); err != nil {
		return nil, err
	}
	c.st.File.writes(ctx, c.want)
	return json.Marshal(c.st)
}

// refuseDockerBackend refuses a host where the ports of containers do not pass the chain DOCKER-USER of iptables.
func refuseDockerBackend(backend string) error {
	const only = "; qhost does not turn the firewall for containers on there and only assesses their ports"
	switch backend {
	case "":
		return Refusef("Docker does not run as a service of the system on this host, so there is nothing to turn on: " +
			"containers of a rootless Docker publish their ports through the rules of ufw already")
	case hostfirewall.DockerNftables:
		return Refusef("Docker writes its rules with nftables (firewall-backend in /etc/docker/daemon.json)" + only)
	case hostfirewall.DockerOff:
		return Refusef("Docker is set not to write firewall rules (iptables false in /etc/docker/daemon.json)" + only)
	}
	return nil
}

// refuseForeignChains refuses a chain DOCKER-USER with rules that qhost did not write: ufw would empty it with every
// reload once the block is in place. It reports whether the chain exists for IPv6 too.
func (h FirewallHost) refuseForeignChains(ctx context.Context) (bool, error) {
	v4, ok := h.dockerUser(ctx, "iptables")
	if !ok {
		return false, Refusef("the chain %s of Docker cannot be read; start Docker, so that qhost sees which ports its containers publish", dockerUserChain)
	}
	v6, ipv6 := h.dockerUser(ctx, "ip6tables")
	for _, c := range []hostfirewall.DockerUserChain{v4, v6} {
		if len(c.Foreign) > 0 {
			return false, Refusef("the chain %s holds rules that qhost did not write, such as %q; qhost leaves them as they are and does not turn the firewall for containers on", dockerUserChain, c.Foreign[0])
		}
	}
	return ipv6, nil
}

// unsetBlockFiles reads both files of the block and refuses when the block is there already or another tool uses
// DOCKER-USER in them.
func (h FirewallHost) unsetBlockFiles() ([]fileState, error) {
	files, on, err := h.readBlockFiles()
	switch {
	case err != nil:
		return nil, err
	case on:
		return nil, Refusef("the firewall for containers is on already")
	}
	for _, f := range files {
		if !f.Existed {
			return nil, Refusef("%s does not exist; it belongs to ufw, which qhost does not repair", f.Path)
		}
		if hostfirewall.OtherDockerUser(f.Content) {
			return nil, Refusef("%s uses the chain %s already, as another tool for the ports of containers does; qhost leaves it as it is", f.Path, dockerUserChain)
		}
	}
	return files, nil
}

// published reads the ports Docker publishes now, for IPv6 too where Docker has rules for it.
func (h FirewallHost) published(ctx context.Context, ipv6 bool) ([]hostfirewall.OpenPort, error) {
	out, err := h.Env.Run(ctx, "iptables", "-t", "nat", "-S", "DOCKER")
	if err != nil {
		return nil, Refusef("the ports Docker publishes cannot be read (iptables -t nat -S DOCKER); start Docker first")
	}
	ports := publishedPorts(string(out))
	if ipv6 {
		// Without this chain Docker publishes nothing for IPv6 past ufw; DOCKER-USER can remain from an earlier block.
		out6, _ := h.Env.Run(ctx, "ip6tables", "-t", "nat", "-S", "DOCKER")
		for _, p := range publishedPorts(string(out6)) {
			if !slices.Contains(ports, p) {
				ports = append(ports, p)
			}
		}
	}
	return sortedPorts(ports), nil
}

func (c *containerSetup) check(ctx context.Context) error {
	rules, err := hostfirewall.ReadUFWRules(c.h.Env.FS)
	if err != nil {
		return err
	}
	open := hostfirewall.OpenPorts(rules)
	for _, p := range c.opened {
		if !slices.Contains(open, p) {
			return fmt.Errorf("ufw does not show port %d (%s) open with its reason after the change", p.Port, p.Protocol)
		}
	}
	if err := c.h.checkBlockFiles(); err != nil {
		return err
	}
	if got, err := os.ReadFile(c.h.listPath()); err != nil || string(got) != string(c.want) {
		return fmt.Errorf("%s does not hold the list of open ports after the change", hostfirewall.PortsFile)
	}
	return c.h.checkChains(ctx, c.st.IPv6, true)
}

// checkChains checks that the rules of the block are loaded (on) or gone (off) in the chain DOCKER-USER.
func (h FirewallHost) checkChains(ctx context.Context, ipv6, on bool) error {
	for _, program := range []string{"iptables", "ip6tables"} {
		if program == "ip6tables" && !ipv6 {
			continue
		}
		chain, ok := h.dockerUser(ctx, program)
		if on && (!ok || !chain.QHost) {
			return fmt.Errorf("ufw did not load the rules for containers into the chain %s (%s)", dockerUserChain, program)
		}
		if !on && chain.QHost {
			return fmt.Errorf("the chain %s (%s) still holds the rules for containers", dockerUserChain, program)
		}
	}
	return nil
}
