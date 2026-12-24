package hostchange

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// readsLabels tells whether the proxy on this host reads the labels of the stacks. A configuration that cannot be read
// counts as one that does not: Traefik does not start with it either.
func (p proxy) readsLabels() bool {
	on, err := routes.LabelsOn(p.stackDir())
	return p.recipe == recipe.TraefikRecipeName && err == nil && on
}

// routeFormat is the format of the files of the routes as the proxy needs them now.
func (p proxy) routeFormat() routes.Format {
	if p.readsLabels() {
		return routes.TraefikBesideLabels
	}
	return p.format
}

// turnsLabels says that the settings turn the labels of the stacks on or off, for which the files of the routes change.
func turnsLabels(name string, values map[string]string) bool {
	p, ok := proxyOf(name)
	return ok && p.recipe == recipe.TraefikRecipeName && (values[recipe.StackLabels] == "on") != p.readsLabels()
}

// labelsCommitPart turns the part that commits new settings of the proxy into the one that also writes the files of the
// routes anew, where the settings turn the labels of the stacks on or off: with labels, a route takes second place for
// the same domain. Any other setting leaves those files alone. A file of a route with a change that is not committed
// refuses it, because the undo writes the file from the list of routes as well.
func labelsCommitPart(commit recipePart, name string, files []string, values map[string]string) recipePart {
	if !turnsLabels(name, values) {
		return commit
	}
	p, _ := proxyOf(name)
	capture := commit.plan.Capture
	commit.plan.Capture = func(ctx context.Context) (json.RawMessage, error) {
		if err := p.keepDiffering(ctx); err != nil {
			return nil, err
		}
		open, err := p.uncommittedRoutes(ctx)
		if err == nil {
			err = refuseUncommitted(open)
		}
		if err != nil {
			return nil, err
		}
		return capture(ctx)
	}
	next := "Traefik stops reading the labels of the stacks. Their services are reachable only through the routes of qhost then."
	if values[recipe.StackLabels] == "on" {
		next = "Traefik then reads the labels of the stacks, and a rule in the labels goes before a route for the same domain."
	}
	commit.plan.Sentence += " " + next + " The file of each route is written anew for that and committed with them." + p.differing() +
		" A stack that runs already keeps its network until its next rollout and takes part, or no longer does, from then on ('qhost stack deploy <stack>' starts one)."
	commit.plan.Commands = []Command{proxyRoutesCommand(verbProxy, p, files)}
	return commit
}

// labelsTail says at a switch to Traefik that the labels of the stacks work from then on.
func labelsTail(values map[string]string) string {
	if values[recipe.StackLabels] != "on" {
		return ""
	}
	return " Traefik also reads the labels of the stacks, a stack that runs already from its next rollout on, and a rule in them goes before a route for the same " +
		"domain; 'qhost software configure traefik " + recipe.StackLabels + "=off' turns that off."
}
