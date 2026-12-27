package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// use makes rec the recipe that the release of the world knows, on the host as env reads it.
func (w *recipeWorld) use(rec recipe.Recipe) {
	w.t.Helper()
	reg, err := recipe.NewRegistry(rec)
	if err != nil {
		w.t.Fatal(err)
	}
	r := NewRegistry()
	if err := RegisterRecipeActions(r, RecipeHost{Env: w.env, Services: hostservices.Reader{Exec: w.sd.show}, Recipes: reg}); err != nil {
		w.t.Fatal(err)
	}
	w.recipe, w.runner.Registry = rec, r
}

// newRelease is the next release of qhost: its recipe has one more revision with a correction, and edit changes it.
func (w *recipeWorld) newRelease(c recipe.Correction, edit func(*recipe.Recipe)) {
	w.t.Helper()
	rec := w.recipe
	rec.Steps, rec.Corrections, rec.Revision = slices.Clone(rec.Steps), slices.Clone(rec.Corrections), rec.Revision+1
	c.Revision, c.What = rec.Revision, recipe.Text{EN: "The demo gets better.", DE: "Das Demo wird besser."}
	rec.Corrections = append(rec.Corrections, c)
	if edit != nil {
		edit(&rec)
	}
	w.use(rec)
}

// pending is what list and the interface show for the recipe of the world.
func (w *recipeWorld) pending() recipe.Pending {
	w.t.Helper()
	st := w.state()
	d, err := recipe.Detect(context.Background(), pkgReader{w.env}, w.recipe, st)
	if err != nil {
		w.t.Fatal(err)
	}
	return w.recipe.Pending(d, st, w.env)
}

func (w *recipeWorld) undone(res Result) {
	w.t.Helper()
	if undo, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil || undo.Entry.Result != ResultApplied {
		w.t.Fatalf("%v %+v", err, undo.Entry)
	}
}

func (w *recipeWorld) wantPending(when, want string) {
	w.t.Helper()
	if got := w.pending(); got.State() != want {
		w.t.Fatalf("%s: %+v, want %q", when, got, want)
	}
}

func TestCorrectUsesTheStoredSettingsAndItsUndoOffersItAgain(t *testing.T) {
	for _, previous := range []bool{false, true} { // true: a release that recorded neither revision nor checksums
		w := newRecipeWorld(t)
		w.mustApply(ActionRecipeInstall, "demo-tool", "mode=loud")
		if previous {
			w.asPreviousRelease(true)
		}
		w.wantPending("same release", "")
		before := w.file(demoConf)
		w.newRelease(recipe.Correction{}, nil)
		w.template("# better\nmode = {{.mode}}\n")
		w.wantPending("after the update", recipe.CorrectionAvailable)
		if w.file(demoConf) != before {
			t.Fatalf("the update changed %q", w.file(demoConf))
		}
		w.calls = nil
		res := w.mustApply(ActionRecipeCorrect, "demo-tool")
		if w.file(demoConf) != "# better\nmode = loud\n" || !slices.Contains(w.calls, "systemctl try-restart -- "+demoUnit) || strings.Contains(strings.Join(w.calls, " "), "apt-get") {
			t.Fatalf("%q %v", w.file(demoConf), w.calls)
		}
		e := w.state().Recipes["demo-tool"]
		if e.Settings["mode"] != "loud" || e.Revision != 1 || len(e.Packages) != 2 || len(e.Journal) != 2 {
			t.Fatalf("%+v", e)
		}
		w.wantPending("after the correction", "")
		w.undone(res)
		if w.file(demoConf) != before {
			t.Fatalf("%q", w.file(demoConf))
		}
		w.wantPending("after the undo", recipe.CorrectionAvailable)
		w.mustApply(ActionRecipeConfigure, "demo-tool", "mode=quiet")
		w.wantPending("after configure", "")
	}
}

func TestCorrectNamesWhatItChangesAndWhatRestarts(t *testing.T) {
	w := newRecipeWorld(t)
	w.mustApply(ActionRecipeInstall, "demo-tool", "mode=loud")
	w.newRelease(recipe.Correction{}, nil)
	if p := w.pending(); p.Changes[0].EN != "The demo gets better." || !slices.Equal(p.Restarts, []string{demoUnit}) {
		t.Errorf("%+v", p)
	}
	w.calls = nil
	plan, err := w.runner.Registry.Preview(ActionRecipeCorrect, []string{"demo-tool"})
	if err != nil || len(w.calls) != 0 {
		t.Fatalf("%v %v", err, w.calls)
	}
	for _, want := range []string{"The demo gets better.", "Restart " + demoUnit, "mode=loud"} {
		if !strings.Contains(plan.Sentence, want) {
			t.Errorf("the sentence lacks %q: %s", want, plan.Sentence)
		}
	}
}

