package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/user"
	"slices"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlserve"
)

// stationEndpoint names the channel of the host service for a control station account, stationProcessUser the user
// this process runs as, empty for an unknown one; tests replace them.
var (
	stationEndpoint    = control.StationAccount.Endpoint
	stationProcessUser = func() string {
		u, err := user.LookupId(strconv.Itoa(os.Geteuid()))
		if err != nil {
			return ""
		}
		return u.Username
	}
)

// stationChannels are the channels of the control stations the host service opens, by role.
func stationChannels() map[string]localipc.ServiceEndpoint {
	out := map[string]localipc.ServiceEndpoint{}
	for _, a := range control.StationAccounts() {
		out[a.Role] = stationEndpoint(a)
	}
	return out
}

// ownStationAccount is the control station account this process runs as, that of the role read for every other user.
// It picks the channel and the size of a request and grants nothing: the host service takes the role from the user ID
// of the peer.
func ownStationAccount() control.StationAccount {
	accounts := control.StationAccounts()
	name := stationProcessUser()
	i := slices.IndexFunc(accounts, func(a control.StationAccount) bool { return a.User == name })
	return accounts[max(i, 0)]
}

// ownStationEndpoint is the channel of ownStationAccount.
func ownStationEndpoint() localipc.ServiceEndpoint { return stationEndpoint(ownStationAccount()) }

