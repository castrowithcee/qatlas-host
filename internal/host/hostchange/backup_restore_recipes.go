package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// ActionBackupRestoreRecipes installs the recipes qhost led on the old server, with their settings in the snapshot, and
// gives Docker the daemon.json of the old server: <target> <snapshot> [recipe:<name>]... [docker:daemon.json]
const ActionBackupRestoreRecipes = "backup.restore-recipes"

// The entries of the step.
const (
	RestoreRecipePrefix = "recipe:"
	RestoreDockerConfig = "docker:daemon.json"
)

const stepRestoreRecipes = "backup-restore-recipes"

// restoreRecipes are the recipes of this build; tests replace them.
var restoreRecipes = recipes.Default

// RecipeCheck says what a restore does with one recipe of the old server: Status is empty when it is to be installed,
// else RestorePresent or RestoreSkipped with the Reason.
type RecipeCheck struct {
	Name, Status, Reason string
	// Settings are the settings of the old server that the install gets, as key=value; a secret is never among them.
	Settings []string
	// Note says what is left to do after the install.
	Note string
}

// RecipeChecks is what a restore finds for the recipes of a snapshot.
type RecipeChecks struct {
	// Recipes are the recipes of the recipes.json of the snapshot, Docker first.
	Recipes []RecipeCheck
	// Problem is why that file cannot be read, empty when it can or the snapshot has none.
	Problem string
	// Docker is nil when the snapshot holds no daemon.json.
	Docker *DockerConfigCheck
}

// CheckRestoreRecipes reads the recipes and the daemon.json of Docker out of a snapshot of a backup target and says what
// a restore does with each on this host. Both are foreign input. It decrypts the key of the target, so only root may
// call it, and it changes nothing.
func CheckRestoreRecipes(ctx context.Context, target, snapshot string) (RecipeChecks, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreRecipes, []string{target, snapshot})
	if err != nil {
		return RecipeChecks{}, err
	}
	var out RecipeChecks
	state, problem, err := snapshotRecipes(ctx, name, t, snapshot)
	if err != nil {
		return out, err
	}
	out.Problem = problem
	for _, n := range recipeOrder(state) {
		c, err := checkRecipe(ctx, n, state)
		if err != nil {
			return out, err
		}
		out.Recipes = append(out.Recipes, c)
	}
	out.Docker, err = checkDockerConfig(ctx, name, t, snapshot)
	return out, err
}

func snapshotRecipes(ctx context.Context, name string, t backuptarget.Target, snapshot string) (recipe.State, string, error) {
	data, ok, err := snapshotFile(ctx, name, t, snapshot, recipe.StatePath)
	if err != nil || !ok {
		return recipe.NewState(), "", err
	}
	st, err := recipe.ParseState(data)
	if err != nil {
		return recipe.NewState(), "the recipes.json of the snapshot cannot be read by this version of Qatlas Host", nil
	}
	return st, "", nil
}

// recipeOrder are the names of the state, Docker first because the stacks of other recipes need it.
func recipeOrder(st recipe.State) []string {
	var names []string
	for n := range st.Recipes {
		names = append(names, n)
	}
	slices.SortFunc(names, func(a, b string) int {
		switch {
		case a == recipes.DockerRecipeName:
			return -1
		case b == recipes.DockerRecipeName:
			return 1
		}
		return strings.Compare(a, b)
	})
	return names
}

// detectHere is what this host has of the recipe.
func detectHere(ctx context.Context, rec recipe.Recipe) (recipe.Detection, error) {
	st, err := readRecipeState()
	if err != nil {
		return recipe.Detection{}, err
	}
	return recipe.Detect(ctx, pkgReader{restoreEnv()}, rec, st)
}

