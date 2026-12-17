package service

import (
	"path/filepath"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// routesOfStack lists the routes of the reverse proxy that lead to services of stack, for the services in only
// (all when empty). A list that cannot be read names none: it only informs a question, it never gates a change.
func routesOfStack(stack string, only ...string) []control.NetworkRoute {
	data, err := routes.ReadFile(filepath.Join(recipe.StackRoot, routes.ListRel))
	if err != nil {
		return nil
	}
	list, err := routes.Decode(data)
	if err != nil {
		return nil
	}
	var out []control.NetworkRoute
	for _, r := range list.Routes {
		if r.Target.Kind == routes.KindStack && r.Target.Stack == stack && (len(only) == 0 || slices.Contains(only, r.Target.Service)) {
			out = append(out, control.NetworkRoute{Service: printable(r.Target.Service), Domain: printable(r.Domain)})
		}
	}
	return out
}