func newControlCommand(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	group := &cobra.Command{
		Use:   "control",
		Short: "List, invite and remove the control stations that may reach this host over SSH, or couple this host to one",
		Long: "A control station reaches this host over SSH as a system account, which has no shell: its key in the key file of\n" +
			"the account allows one forced command only, which answers a fixed list of questions and can swap the key of that\n" +
			"station for a new one it sends, in its own line and nothing else. Each role has its own account, key file and\n" +
			"channel: " + control.StationUser + " for the role read, whose stations ask for the status, load, alerts,\n" +
			"last backup, open updates and stacks of this host, and\n" +
			control.StationProposeUser + " for the role propose, whose stations may also send proposals of the kinds host-change, station-device and station-profile and, to the\n" +
			"deploy services, restart, update (within the update rule) or deploy of a stack, list them and withdraw them, each station its own only, or lead the handover of a stack to or from this host; an administrator of this host decides on them as on any other\n" +
			"('qhost help proposals'). An administrator may allow such a station groups of fixed actions without an approval\n" +
			"(permission, needs sudo to change). The role comes from the account alone. The host service records every request with the\n" +
			"id of the station in the action log ('qhost audit'). list shows the stations of both key files with their role,\n" +
			"the fingerprint of their key and the time of their latest request; it needs no sudo for an administrator. invite\n" +
			"prints a token, once, that a control station pastes to couple with this host: it holds a single-use key that is\n" +
			"valid for 1 hour by default and can only register the permanent key of the station. By default the station then also\n" +
			"keeps the keys of the backup targets of this host, encrypted so that only the station reads them. When the station sends that\n" +
			"key, the host service checks the invitation and has the root helper replace the line of the single-use key with\n" +
			"the line of the station, so the token is used up; the root helper also removes expired invitations when the host\n" +
			"service starts and every hour after. Both are in the action log. remove ends the access of a station at once,\n" +
			"also for a session that is open. invite and remove need sudo and are changes of the host with the sentence, the\n" +
			"commands, a confirmation, the journal and undo of 'qhost host apply' (actions control.invite and\n" +
			"control.remove). Each deploy service answers for its stacks itself; that of a user who is no administrator does\n" +
			"so only after stacks-access switched it on (needs sudo). redeem is the other side: it takes the token of another host, checks its host key against the\n" +
			"token and couples this host to it (needs sudo). hosts shows the coupled hosts with the latest result of the host\n" +
			"service (state, version, load, alerts, last backup, open updates, kept backup keys) while the purpose area control is on.\n" +
			"backup-keys shows the keys of the backup targets this host keeps of its coupled hosts, also of one that is lost\n" +
			"(needs sudo).\n" +
			"rekey swaps the key of this host on every coupled host without a new token (needs sudo). group puts the coupled\n" +
			"hosts into groups that only order the list of hosts, never sent to a host (needs sudo). propose sends a coupled\n" +
			"host that gave this host the role propose a\n" +
			"proposal to install its updates, install a recipe or restart a service, proposals lists them with their state and\n" +
			"withdraw takes one back; they need no sudo, and nothing changes there until an administrator of that host applies\n" +
			"a proposal. Where this host service is not a control station of this computer, or there is none, a user without root\n" +
			"has a control station of their own, which keeps its state in a vault in ~/.qatlas/qhost/control that a passphrase opens\n" +
			"('qhost control passphrase' changes it); 'qhost control redeem' makes it. See 'qhost help host-admin', and 'qhost help qhost'\n" +
			"for the installation of a control station without root and without the service.",
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	group.AddCommand(newControlListCommand(program, state), newControlRemoveCommand(program, state, secrets),
		newControlInviteCommand(program, state, secrets), newControlStacksAccessCommand(program, state), newControlPermissionCommand(program, secrets), newControlPairCommand(), newControlServeCommand())
	group.AddCommand(controlCommands(program, state, secrets)...)
	return group
}

// newControlServeCommand is the forced command of a station: it answers its questions through the host service.
func newControlServeCommand() *cobra.Command {
	return &cobra.Command{
		Use:    "serve <station-id>",
		Short:  "Answer the questions of a control station, or swap its key, as JSON lines on standard input and output",
		Hidden: true,
		Args:   cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			id := args[0]
			if !control.ValidStationID(id) {
				return errors.New("the id of the control station is not valid")
			}
			ask := func(ctx context.Context, command string, args any) (json.RawMessage, error) {
				switch {
				case command == control.StationStacksCommand:
					res, err := controlserve.Stacks(client.WithStation(ctx, id), stationStackSources(ownStationAccount()))
					if err != nil {
						return nil, err
					}
					return json.Marshal(res)
				case control.StationStackProposalQuestion(command):
					return controlserve.StackProposals(client.WithStation(ctx, id), command, args, stationStackSources(ownStationAccount()))
				case control.StationStackOrderQuestion(command):
					return controlserve.StackOrders(client.WithStation(ctx, id), command, args, stationStackSources(ownStationAccount()))
				case command == control.StationMovePreviewCommand:
					return controlserve.MovePreview(client.WithStation(ctx, id), args, stationStackSources(ownStationAccount()))
				case control.StationHandoverQuestion(command):
					return controlserve.Handovers(client.WithStation(ctx, id), command, args, stationStackSources(ownStationAccount()))
				}
				var out json.RawMessage
				err := client.Do(client.WithStation(ctx, id), ownStationEndpoint(), controlserve.AskTimeout, command, args, &out)
				return out, err
			}
			rekey := func(ctx context.Context, key string) (json.RawMessage, error) {
				var out json.RawMessage
				err := client.Do(client.WithStation(ctx, id), ownStationEndpoint(), controlserve.PairTimeout, control.StationRekeyCommand,
					control.StationRekeyArgs{Key: key}, &out)
				return out, err
			}
			return controlserve.Serve(c.Context(), c.InOrStdin(), c.OutOrStdout(), ownStationAccount().Role, ask, rekey)
		},
	}
}

// newControlPairCommand is the forced command of an invitation: it hands the permanent key of the station to the
// host service, which has the root helper put it in the place of the invitation.
func newControlPairCommand() *cobra.Command {
	return &cobra.Command{
		Use:    "pair <station-id>",
		Short:  "Register the permanent key of a control station, read as one JSON line on standard input, in place of its invitation",
		Hidden: true,
		Args:   cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			id := args[0]
			if !control.ValidStationID(id) {
				return errors.New("the id of the control station is not valid")
			}
			register := func(ctx context.Context, key, recipient, voucher string) (json.RawMessage, error) {
				var out json.RawMessage
				err := client.Do(client.WithStation(ctx, id), ownStationEndpoint(), controlserve.PairTimeout, control.StationPairCommand,
					control.StationPairArgs{Key: key, Escrow: recipient, Voucher: voucher}, &out)
				return out, err
			}
			return controlserve.Pair(c.Context(), c.InOrStdin(), c.OutOrStdout(), register)
		},
	}
}
