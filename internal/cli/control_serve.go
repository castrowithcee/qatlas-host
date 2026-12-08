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
		Short: "List, invite and remove the control stations that may reach this host over SSH",
		Long: "A control station reaches this host over SSH as the system account " + control.StationUser + ", which has no shell: its\n" +
			"key in the key file of the account allows one forced command only, which answers a fixed list of read\n" +
			"questions (status and load of this host) and nothing else. The host service records every request with the\n" +
			"id of the station in the action log ('qhost audit'). list shows the stations of the key file with the\n" +
			"fingerprint of their key and the time of their latest request; it needs no sudo for an administrator.\n" +
			"invite prints a token, once, that a control station pastes to couple with this host: it holds a single-use\n" +
			"key that is valid for 1 hour by default and can only register the permanent key of the station. remove\n" +
			"ends the access of a station at once, also for a session that is open. invite and remove need sudo and are\n" +
			"changes of the host with the sentence, the commands, a confirmation, the journal and undo of 'qhost host\n" +
			"apply' (actions control.invite and control.remove). See 'qhost help host-admin'.",
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	group.AddCommand(newControlListCommand(program, state), newControlRemoveCommand(program, state, secrets),
		newControlInviteCommand(program, state, secrets))
	group.AddCommand(&cobra.Command{
		Use:    "serve <station-id>",
		Short:  "Answer the read questions of a control station as JSON lines on standard input and output",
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
			return controlserve.Serve(c.Context(), c.InOrStdin(), c.OutOrStdout(), ask)
		},
	})
	return group
}
