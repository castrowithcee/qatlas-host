package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/vpndetect"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// vpnDetectSource reads the VPNs of the host; root says whether the configurations of WireGuard may be read. Tests
// replace it.
var vpnDetectSource = vpndetect.System

func init() {
	tools.Register("vpn.detect", func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		if err := hostEnv.requireAdmin(); err != nil {
			return nil, err
		}
		return encodeResult(vpnDetectResult(ctx, output.FormatJSON), nil)
	})
}

func newVPNDetectCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "detect",
		Short: "Show the VPNs of this host: WireGuard, NetBird, Tailscale and Headscale",
		Long: "Lists every WireGuard interface and every configuration in " + vpnhub.ConfigDir + " with its role (hub, member or other),\n" +
			"address, port, public key and peers (public key, allowed addresses, endpoint and last contact), and whether qhost can take it\n" +
			"over, or why not. It also shows NetBird, Tailscale and Headscale when they are on this host. It changes nothing and never\n" +
			"shows a private or preshared key. The configurations and peers of WireGuard need root: without sudo it shows the interfaces\n" +
			"with their addresses only.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return output.Encode(c.OutOrStdout(), program.Format(), vpnDetectResult(c.Context(), program.Format()))
		},
	}
}

func newVPNTakeOverCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var dnsName string
	cmd := &cobra.Command{
		Use:   "take-over <interface> [--dns-name <name>]",
		Short: "Take over a WireGuard that is there already, as the hub or as a member (needs root)",
		Long: "Runs the action vpn.take-over as root for a configuration that 'qhost vpn detect' shows as one qhost can take over: a hub\n" +
			"on the first address of a private IPv4 network with peers of single addresses, or a member with the hub at a DNS name as its\n" +
			"only peer. A hub needs --dns-name, the name its members reach it by. The configuration keeps its key, address, port and peers\n" +
			"and moves to " + vpnhub.ConfigPath + ": the old unit stops and " + vpnhub.Unit + " starts, so the VPN is down for a moment.\n" +
			"A hub gets forwarding, the firewall rule inside the network and the open port as 'qhost vpn hub setup' makes them, and its peers\n" +
			"become members named after their address. Without --confirm it shows the sentence and the commands and exits with code 2.\n" +
			"'sudo qhost host undo' puts the old name and unit back.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("vpn take-over"); err != nil {
				return err
			}
			t, err := vpnTakeover(c.Context(), args[0], dnsName)
			if err != nil {
				return err
			}
			return applyChange(c, program, secrets, clitext.ConsentOf(program, gate), hostChange{args: append([]string{hostchange.ActionVPNTakeOver}, hostchange.VPNTakeOverArgs(args[0], t, dnsName)...), question: "The VPN is down for a moment. Take over the WireGuard " + args[0] + "?"})
		},
	}
	cmd.Flags().StringVar(&dnsName, "dns-name", "", "DNS name of the hub that its members reach it by (for a hub only)")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

// vpnTakeover reads the interface as root and returns its takeover, or why it cannot be taken over.
func vpnTakeover(ctx context.Context, iface, dnsName string) (vpnhub.Takeover, error) {
	if err := vpnhub.CheckInterfaceName(iface); err != nil {
		return vpnhub.Takeover{}, usageFailure(err.Error(), "Give the name of an interface that 'qhost vpn detect' lists.")
	}
	for _, w := range vpndetect.WireGuards(ctx, vpnDetectSource(true)) {
		switch {
		case w.Name != iface:
		case w.Takeover == nil:
			return vpnhub.Takeover{}, hostError("vpn take-over", fmt.Errorf("%s cannot be taken over: %s", iface, w.Problem+w.Reason))
		case w.Takeover.Role == vpnhub.RoleHub && dnsName == "":
			return vpnhub.Takeover{}, usageFailure(iface+" is a hub: give the DNS name its members reach it by with --dns-name",
				"Repeat the command with --dns-name and a name such as vpn.example.org that points to this host.")
		case w.Takeover.Role == vpnhub.RoleMember && dnsName != "":
			return vpnhub.Takeover{}, usageFailure(iface+" is a member of the hub "+w.Takeover.HubDNSName+"; it takes no --dns-name",
				"Repeat the command without --dns-name.")
		default:
			if _, err := vpnhub.CheckDNSName(dnsName); err != nil && dnsName != "" {
				return vpnhub.Takeover{}, usageFailure(err.Error(), "Give a DNS name such as vpn.example.org that points to this host.")
			}
			return *w.Takeover, nil
		}
	}
	return vpnhub.Takeover{}, usageFailure("this host has no WireGuard interface or configuration named "+iface, "See 'qhost vpn detect'.")
}

