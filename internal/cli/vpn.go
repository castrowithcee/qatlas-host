package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// vpnEnv is what the VPN commands read from the host. Tests replace it so no real host is involved.
var vpnEnv = vpnEnvironment{
	statePath:          vpnhub.StatePath,
	wireGuardInstalled: hostchange.DefaultVPNHost().WireGuardInstalled,
	hubFirewall:        hostchange.DefaultVPNHost().CheckHubFirewall,
	unit:               func(ctx context.Context) (string, error) { return unitActive(ctx, hostservices.Reader{}) },
	interfaceUp: func() bool {
		_, err := os.Stat("/sys/class/net/" + vpnhub.Interface)
		return err == nil
	},
	handshakes: latestHandshakes,
}

type vpnEnvironment struct {
	statePath          string
	wireGuardInstalled func() bool
	// hubFirewall refuses a host that cannot be the hub because of its firewall.
	hubFirewall func(context.Context) error
	// unit returns the ActiveState of the unit of the hub, "" when systemd does not know it.
	unit        func(context.Context) (string, error)
	interfaceUp func() bool
	// handshakes returns the latest handshake of each peer by public key in unix seconds, nil when it cannot be read.
	handshakes func(context.Context) map[string]int64
}

func unitActive(ctx context.Context, r hostservices.Reader) (string, error) {
	s, err := r.Show(ctx, vpnhub.Unit)
	if errors.Is(err, hostservices.ErrNotFound) {
		return "", nil
	}
	return s.Active, err
}

func init() {
	tools.Register("vpn.hub.show", func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		if err := hostEnv.requireAdmin(); err != nil {
			return nil, err
		}
		return encodeResult(vpnHubResult(ctx))
	})
}

func newVPNCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	hub := &cobra.Command{
		Use:   "hub",
		Short: "Make this host the hub of your own WireGuard network, show it, move it to another host or remove it",
		Long: "The hub is the host that the devices and hosts of your own WireGuard network connect to, reachable by a DNS name.\n" +
			"show and dns read without root; setup, remove, export and import change the host as root. export and import move the hub to another\n" +
			"host without touching its members and devices. See 'qhost help vpn-hub'.",
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	hub.AddCommand(newVPNHubSetupCommand(program, secrets), newVPNHubShowCommand(program), newVPNHubRemoveCommand(program, secrets),
		newVPNHubExportCommand(program, secrets), newVPNHubImportCommand(program, secrets), newVPNHubDNSCommand(program))
	cmd := &cobra.Command{
		Use:   "vpn",
		Short: "Your own WireGuard network: its hub, the hosts that join it, your devices and the VPNs that are there",
		Long: "The VPN connects your own hosts and devices. A host is its hub or joins the hub as a member; the hub adds devices.\n" +
			"detect shows the VPNs that are on this host, and take-over makes a WireGuard that is there the hub or a member.\n" +
			"See 'qhost help vpn-hub'.",
		PersistentPreRunE: func(_ *cobra.Command, _ []string) error { return hostEnv.requireAdmin() },
		RunE:              func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	cmd.AddCommand(hub, newVPNMembersCommand(program, secrets), newVPNDevicesCommand(program, secrets), newVPNJoinCommand(program, secrets),
		newVPNAnswerCommand(program), newVPNDetectCommand(program), newVPNTakeOverCommand(program, secrets), newVPNSSHCommand(program, secrets))
	return cmd
}

func wireGuardRecipe() []string {
	return []string{hostchange.ActionRecipeInstall, recipes.WireGuardRecipeName}
}

func newVPNHubSetupCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var network string
	var port int
	cmd := &cobra.Command{
		Use:   "setup <dns-name> [--network <cidr>] [--port <port>]",
		Short: "Make this host the hub of your own WireGuard network (needs root)",
		Long: "Runs the action vpn.hub-setup as root. The DNS name is the name the members connect to; it must already point to this\n" +
			"host, qhost sets no DNS record. The network defaults to " + vpnhub.DefaultNetwork + " (a private network that must not overlap a route of\n" +
			"this host) and the port to " + strconv.Itoa(vpnhub.DefaultPort) + " (udp). If WireGuard is not installed, the recipe wireguard (wireguard-tools) is installed first.\n" +
			"The hub makes its private key on this host and keeps it only in " + vpnhub.ConfigPath + " (root only); no output shows it.\n" +
			"It turns on forwarding of IPv4, lets the firewall forward only inside the network (one rule in ufw or the policy\n" +
			"qhost-vpn in firewalld), opens the port with the reason WireGuard, starts " + vpnhub.Unit + " and writes\n" +
			vpnhub.StatePath + ". ufw or firewalld must be on: RHEL, Rocky Linux and AlmaLinux without firewalld are refused before\n" +
			"anything is installed. Without --confirm it shows the sentence and the commands of each step and exits with code 2.\n" +
			"'sudo qhost host undo' takes back the setup; the recipe stays.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("vpn hub setup"); err != nil {
				return err
			}
			portArg := ""
			if c.Flags().Changed("port") {
				portArg = strconv.Itoa(port)
			}
			s, err := vpnhub.ParseSettings(args[0], network, portArg)
			if err != nil {
				return usageFailure(err.Error(), "Give a DNS name such as vpn.example.org, a private network such as "+vpnhub.DefaultNetwork+" and a port from 1 to 65535.")
			}
			first, err := hubNeedsWireGuard(c, program)
			if err != nil {
				return err
			}
			return applyChange(c, program, secrets, clitext.ConsentOf(program, gate), append(first, hostChange{
				args:     append([]string{hostchange.ActionVPNHubSetup}, hostchange.VPNHubSetupArgs(s)...),
				question: "Make this host the hub " + args[0] + " of your own VPN?"})...)
		},
	}
	cmd.Flags().StringVar(&network, "network", "", "private network of the VPN (default "+vpnhub.DefaultNetwork+")")
	cmd.Flags().IntVar(&port, "port", vpnhub.DefaultPort, "UDP port of the hub")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func newVPNHubRemoveCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "remove",
		Short: "Take the hub away from this host (needs root)",
		Long: "Runs the action vpn.hub-remove as root: stops and turns off " + vpnhub.Unit + ", deletes the forwarding rule in ufw or the policy\n" +
			"qhost-vpn in firewalld, closes the port (unless a rule opened it before the hub was taken over) and deletes " + vpnhub.SysctlPath + ", " + vpnhub.ConfigPath + " (with the private key of the hub) and " + vpnhub.StatePath + ".\n" +
			"Forwarding of IPv4 stays on and WireGuard stays installed. Members can no longer connect, and a new hub makes a new key that\n" +
			"every member has to learn. It cannot be undone. To move the hub, remove the old one only after 'qhost vpn hub import' ran on the new host and\n" +
			"'qhost vpn hub dns' there says the name points to it. Without --confirm it shows the sentence and the commands and exits with code 2.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot("vpn hub remove"); err != nil {
				return err
			}
			return applyChange(c, program, secrets, clitext.ConsentOf(program, gate), hostChange{args: []string{hostchange.ActionVPNHubRemove}, question: "The members can no longer connect then. Remove the VPN hub from this host?"})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func newVPNHubShowCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Show whether this host is the hub and whether it runs",
		Long: "Shows the hub of " + vpnhub.StatePath + " (DNS name, network, address of the hub, port, interface) and whether the\n" +
			"interface exists and the unit " + vpnhub.Unit + " is active. It needs no root and changes nothing. The private key is never shown.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			r, err := vpnHubResult(c.Context())
			if err != nil {
				return hostError("vpn hub show", err)
			}
			return output.Encode(c.OutOrStdout(), program.Format(), r)
		},
	}
}

func vpnHubResult(ctx context.Context) (output.Object, error) {
	st, err := vpnhub.Read(vpnEnv.statePath)
	if err != nil {
		return output.Object{}, err
	}
	h := st.Hub
	if h == nil {
		return output.Object{Fields: []output.Field{{Name: "hub", Value: false}}}, nil
	}
	active, err := vpnEnv.unit(ctx)
	if err != nil {
		return output.Object{}, err
	}
	up := vpnEnv.interfaceUp()
	return output.Object{Fields: []output.Field{
		{Name: "hub", Value: true}, {Name: "dns_name", Value: h.DNSName}, {Name: "network", Value: h.Network},
		{Name: "address", Value: h.Address}, {Name: "port", Value: h.Port}, {Name: "interface", Value: h.Interface},
		{Name: "interface_up", Value: up}, {Name: "unit", Value: vpnhub.Unit}, {Name: "unit_active", Value: active == "active"},
		{Name: "running", Value: up && active == "active"},
	}}, nil
}
