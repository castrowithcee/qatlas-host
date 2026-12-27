package hostchange

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// The recipe actions install, set up, remove and take over a tool from a recipe (internal/software/recipe).
// Every one runs the blocks of the recipe as parts of a single action, with one journal entry that the undo
// reverses. The first argument is the recipe name. Install, configure and take-over then take the settings as
// key=value arguments; a secret setting is never an argument, it lives in the vault. Install, configure and remove also
// take OptionReplaceChanged for a file that was changed by hand.
const (
	ActionRecipeInstall   = "recipe.install"
	ActionRecipeConfigure = "recipe.configure"
	ActionRecipeRemove    = "recipe.remove"
	ActionRecipeTakeOver  = "recipe.take-over"
)

// RecipeHost is what the recipe actions read from the host and which recipes they know.
type RecipeHost struct {
	Env      pkgmgr.Env
	Services hostservices.Reader
	Recipes  *recipe.Registry
}

// RegisterRecipeActions adds the recipe actions for the recipes of h.
func RegisterRecipeActions(r *Registry, h RecipeHost) error {
	a := recipeActions{env: h.Env, rd: h.Services, recipes: h.Recipes}
	for _, d := range []struct {
		id   string
		plan func([]string) (Plan, error)
	}{
		{ActionRecipeInstall, a.planInstall},
		{ActionRecipeConfigure, a.planConfigure},
		{ActionRecipeCorrect, a.planCorrect},
		{ActionRecipeRemove, a.planRemove},
		{ActionRecipeTakeOver, a.planTakeOver},
		{ActionProxySwitch, a.planSwitchProxy},
	} {
		if err := r.Register(Definition{ID: d.id,
			Plan:    func(args []string, _ []byte) (Plan, error) { return d.plan(args) },
			Inverse: a.inverseParts, CutOff: cutOff(a.cutOffParts)}); err != nil {
			return err
		}
	}
	return nil
}

type recipeActions struct {
	env     pkgmgr.Env
	rd      hostservices.Reader
	recipes *recipe.Registry
}

// pkgReader lets the detection of the recipe package read through the package manager of the host.
type pkgReader struct{ env pkgmgr.Env }

func (p pkgReader) Installed(ctx context.Context, names []string) (map[string]string, error) {
	return pkgmgr.Installed(ctx, p.env, names)
}

// parse reads the arguments: the recipe, then the checked settings; with noSettings the recipe alone.
func (a recipeActions) parse(id string, args []string, noSettings bool) (recipe.Recipe, map[string]string, error) {
	if len(args) == 0 {
		return recipe.Recipe{}, nil, Argf("%s needs the name of a recipe", id)
	}
	rec, ok := a.recipes.Get(args[0])
	if !ok {
		return recipe.Recipe{}, nil, Argf("%v", a.recipes.Unknown(args[0]))
	}
	rec = rec.For(pkgmgr.BackendName(a.env))
	if noSettings {
		if len(args) > 1 {
			return recipe.Recipe{}, nil, Argf("%s takes the recipe name only", id)
		}
		return rec, nil, nil
	}
	given := map[string]string{}
	secret := map[string]bool{}
	for _, s := range rec.Settings {
		secret[s.Key] = s.Secret()
	}
	for _, kv := range args[1:] {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			return recipe.Recipe{}, nil, Argf("a setting is given as key=value")
		}
		if _, dup := given[k]; dup {
			return recipe.Recipe{}, nil, Argf("the setting %s is given twice", k)
		}
		if secret[k] {
			return recipe.Recipe{}, nil, Argf("the setting %s is secret and is stored in the vault, never passed as an argument", k)
		}
		given[k] = v
	}
	if id == ActionRecipeConfigure {
		if err := keepOlder(rec, given); err != nil {
			return recipe.Recipe{}, nil, err
		}
	}
	values, err := rec.Check(given)
	if err != nil {
		return recipe.Recipe{}, nil, Argf("%v", err)
	}
	return rec, values, nil
}

// keepOlder gives each setting with an Older that is not named the value the installation has.
func keepOlder(rec recipe.Recipe, given map[string]string) error {
	for _, s := range rec.Settings {
		if _, named := given[s.Key]; named || s.Older == "" {
			continue
		}
		st, err := readRecipeState()
		if err != nil {
			return err
		}
		given[s.Key] = rec.Stored(st.Recipes[rec.Name].Settings)[s.Key]
	}
	return nil
}

