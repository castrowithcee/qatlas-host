package cli

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/localipc"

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

func newControlCommand() *cobra.Command {
	group := &cobra.Command{
		Use:    "control",
		Short:  "Serve control stations that reach this host",
		Hidden: true,
	}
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
