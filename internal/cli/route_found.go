package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/routefound"
)

// routeFoundSource reads the stacks and containers of the host through the deploy services; tests replace it.
var routeFoundSource = func(c *cobra.Command, state *notRunning) routefound.Source { return serviceFoundSource{c, state} }

// foundHeading is the line above the labels that were found, in the table of 'route list'.
const foundHeading = "Found labels: Traefik and Caddy labels in compose files and running containers, and running Caddy containers that qhost did not set up. qhost only shows them and never changes them."

type serviceFoundSource struct {
	c     *cobra.Command
	state *notRunning
}

func (s serviceFoundSource) Stacks(context.Context) ([]control.StacksResult, error) {
	replies, err := askOverview[control.StacksResult](s.c, s.state, control.StacksListCommand)
	if err != nil {
		return nil, err
	}
	out := make([]control.StacksResult, len(replies))
	for i, r := range replies {
		out[i] = r.value
	}
	return out, nil
}

func (s serviceFoundSource) Containers(context.Context) ([]control.ContainerGroup, error) {
	l, err := listContainers(s.c, s.state, false)
	return l.Groups, err
}

func (s serviceFoundSource) Container(_ context.Context, name string) (control.ContainerDetail, error) {
	return locateContainer(s.c, s.state, "", name, false)
}

// printFoundRoutes prints the labels found next to the routes of a table. Notes go to standard error and a search
// that finds nothing prints nothing, so a host without a service still lists its routes.
func printFoundRoutes(c *cobra.Command, state *notRunning, format output.Format) error {
	if format != output.FormatTable {
		return nil
	}
	res := routefound.Collect(c.Context(), routeFoundSource(c, state))
	for _, n := range res.Notes {
		_, _ = fmt.Fprintln(c.ErrOrStderr(), "note: "+n)
	}
	if len(res.Found) == 0 {
		return nil
	}
	return writeFound(c.OutOrStdout(), res.Found)
}

func writeFound(w io.Writer, found []routefound.Found) error {
	if _, err := fmt.Fprintln(w, "\n"+foundHeading); err != nil {
		return err
	}
	out := output.Collection{Columns: []string{"stack", "service", "router", "rule", "enable", "found in"}}
	for _, f := range found {
		var in []string
		if f.InCompose {
			in = append(in, "compose file")
		}
		if f.Running {
			in = append(in, "running container "+f.Container)
		}
		out.Rows = append(out.Rows, output.Row{"stack": f.Stack, "service": f.Service, "router": f.Router, "rule": f.Rule,
			"enable": f.Enable, "found in": strings.Join(in, ", ")})
	}
	return output.Encode(w, output.FormatTable, out)
}