func TestCorrectRefusesWhatHasNothingToCorrect(t *testing.T) {
	w := newRecipeWorld(t)
	if _, err := w.apply(ActionRecipeCorrect, "demo-tool"); err == nil || !strings.Contains(err.Error(), "not led by qhost") {
		t.Fatalf("not installed: %v", err)
	}
	w.mustApply(ActionRecipeInstall, "demo-tool")
	w.calls = nil
	if _, err := w.apply(ActionRecipeCorrect, "demo-tool"); err == nil || !strings.Contains(err.Error(), "nothing to correct") {
		t.Fatalf("up to date: %v", err)
	}
	if _, err := w.apply(ActionRecipeCorrect, "demo-tool", "mode=loud"); !errors.As(err, new(*ArgumentError)) || len(w.calls) != 0 {
		t.Fatalf("a setting: %v %v", err, w.calls)
	}
	w.newRelease(recipe.Correction{}, func(r *recipe.Recipe) {
		r.Settings = slices.Clone(r.Settings)
		r.Settings[0].Choices, r.Settings[0].Default = []string{"loud"}, "loud"
	})
	if _, err := w.apply(ActionRecipeCorrect, "demo-tool"); err == nil || !strings.Contains(err.Error(), "software configure demo-tool") || len(w.calls) != 0 {
		t.Fatalf("settings that do not fit any more: %v %v", err, w.calls)
	}
}

func TestCorrectAsksForAFileChangedByHand(t *testing.T) {
	for _, previous := range []bool{false, true} {
		w := newRecipeWorld(t)
		w.mustApply(ActionRecipeInstall, "demo-tool", "mode=loud")
		if previous {
			w.asPreviousRelease(true)
		}
		w.write(demoConf, handEdit)
		w.wantPending("a change by hand alone", "")
		w.newRelease(recipe.Correction{}, nil)
		w.template("# better\nmode = {{.mode}}\n")
		w.wantPending("a change by hand and a correction", recipe.CorrectionAvailable)
		shown := w.refused(ActionRecipeCorrect, "demo-tool")
		if diff := strings.Join(shown[0].Diff, "\n"); w.file(demoConf) != handEdit || !strings.Contains(diff, "-limit = 7") || !strings.Contains(diff, "+mode = loud") {
			t.Fatalf("%q %s", w.file(demoConf), diff)
		}
		w.wantPending("after the refusal", recipe.CorrectionAvailable)
		w.mustApply(ActionRecipeCorrect, "demo-tool", shown[0].Option())
		if w.file(demoConf) != "# better\nmode = loud\n" {
			t.Fatalf("%q", w.file(demoConf))
		}
		w.wantPending("after the choice", "")
	}
}

func TestCorrectBringsANewPackageThatConfigureDoesNot(t *testing.T) {
	w := newRecipeWorld(t)
	w.mustApply(ActionRecipeInstall, "demo-tool")
	w.newRelease(recipe.Correction{Setup: true}, nil)
	w.mustApply(ActionRecipeConfigure, "demo-tool", "mode=loud")
	w.wantPending("configure does not bring it", recipe.CorrectionAvailable)
	w.newRelease(recipe.Correction{Setup: true}, func(r *recipe.Recipe) {
		r.Steps[0] = recipe.Package{Names: []string{"demo-tool", "demo-lib", "demo-extra"}}
	})
	w.wantPending("a new package", recipe.CorrectionAvailable)
	w.calls = nil
	res := w.mustApply(ActionRecipeCorrect, "demo-tool")
	apt := slices.DeleteFunc(slices.Clone(w.calls), func(c string) bool { return !strings.Contains(c, "apt-get") })
	if len(apt) != 1 || !strings.HasSuffix(apt[0], "-- demo-extra") || !slices.Equal(w.state().Recipes["demo-tool"].Packages, []string{"demo-tool", "demo-lib", "demo-extra"}) {
		t.Fatalf("%v %+v", apt, w.state().Recipes)
	}
	w.wantPending("after the correction", "")
	if w.undone(res); w.installed["demo-extra"] != "" || w.installed["demo-lib"] == "" {
		t.Fatalf("%v", w.installed)
	}
}

