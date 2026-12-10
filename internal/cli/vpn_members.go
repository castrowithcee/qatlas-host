package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// latestHandshakes reads when each peer of the hub last made contact, by public key in unix seconds; nil without root,
// since only root reads the interface.
func latestHandshakes(ctx context.Context) map[string]int64 {
	if hostEnv.euid() != 0 {
		return nil
	}
	out, err := exec.CommandContext(ctx, "wg", "show", vpnhub.Interface, "latest-handshakes").Output()
	if err != nil {
		return nil
	}
	seen := map[string]int64{}
	for _, line := range strings.Split(string(out), "\n") {
		if f := strings.Fields(line); len(f) == 2 {
			if n, err := strconv.ParseInt(f[1], 10, 64); err == nil {
				seen[f[0]] = n
			}
		}
	}
	return seen
}

func init() {
	tools.Register("vpn.members.list", func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		if err := hostEnv.requireAdmin(); err != nil {
			return nil, err
		}
		return encodeResult(vpnMembersResult(ctx))
	})
	tools.Register("vpn.answer.show", func(context.Context, json.RawMessage) (json.RawMessage, error) {
		if err := hostEnv.requireAdmin(); err != nil {
			return nil, err
		}
		return encodeResult(vpnAnswerResult())
	})
}

func newVPNMembersCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "members",
		Short: "On the hub: invite hosts, take their answers, list and remove the members",
		Long: "A host joins the hub in three steps: 'members invite' on the hub makes a single-use invitation, 'qhost vpn join' on the\n" +
			"new host makes its own key and shows an answer, and 'members accept' on the hub lets it in. See 'qhost help vpn-hub'.",
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	cmd.AddCommand(newVPNMembersInviteCommand(program, secrets), newVPNMemberChangeCommand(program, secrets, "accept <answer>",
		"Let a new host in with its answer (needs root)", hostchange.ActionVPNMemberAdd,
		"Runs the action vpn.member-add as root with the answer that 'qhost vpn join' showed on the new host. It adds the host as a\n"+
			"peer with its public key and its address to "+vpnhub.ConfigPath+" and to the running interface, and records it as a member.\n"+
			"An answer to an invitation that expired, was used or was removed is refused. The hub must run. 'sudo qhost host undo' takes it back."),
		newVPNMembersListCommand(program), newVPNMemberChangeCommand(program, secrets, "remove <name>",
			"Remove a member or take back an open invitation (needs root)", hostchange.ActionVPNMemberRemove,
			"Runs the action vpn.member-remove as root. A member is taken off the running interface and out of "+vpnhub.ConfigPath+
				" and\n"+vpnhub.StatePath+"; it can no longer reach the hub or the other members. An open invitation is removed, so its answer\n"+
				"is refused. The configuration on the removed host stays. 'sudo qhost host undo' takes it back."))
	return cmd
}

func newVPNMembersInviteCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "invite <name>",
		Short: "Make a single-use invitation for a new host (needs root)",
		Long: "Runs the action vpn.member-invite as root: it gives the new host the next free address of the network and records an\n" +
			"invitation, valid for 24 hours and used once, in " + vpnhub.StatePath + " with the public key of the hub. The output field\n" +
			"invitation is the text to paste on the new host with 'sudo qhost vpn join'; it holds the address, the public key and the\n" +
			"DNS name with the port of the hub, and no private key. 'qhost vpn members list' shows it again.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("vpn members invite"); err != nil {
				return err
			}
			if err := vpnhub.CheckMemberName(args[0]); err != nil {
				return usageFailure(err.Error(), "Give the new host a short name such as web-1.")
			}
			unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
			return applyChangeTo(c, program, secrets, []string{hostchange.ActionVPNMemberInvite, args[0]}, 0, unconfirmed,
				changeRun{live: c.ErrOrStderr(), fields: func() []output.Field {
					st, _ := vpnhub.Read(vpnEnv.statePath)
					inv, ok := st.Invitation(args[0])
					if !ok {
						return nil
					}
					return []output.Field{{Name: "invitation", Value: inv.String()}, {Name: "address", Value: inv.Address.Addr().String()},
						{Name: "expires", Value: inv.Expires.UTC().Format(time.RFC3339)}}
				}})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

// newVPNMemberChangeCommand is a command of the hub that runs action with its one argument.
func newVPNMemberChangeCommand(program *cobracli.Program, secrets *redact.Redactor, use, short, action, long string) *cobra.Command {
	var gate *cobracli.Gate
	name := "vpn members " + strings.Fields(use)[0]
	cmd := &cobra.Command{
		Use: use, Short: short, Long: long + "\nWithout --confirm it shows the sentence and the commands and exits with code 2.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot(name); err != nil {
				return err
			}
			unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
			return applyChange(c, program, secrets, []string{action, args[0]}, 0, unconfirmed)
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func newVPNMembersListCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the members and the open invitations of the hub",
		Long: "Lists the members of " + vpnhub.StatePath + " with name, address, public key, when they joined and their last contact,\n" +
			"and the open invitations with their expiry. The last contact is the latest handshake of WireGuard; only root reads it,\n" +
			"so without sudo it says needs-root. It changes nothing and shows no private key.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			r, err := vpnMembersResult(c.Context())
			if err != nil {
				return hostError("vpn members list", err)
			}
			return output.Encode(c.OutOrStdout(), program.Format(), r)
		},
	}
}

