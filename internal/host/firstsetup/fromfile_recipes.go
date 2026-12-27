package firstsetup

import (
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// StepRecipes is the step of every recipe of a setup file but those that ban addresses, which are StepBans. The guided
// setup does not offer it.
const StepRecipes Step = "recipes"

// banRecipes settle the step for banning addresses.
var banRecipes = []string{BanRecipe, recipes.CrowdSecRecipeName}

// recipes plans the recipes of the file: one that is missing is installed, a tool that is there without qhost is taken
// over and one that qhost leads stays. Docker comes first and container recipes last, because they need it. All of them
// come before the ports of the firewall, whose list needs the deploy service that a container recipe sets up.
func (b *fileBuilder) recipes() {
	if b.v.Recipes == nil {
		return
	}
	reg := recipes.Default().For(b.s.Backend)
	names := orderRecipes(reg, b.v.Recipes)
	if slices.ContainsFunc(names, func(n string) bool { return slices.Contains(banRecipes, n) }) {
		b.covered[StepBans] = true
	}
	changes, err := b.planRecipes(reg, names)
	if err != nil {
		b.set(EntryResult{Name: "recipes", Status: EntryNoFit, Reason: err.Error()})
		return
	}
	runs, open := false, []string{}
	for _, c := range changes {
		if c.Open != "" {
			open = append(open, c.Recipe+": "+c.Open)
			continue
		}
		runs = true
	}
	for _, reason := range open {
		b.openEntry("recipes", reason, wayAllRecipes)
	}
	r := EntryResult{Name: "recipes", Status: EntryDone}
	switch {
	case runs:
		r.Status = EntryRuns
	case len(open) > 0:
		r.Status, r.Reason, r.Way = EntryElsewhere, strings.Join(open, "; "), wayAllRecipes
	}
	b.set(r)
}

// RecipeChange is what one wanted recipe still needs: the action, or why there is none.
type RecipeChange struct {
	Recipe string
	// TakeOver says the tool is there without qhost.
	TakeOver bool
	Action   Action
	Open     string
}

// PlanRecipes plans the named recipes on a host in state s as the setup from a file does, Docker first and container
// recipes last. A recipe that qhost leads needs nothing and is not listed. An unknown name is an error.
func (s State) PlanRecipes(names []string) ([]RecipeChange, error) {
	reg := recipes.Default().For(s.Backend)
	for _, n := range names {
		if _, ok := reg.Get(n); !ok {
			return nil, reg.Unknown(n)
		}
	}
	b := &fileBuilder{s: s}
	return b.planRecipes(reg, orderRecipes(reg, names))
}

// planRecipes lists the changes of the ordered names and collects their actions in b.acts.
func (b *fileBuilder) planRecipes(reg *recipe.Registry, names []string) ([]RecipeChange, error) {
	members, err := recipe.Members(reg, b.findRecipe, names)
	if err != nil {
		return nil, err
	}
	var out []RecipeChange
	for _, m := range members {
		rec, _ := reg.Get(m.Recipe)
		if m.Do == recipe.DoKeep {
			continue
		}
		reason, act := b.recipeOpen(reg, rec, m.Do), b.recipeAction(rec, m.Do)
		if reason == "" && b.in.Refusal != nil {
			reason = b.in.Refusal(act.ID, act.Args)
		}
		c := RecipeChange{Recipe: m.Recipe, TakeOver: m.Do == recipe.DoTakeOver, Open: reason}
		if reason == "" {
			c.Action = act
			b.acts = append(b.acts, act)
		}
		out = append(out, c)
	}
	return out, nil
}

// orderRecipes returns the names once each: Docker, the packages and the containers, otherwise as the file has them.
func orderRecipes(reg *recipe.Registry, names []string) []string {
	var docker, packages, containers []string
	for _, n := range names {
		rec, _ := reg.Get(n)
		_, container := rec.Stack()
		switch {
		case slices.Contains(slices.Concat(docker, packages, containers), n):
		case n == recipes.DockerRecipeName:
			docker = append(docker, n)
		case container:
			containers = append(containers, n)
		default:
			packages = append(packages, n)
		}
	}
	return slices.Concat(docker, packages, containers)
}

// findRecipe answers from what the state holds of the host. Without a finding the running ban tool counts as there.
func (b *fileBuilder) findRecipe(rec recipe.Recipe) (recipe.Detection, error) {
	d, ok := b.s.Recipes[rec.Name]
	if !ok && b.s.BanTool == rec.Name {
		return recipe.Detection{Entry: &recipe.Entry{}}, nil
	}
	if !ok {
		d.Status = recipe.Missing
	}
	return d, nil
}

// recipeOpen says why a recipe stays open: the action would refuse it here, or it needs an answer the file cannot hold.
func (b *fileBuilder) recipeOpen(reg *recipe.Registry, rec recipe.Recipe, do recipe.Do) string {
	_, container := rec.Stack()
	if do == recipe.DoTakeOver {
		if container {
			return "it is there and not led by qhost; move it away first"
		}
		return problem(rec.Check(nil))
	}
	if !b.s.Bans {
		return "this host has no package manager qhost installs with"
	}
	if b.s.Backend != "" && !rec.InstallableOn(b.s.Backend) {
		return "it is not in the package sources of this system"
	}
	if p := problem(rec.Check(nil)); p != "" {
		return p
	}
	if err := rec.RequireSecrets(nil); err != nil {
		return err.Error()
	}
	if !container {
		return ""
	}
	if other := b.otherProxy(reg, rec.Name); other != "" {
		return fmt.Sprintf("%s is the reverse proxy already, and only one can run", other)
	}
	if !b.hasDocker(reg) {
		return "it needs Docker; add the recipe " + recipes.DockerRecipeName
	}
	return ""
}

func problem(_ map[string]string, err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}

// otherProxy is the reverse proxy other than name that qhost leads or that this file installs, "" when there is none.
func (b *fileBuilder) otherProxy(reg *recipe.Registry, name string) string {
	proxies := []string{recipe.TraefikRecipeName, recipe.CaddyRecipeName}
	if !slices.Contains(proxies, name) {
		return ""
	}
	for _, p := range proxies {
		if p != name && (b.willRun(p) || b.recipeLed(reg, p)) {
			return p
		}
	}
	return ""
}

// hasDocker says Docker is on the host or comes with this file.
func (b *fileBuilder) hasDocker(reg *recipe.Registry) bool {
	rec, _ := reg.Get(recipes.DockerRecipeName)
	d, _ := b.findRecipe(rec)
	return b.willRun(rec.Name) || d.Status != recipe.Missing && !d.Stale
}

func (b *fileBuilder) recipeLed(reg *recipe.Registry, name string) bool {
	rec, _ := reg.Get(name)
	d, _ := b.findRecipe(rec)
	return d.Entry != nil && !d.Stale
}

func (b *fileBuilder) willRun(name string) bool {
	return slices.ContainsFunc(b.acts, func(a Action) bool { return isRecipeAction(a) && a.Args[0] == name })
}

func isRecipeAction(a Action) bool {
	return a.ID == hostchange.ActionRecipeInstall || a.ID == hostchange.ActionRecipeTakeOver
}

func (b *fileBuilder) recipeAction(rec recipe.Recipe, do recipe.Do) Action {
	a := Action{Step: StepRecipes, ID: hostchange.ActionRecipeInstall, Args: []string{rec.Name}}
	if slices.Contains(banRecipes, rec.Name) {
		a.Step = StepBans
	}
	if do == recipe.DoTakeOver {
		a.ID = hostchange.ActionRecipeTakeOver
		return a
	}
	if _, container := rec.Stack(); container && (b.s.NoDeploy || b.in.NoPortList) && !b.deployComes() {
		a.Args = append(a.Args, hostchange.OptionEnableDeploy)
	}
	return a
}

// deployComes says a recipe of this file sets up the deploy service.
func (b *fileBuilder) deployComes() bool {
	return slices.ContainsFunc(b.acts, func(a Action) bool {
		return isRecipeAction(a) && slices.Contains(a.Args, hostchange.OptionEnableDeploy)
	})
}
