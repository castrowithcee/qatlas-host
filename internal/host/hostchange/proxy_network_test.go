package hostchange

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

func TestRemoveProxyTakesTheNetworkAwayAndUndoStartsItAgain(t *testing.T) {
	w, f, e := newSwitchWorld(t)
	plan, err := w.runner.Registry.Preview(ActionRecipeRemove, []string{recipe.TraefikRecipeName})
	if err != nil || !strings.Contains(plan.Sentence, "docker compose down") || !strings.Contains(plan.Sentence, "no -v") {
		t.Fatalf("the preview does not name the network: %v %q", err, plan.Sentence)
	}
	if got := commandsText(plan.Commands); !strings.Contains(got, "traefik down --remove-orphans") {
		t.Errorf("the preview commands lack the down: %s", got)
	}
	deployed := len(f.deployed)
	res := w.mustApply(ActionRecipeRemove, recipe.TraefikRecipeName)
	if len(e.docker) != 1 || !strings.HasSuffix(e.docker[0], "/traefik down --remove-orphans") {
		t.Fatalf("docker %v", e.docker)
	}
	checkDownBeforeFiles(t, w.calls)
	if w.file("srv/stacks/traefik/compose.yaml") != "" || w.file("srv/stacks/traefik/dynamic/qhost-app.example.org.yml") == "" {
		t.Error("the files of the recipe stay or the data goes")
	}
	undo, err := w.runner.Undo(context.Background(), res.Entry.ID)
	if err != nil || undo.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, undo.Entry)
	}
	if w.file("srv/stacks/traefik/compose.yaml") == "" {
		t.Error("the compose file is not back")
	}
	if got := f.deployed[deployed:]; len(got) != 1 || got[0] != "traefik" {
		t.Errorf("the undo started %v, want a run of traefik", got)
	}
}

// checkDownBeforeFiles says 'docker compose down' runs while the compose file of the stack is still there.
func checkDownBeforeFiles(t *testing.T, calls []string) {
	t.Helper()
	down, files := -1, -1
	for i, c := range calls {
		if strings.Contains(c, "down --remove-orphans") {
			down = i
		}
		if strings.Contains(c, "file-remove") && files < 0 {
			files = i
		}
	}
	if down < 0 || files < 0 || down > files {
		t.Errorf("the compose file goes before the down reads it: down %d, files %d in %q", down, files, calls)
	}
}

func commandsText(cmds []Command) string {
	var out []string
	for _, c := range cmds {
		out = append(out, strings.Join(c.Argv, " "))
	}
	return strings.Join(out, "\n")
}

func TestInstallProxyRemovesTheNetworkOfTheRemovedOne(t *testing.T) {
	w, _, e := newSwitchWorld(t)
	w.mustApply(ActionRecipeRemove, recipe.TraefikRecipeName)
	e.docker = nil
	listDockerNetworks = func(context.Context) ([]dockerNetwork, error) {
		return []dockerNetwork{
			{ID: "id-bridge", Name: "bridge", Subnets: []string{"172.17.0.0/16"}},
			{ID: "id-left", Name: "traefik_default", Project: "traefik", Key: "default", Subnets: []string{routes.ProxySubnet}},
		}, nil
	}
	w.mustApply(ActionRecipeInstall, recipe.CaddyRecipeName)
	if len(e.docker) != 1 || e.docker[0] != "docker network rm -- id-left" {
		t.Fatalf("docker %v", e.docker)
	}
}

// A proxy that comes back with the files of its last run gets no run from the commit alone, so the install starts one.
func TestInstallProxyAfterTheRemovalOfTheOtherStartsARun(t *testing.T) {
	w, f, _ := newSwitchWorld(t)
	w.mustApply(ActionProxySwitch, recipe.CaddyRecipeName)
	w.mustApply(ActionProxySwitch, recipe.TraefikRecipeName)
	w.mustApply(ActionRecipeRemove, recipe.TraefikRecipeName)
	f.deployed = nil
	plan, err := w.runner.Registry.Preview(ActionRecipeInstall, []string{recipe.CaddyRecipeName})
	if err != nil || !strings.Contains(commandsText(plan.Commands), stepRouteApply+" start caddy") {
		t.Fatalf("the preview does not start caddy: %v %s", err, commandsText(plan.Commands))
	}
	w.mustApply(ActionRecipeInstall, recipe.CaddyRecipeName)
	if len(f.deployed) != 1 || f.deployed[0] != recipe.CaddyRecipeName {
		t.Errorf("runs after the install: %v, want one of caddy", f.deployed)
	}
}

func TestInstallProxyKeepsANetworkThatIsNotQhostsToRemove(t *testing.T) {
	left := dockerNetwork{ID: "id-left", Name: "traefik_default", Project: "traefik", Key: "default", Subnets: []string{routes.ProxySubnet}}
	busy := left
	busy.Containers = 1
	foreign := dockerNetwork{ID: "id-x", Name: "lab", Project: "lab", Key: "default", Subnets: []string{"10.213.42.0/25"}}
	own := dockerNetwork{ID: "id-own", Name: "caddy_default", Project: "caddy", Key: "default", Subnets: []string{routes.ProxySubnet}, Containers: 2}
	for what, tc := range map[string]struct {
		net  dockerNetwork
		fail string
	}{
		"containers":  {busy, "still has 1 container"},
		"foreign":     {foreign, "qhost did not make it"},
		"its own one": {own, ""},
	} {
		w, _, e := newSwitchWorld(t)
		w.mustApply(ActionRecipeRemove, recipe.TraefikRecipeName)
		e.docker = nil
		listDockerNetworks = func(context.Context) ([]dockerNetwork, error) { return []dockerNetwork{tc.net}, nil }
		_, err := w.apply(ActionRecipeInstall, recipe.CaddyRecipeName)
		var refused *RefusedError
		switch {
		case tc.fail == "" && err != nil:
			t.Errorf("%s: %v", what, err)
		case tc.fail != "" && (!errors.As(err, &refused) || !strings.Contains(err.Error(), tc.fail)):
			t.Errorf("%s: %v", what, err)
		}
		if len(e.docker) != 0 {
			t.Errorf("%s: docker %v", what, e.docker)
		}
		if tc.fail != "" && w.file("srv/stacks/caddy/compose.yaml") != "" {
			t.Errorf("%s: the stack was written", what)
		}
	}
}
