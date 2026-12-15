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

// ownStationEndpoint is the channel of the control station account this process runs as, that of the role read for
// every other user. The choice grants nothing: the host service takes the role from the user ID of the peer.
func ownStationEndpoint() localipc.ServiceEndpoint {
	accounts := control.StationAccounts()
	name := stationProcessUser()
	i := slices.IndexFunc(accounts, func(a control.StationAccount) bool { return a.User == name })
	return stationEndpoint(accounts[max(i, 0)])
}

func newControlCommand(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	group := &cobra.Command{
		Use:   "control",
		Short: "List, invite and remove the control stations that may reach this host over SSH, or couple this host to one",
		Long: "A control station reaches this host over SSH as a system account, which has no shell: its key in the key file of\n" +
			"the account allows one forced command only, which answers a fixed list of questions and can swap the key of that\n" +
			"station for a new one it sends, in its own line and nothing else. Each role has its own account, key file and\n" +
			"channel: " + control.StationUser + " for the role read, whose stations ask for the status and load of this host, and\n" +
			control.StationProposeUser + " for the role propose, which is for stations that may also send proposals an administrator\n" +
			"of this host decides on. The role comes from the account alone. The host service records every request with the\n" +
			"id of the station in the action log ('qhost audit'). list shows the stations of both key files with their role,\n" +
			"the fingerprint of their key and the time of their latest request; it needs no sudo for an administrator. invite\n" +
			"prints a token, once, that a control station pastes to couple with this host: it holds a single-use key that is\n" +
			"valid for 1 hour by default and can only register the permanent key of the station. When the station sends that\n" +
			"key, the host service checks the invitation and has the root helper replace the line of the single-use key with\n" +
			"the line of the station, so the token is used up; the root helper also removes expired invitations when the host\n" +
			"service starts and every hour after. Both are in the action log. remove ends the access of a station at once,\n" +
			"also for a session that is open. invite and remove need sudo and are changes of the host with the sentence, the\n" +
			"commands, a confirmation, the journal and undo of 'qhost host apply' (actions control.invite and\n" +
			"control.remove). redeem is the other side: it takes the token of another host, checks its host key against the\n" +
			"token and couples this host to it (needs sudo). hosts shows the coupled hosts with the latest result of the host\n" +
			"service (state, version, load) while the purpose area control is on. rekey swaps the key of this host on every\n" +
			"coupled host without a new token (needs sudo). See 'qhost help host-admin'.",
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	group.AddCommand(newControlListCommand(program, state), newControlRemoveCommand(program, state, secrets),
		newControlInviteCommand(program, state, secrets), newControlPairCommand(), newControlRedeemCommand(program, state, secrets), newControlHostsCommand(program, state),
		newControlRekeyCommand(program, state))
	group.AddCommand(&cobra.Command{
		Use:    "serve <station-id>",
		Short:  "Answer the read questions of a control station, or swap its key, as JSON lines on standard input and output",
		Hidden: true,
		Args:   cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			id := args[0]
			if !control.ValidStationID(id) {
				return errors.New("the id of the control station is not valid")
			}
			ask := func(ctx context.Context, command string) (json.RawMessage, error) {
				var out json.RawMessage
				err := client.Do(client.WithStation(ctx, id), ownStationEndpoint(), controlserve.AskTimeout, command, nil, &out)
				return out, err
			}
			rekey := func(ctx context.Context, key string) (json.RawMessage, error) {
				var out json.RawMessage
				err := client.Do(client.WithStation(ctx, id), ownStationEndpoint(), controlserve.PairTimeout, control.StationRekeyCommand,
					control.StationRekeyArgs{Key: key}, &out)
				return out, err
			}
			return controlserve.Serve(c.Context(), c.InOrStdin(), c.OutOrStdout(), ask, rekey)
		},
	})
	return group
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
			register := func(ctx context.Context, key string) (json.RawMessage, error) {
				var out json.RawMessage
				err := client.Do(client.WithStation(ctx, id), ownStationEndpoint(), controlserve.PairTimeout, control.StationPairCommand,
					control.StationPairArgs{Key: key}, &out)
				return out, err
			}
			return controlserve.Pair(c.Context(), c.InOrStdin(), c.OutOrStdout(), register)
		},
	}
}
