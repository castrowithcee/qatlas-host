package hostchange

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// restoreRecipeState keeps the recipes of this host below the temporary folder.
func restoreRecipeState(t *testing.T, w *restoreWorld) {
	t.Helper()
	old := recipeStatePath
	recipeStatePath = w.root + "/recipes.json"
	t.Cleanup(func() { recipeStatePath = old })
}

func TestRestoreDockerConfig(t *testing.T) {
	old := `{"data-root": "/srv/docker", "log-driver": "journald"}`
	for _, c := range []struct {
		name, old, here, want string
		fail                  bool
		left                  string
	}{
		{name: "new", old: old, want: RestoreApplied, left: old},
		{name: "here already", old: old, here: old, want: RestorePresent, left: old},
		{name: "other file here", old: old, here: `{"debug": true}`, want: RestoreSkipped, left: `{"debug": true}`},
		{name: "Docker does not start", old: old, fail: true, want: RestoreSkipped},
		{name: "not an object", old: `[1]`, want: RestoreSkipped},
		{name: "open API", old: `{"hosts": ["tcp://0.0.0.0:2375"]}`, want: RestoreSkipped},
		{name: "relative data-root", old: `{"data-root": "x"}`, want: RestoreSkipped},
	} {
		w := newRestoreWorld(t)
		restoreRecipeState(t, w)
		w.snapshot = map[string]string{dockerConfigPath: c.old}
		if c.here != "" {
			w.write(t, dockerConfigPath, c.here)
		}
		w.installed = []string{"docker-ce", "docker-ce-cli", "containerd.io", "docker-buildx-plugin", "docker-compose-plugin"}
		restarts := 0
		restoreRun = func(_ context.Context, argv []string) ([]byte, error) {
			if slices.Contains(argv, "restart") {
				if restarts++; c.fail && restarts == 1 {
					return []byte("failed to start"), errors.New("exit status 1")
				}
			}
			return nil, nil
		}
		plan, err := planBackupRestoreRecipes([]string{"disk", "0123abcd", RestoreDockerConfig}, nil)
		if err != nil {
			t.Fatal(err)
		}
		out, err := runRestoreRecipesStep(context.Background(), plan.Commands[0])
		if err != nil {
			t.Fatal(err)
		}
		if got := ParseRestoreOutcomes(out); len(got) != 1 || got[0].Status != c.want {
			t.Errorf("%s: %+v, want %s", c.name, got, c.want)
		}
		if left, _ := hostFile(dockerConfigPath); string(left) != c.left {
			t.Errorf("%s: the file holds %q, want %q", c.name, left, c.left)
		}
	}
}

func TestCheckRestoreRecipes(t *testing.T) {
	w := newRestoreWorld(t)
	restoreRecipeState(t, w)
	st := recipe.NewState()
	for n, settings := range map[string]map[string]string{
		recipes.DockerRecipeName: nil, recipes.WireGuardRecipeName: nil, "unheard-of": nil, "tmux": nil,
		recipes.Fail2banRecipeName: {"maxretry": "7"},
	} {
		st.Recipes[n] = recipe.Entry{Origin: recipe.OriginInstalled, Settings: settings}
	}
	data, err := st.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	w.snapshot = map[string]string{recipe.StatePath: string(data)}
	w.installed = []string{"tmux"}
	found, err := CheckRestoreRecipes(context.Background(), "disk", "0123abcd")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range found.Recipes {
		got[c.Name] = c.Status
		if c.Name == recipes.Fail2banRecipeName && !slices.Contains(c.Settings, "maxretry=7") {
			t.Errorf("settings %q", c.Settings)
		}
	}
	want := map[string]string{recipes.DockerRecipeName: "", recipes.Fail2banRecipeName: "", recipes.WireGuardRecipeName: RestoreSkipped,
		"unheard-of": RestoreSkipped, "tmux": RestorePresent}
	for n, s := range want {
		if got[n] != s {
			t.Errorf("%s: %q, want %q", n, got[n], s)
		}
	}
	if found.Recipes[0].Name != recipes.DockerRecipeName {
		t.Errorf("Docker is not first: %+v", found.Recipes)
	}
}

func TestRestoreRecipesStepInstallsAsOwnChanges(t *testing.T) {
	w := newRecipeWorld(t)
	r := newRestoreWorld(t)
	st := recipe.NewState()
	st.Recipes[w.recipe.Name] = recipe.Entry{Origin: recipe.OriginInstalled}
	data, _ := st.Marshal()
	r.snapshot = map[string]string{recipe.StatePath: string(data)}
	oldRecipes := restoreRecipes
	t.Cleanup(func() { restoreRecipes = oldRecipes })
	restoreRecipes = func() *recipe.Registry {
		reg, err := recipe.NewRegistry(w.recipe)
		if err != nil {
			t.Fatal(err)
		}
		return reg
	}
	plan, err := planBackupRestoreRecipes([]string{"disk", "0123abcd", RestoreRecipePrefix + w.recipe.Name}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Without a run there is nothing to install within: the outcome says so and the step goes on.
	out, err := runRestoreRecipesStep(context.Background(), plan.Commands[0])
	if got := ParseRestoreOutcomes(out); err != nil || len(got) != 1 || got[0].Status != RestoreSkipped || !strings.Contains(got[0].Reason, ActionRecipeInstall) {
		t.Errorf("%v %+v", err, got)
	}
}
