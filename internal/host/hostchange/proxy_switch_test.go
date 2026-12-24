package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// switchExec runs the built-in steps of the routes and records the commands of Docker; the rest is the fake host.
type switchExec struct {
	w      *recipeWorld
	docker []string
}

func (e *switchExec) Run(ctx context.Context, c Command) ([]byte, error) {
	switch {
	case c.Builtin && routeSteps[c.Argv[0]]:
		e.w.calls = append(e.w.calls, c.Display())
		return nil, runRouteStep(c)
	case !c.Builtin && c.Argv[0] == "docker":
		e.w.calls = append(e.w.calls, c.Display())
		e.docker = append(e.docker, strings.Join(c.Argv, " "))
		return nil, nil
	}
	return e.w.Run(ctx, c)
}

// newSwitchWorld has the real recipes of both proxies, a stack with a route to it and Traefik installed.
func newSwitchWorld(t *testing.T) (*recipeWorld, *fakeStacks, *switchExec) {
	t.Helper()
	w, f := newStackWorld(t)
	reg := proxyRegistry(t)
	r := NewRegistry()
	if err := RegisterRecipeActions(r, RecipeHost{Env: w.env, Services: hostservices.Reader{Exec: w.sd.show}, Recipes: reg}); err != nil {
		t.Fatal(err)
	}
	if err := RegisterRouteActions(r); err != nil {
		t.Fatal(err)
	}
	w.runner.Registry = r
	e := &switchExec{w: w}
	w.runner.Exec = e
	oldGw := routeGateway
	t.Cleanup(func() { routeGateway = oldGw })
	w.mustApply(ActionRecipeInstall, recipe.TraefikRecipeName)
	w.mustApply(ActionRouteAdd, "app.example.org", "acme", "stack", "shop", "web", "8080")
	return w, f, e
}

func TestSwitchProxyMovesTheRoutesToCaddyAndBack(t *testing.T) {
	w, f, e := newSwitchWorld(t)
	f.deployed = nil
	list := w.file("srv/stacks/" + routeListRel)
	res := w.mustApply(ActionProxySwitch, recipe.CaddyRecipeName)
	if !res.Entry.Reversible {
		t.Error("the switch cannot be undone")
	}
	checkSwitchedToCaddy(t, w, list)
	st := w.state()
	if _, ok := st.Recipes[recipe.TraefikRecipeName]; ok || st.Recipes[recipe.CaddyRecipeName].Origin != recipe.OriginInstalled {
		t.Errorf("state %+v", st.Recipes)
	}
	if len(e.docker) != 1 || !strings.HasSuffix(e.docker[0], "/traefik down --remove-orphans") || len(f.stopped) != 1 || f.stopped[0] != "traefik" {
		t.Errorf("docker %v stopped %v", e.docker, f.stopped)
	}
	last := strings.Join(f.commits[len(f.commits)-1], " ")
	if !strings.Contains(last, "caddy/compose.yaml") || !strings.Contains(last, "caddy/routes/qhost-app.example.org.caddy") {
		t.Errorf("the stack and its routes are not committed together: %v", last)
	}
	checkDownBeforeNewFiles(t, w)
	w.mustApply(ActionProxySwitch, recipe.TraefikRecipeName)
	if w.file("srv/stacks/traefik/compose.yaml") == "" || w.file("srv/stacks/caddy/compose.yaml") != "" ||
		!strings.Contains(w.file("srv/stacks/traefik/dynamic/qhost-app.example.org.yml"), "http://web.shop.qhost:8080") {
		t.Error("the switch back does not leave Traefik with its route")
	}
	if _, ok := w.state().Recipes[recipe.CaddyRecipeName]; ok {
		t.Error("Caddy is still in the state")
	}
	// The install of Traefik comes first; each switch confirms the stack it removes and then the one it brings.
	const want = "caddy traefik, confirmed traefik traefik caddy caddy traefik"
	if got := strings.Join(f.deployed, " ") + ", confirmed " + strings.Join(f.confirmed, " "); got != want {
		t.Errorf("runs after the commits: %q, want the target of each switch: %q", got, want)
	}
}

