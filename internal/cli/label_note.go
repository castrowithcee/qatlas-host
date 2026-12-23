package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/routefound"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// showLabelNote says below the plan of a change what it means for the domains in Traefik labels: a new route that labels
// go before, and the domains that only labels lead to when Caddy takes over. It says nothing for any other change and
// where the proxy does not read labels.
func showLabelNote(c *cobra.Command, action []string) {
	domain := ""
	switch {
	case len(action) > 1 && action[0] == hostchange.ActionRouteAdd:
		domain = strings.ToLower(action[1])
	case len(action) > 1 && action[0] == hostchange.ActionProxySwitch && action[1] == recipe.CaddyRecipeName:
	default:
		return
	}
	if on, err := routes.LabelsOn(recipe.StackDir(recipe.TraefikRecipeName)); err != nil || !on {
		return
	}
	found := routefound.Collect(c.Context(), routeFoundSource(quietCommand(c.Context()), &notRunning{}))
	text := ""
	if domain != "" {
		text = newRouteNote(found, domain)
	} else {
		text = caddyNote(found)
	}
	if len(found.Notes) > 0 {
		text = strings.TrimSpace(text + " Not all labels could be read, so a domain in them may be missing here: " + strings.Join(found.Notes, "; ") + ".")
	}
	if text != "" {
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "%s\n", plainText(text))
	}
}

// quietCommand carries the context for calls whose warnings nobody should see.
func quietCommand(ctx context.Context) *cobra.Command {
	c := &cobra.Command{}
	c.SetContext(ctx)
	c.SetErr(io.Discard)
	return c
}

func newRouteNote(found routefound.Result, domain string) string {
	s := found.NewRoute(domain)
	switch s.State {
	case routefound.RouteReplaced:
		return fmt.Sprintf("The Traefik labels of %s already serve %s and go before a route: the route has no effect until they are gone.", s.By.Owner(), domain)
	case routefound.RouteBlocked:
		return fmt.Sprintf("The Traefik labels of %s take %s before a route although they do not work (%s): the route has no effect until they are corrected or gone.",
			s.By.Owner(), domain, routefound.ReasonText(s.By.Status.Reasons...))
	}
	for _, f := range found.Found {
		for _, d := range f.Status.Domains {
			if f.Status.Own && d.Domain == domain && d.State == routefound.StateActive {
				return fmt.Sprintf("The Traefik labels of %s already serve %s, by the rule %.200s. With the route, Traefik gives each request to the rule with the higher priority, "+
					"which is the longer one unless a label sets it.", f.Owner(), domain, f.Rule)
			}
		}
	}
	return ""
}

func caddyNote(found routefound.Result) string {
	var list routes.List
	if data, err := routes.ReadFile(routeListFile()); err == nil {
		// A list that cannot be read has no route to leave out, so more domains are named, not fewer.
		list, _ = routes.Decode(data)
	}
	active, open := found.OnlyInLabels(list.Routes)
	var out []string
	if len(active) > 0 {
		out = append(out, "Caddy reads no Traefik labels. These domains have no route of qhost and stop working: "+strings.Join(active, ", ")+
			". Add a route for each that you still need ('qhost route add').")
	}
	if len(open) > 0 {
		out = append(out, "These domains stand only in Traefik labels, too, and get no answer from Caddy. Now they are not served, because their stack or the proxy does not run "+
			"or was not rolled out, or qhost cannot tell: "+strings.Join(open, ", ")+".")
	}
	return strings.Join(out, " ")
}