// guard reads the state file and the detection of the recipe, keeps the entry in run and lets want refuse.
func (a recipeActions) guard(rec recipe.Recipe, run *recipeRun, want func(recipe.Detection) error) func(context.Context) error {
	return func(ctx context.Context) error {
		st, err := readRecipeState()
		if err != nil {
			return err
		}
		d, err := recipe.Detect(ctx, pkgReader{a.env}, rec, st)
		if err != nil {
			return fmt.Errorf("read the installed packages: %w", err)
		}
		run.entry = d.Entry
		return want(d)
	}
}

func (a recipeActions) planInstall(args []string) (Plan, error) {
	args, enable := cutEnableDeploy(args)
	rec, values, files, err := a.parseFiles(ActionRecipeInstall, args, false)
	if err != nil {
		return Plan{}, err
	}
	files.install = true
	if _, container := rec.Stack(); enable && !container {
		return Plan{}, Argf("%s is for container recipes only; %s is no container", OptionEnableDeploy, rec.Name)
	}
	if p, ok, err := a.planRelease(ActionRecipeInstall, rec, values); ok {
		return p, err
	}
	if be := pkgmgr.BackendName(a.env); be != "" && !rec.InstallableOn(be) {
		return Plan{}, Refusef("%s cannot be installed on this system: its package is not in the package sources of this system "+
			"(on RHEL, Rocky Linux and AlmaLinux it is only in EPEL, which qhost does not set up). "+
			"Install it yourself, then take it over with qhost software take-over %s", rec.Name, rec.Name)
	}
	run := &recipeRun{enableDeploy: enable}
	var parts []recipePart
	wroteFile := false
	for _, s := range rec.Steps {
		ps, err := a.installParts(rec, s, values, run, files)
		if err != nil {
			return Plan{}, err
		}
		parts = append(parts, ps...)
		switch st := s.(type) {
		case recipe.File:
			wroteFile = true
		case recipe.Service:
			// A package may start its service while it installs, and enable --now leaves a running one as it is.
			if wroteFile {
				parts = append(parts, restartPart(st.Unit))
			}
		}
	}
	state, err := statePlan(stateSet, rec.Name, versionPackage(rec), func(ctx context.Context) recipeStateInput {
		return recipeStateInput{Origin: recipe.OriginInstalled, Packages: run.installed, Journal: EntryID(ctx), Settings: values, Revision: rec.Revision, Files: files.marks()}
	})
	if err != nil {
		return Plan{}, err
	}
	parts = append(parts, recipePart{partState, state})
	guard := files.checked(a.guard(rec, run, wantInstallable(rec)))
	return composePlan(describe(rec, "Install", values, a.clashTail(rec), parts), guard, parts), nil
}

// wantInstallable refuses an install of a recipe that qhost leads, that is there without qhost, or of a second reverse proxy.
func wantInstallable(rec recipe.Recipe) func(recipe.Detection) error {
	return func(d recipe.Detection) error {
		if d.Entry != nil && !d.Stale {
			return Refusef("%s is led by qhost already", rec.Name)
		}
		if err := refuseSecondProxyNow(rec); err != nil {
			return err
		}
		if d.Status == recipe.Foreign {
			return Refusef("%s is there already: take it over instead of installing it again", rec.Name)
		}
		return nil
	}
}

// clashTail is the notice of the tools that clash with the recipe and are installed, such as Podman next to Docker,
// shown in the sentence the admin confirms. Nothing is removed. A host that cannot be read shows no notice.
func (a recipeActions) clashTail(rec recipe.Recipe) string {
	if a.env.Run == nil {
		return ""
	}
	notices, _ := rec.ClashNotices(context.Background(), pkgReader{a.env})
	var out []string
	for _, n := range notices {
		out = append(out, "Note: "+n.EN)
	}
	return strings.Join(out, " ")
}

func (a recipeActions) installParts(rec recipe.Recipe, s recipe.Step, values map[string]string, run *recipeRun, files *recipeFiles) ([]recipePart, error) {
	switch st := s.(type) {
	case recipe.Package:
		p, err := a.pkgInstallPart(st, run)
		return []recipePart{p}, err
	case recipe.Source:
		parts, err := files.stepParts(s, a.withHost(values))
		if err != nil {
			return nil, err
		}
		refresh, err := a.refreshPart()
		return append(parts, refresh), err
	case recipe.EPEL:
		return a.epelParts(rec, st, values, files)
	case recipe.File:
		return files.stepParts(s, values)
	case recipe.Merge:
		return nil, nil // only a take-over merges
	case recipe.Service:
		p, err := a.serviceUpPart(st.Unit)
		return []recipePart{p}, err
	case recipe.Verify:
		return []recipePart{a.verifyPart(st)}, nil
	case recipe.Space:
		return []recipePart{spacePart(st, values)}, nil
	case recipe.TailscaleUp:
		return []recipePart{loginPart(st, values, false)}, nil
	case recipe.KernelModule:
		return a.moduleParts(st, values, files)
	case recipe.Stack:
		return a.stackOrProxyInstallParts(rec, values, run.enableDeploy, files)
	case recipe.CrowdSecReader:
		return []recipePart{readerPart(rec)}, nil
	case recipe.CrowdSecCollections:
		return []recipePart{collectionsPart(st, values, true)}, nil
	}
	return nil, fmt.Errorf("recipe %s has a step of an unknown kind", rec.Name)
}