func TestAToolTakenOverIsCorrectedOnlyWhereQhostWroteItsFiles(t *testing.T) {
	w := newRecipeWorld(t)
	w.installed["demo-tool"], w.installed["demo-lib"] = "1", "1"
	w.sd.units[demoUnit] = [2]string{"active", "enabled"}
	w.mustApply(ActionRecipeTakeOver, "demo-tool")
	w.newRelease(recipe.Correction{}, nil)
	w.wantPending("taken over", "")
	if _, err := w.apply(ActionRecipeCorrect, "demo-tool"); err == nil || w.file(demoConf) != "" {
		t.Fatalf("a tool that was only taken over was changed: %v %q", err, w.file(demoConf))
	}
	w.mustApply(ActionRecipeConfigure, "demo-tool", "mode=loud")
	w.wantPending("configured", "")
	w.newRelease(recipe.Correction{}, nil)
	w.wantPending("the next release", recipe.CorrectionAvailable)
	w.mustApply(ActionRecipeCorrect, "demo-tool")
	if len(w.state().Recipes["demo-tool"].Packages) != 0 || w.file(demoConf) != "mode = loud\n" {
		t.Fatalf("%+v %q", w.state(), w.file(demoConf))
	}
}

// netbirdHere is the recipe of NetBird for a host in a test, which must not look at the network of the real one.
func netbirdHere(t *testing.T) recipe.Recipe {
	t.Helper()
	rec, _ := recipes.Default().Get(recipe.NetbirdRecipeName)
	rec.Steps = slices.Clone(rec.Steps)
	for i, s := range rec.Steps {
		if st, ok := s.(recipe.Stack); ok {
			st.Conflict = nil
			rec.Steps[i] = st
		}
	}
	return rec
}