func vpnDetectResult(ctx context.Context, f output.Format) output.Object {
	r := vpndetect.Detect(ctx, vpnDetectSource(hostEnv.euid() == 0))
	var notes []string
	if !r.Root {
		notes = append(notes, "the configurations in "+vpnhub.ConfigDir+" and the peers need root: run 'sudo qhost vpn detect' to see them")
	}
	wg, others := vpnWireGuardJSON(r), vpnOthersJSON(r)
	fields := []output.Field{{Name: "root", Value: r.Root}}
	if f == output.FormatJSON {
		return output.Object{Fields: append(fields, output.Field{Name: "wireguard", Value: wg}, output.Field{Name: "other_vpns", Value: others},
			output.Field{Name: "notes", Value: listValueSep(f, notes, "\n")})}
	}
	return output.Object{Fields: append(fields, output.Field{Name: "wireguard", Value: vpnWireGuardText(wg)},
		output.Field{Name: "other_vpns", Value: vpnOthersText(others)}, output.Field{Name: "notes", Value: listValueSep(f, notes, "\n")})}
}

type vpnWGEntry struct {
	Name        string         `json:"name"`
	Up          bool           `json:"up"`
	Led         bool           `json:"led_by_qhost"`
	Addresses   []string       `json:"addresses"`
	Role        string         `json:"role,omitempty"`
	ListenPort  int            `json:"listen_port,omitempty"`
	PublicKey   string         `json:"public_key,omitempty"`
	Peers       []vpnPeerEntry `json:"peers"`
	CanTakeOver bool           `json:"can_take_over"`
	TakeOver    string         `json:"take_over_command,omitempty"`
	Reason      string         `json:"reason,omitempty"`
	Problem     string         `json:"problem,omitempty"`
}

type vpnPeerEntry struct {
	PublicKey   string   `json:"public_key"`
	AllowedIPs  []string `json:"allowed_ips"`
	Endpoint    string   `json:"endpoint,omitempty"`
	LastContact string   `json:"last_contact"`
}

type vpnOtherEntry struct {
	Kind      string   `json:"kind"`
	State     string   `json:"state"`
	Addresses []string `json:"addresses"`
	Detail    string   `json:"detail,omitempty"`
}

func vpnWireGuardJSON(r vpndetect.Report) []vpnWGEntry {
	out := []vpnWGEntry{}
	for _, w := range r.WireGuard {
		j := vpnWGEntry{Name: w.Name, Up: w.Up, Led: w.Led, Addresses: netPrefixes(w.Addresses), Role: string(w.Role), ListenPort: w.ListenPort,
			PublicKey: w.PublicKey, Peers: []vpnPeerEntry{}, CanTakeOver: w.Takeover != nil, Reason: w.Reason, Problem: w.Problem}
		if w.Takeover != nil {
			j.TakeOver = "sudo qhost vpn take-over " + w.Name
			if w.Takeover.Role == vpnhub.RoleHub {
				j.TakeOver += " --dns-name <dns-name>"
			}
		}
		for _, p := range w.Peers {
			last := "unknown"
			switch {
			case p.LastContact == 0:
				last = "never"
			case p.LastContact > 0:
				last = time.Unix(p.LastContact, 0).UTC().Format(time.RFC3339)
			}
			j.Peers = append(j.Peers, vpnPeerEntry{PublicKey: p.PublicKey, AllowedIPs: netPrefixes(p.AllowedIPs), Endpoint: p.Endpoint, LastContact: last})
		}
		out = append(out, j)
	}
	return out
}

func vpnOthersJSON(r vpndetect.Report) []vpnOtherEntry {
	out := []vpnOtherEntry{}
	for _, o := range r.Others {
		out = append(out, vpnOtherEntry{Kind: o.Kind, State: o.State, Addresses: netStrings(o.Addresses), Detail: o.Detail})
	}
	return out
}

func vpnWireGuardText(wg []vpnWGEntry) string {
	var lines []string
	for _, w := range wg {
		head := []string{"down"}
		if w.Up {
			head[0] = "up"
		}
		if w.Led {
			head = append(head, "led by qhost")
		}
		if w.Role != "" {
			head = append(head, w.Role)
		}
		if w.ListenPort > 0 {
			head = append(head, fmt.Sprintf("port %d", w.ListenPort))
		}
		line := fmt.Sprintf("%s (%s)  %s", w.Name, strings.Join(head, ", "), strings.Join(w.Addresses, ", "))
		if w.PublicKey != "" {
			line += "  key " + w.PublicKey
		}
		switch {
		case w.TakeOver != "":
			line += "\n  can be taken over: " + w.TakeOver
		case w.Problem+w.Reason != "":
			line += "\n  " + w.Problem + w.Reason
		}
		for _, p := range w.Peers {
			line += fmt.Sprintf("\n  peer %s  allowed %s  endpoint %s  last contact %s", p.PublicKey, strings.Join(p.AllowedIPs, ","), p.Endpoint, p.LastContact)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func vpnOthersText(others []vpnOtherEntry) string {
	var lines []string
	for _, o := range others {
		line := o.Kind + " (" + o.State + ")  " + strings.Join(o.Addresses, ", ")
		if o.Detail != "" {
			line += "  " + o.Detail
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