// versionPackage is the package whose installed version the state records; a container recipe has none.
func versionPackage(rec recipe.Recipe) string {
	if p := rec.Packages(); len(p) > 0 {
		return p[0]
	}
	return ""
}

func (a recipeActions) verifyPart(v recipe.Verify) recipePart {
	return recipePart{partVerify, Plan{Check: func(ctx context.Context) error {
		for _, u := range v.Units {
			if err := a.checkUnitRunning(ctx, u, false); err != nil {
				return err
			}
		}
		for _, f := range v.Files {
			if r, err := resultOf(f); err != nil || !r.Exists {
				return fmt.Errorf("%s is missing after the change", f)
			}
		}
		return nil
	}}}
}

func (a recipeActions) planConfigure(args []string) (Plan, error) {
	rec, values, files, err := a.parseFiles(ActionRecipeConfigure, args, false)
	if err != nil {
		return Plan{}, err
	}
	if p, ok, err := a.planRelease(ActionRecipeConfigure, rec, values); ok {
		return p, err
	}
	parts, restarts, err := a.configureParts(rec, values, files)
	if err != nil {
		return Plan{}, err
	}
	run := &recipeRun{}
	state, err := statePlan(stateConfigure, rec.Name, "", func(ctx context.Context) recipeStateInput {
		in := recipeStateInput{Journal: EntryID(ctx), Settings: values, Revision: rec.Revision, Files: files.marks()}
		if run.entry != nil && rec.SetupPending(*run.entry, a.env) {
			in.Revision = run.entry.Revision // only recipe.correct brings that correction
		}
		return in
	})
	if err != nil {
		return Plan{}, err
	}
	parts = append(append(parts, restarts...), recipePart{partState, state})
	return composePlan(describe(rec, "Apply the settings of", values, "", parts), files.checked(a.guard(rec, run, wantLed(rec, false))), parts), nil
}

// configureParts write the files of the recipe again and, in after, have its services take the settings.
func (a recipeActions) configureParts(rec recipe.Recipe, values map[string]string, files *recipeFiles) (parts, after []recipePart, err error) {
	for _, s := range rec.Steps {
		var ps []recipePart
		switch st := s.(type) {
		case recipe.File:
			ps, err = files.stepParts(s, values)
		case recipe.Space:
			ps = []recipePart{spacePart(st, values)}
		case recipe.KernelModule:
			ps, err = a.moduleParts(st, values, files)
		case recipe.Service:
			after = append(after, restartPart(st.Unit))
		case recipe.TailscaleUp:
			after = append(after, loginPart(st, values, true))
		case recipe.Stack:
			ps, err = stackConfigureParts(rec, st, values, files)
		case recipe.CrowdSecCollections:
			after = append(after, collectionsPart(st, values, false))
		}
		if err != nil {
			return nil, nil, err
		}
		parts = append(parts, ps...)
	}
	return parts, after, nil
}

// wantLed refuses a recipe that qhost does not lead, or whose packages are gone; partly gone packages are
// accepted where partial is set, so that a damaged install can still be removed.
func wantLed(rec recipe.Recipe, partial bool) func(recipe.Detection) error {
	return func(d recipe.Detection) error {
		switch {
		case d.Entry == nil:
			return Refusef("%s is not led by qhost: install it or take it over first", rec.Name)
		case d.Status == recipe.Missing || (d.Status == recipe.Partial && !partial):
			return Refusef("%s is listed but its packages are not all installed; the state does not match the host", rec.Name)
		}
		return nil
	}
}

func (a recipeActions) planRemove(args []string) (Plan, error) {
	rec, _, files, err := a.parseFiles(ActionRecipeRemove, args, true)
	if err != nil {
		return Plan{}, err
	}
	if p, ok, err := a.planRelease(ActionRecipeRemove, rec, nil); ok {
		return p, err
	}
	run := &recipeRun{}
	parts, tail, err := a.removeParts(rec, run, files)
	if err != nil {
		return Plan{}, err
	}
	state, err := statePlan(stateDelete, rec.Name, "", nil)
	if err != nil {
		return Plan{}, err
	}
	parts = append(parts, recipePart{partState, state})
	return composePlan(describe(rec, "Remove", nil, tail, parts), files.checked(a.guard(rec, run, wantLed(rec, true))), parts), nil
}