func TestCorrectKeepsTheServerAndTheKeyOfNetbird(t *testing.T) {
	rec := netbirdHere(t)
	w, module := newModuleWorld(t, moduleRocky9)
	w.env.FS = fstest.MapFS{"etc/os-release": {Data: []byte(moduleRocky9)}}
	w.use(rec)
	const server = "management-url=https://netbird.example.org"
	key := strings.Repeat("example-", 3)
	if _, err := w.runner.Apply(WithRecipeSecrets(context.Background(), map[string]string{"setup-key": key}), ActionRecipeInstall, []string{rec.Name, server}, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(module); err != nil {
		t.Fatal(err)
	}
	w.asPreviousReleaseOf(rec.Name)
	w.wantPending("after the update", recipe.CorrectionAvailable)
	w.calls, currentFake.secrets = nil, map[string]string{}
	res := w.mustApply(ActionRecipeCorrect, rec.Name)
	if _, err := os.Stat(module); err != nil || !loads(w.calls) || !strings.Contains(w.file("srv/stacks/netbird/.env"), "MANAGEMENT_URL=https://netbird.example.org\n") {
		t.Fatalf("%v %v %q", err, w.calls, w.file("srv/stacks/netbird/.env"))
	}
	if e := w.state().Recipes[rec.Name]; "management-url="+e.Settings["management-url"] != server || len(currentFake.secrets) != 0 {
		t.Fatalf("%+v %d secrets written", e, len(currentFake.secrets))
	}
	if data, err := json.Marshal(res.Entry); err != nil || strings.Contains(string(data)+strings.Join(w.calls, " "), key) || strings.Contains(res.Entry.Sentence, "secrets.env") {
		t.Fatalf("the correction speaks of the key: %v %s", err, res.Entry.Sentence)
	}
	w.wantPending("after the correction", "")
}

// asPreviousReleaseOf is asPreviousRelease with the journal, for an entry that recorded a revision.
func (w *recipeWorld) asPreviousReleaseOf(name string) {
	w.t.Helper()
	w.asPreviousRelease(true)
	st := w.state()
	e := st.Recipes[name]
	e.Revision = 0
	data, err := json.Marshal(map[string]any{"format": 1, "recipes": map[string]recipe.Entry{name: e}})
	if err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(recipeStatePath, data, 0o640); err != nil {
		w.t.Fatal(err)
	}
}

func TestCorrectNeverLowersARaisedImage(t *testing.T) {
	const compose, env = "srv/stacks/image-box/compose.yaml", "srv/stacks/image-box/.env"
	w := newImageWorld(t)
	box := w.recipe
	w.write(compose, strings.Replace(w.file(compose), "acme/app:1.2.0", "acme/app:1.4.0", 1))
	w.write(env, "JOB=acme/job:1.1.0\n")
	w.wantPending("a run raised the images", "")
	box.Templates.(fstest.MapFS)["c"].Data = []byte("services:\n  app:\n    image: acme/app:1.3.0\n    command: {{.mode}}\n  job:\n    image: ${JOB}\n")
	w.wantPending("raised above the release", "")
	w.newRelease(recipe.Correction{}, nil)
	w.wantPending("another correction", recipe.CorrectionAvailable)
	w.mustApply(ActionRecipeCorrect, imageStack)
	if c := w.file(compose); !strings.Contains(c, "acme/app:1.4.0") || w.file(env) != "JOB=acme/job:1.1.0\n" {
		t.Fatalf("%s%s", c, w.file(env))
	}
	w.wantPending("after the correction", "")
	w.recipe.Templates.(fstest.MapFS)["c"].Data = []byte("services:\n  app:\n    image: acme/app:1.5.0\n    command: {{.mode}}\n  job:\n    image: ${JOB}\n")
	w.wantPending("a release with a newer image", recipe.CorrectionAvailable)
	w.mustApply(ActionRecipeCorrect, imageStack)
	if !strings.Contains(w.file(compose), "acme/app:1.5.0") {
		t.Fatalf("%s", w.file(compose))
	}
	w.wantPending("after the newer image", "")
}

func TestCorrectWritesThePackageSourceOfTailscaleAgainAndSignsNobodyIn(t *testing.T) {
	rec, _ := recipes.Default().Get(recipes.TailscaleRecipeName)
	w := newRecipeWorld(t)
	repo := strings.TrimPrefix(recipe.RepoPath("tailscale"), "/")
	fsys := fstest.MapFS{"etc/os-release": {Data: []byte(moduleRocky9)}, repo: {Data: []byte("baseurl=https://pkgs.tailscale.com/stable/centos/$releasever/$basearch\n")}}
	reg, err := recipe.NewRegistry(rec)
	if err != nil {
		t.Fatal(err)
	}
	a := recipeActions{env: pkgmgr.Env{FS: fsys, Run: w.env.Run}, recipes: reg}
	w.setState(recipe.NewState().With(rec.Name, &recipe.Entry{Origin: recipe.OriginInstalled, Settings: map[string]string{"login-server": "https://headscale.example.org"}}))
	plan, err := a.planCorrect([]string{rec.Name})
	if err != nil {
		t.Fatal(err)
	}
	cmds := commandLines(plan)
	if !strings.Contains(cmds, recipe.RepoPath("tailscale")) || !strings.Contains(cmds, "makecache") || strings.Contains(cmds, "tailscale up") || strings.Contains(cmds, "restart") {
		t.Errorf("%s", cmds)
	}
	if !strings.Contains(plan.Sentence, "package source for RHEL") || !strings.Contains(plan.Sentence, "login-server=https://headscale.example.org") {
		t.Errorf("%s", plan.Sentence)
	}
	fsys[repo].Data = []byte("baseurl=https://pkgs.tailscale.com/stable/rhel/$releasever/$basearch\nenabled=0\n")
	if _, err := a.planCorrect([]string{rec.Name}); err == nil || !strings.Contains(err.Error(), "nothing to correct") {
		t.Errorf("a source of this release that was turned off by hand: %v", err)
	}
}

func (w *recipeWorld) setState(st recipe.State) {
	w.t.Helper()
	data, err := st.Marshal()
	if err == nil {
		err = os.WriteFile(recipeStatePath, data, 0o640)
	}
	if err != nil {
		w.t.Fatal(err)
	}
}

// writesOf is the state that the state command of a planned action leaves.
func writesOf(t *testing.T, st recipe.State, p Plan) recipe.State {
	t.Helper()
	for _, c := range p.Commands {
		if c.Builtin && c.Argv[0] == stepRecipeState {
			c.Secret = []byte(strings.Replace(string(c.Secret), `"journal":""`, `"journal":"20300102-030405"`, 1))
			out, err := applyRecipeState(st, c)
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
	}
	t.Fatal("the action does not change the state file")
	return st
}

// No recipe of this release shows a correction right after qhost installed it, set it up or took it over, nor after a
// person or a run changed its files.
func TestNoRecipeShowsACorrectionThatIsNone(t *testing.T) {
	reg := recipes.Default()
	hosts := map[string]string{"debian": "ID=debian\nVERSION_CODENAME=bookworm\n", "rocky 9": moduleRocky9, "rocky 10": moduleRocky10}
	for _, name := range reg.Names() {
		for host, osRelease := range hosts {
			rec, _ := reg.Get(name)
			if name == recipe.NetbirdRecipeName {
				rec = netbirdHere(t)
			}
			if _, container := rec.Stack(); container {
				t.Run(name+" on "+host, func(t *testing.T) { containerShowsNoCorrection(t, rec, osRelease) })
			} else {
				t.Run(name+" on "+host, func(t *testing.T) { packageShowsNoCorrection(t, rec, osRelease) })
			}
		}
	}
}

func packageShowsNoCorrection(t *testing.T, rec recipe.Recipe, osRelease string) {
	fsys := fstest.MapFS{"etc/os-release": {Data: []byte(osRelease)}}
	env := pkgmgr.Env{FS: fsys}
	reg, err := recipe.NewRegistry(rec)
	if err != nil {
		t.Fatal(err)
	}
	a := recipeActions{env: env, recipes: reg}
	rec = rec.For(pkgmgr.BackendName(env))
	check := func(when string, st recipe.State) {
		t.Helper()
		e := st.Recipes[rec.Name]
		if p := rec.Pending(recipe.Detection{Status: recipe.Status(e.Origin), Entry: &e}, st, env); p.State() != "" {
			t.Errorf("%s: %+v", when, p)
		}
	}
	for verb, plan := range map[string]func([]string) (Plan, error){"install": a.planInstall, "take-over": a.planTakeOver} {
		p, err := plan([]string{rec.Name})
		if err != nil {
			t.Fatal(err)
		}
		st := writesOf(t, recipe.NewState(), p)
		values, err := rec.Check(nil)
		if err != nil {
			t.Fatal(err)
		}
		files, err := rec.Files(pkgmgr.BackendName(env), a.withHost(values))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			fsys[f.Path[1:]] = &fstest.MapFile{Data: f.Content}
		}
		check("after "+verb, st)
		if _, release := rec.Release(); release {
			continue // there is nothing to configure
		}
		if p, err = a.planConfigure([]string{rec.Name}); err != nil {
			t.Fatal(err)
		}
		check("after "+verb+" and configure", writesOf(t, st, p))
		for _, f := range files {
			fsys[f.Path[1:]] = &fstest.MapFile{Data: append(slices.Clone(f.Content), "# mine\n"...)}
		}
		check("after "+verb+" and a change by hand", st)
	}
}

func containerShowsNoCorrection(t *testing.T, rec recipe.Recipe, osRelease string) {
	w, _ := newStackWorld(t)
	if err := os.Mkdir(filepath.Join(w.root, "etc", "modules-load.d"), 0o750); err != nil {
		t.Fatal(err)
	}
	w.env.FS = fstest.MapFS{"etc/os-release": {Data: []byte(osRelease)}}
	w.runner.Exec = &switchExec{w: w}
	w.use(rec)
	w.mustApply(ActionRecipeInstall, rec.Name)
	w.wantPending("after the install", "")
	w.mustApply(ActionRecipeConfigure, rec.Name)
	w.wantPending("after configure", "")
	compose := "srv/stacks/" + rec.Name + "/compose.yaml"
	written := w.file(compose)
	for _, previous := range []bool{false, true} {
		if previous {
			w.asPreviousRelease(false) // the entry keeps its revision: without it NetBird on RHEL 9 needs the correction
		}
		for service, ref := range (recipe.Images{}).Of(compose, []byte(written)) {
			name, _, _ := strings.Cut(ref, ":")
			w.write(compose, strings.Replace(written, ref, name+":999.0.0", 1))
			w.wantPending("after a run raised "+service, "")
		}
		w.write(compose, written+"# mine\n")
		w.wantPending("after a change by hand", "")
	}
}
