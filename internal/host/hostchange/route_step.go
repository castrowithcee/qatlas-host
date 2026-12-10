package hostchange

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

const (
	routeListDir = ".qhost"
	routeListRel = routes.ListRel
	// routeDynamicDir is the folder of the proxy stack that holds the files for the routes.
	routeDynamicDir = "dynamic"
)

func routeListPath() string { return filepath.Join(recipe.StackRoot, routeListRel) }

func proxyStackDir() string { return recipe.StackDir(recipe.TraefikRecipeName) }

func proxyDynamicDir() string { return filepath.Join(proxyStackDir(), routeDynamicDir) }

// routeFiles are the files below the stack root that belong to the routes now: the list and the files of the proxy.
func routeFiles() []string {
	files := []string{routeListRel}
	entries, _ := os.ReadDir(proxyDynamicDir())
	for _, e := range entries {
		if n := e.Name(); strings.HasPrefix(n, "qhost-") && strings.HasSuffix(n, ".yml") {
			files = append(files, recipe.TraefikRecipeName+"/dynamic/"+n)
		}
	}
	if _, err := os.Lstat(filepath.Join(proxyStackDir(), routes.OverrideFile)); err == nil {
		files = append(files, recipe.TraefikRecipeName+"/"+routes.OverrideFile)
	}
	return files
}

// runRouteStep runs the steps of the route actions as root. Both read the list, make the new one, write the files
// of the proxy from it, write the list, and let the deploy service commit what changed. Nothing is written
// before every route has been rendered.
func runRouteStep(c Command) error {
	ctx, cancel := context.WithTimeout(context.Background(), stackStepTimeout)
	defer cancel()
	bad := fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	switch {
	case c.Argv[0] == stepRouteRestore && len(c.Argv) == 1:
		var st routeState
		if err := decodeState(c.Secret, &st); err != nil {
			return err
		}
		return applyRoutes(ctx, func(routes.List) (routes.List, bool, error) {
			l, err := routes.Decode([]byte(st.Content))
			return l, st.Existed, err
		})
	case c.Argv[0] == stepRouteApply && len(c.Argv) == 2 && c.Argv[1] == "sync":
		return applyRoutes(ctx, func(l routes.List) (routes.List, bool, error) { return l, true, nil })
	case c.Argv[0] == stepRouteApply && len(c.Argv) == 3 && c.Argv[1] == "remove":
		return applyRoutes(ctx, func(l routes.List) (routes.List, bool, error) {
			next, err := l.Without(c.Argv[2])
			return next, true, err
		})
	case c.Argv[0] == stepRouteApply && len(c.Argv) > 2 && c.Argv[1] == "add":
		return addRoute(ctx, c.Argv[2:])
	}
	return bad
}

// addRoute adds the route of args; a route to a stack first has its service join the network with the proxy.
func addRoute(ctx context.Context, args []string) error {
	r, err := parseRoute(args)
	if err != nil {
		return err
	}
	return applyRoutes(ctx, func(l routes.List) (routes.List, bool, error) {
		next, err := l.With(r)
		if err == nil && r.Target.Kind == routes.KindStack {
			err = joinProxyNetwork(ctx, r.Target)
		}
		return next, true, err
	})
}

// JoinHeldInCompose is the state JoinProxyNetwork answers when the compose files of the stack hold the join; it is
// the value of control.NetworkStateCompose, which this package may not import.
const JoinHeldInCompose = "compose"

// joinProxyNetwork has the service of a stack target join the network of its stack with the proxy, before any file
// is written. A join that the compose files of the stack hold themselves is refused: it has no alias, and the route
// reaches the service by its alias, which no other stack shares.
func joinProxyNetwork(ctx context.Context, t routes.Target) error {
	state, err := stackService.JoinProxyNetwork(ctx, t.Stack, t.Service)
	if err != nil {
		return err
	}
	if state == JoinHeldInCompose {
		return fmt.Errorf("the compose files of the stack %s join the network of the proxy themselves, without the alias %s that the route needs. "+
			"Add the alias to that network of the service, or remove those lines and let qhost keep the join ('qhost stack network show %s' prints them)",
			t.Stack, routes.Alias(t.Stack, t.Service), t.Stack)
	}
	return nil
}

// syncProxyNetworks writes the file that joins the proxy to the network of each stack the list leads to, and adds
// it to files when it changed. Like the files of the routes it needs the stack of the proxy.
func syncProxyNetworks(l routes.List, files *[]string) error {
	if info, err := os.Lstat(proxyStackDir()); err != nil || !info.IsDir() {
		return nil
	}
	changed, err := routes.SyncOverride(proxyStackDir(), recipe.TraefikRecipeName, l)
	if changed {
		*files = append(*files, recipe.TraefikRecipeName+"/"+routes.OverrideFile)
	}
	return err
}

// applyRoutes makes the new list from the one on the host. exists false removes the list file.
func applyRoutes(ctx context.Context, change func(routes.List) (routes.List, bool, error)) error {
	if bound, err := stackService.Bound(ctx, recipe.StackRoot); err != nil || !bound {
		return fmt.Errorf("%s is not a source of the deploy service: %v", recipe.StackRoot, err)
	}
	data, err := routes.ReadFile(routeListPath())
	if err != nil {
		return err
	}
	cur, err := routes.Decode(data)
	if err != nil {
		return err
	}
	next, exists, err := change(cur)
	if err != nil {
		return err
	}
	files := []string{routeListRel}
	// Without the stack of the proxy there is no file to write; the list alone is kept, and route.sync writes the
	// files when the proxy is there.
	if info, err := os.Lstat(proxyStackDir()); err == nil && info.IsDir() {
		changed, err := routes.Sync(proxyDynamicDir(), next, routeGateway)
		if err != nil {
			return err
		}
		for _, n := range changed {
			files = append(files, recipe.TraefikRecipeName+"/dynamic/"+n)
		}
	}
	if err := syncProxyNetworks(next, &files); err != nil {
		return err
	}
	if exists {
		err = routes.WriteFile(routeListPath(), next)
	} else {
		err = routes.RemoveFile(routeListPath())
	}
	if err != nil {
		return err
	}
	return stackService.Commit(ctx, recipe.StackRoot, files)
}