// removeParts are the parts that undo the blocks of the recipe, and the closing sentence of the action.
func (a recipeActions) removeParts(rec recipe.Recipe, run *recipeRun, files *recipeFiles) ([]recipePart, string, error) {
	if _, ok := rec.Stack(); ok {
		const stays = "The volumes and the data the stack keeps in its folder stay, and so does its folder."
		if p, isProxy := proxyOf(rec.Name); isProxy {
			return proxyRemoveParts(rec, p, files), stays, nil
		}
		modules, err := a.moduleRemoveParts(rec, files)
		return append(stackRemoveParts(rec, files), modules...), stays, err
	}
	var parts []recipePart
	for _, s := range rec.Steps {
		switch s.(type) {
		case recipe.TailscaleUp:
			parts = append(parts, logoutPart(run))
		case recipe.CrowdSecReader:
			parts = append(parts, readerRemovePart(rec))
		}
	}
	units := rec.Units()
	for i := len(units) - 1; i >= 0; i-- {
		p, err := a.serviceDownPart(units[i], run)
		if err != nil {
			return nil, "", err
		}
		parts = append(parts, p)
	}
	pk, err := a.pkgRemovePart(rec, run)
	tail := "Only what qhost installed is removed: for a recipe it took over, that is nothing, and it only ends its lead. " +
		"Configuration files and package sources that qhost wrote stay, so a later install finds them."
	return append(parts, pk), tail, err
}

func (a recipeActions) planTakeOver(args []string) (Plan, error) {
	rec, values, err := a.parse(ActionRecipeTakeOver, args, false)
	if err != nil {
		return Plan{}, err
	}
	if p, ok, err := a.planRelease(ActionRecipeTakeOver, rec, values); ok {
		return p, err
	}
	if _, ok := rec.Stack(); ok {
		return Plan{}, Refusef("%s is a container recipe: install it as a stack of the deployment, it is not taken over", rec.Name)
	}
	state, err := statePlan(stateSet, rec.Name, rec.Packages()[0], func(ctx context.Context) recipeStateInput {
		return recipeStateInput{Origin: recipe.OriginTakenOver, Journal: EntryID(ctx), Settings: values, Revision: rec.Revision}
	})
	if err != nil {
		return Plan{}, err
	}
	var parts []recipePart
	tail := "Nothing of the tool itself changes: qhost only records that it leads it from now on."
	for _, step := range rec.Steps {
		switch st := step.(type) {
		case recipe.Merge:
			ps, err := mergeParts(rec, st, pkgmgr.BackendName(a.env), values)
			if err != nil {
				return Plan{}, err
			}
			parts = append(parts, ps...)
			tail = "No package changes and no restart: qhost merges its settings into the configuration file, which they reach at the next restart, and records that it leads the tool from now on."
		case recipe.CrowdSecReader:
			// The person hands the tool to qhost, so qhost gets the same read access as after an install.
			parts = append(parts, readerPart(rec))
			tail = "Apart from this read access, nothing of the tool itself changes: qhost records that it leads it from now on."
		}
	}
	parts = append(parts, recipePart{partState, state})
	guard := a.guard(rec, &recipeRun{}, func(d recipe.Detection) error {
		switch {
		case d.Entry != nil && !d.Stale:
			return Refusef("%s is led by qhost already", rec.Name)
		case d.Status != recipe.Foreign:
			return Refusef("%s is not there to take over: not all of its packages are installed (install it instead)", rec.Name)
		}
		return nil
	})
	return composePlan(describe(rec, "Take over", values, tail, parts), guard, parts), nil
}

// describe is the sentence of a recipe action: the title, what the parts do, the settings without a secret.
func describe(rec recipe.Recipe, verb string, values map[string]string, tail string, parts []recipePart) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s.", verb, rec.Title.EN)
	for _, p := range parts {
		if p.plan.Sentence != "" && p.kind != partState {
			b.WriteString(" " + p.plan.Sentence)
		}
	}
	if len(values) > 0 {
		keys := make([]string, 0, len(values))
		for k := range values {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for i, k := range keys {
			keys[i] = k + "=" + values[k]
		}
		b.WriteString(" Settings: " + strings.Join(keys, ", ") + ".")
	}
	if tail != "" {
		b.WriteString(" " + tail)
	}
	return b.String()
}