func checkRecipe(ctx context.Context, name string, old recipe.State) (RecipeCheck, error) {
	c := RecipeCheck{Name: name, Status: RestoreSkipped}
	backend := pkgmgr.BackendName(restoreEnv())
	entry, listed := old.Recipes[name]
	rec, known := restoreRecipes().Get(name)
	switch {
	case !listed:
		c.Reason = "the snapshot holds no settings of it"
		return c, nil
	case !known:
		c.Reason = "this version of Qatlas Host has no recipe of this name"
		return c, nil
	}
	rec = rec.For(backend)
	d, err := detectHere(ctx, rec)
	switch {
	case err != nil:
		return c, err
	case d.Entry != nil && !d.Stale:
		c.Status, c.Reason = RestorePresent, "Qatlas Host leads it here"
	case d.Status == recipe.Foreign:
		c.Status, c.Reason = RestorePresent, "it is installed here without Qatlas Host; 'sudo qhost software take-over "+name+"' hands it over"
	default:
		c.Reason = notBroughtBack(rec, backend)
		if c.Reason == "" {
			c.Settings, c.Reason = oldSettings(rec, entry)
		}
		if c.Reason == "" {
			c.Status, c.Note = "", afterInstall(rec)
		}
	}
	return c, nil
}

// notBroughtBack is why a restore does not install the recipe and what to do instead, empty when it does.
func notBroughtBack(rec recipe.Recipe, backend string) string {
	switch {
	case rec.Name == recipes.WireGuardRecipeName:
		return "it belongs to your VPN, which needs keys and peers: set the hub up with 'sudo qhost vpn hub import <file>' or 'sudo qhost vpn hub setup <dns-name>'"
	case rec.Name == recipe.NetbirdRecipeName:
		return "it joins a private network with a setup key, which is not in the backup: run 'sudo qhost software install netbird --secrets-stdin'"
	case !rec.InstallableOn(backend):
		return "its packages are not in the sources of this system: install it yourself, then run 'sudo qhost software take-over " + rec.Name + "'"
	}
	return ""
}

// oldSettings are the settings of the old server as key=value, without secrets, or why the recipe cannot get them.
func oldSettings(rec recipe.Recipe, entry recipe.Entry) (settings []string, reason string) {
	plain := map[string]string{}
	for k, v := range entry.Settings {
		i := slices.IndexFunc(rec.Settings, func(s recipe.Setting) bool { return s.Key == k })
		if i < 0 {
			return nil, "it has a setting this version of Qatlas Host does not know: run 'sudo qhost software install " + rec.Name + "'"
		}
		if !rec.Settings[i].Secret() {
			plain[k] = v
		}
	}
	values, err := rec.Check(rec.Stored(plain))
	if err == nil {
		err = rec.RequireSecrets(nil)
	}
	if err != nil {
		return nil, err.Error() + ": run 'sudo qhost software install " + rec.Name + "' with it"
	}
	for k, v := range values {
		settings = append(settings, k+"="+v)
	}
	slices.Sort(settings)
	return settings, ""
}

// afterInstall says what is left to do once the recipe is installed.
func afterInstall(rec recipe.Recipe) string {
	switch {
	case rec.Name == recipes.TailscaleRecipeName:
		return "sign this host in with 'sudo tailscale up'"
	case slices.ContainsFunc(rec.Settings, recipe.Setting.Secret):
		return "its secrets are not in the backup: add them with 'sudo qhost software configure " + rec.Name + " --secrets-stdin'"
	}
	return ""
}

// restoreRecipeEntries splits the entries into the names of recipes and the daemon.json of Docker.
func restoreRecipeEntries(args []string) (names []string, docker bool, err error) {
	if len(args) == 0 || len(args) > maxRestoreEntries {
		return nil, false, Argf("name 1 to %d entries", maxRestoreEntries)
	}
	for _, a := range args {
		if a == RestoreDockerConfig {
			docker = true
		} else if n, ok := strings.CutPrefix(a, RestoreRecipePrefix); ok && recipe.NamePattern.MatchString(n) {
			names = append(names, n)
		} else {
			return nil, false, Argf("%q is no entry; name %s<name> or %s", a, RestoreRecipePrefix, RestoreDockerConfig)
		}
	}
	return unique(names), docker, nil
}