// checkDownBeforeNewFiles says the old proxy is gone before the new stack is written, so the ports are never taken twice.
func checkDownBeforeNewFiles(t *testing.T, w *recipeWorld) {
	t.Helper()
	down, files := -1, -1
	for i, c := range w.calls {
		if strings.Contains(c, "down --remove-orphans") {
			down = i
		}
		if strings.Contains(c, "caddy/compose.yaml") && files < 0 {
			files = i
		}
	}
	if down < 0 || files < 0 || down > files {
		t.Errorf("order of the commands: down %d, new files %d", down, files)
	}
}

// checkSwitchedToCaddy checks the files after the switch: Caddy has its stack, its route and its join, Traefik only its data.
func checkSwitchedToCaddy(t *testing.T, w *recipeWorld, list string) {
	t.Helper()
	const root = "srv/stacks/"
	if w.file(root+"caddy/compose.yaml") == "" || w.file(root+"traefik/compose.yaml") != "" {
		t.Fatal("the stacks are not swapped")
	}
	if route := w.file(root + "caddy/routes/qhost-app.example.org.caddy"); !strings.Contains(route, "reverse_proxy http://web.shop.qhost:8080") {
		t.Errorf("the route file:\n%s", route)
	}
	if !strings.Contains(w.file(root+"caddy/compose.override.yaml"), "qhost-proxy-shop") {
		t.Error("the new proxy does not join the network of the stack")
	}
	if w.file(root+routeListRel) != list {
		t.Error("the list of routes changed")
	}
	if w.file(root+"traefik/dynamic/qhost-app.example.org.yml") != "" || w.file(root+"traefik/compose.override.yaml") != "" {
		t.Error("the old proxy keeps files of the routes")
	}
}

func TestSwitchProxyRefusals(t *testing.T) {
	w, _, _ := newSwitchWorld(t)
	for what, args := range map[string][]string{
		"the same proxy": {ActionProxySwitch, "traefik"},
		"no proxy":       {ActionProxySwitch, "tmux"},
		"no argument":    {ActionProxySwitch},
	} {
		if err := mustFail(w.apply(args[0], args[1:]...)); err == nil {
			t.Errorf("%s was accepted", what)
		}
	}
	err := mustFail(w.apply(ActionRecipeInstall, recipe.CaddyRecipeName))
	var refused *RefusedError
	if !errors.As(err, &refused) || !strings.Contains(err.Error(), "qhost software switch caddy") {
		t.Fatalf("a second proxy was not refused with the way to switch: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(w.root, "srv/stacks/caddy")); statErr == nil {
		t.Error("the stack of the second proxy was made")
	}
}

func TestSwitchProxyWithoutALedProxyPointsToInstall(t *testing.T) {
	w, _ := newStackWorld(t)
	reg := proxyRegistry(t)
	r := NewRegistry()
	if err := RegisterRecipeActions(r, RecipeHost{Env: w.env, Services: hostservices.Reader{Exec: w.sd.show}, Recipes: reg}); err != nil {
		t.Fatal(err)
	}
	w.runner.Registry = r
	err := mustFail(w.apply(ActionProxySwitch, "caddy"))
	if err == nil || !strings.Contains(err.Error(), "software install caddy") {
		t.Fatalf("%v", err)
	}
}

func TestSwitchProxyUndoPutsTheOldStackBack(t *testing.T) {
	w, _, _ := newSwitchWorld(t)
	res := w.mustApply(ActionProxySwitch, recipe.CaddyRecipeName)
	undo, err := w.runner.Undo(context.Background(), res.Entry.ID)
	if err != nil || undo.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, undo.Entry)
	}
	if w.file("srv/stacks/traefik/compose.yaml") == "" || w.file("srv/stacks/caddy/compose.yaml") != "" {
		t.Error("the stacks are not as before")
	}
	if _, ok := w.state().Recipes[recipe.TraefikRecipeName]; !ok {
		t.Error("Traefik is not led again")
	}
}

// mustFail returns the error of an action that was refused, or an error if it was applied.
func mustFail(res Result, err error) error {
	if err == nil && res.Entry.Result == ResultApplied {
		return nil
	}
	return err
}

// proxyRegistry has the real recipes of the two proxies only.
func proxyRegistry(t *testing.T) *recipe.Registry {
	t.Helper()
	reg, err := recipe.NewRegistry(recipes.TraefikRecipe(), recipes.CaddyRecipe())
	if err != nil {
		t.Fatal(err)
	}
	return reg
}
