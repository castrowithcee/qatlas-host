package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// The files of the routes and of the networks in the stack of a proxy always follow the list of routes: an install, a
// switch and an undo write them from the list as it is then, before the proxy starts, and a proxy that goes takes them
// along. No change keeps an old state of them.

const (
	// verbProxy writes the files of the routes for a proxy that is there, or takes them away for one that is not, and
	// commits them with the files of the stack.
	verbProxy = "proxy"
	// verbUnproxy takes them away and commits that, also with the files of the stack.
	verbUnproxy = "unproxy"
)

func proxyRoutesCommand(verb string, p proxy, stackFiles []string) Command {
	return Command{Argv: append([]string{stepRouteApply, verb, p.recipe}, stackFiles...), Builtin: true}
}

// proxyCommitPart turns the part that commits the files of a new proxy stack into the one that also writes the files of
// the routes before that commit.
func proxyCommitPart(commit recipePart, p proxy, names []string) recipePart {
	commit.kind = partProxyRoutes
	commit.plan.Capture = func(ctx context.Context) (json.RawMessage, error) {
		if err := p.keepDiffering(ctx); err != nil {
			return nil, err
		}
		return json.Marshal(stackHeadState{Recipe: p.recipe})
	}
	commit.plan.Sentence = fmt.Sprintf("Write the file of each route for %s and the file that joins it to the network of each stack a route leads to, "+
		"and let the deploy service commit them with the files of the stack. The list of routes is not changed.%s Then start a run of the stack.", p.title, p.differing())
	commit.plan.Commands = []Command{proxyRoutesCommand(verbProxy, p, names), stackCommand(stepStackStart, p.recipe, nil)}
	commit.plan.Resolve = nil
	return commit
}

// proxyLeavePart turns the part that commits the removal of a proxy stack into the one that also takes the files of the
// routes away.
func proxyLeavePart(commit recipePart, p proxy, names []string) recipePart {
	commit.plan.Sentence = fmt.Sprintf("Remove the files qhost wrote for %s for the routes and the networks of the stacks, and let the deploy service commit that "+
		"with the files of the stack. The list of routes is not changed, and files qhost did not write stay.%s", p.title, p.differing())
	commit.plan.Commands = []Command{proxyRoutesCommand(verbUnproxy, p, names)}
	return commit
}

// differing names the files with the mark of qhost that do not match the list of routes, for the person who confirms
// that they are replaced or removed; empty when there are none or the list cannot be read.
func (p proxy) differing() string {
	files := p.differingFiles()
	if len(files) == 0 {
		return ""
	}
	return fmt.Sprintf(" These files in %s carry the mark of qhost but differ from the list of routes, for example because they were changed by hand, "+
		"and that difference is lost: %s.", p.stackDir(), strings.Join(files, ", "))
}

func (p proxy) differingFiles() (files []string) {
	l, err := routeList()
	if err != nil {
		return nil
	}
	differing := p.format.Differing(p.routesDir(), l, routeGateway)
	if p.recipe == recipe.TraefikRecipeName {
		// Without its stack nothing says whether qhost wrote a file for a proxy that reads labels.
		beside := routes.TraefikBesideLabels.Differing(p.routesDir(), l, routeGateway)
		differing = slices.DeleteFunc(differing, func(n string) bool { return !slices.Contains(beside, n) })
	}
	for _, n := range differing {
		files = append(files, p.dir+"/"+n)
	}
	if routes.OverrideDiffers(p.stackDir(), p.recipe, l) {
		files = append(files, routes.OverrideFile)
	}
	return files
}

// keepDiffering refuses to lose the files of differing in the order of a control station, which no person confirmed
// after reading that sentence.
func (p proxy) keepDiffering(ctx context.Context) error {
	if r, ok := ctx.Value(runnerKey{}).(*Runner); !ok || r.Station == "" {
		return nil
	}
	var changed []FileChange
	for _, f := range p.differingFiles() {
		changed = append(changed, FileChange{Path: p.stackDir() + "/" + f})
	}
	return refuseChanged(changed)
}

func routeList() (routes.List, error) {
	data, err := routes.ReadFile(routeListPath())
	if err != nil {
		return routes.List{}, err
	}
	return routes.Decode(data)
}

// commitProxyRoutes makes the files of the routes of the proxy of recipe name match the list, or takes them away when
// the proxy is not there or leaves, and commits them with the files of its stack in one go.
func commitProxyRoutes(ctx context.Context, name string, stackFiles []string, leave bool) error {
	p, ok := proxyOf(name)
	if !ok {
		return fmt.Errorf("built-in step %s has the wrong arguments", stepRouteApply)
	}
	if bound, err := stackService.Bound(ctx, recipe.StackRoot); err != nil || !bound {
		return fmt.Errorf("%s is not a source of the deploy service: %v", recipe.StackRoot, err)
	}
	files := stackPaths(p.recipe, stackFiles)
	var err error
	if leave || !p.installed() {
		err = clearProxyRoutes(p, &files)
	} else {
		var l routes.List
		if l, err = routeList(); err == nil {
			err = writeProxyRoutes(ctx, p, l, &files)
		}
	}
	if err != nil {
		return err
	}
	return stackService.Commit(ctx, recipe.StackRoot, files, true)
}

// clearProxyRoutes removes the files qhost wrote for the routes of the proxy, and their folder when it is empty then.
func clearProxyRoutes(p proxy, files *[]string) error {
	if _, err := os.Lstat(p.routesDir()); err == nil {
		changed, err := p.format.Sync(p.routesDir(), routes.List{}, routeGateway)
		if err != nil {
			return err
		}
		for _, n := range changed {
			*files = append(*files, p.recipe+"/"+p.dir+"/"+n)
		}
		_ = os.Remove(p.routesDir())
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	joined, err := routes.SyncOverride(p.stackDir(), p.recipe, routes.List{})
	if joined {
		*files = append(*files, p.recipe+"/"+routes.OverrideFile)
	}
	return err
}

// inverseProxyRoutes removes what the part wrote: the files of the routes and the file that joins the proxy to the
// networks, which qhost marked as its own, and commits that.
func inverseProxyRoutes(ps recipePartState) (Plan, error) {
	if string(ps.State) == noFileState {
		return Plan{}, nil
	}
	var st stackHeadState
	if err := decodeState(ps.State, &st); err != nil {
		return Plan{}, err
	}
	p, ok := proxyOf(st.Recipe)
	if !ok {
		return Plan{}, errors.New("the recorded state of the proxy is not usable")
	}
	return Plan{Sentence: "Remove the files of the routes and the join of the networks that qhost wrote for " + st.Recipe + ", and let the deploy service commit that." + p.differing(),
		Commands: []Command{proxyRoutesCommand(verbUnproxy, p, nil)}}, nil
}

// runProxyRouteStep runs the steps verbProxy and verbUnproxy: "<verb> <recipe> <stack files...>".
func runProxyRouteStep(ctx context.Context, args []string, bad error) error {
	if args[0] == verbProxy && len(args) < 3 || slices.ContainsFunc(args[2:], func(f string) bool { return !recipe.ValidStackFile(f) }) {
		return bad
	}
	return commitProxyRoutes(ctx, args[1], args[2:], args[0] == verbUnproxy)
}

func isProxyVerb(argv []string) bool {
	return len(argv) > 2 && (argv[1] == verbProxy || argv[1] == verbUnproxy)
}