func planBackupRestoreRecipes(args []string, _ []byte) (Plan, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreRecipes, args)
	if err != nil {
		return Plan{}, err
	}
	names, docker, err := restoreRecipeEntries(args[2:])
	if err != nil {
		return Plan{}, err
	}
	var what []string
	if len(names) > 0 {
		what = append(what, "install these recipes with the settings of the old server, each as its own change in the journal: "+strings.Join(names, ", "))
	}
	if docker {
		what = append(what, "give Docker the "+dockerConfigPath+" of the old server and restart it, before the recipes that follow Docker. "+
			"A data-root in that file moves the images, containers and volumes of Docker there. A "+dockerConfigPath+" that is here is not "+
			"replaced, and the file is taken back when Docker does not start with it")
	}
	return Plan{
		Sentence: fmt.Sprintf("From the snapshot %s of the backup target %s at %s, %s. A recipe that is here stays as it is, "+
			"and one that fails does not hold back the others.", snapshot, name, t.Repository(), strings.Join(what, ". Then ")),
		Commands:      []Command{{Argv: append([]string{stepRestoreRecipes, name, snapshot}, args[2:]...), Builtin: true}},
		NotReversible: "undo each installed recipe by its own journal entry; the file of Docker is not taken back",
		Live:          true,
		Capture:       func(context.Context) (json.RawMessage, error) { return nil, requireListedTarget(name) },
	}, nil
}

// runRestoreRecipesStep installs Docker, gives it its daemon.json and installs the other recipes; each entry gets its
// outcome.
func runRestoreRecipesStep(ctx context.Context, c Command) ([]byte, error) {
	if len(c.Argv) < 4 {
		return nil, fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	}
	name, t, snapshot, err := restoreSource(ActionBackupRestoreRecipes, c.Argv[1:3])
	if err != nil {
		return nil, err
	}
	names, docker, err := restoreRecipeEntries(c.Argv[3:])
	if err != nil {
		return nil, err
	}
	state, problem, err := snapshotRecipes(ctx, name, t, snapshot)
	if err != nil {
		return nil, err
	}
	var out []RestoreOutcome
	install := func(n string) error {
		o, err := restoreRecipe(ctx, n, state, problem)
		if err == nil {
			out = append(out, o)
		}
		return err
	}
	if slices.Contains(names, recipes.DockerRecipeName) {
		if err := install(recipes.DockerRecipeName); err != nil {
			return formatOutcomes(out), err
		}
	}
	if docker {
		o, err := restoreDockerConfig(ctx, name, t, snapshot)
		if err != nil {
			return formatOutcomes(out), err
		}
		out = append(out, o)
	}
	for _, n := range names {
		if n == recipes.DockerRecipeName {
			continue
		}
		if err := install(n); err != nil {
			return formatOutcomes(out), err
		}
	}
	return formatOutcomes(out), nil
}

// restoreRecipe installs one recipe as its own change, which takes itself back when it fails.
func restoreRecipe(ctx context.Context, name string, state recipe.State, problem string) (RestoreOutcome, error) {
	o := RestoreOutcome{ID: RestoreRecipePrefix + name}
	check, err := checkRecipe(ctx, name, state)
	if err != nil {
		return o, err
	}
	o.Status, o.Reason = check.Status, check.Reason
	if problem != "" {
		o.Reason = problem
	}
	if o.Status != "" {
		return o, nil
	}
	o.Status, o.Reason = RestoreApplied, check.Note
	if err := applyWithin(ctx, ActionRecipeInstall, append([]string{name}, check.Settings...)...); err != nil {
		o.Status, o.Reason = RestoreSkipped, "not installed, see 'sudo qhost software install "+name+"': "+err.Error()
	}
	return o, nil
}
