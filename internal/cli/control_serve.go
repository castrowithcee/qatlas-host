package cli

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlserve"
)

// stationEndpoint names the channel of the host service for the control station account; tests replace it.
var stationEndpoint = control.StationEndpoint

// stationChannel is the channel of the control stations the host service opens.
func stationChannel() *localipc.ServiceEndpoint {
	ep := stationEndpoint()
	return &ep
}

func newControlCommand(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	group := &cobra.Command{
		Use:   "control",
		Short: "List, invite and remove the control stations that may reach this host over SSH, or couple this host to one",
		Long: "A control station reaches this host over SSH as the system account " + control.StationUser + ", which has no shell: its\n" +
			"key in the key file of the account allows one forced command only, which answers a fixed list of read\n" +
			"questions (status and load of this host) and can swap the key of that station for a new one it sends, in its own\n" +
			"line and nothing else. The host service records every request with the id of the station in the action log\n" +
			"('qhost audit'). list shows the stations of the key file with the\n" +
			"fingerprint of their key and the time of their latest request; it needs no sudo for an administrator.\n" +
			"invite prints a token, once, that a control station pastes to couple with this host: it holds a single-use\n" +
			"key that is valid for 1 hour by default and can only register the permanent key of the station. When the\n" +
			"station sends that key, the host service checks the invitation and has the root helper replace the line of\n" +
			"the single-use key with the line of the station, so the token is used up; the root helper also removes\n" +
			"expired invitations when the host service starts and every hour after. Both are in the action log. remove\n" +
			"ends the access of a station at once, also for a session that is open. invite and remove need sudo and are\n" +
			"changes of the host with the sentence, the commands, a confirmation, the journal and undo of 'qhost host\n" +
			"apply' (actions control.invite and control.remove). redeem is the other side: it takes the token of another host,\n" +
			"checks its host key against the token and couples this host to it (needs sudo). hosts shows the coupled hosts with the\n" +
			"latest result of the host service (state, version, load) while the purpose area control is on. rekey swaps the key\n" +
			"of this host on every coupled host without a new token (needs sudo). See 'qhost help host-admin'.",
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
				err := client.Do(client.WithStation(ctx, id), stationEndpoint(), controlserve.AskTimeout, command, nil, &out)
				return out, err
			}
			rekey := func(ctx context.Context, key string) (json.RawMessage, error) {
				var out json.RawMessage
				err := client.Do(client.WithStation(ctx, id), stationEndpoint(), controlserve.PairTimeout, control.StationRekeyCommand,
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
				err := client.Do(client.WithStation(ctx, id), stationEndpoint(), controlserve.PairTimeout, control.StationPairCommand,
					control.StationPairArgs{Key: key}, &out)
				return out, err
			}
			return controlserve.Pair(c.Context(), c.InOrStdin(), c.OutOrStdout(), register)
		},
	}
}
