package hostchange

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

const (
	routeListDir = ".qhost"
	routeListRel = routes.ListRel
)

func routeListPath() string { return filepath.Join(recipe.StackRoot, routeListRel) }

// proxy is a reverse proxy that qhost writes the routes for: its recipe and stack, the folder of the stack that holds
// one file per route, and how it learns of a change. Traefik watches its folder; Caddy is told to reload.
type proxy struct {
	recipe string
	title  string
	dir    string
	format routes.Format
	reload func(ctx context.Context, stackDir string) error
}

var (
	traefikProxy = proxy{recipe.TraefikRecipeName, "Traefik", "dynamic", routes.Traefik, nil}
	caddyProxy   = proxy{recipe.CaddyRecipeName, "Caddy", "routes", routes.Caddy, reloadCaddy}
	proxies      = []proxy{traefikProxy, caddyProxy}
)

func (p proxy) stackDir() string  { return recipe.StackDir(p.recipe) }
func (p proxy) routesDir() string { return filepath.Join(p.stackDir(), p.dir) }

// installed says the stack of the proxy is on the host: its compose file is there. The folder alone does not count,
// because it stays with its data when the proxy is removed or replaced. Without the stack there is no file to write;
// the list alone is kept and route.sync writes the files when the proxy is there.
func (p proxy) installed() bool {
	info, err := os.Lstat(filepath.Join(p.stackDir(), "compose.yaml"))
	return err == nil && info.Mode().IsRegular()
}

// installedProxies are the proxies with a stack, in the order of proxies. Both only while one is being replaced
// by the other, so that the new one has every route before the old one goes.
func installedProxies() []proxy {
	var out []proxy
	for _, p := range proxies {
		if p.installed() {
			out = append(out, p)
		}
	}
	return out
}

// caddyReload runs "caddy reload" in the container of the Caddy stack, which makes Caddy read its Caddyfile and the
// files in routes/ again without dropping connections. A stack that is not running needs none: it reads them when it
// starts. The run of the stack that the commit of the routes starts can stop the container, for a backup of its data,
// and start it again, so the container can be in the middle of stopping when it is asked ("cannot exec in a stopped
// state") while Docker still lists it as running. A failed reload is therefore tried again until the container runs and reloads, or
// is not running. Tests replace it.
var caddyReload = func(ctx context.Context, stackDir string) error {
	run := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "docker", append([]string{"compose", "--project-directory", stackDir}, args...)...)
		cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	for attempt := 0; ; attempt++ {
		id, err := run("ps", "--status", "running", "-q", "caddy")
		if err != nil {
			return fmt.Errorf("cannot ask Docker whether Caddy runs: %v: %s", err, id)
		}
		if id == "" {
			return nil
		}
		out, err := run("exec", "-T", "caddy", "caddy", "reload", "--config", "/etc/caddy/Caddyfile", "--adapter", "caddyfile")
		if err == nil {
			return nil
		}
		if attempt == caddyReloadTries {
			return fmt.Errorf("caddy reload failed: %v: %s", err, out)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(caddyReloadWait):
		}
	}
}

// caddyReloadTries and caddyReloadWait bound how long a reload waits for a container that is being stopped or started.
const (
	caddyReloadTries = 10
	caddyReloadWait  = 2 * time.Second
)

func reloadCaddy(ctx context.Context, stackDir string) error { return caddyReload(ctx, stackDir) }

// routeFiles are the files below the stack root that belong to the routes now: the list and the files of the proxies.
func routeFiles() []string {
	files := []string{routeListRel}
	for _, p := range proxies {
		entries, _ := os.ReadDir(p.routesDir())
		for _, e := range entries {
			if n := e.Name(); strings.HasPrefix(n, "qhost-") && strings.HasSuffix(n, p.format.Suffix) {
				files = append(files, p.recipe+"/"+p.dir+"/"+n)
			}
		}
		if _, err := os.Lstat(filepath.Join(p.stackDir(), routes.OverrideFile)); err == nil {
			files = append(files, p.recipe+"/"+routes.OverrideFile)
		}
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
	case c.Argv[0] == stepRouteApply && isProxyVerb(c.Argv):
		return runProxyRouteStep(ctx, c.Argv[1:], bad)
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

// writeProxyRoutes makes the folder of the proxy hold the files of the routes in l, joins the proxy to the network
// of each stack the routes lead to, and has the proxy read the files when it must be told. It adds what it wrote or
// removed to files. It is the one place that writes the routes for a proxy, for the actions of the routes and for
// moving them to another proxy.
func writeProxyRoutes(ctx context.Context, p proxy, l routes.List, files *[]string) error {
	changed, err := p.routeFormat().Sync(p.routesDir(), l, routeGateway)
	if err != nil {
		return err
	}
	for _, n := range changed {
		*files = append(*files, p.recipe+"/"+p.dir+"/"+n)
	}
	joined, err := routes.SyncOverride(p.stackDir(), p.recipe, l)
	if joined {
		*files = append(*files, p.recipe+"/"+routes.OverrideFile)
	}
	if err != nil {
		return err
	}
	if p.reload != nil && len(changed) > 0 {
		return p.reload(ctx, p.stackDir())
	}
	return nil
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
	// Without the stack of a proxy there is no file to write; the list alone is kept, and route.sync writes the
	// files when the proxy is there.
	for _, p := range installedProxies() {
		if err := writeProxyRoutes(ctx, p, next, &files); err != nil {
			return err
		}
	}
	if exists {
		err = routes.WriteFile(routeListPath(), next)
	} else {
		err = routes.RemoveFile(routeListPath())
	}
	if err != nil {
		return err
	}
	return stackService.Commit(ctx, recipe.StackRoot, files, false)
}
