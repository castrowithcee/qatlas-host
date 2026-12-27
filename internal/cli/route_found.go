package cli

import (
	"context"
	"fmt"
	"io"
	"slices"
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
		for j := range out[i].Stacks {
			if s := &out[i].Stacks[j]; s.Engine == "" {
				s.Engine = r.target.id()
			}
		}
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

// kindLabel is the kind of a row of 'route list' that stands for a rule in labels.
const kindLabel = "label"

// foundRoutes reads the labels of the host. Its notes go to standard error, so a host without a service still lists its
// routes.
func foundRoutes(c *cobra.Command, state *notRunning) routefound.Result {
	res := routefound.Collect(c.Context(), routeFoundSource(c, state))
	for _, n := range res.Notes {
		_, _ = fmt.Fprintln(c.ErrOrStderr(), "note: "+n)
	}
	return res
}

// labelRows has one row for each domain of the rules in labels, and one for a rule that names none.
func labelRows(found []routefound.Found) []output.Row {
	var out []output.Row
	for _, f := range found {
		if f.Unnamed() {
			continue
		}
		row := func(domain any, state routefound.State, reasons []routefound.Reason) {
			r := output.Row{"domain": domain, "kind": kindLabel, "stack": f.Stack, "service": f.Service, "router": f.Router,
				"rule": f.Rule, "container": f.Container, "proxy": f.Status.Proxy, "note": statusNote(f.Status, reasons)}
			if state != "" {
				r["state"] = string(state)
			}
			if len(reasons) > 0 {
				r["reason"] = string(reasons[0].Code)
			}
			out = append(out, r)
		}
		switch {
		case f.Status.State == "":
			for _, d := range f.Domains() {
				row(d, "", nil)
			}
		case len(f.Status.Domains) > 0:
			for _, d := range f.Status.Domains {
				row(d.Domain, d.State, d.Reasons)
			}
		default:
			row(nil, f.Status.State, f.Status.Reasons)
		}
	}
	return out
}

func statusNote(s routefound.Status, reasons []routefound.Reason) string {
	return routefound.ReasonText(slices.Concat(reasons, s.Hints)...)
}

// writeFound prints the labels found below the routes of a table; a search that finds nothing prints nothing.
func writeFound(w io.Writer, found []routefound.Found) error {
	if len(found) == 0 {
		return nil
	}
	if _, err := fmt.Fprintln(w, "\n"+foundHeading); err != nil {
		return err
	}
	out := output.Collection{Columns: []string{"stack", "service", "router", "rule", "enable", "found in", "state", "note"}}
	for _, f := range found {
		var in []string
		if f.InCompose {
			in = append(in, "compose file")
		}
		if f.Running {
			in = append(in, "running container "+f.Container)
		}
		out.Rows = append(out.Rows, output.Row{"stack": f.Stack, "service": f.Service, "router": f.Router, "rule": f.Rule,
			"enable": f.Enable, "found in": strings.Join(in, ", "), "state": string(f.Status.State), "note": statusNote(f.Status, f.Status.Reasons)})
	}
	return output.Encode(w, output.FormatTable, out)
}