func vpnMembersResult(ctx context.Context) (output.Collection, error) {
	st, err := vpnhub.Read(vpnEnv.statePath)
	if err != nil {
		return output.Collection{}, err
	}
	if st.Hub == nil {
		return output.Collection{}, errors.New("this host is not the hub of a WireGuard network")
	}
	seen := vpnEnv.handshakes(ctx)
	out := output.Collection{Columns: []string{"name", "kind", "address", "public_key", "joined", "expires", "last_contact"}}
	for _, m := range st.Members {
		last := "needs-root"
		if seen != nil {
			last = "never"
			if n := seen[m.PublicKey]; n > 0 {
				last = time.Unix(n, 0).UTC().Format(time.RFC3339)
			}
		}
		out.Rows = append(out.Rows, output.Row{"name": m.Name, "kind": "member", "address": m.Address, "public_key": m.PublicKey,
			"joined": m.Joined.UTC().Format(time.RFC3339), "expires": "", "last_contact": last})
	}
	for _, i := range st.Invites {
		kind := "invitation"
		if !time.Now().Before(i.Expires) {
			kind = "expired-invitation"
		}
		out.Rows = append(out.Rows, output.Row{"name": i.Name, "kind": kind, "address": i.Address, "public_key": "", "joined": "",
			"expires": i.Expires.UTC().Format(time.RFC3339), "last_contact": ""})
	}
	return out, nil
}

func newVPNJoinCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "join <invitation>",
		Short: "Join the hub of your WireGuard network with an invitation (needs root)",
		Long: "Runs the action vpn.join as root with the invitation that 'qhost vpn members invite' showed on the hub. If WireGuard is\n" +
			"not installed, the recipe wireguard (wireguard-tools) is installed first. The private key of this host is made here and\n" +
			"kept only in " + vpnhub.ConfigPath + " (root only); it never leaves this host. The configuration has the hub as its only\n" +
			"peer; " + vpnhub.Unit + " starts now and at every boot, and " + vpnhub.StatePath + " records the membership. The output\n" +
			"field answer is the text to paste on the hub with 'sudo qhost vpn members accept'; 'qhost vpn answer' shows it again.\n" +
			"An expired invitation is refused. Without --confirm it shows the sentence and the commands of each step and exits with\n" +
			"code 2. 'sudo qhost host undo' takes the join back; the recipe stays.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("vpn join"); err != nil {
				return err
			}
			if _, err := vpnhub.ParseInvitation(args[0]); err != nil {
				return usageFailure(err.Error(), "Paste the whole invitation as one argument; it starts with qhost-vpn-invitation-v1:.")
			}
			unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
			if !vpnEnv.wireGuardInstalled() {
				recipe := []string{hostchange.ActionRecipeInstall, recipes.WireGuardRecipeName}
				// An unconfirmed run shows the plan and ends with the missing confirmation; go on to show the next plan then.
				if err := applyChange(c, program, secrets, recipe, 0, unconfirmed); err != nil && (unconfirmed == nil || !errors.Is(err, unconfirmed)) {
					return err
				}
			}
			return applyChangeTo(c, program, secrets, []string{hostchange.ActionVPNJoin, args[0]}, 0, unconfirmed,
				changeRun{live: c.ErrOrStderr(), fields: func() []output.Field {
					st, _ := vpnhub.Read(vpnEnv.statePath)
					if st.Membership == nil {
						return nil
					}
					return []output.Field{{Name: "answer", Value: st.Membership.Answer().String()}}
				}})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func newVPNAnswerCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "answer",
		Short: "Show the answer of this host to its invitation again",
		Long: "Shows the answer that 'qhost vpn join' made, with the hub and the address of this host, from " + vpnhub.StatePath + ".\n" +
			"The answer holds the public key of this host, never its private key. It needs no root and changes nothing.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			r, err := vpnAnswerResult()
			if err != nil {
				return hostError("vpn answer", err)
			}
			return output.Encode(c.OutOrStdout(), program.Format(), r)
		},
	}
}

func vpnAnswerResult() (output.Object, error) {
	st, err := vpnhub.Read(vpnEnv.statePath)
	if err != nil {
		return output.Object{}, err
	}
	m := st.Membership
	if m == nil {
		return output.Object{}, errors.New("this host has not joined a hub; join one with 'sudo qhost vpn join <invitation>'")
	}
	return output.Object{Fields: []output.Field{
		{Name: "answer", Value: m.Answer().String()}, {Name: "hub", Value: m.HubDNSName + ":" + strconv.Itoa(m.HubPort)},
		{Name: "address", Value: m.Address}, {Name: "public_key", Value: m.PublicKey}, {Name: "interface", Value: m.Interface},
	}}, nil
}
