package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

const demoUnit = "demo-tool.service"

// stackStepNames are the built-in steps of the Stack block, which the fake host runs as qhost does.
var stackStepNames = []string{stepStackCommit, stepStackStop, stepStackStart, stepStackSecrets, stepStackRelease, stepStackHold, stepStackRestore}

// recipeWorld is an invented host for the recipe actions: a dpkg database, a systemd and a file tree below a
// temporary folder, which the executor changes as the commands say. The state file lives in the same tree.
type recipeWorld struct {
	t         *testing.T
	root      string
	installed map[string]string
	sd        *systemd
	calls     []string
	failApt   bool   // the install fails, a removal of what is not there passes as with apt
	pkgDir    string // a folder the package install creates
	runner    *Runner
	recipe    recipe.Recipe
	env       pkgmgr.Env
	// timers are the timers of packages and the dpkg overrides of their cron scripts.
	timers schedules
}

func (w *recipeWorld) Run(ctx context.Context, c Command) ([]byte, error) {
	w.calls = append(w.calls, c.Display())
	switch {
	case c.Builtin && slicesContains(stackStepNames, c.Argv[0]):
		return nil, runStackStep(c)
	case c.Argv[0] == stepReleaseInstall, c.Argv[0] == stepReleaseRemove:
		return nil, runReleaseStep(ctx, c)
	case c.Argv[0] == qhostProgram:
		return nil, w.qhostCall(c.Argv)
	case w.timers.handles(c):
		return nil, w.scheduleCall(ctx, c)
	case c.Builtin && c.Argv[0] == stepRecipeState:
		return nil, runRecipeState(c, fileOps{chown: func(int, int, int) error { return nil }})
	case c.Builtin:
		return nil, runFileStep(c, fileOps{chown: func(int, int, int) error { return nil }})
	case c.Argv[0] == "env":
		return nil, w.apt(c.Argv)
	}
	if c.Argv[1] == "enable" || c.Argv[1] == "disable" {
		verb := "start"
		if c.Argv[1] == "disable" {
			verb = "stop"
		}
		if slicesContains(c.Argv, "--now") {
			if _, err := w.sd.Run(ctx, Command{Argv: []string{"systemctl", verb, "--", c.Argv[len(c.Argv)-1]}}); err != nil {
				return nil, err
			}
		}
	}
	return w.sd.Run(ctx, c)
}

func slicesContains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func (w *recipeWorld) apt(argv []string) error {
	if w.failApt && slicesContains(argv, "install") {
		return errors.New("apt-get: exit status 100")
	}
	dash := slicesIndex(argv, "--")
	for _, p := range argv[dash+1:] {
		switch {
		case slicesContains(argv, "install"):
			w.installed[p] = "1.0-1"
			if w.pkgDir != "" {
				if err := os.MkdirAll(w.pkgDir, 0o750); err != nil {
					return err
				}
			}
			// a service comes with the package
			if _, ok := w.sd.units[demoUnit]; !ok {
				w.sd.units[demoUnit] = [2]string{"inactive", "disabled"}
			}
		case slicesContains(argv, "remove"):
			delete(w.installed, p)
			if p == "demo-tool" { // the service goes with its own package only
				delete(w.sd.units, demoUnit)
			}
		}
	}
	return nil
}

func slicesIndex(s []string, v string) int {
	for i, x := range s {
		if x == v {
			return i
		}
	}
	return -1
}

func demoRecipe(root string) recipe.Recipe {
	return recipe.Recipe{
		Name:     "demo-tool",
		Title:    recipe.Text{EN: "Demo tool", DE: "Demo-Werkzeug"},
		Summary:  recipe.Text{EN: "A demo.", DE: "Ein Demo."},
		Backends: []string{"apt"},
		Settings: []recipe.Setting{
			{Key: "mode", Kind: tui.FieldChoice, Choices: []string{"quiet", "loud"}, Default: "quiet",
				Label: recipe.Text{EN: "Mode", DE: "Modus"}, Help: recipe.Text{EN: "Mode.", DE: "Modus."}},
			{Key: "token", Kind: tui.FieldMasked, Label: recipe.Text{EN: "Token", DE: "Token"}, Help: recipe.Text{EN: "Secret.", DE: "Geheim."}},
		},
		Steps: []recipe.Step{
			recipe.Package{Names: []string{"demo-tool", "demo-lib"}},
			recipe.File{Path: root + "/etc/demo-tool.conf", Template: "demo.tmpl"},
			recipe.Service{Unit: demoUnit},
			recipe.Verify{Units: []string{demoUnit}},
		},
		Templates: fstest.MapFS{"demo.tmpl": {Data: []byte("mode = {{.mode}}\n")}},
	}
}

func newRecipeWorld(t *testing.T, edit ...func(*recipe.Recipe)) *recipeWorld {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"etc", "qhost-etc"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	oldRoot, oldState := recipe.WriteRoot, recipeStatePath
	recipe.WriteRoot, recipeStatePath = dir+"/etc/", dir+"/qhost-etc/recipes.json"
	oldVer := recipeInstalledVersion
	recipeInstalledVersion = func(string) string { return "1.0-1" }
	t.Cleanup(func() { recipe.WriteRoot, recipeStatePath, recipeInstalledVersion = oldRoot, oldState, oldVer })
	w := &recipeWorld{t: t, root: dir, installed: map[string]string{}, sd: &systemd{units: map[string][2]string{}}}
	w.recipe = demoRecipe(dir)
	for _, e := range edit {
		e(&w.recipe)
	}
	reg, err := recipe.NewRegistry(w.recipe)
	if err != nil {
		t.Fatal(err)
	}
	env := pkgmgr.Env{
		FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=debian\n")}},
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			if name == "rpm" {
				var out string
				for p, v := range w.installed {
					out += p + " " + v + "\n"
				}
				return []byte(out), nil
			}
			if name == "systemctl" {
				return w.showTimer(args[len(args)-1]), nil
			}
			pkg := args[len(args)-1]
			if v, ok := w.installed[pkg]; ok {
				return []byte("install ok installed\t" + v), nil
			}
			return nil, errors.New("dpkg-query: no packages found matching " + pkg)
		},
		Now: time.Now,
	}
	w.env = env
	r := NewRegistry()
	if err := RegisterRecipeActions(r, RecipeHost{Env: env, Services: hostservices.Reader{Exec: w.sd.show}, Recipes: reg}); err != nil {
		t.Fatal(err)
	}
	j, err := OpenJournal(filepath.Join(dir, "host", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	w.runner = &Runner{Registry: r, Journal: j, Exec: w, SudoUID: 1000,
		Now: func() time.Time { clock = clock.Add(time.Second); return clock }}
	return w
}

func (w *recipeWorld) apply(action string, args ...string) (Result, error) {
	w.t.Helper()
	return w.runner.Apply(context.Background(), action, args, nil)
}

func (w *recipeWorld) mustApply(action string, args ...string) Result {
	w.t.Helper()
	res, err := w.apply(action, args...)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed {
		w.t.Fatalf("%s: %v %+v", action, err, res.Entry)
	}
	return res
}

func (w *recipeWorld) file(name string) string {
	b, err := os.ReadFile(filepath.Join(w.root, name))
	if err != nil {
		return ""
	}
	return string(b)
}

func (w *recipeWorld) state() recipe.State {
	w.t.Helper()
	st, err := readRecipeState()
	if err != nil {
		w.t.Fatal(err)
	}
	return st
}

func TestRecipeInstallRunsTheBlocksAndRecordsTheState(t *testing.T) {
	w := newRecipeWorld(t)
	res := w.mustApply(ActionRecipeInstall, "demo-tool", "mode=loud")
	if _, ok := w.installed["demo-tool"]; !ok || w.file("etc/demo-tool.conf") != "mode = loud\n" || w.sd.units[demoUnit] != [2]string{"active", "enabled"} {
		t.Fatalf("host after install: %v %q %v", w.installed, w.file("etc/demo-tool.conf"), w.sd.units)
	}
	e := w.state().Recipes["demo-tool"]
	if e.Origin != recipe.OriginInstalled || e.Version != "1.0-1" || e.Settings["mode"] != "loud" {
		t.Fatalf("state entry %+v", e)
	}
	if !res.Entry.Reversible || !strings.Contains(strings.Join(res.Entry.Commands, "\n"), "DEBIAN_FRONTEND=noninteractive") {
		t.Fatalf("journal entry %+v", res.Entry)
	}
	info, err := os.Stat(recipeStatePath)
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("state file %v %v", info, err)
	}
}

func TestRecipeInstallRefusesWhatIsThereAlready(t *testing.T) {
	w := newRecipeWorld(t)
	w.installed["demo-tool"], w.installed["demo-lib"] = "0.9", "0.9"
	if _, err := w.apply(ActionRecipeInstall, "demo-tool"); err == nil || !strings.Contains(err.Error(), "take it over") {
		t.Fatalf("installed package: %v", err)
	}
	delete(w.installed, "demo-tool")
	delete(w.installed, "demo-lib")
	if err := os.WriteFile(filepath.Join(w.root, "etc/demo-tool.conf"), []byte("mine\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := w.apply(ActionRecipeInstall, "demo-tool"); err == nil || !strings.Contains(err.Error(), "exists already") {
		t.Fatalf("existing file: %v", err)
	}
	if len(w.calls) != 0 || w.file("etc/demo-tool.conf") != "mine\n" {
		t.Fatalf("something ran or changed: %v", w.calls)
	}
	if _, err := os.Stat(recipeStatePath); err == nil {
		t.Fatal("the state file exists before any recipe was installed")
	}
}

func TestRecipeInstallUndoRestoresTheHost(t *testing.T) {
	w := newRecipeWorld(t)
	res := w.mustApply(ActionRecipeInstall, "demo-tool")
	undone, err := w.runner.Undo(context.Background(), res.Entry.ID)
	if err != nil || undone.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, undone.Entry)
	}
	if len(w.installed) != 0 || w.file("etc/demo-tool.conf") != "" {
		t.Fatalf("host after undo: %v %q", w.installed, w.file("etc/demo-tool.conf"))
	}
	if _, err := os.Stat(recipeStatePath); err == nil {
		t.Fatal("the state file stays after the undo of the first recipe")
	}
}

func TestRecipeFailedInstallIsTakenBack(t *testing.T) {
	w := newRecipeWorld(t)
	w.failApt = true
	// the first recipe on a host without a state file, failing before its files are created
	res, err := w.apply(ActionRecipeInstall, "demo-tool")
	if err != nil || res.Entry.Result != ResultRestored {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if w.file("etc/demo-tool.conf") != "" || len(w.installed) != 0 {
		t.Fatal("a failed install left its file behind")
	}
}

func TestRecipeFailedInstallTurnsOffOnlyAUnitThatAppeared(t *testing.T) {
	// a recipe of packages and a service, on a host with a state file, as the docker recipe on a used host
	world := func() *recipeWorld {
		w := newRecipeWorld(t, func(r *recipe.Recipe) {
			r.Steps = slices.DeleteFunc(r.Steps, func(s recipe.Step) bool { _, ok := s.(recipe.File); return ok })
		})
		data, err := recipe.NewState().Marshal()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(recipeStatePath, data, 0o640); err != nil {
			t.Fatal(err)
		}
		return w
	}
	disabled := func(w *recipeWorld) bool {
		return slices.Contains(w.calls, "systemctl disable --now -- "+demoUnit)
	}
	w := world()
	w.failApt = true
	res, err := w.apply(ActionRecipeInstall, "demo-tool")
	if err != nil || res.Entry.Result != ResultRestored || disabled(w) {
		t.Fatalf("failed before the packages: %v %+v %v", err, res.Entry, w.calls)
	}

	w = world()
	w.sd.stuck = true
	res, err = w.apply(ActionRecipeInstall, "demo-tool")
	if err != nil || res.Entry.Result != ResultRestored || !disabled(w) {
		t.Fatalf("failed after the packages: %v %+v %v", err, res.Entry, w.calls)
	}
}

func TestRecipeConfigureRewritesTheFileAndRestartsOnlyAfterIt(t *testing.T) {
	w := newRecipeWorld(t)
	if _, err := w.apply(ActionRecipeConfigure, "demo-tool"); err == nil || !strings.Contains(err.Error(), "not led by qhost") {
		t.Fatalf("configure before install: %v", err)
	}
	w.mustApply(ActionRecipeInstall, "demo-tool")
	w.calls = nil
	res := w.mustApply(ActionRecipeConfigure, "demo-tool", "mode=loud")
	if w.file("etc/demo-tool.conf") != "mode = loud\n" || w.state().Recipes["demo-tool"].Settings["mode"] != "loud" {
		t.Fatal("configure did not write the file and the settings")
	}
	if len(w.calls) != 3 || !strings.HasPrefix(w.calls[1], "systemctl try-restart") {
		t.Fatalf("calls %q", w.calls)
	}
	if _, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if w.file("etc/demo-tool.conf") != "mode = quiet\n" || w.state().Recipes["demo-tool"].Settings["mode"] != "quiet" {
		t.Fatal("undo did not bring back the file and the settings")
	}
}

func TestRecipeRemoveAndItsUndo(t *testing.T) {
	w := newRecipeWorld(t)
	w.mustApply(ActionRecipeInstall, "demo-tool")
	res := w.mustApply(ActionRecipeRemove, "demo-tool")
	if len(w.installed) != 0 || len(w.sd.units) != 0 {
		t.Fatalf("host after remove: %v %v", w.installed, w.sd.units)
	}
	if _, ok := w.state().Recipes["demo-tool"]; ok || w.file("etc/demo-tool.conf") == "" {
		t.Fatal("remove must drop the entry and keep the configuration file")
	}
	if _, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.installed["demo-tool"]; !ok || w.sd.units[demoUnit] != [2]string{"active", "enabled"} {
		t.Fatalf("undo of the removal: %v %v", w.installed, w.sd.units)
	}
	if _, ok := w.state().Recipes["demo-tool"]; !ok {
		t.Fatal("undo did not bring the entry back")
	}
}

func TestRecipeTakeOverOnlyRecordsAndOnlyForAForeignTool(t *testing.T) {
	w := newRecipeWorld(t)
	if _, err := w.apply(ActionRecipeTakeOver, "demo-tool"); err == nil || !strings.Contains(err.Error(), "not there to take over") {
		t.Fatalf("take over a missing tool: %v", err)
	}
	w.installed["demo-tool"], w.installed["demo-lib"] = "0.9", "0.9"
	w.sd.units[demoUnit] = [2]string{"active", "enabled"}
	if err := os.WriteFile(filepath.Join(w.root, "etc/demo-tool.conf"), []byte("mine\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	res := w.mustApply(ActionRecipeTakeOver, "demo-tool")
	for _, c := range w.calls {
		if !strings.HasPrefix(c, "[builtin] recipe-state") {
			t.Fatalf("take over ran %q", c)
		}
	}
	if e := w.state().Recipes["demo-tool"]; e.Origin != recipe.OriginTakenOver || w.file("etc/demo-tool.conf") != "mine\n" {
		t.Fatalf("%+v", e)
	}
	if _, err := w.apply(ActionRecipeTakeOver, "demo-tool"); err == nil || !strings.Contains(err.Error(), "led by qhost already") {
		t.Fatalf("second take over: %v", err)
	}
	if _, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.state().Recipes["demo-tool"]; ok {
		t.Fatal("undo kept the entry")
	}
}

func TestRecipeArgumentsAreChecked(t *testing.T) {
	w := newRecipeWorld(t)
	for name, args := range map[string][]string{
		"no recipe":      nil,
		"unknown recipe": {"nope"},
		"secret":         {"demo-tool", "token=demo-secret-value"},
		"unknown key":    {"demo-tool", "color=red"},
		"bad choice":     {"demo-tool", "mode=--purge"},
		"no equals":      {"demo-tool", "mode"},
		"twice":          {"demo-tool", "mode=loud", "mode=quiet"},
	} {
		if _, err := w.apply(ActionRecipeInstall, args...); err == nil {
			t.Errorf("%s was accepted", name)
		} else if strings.Contains(err.Error(), "demo-secret-value") {
			t.Errorf("%s: the secret is in the error: %v", name, err)
		}
	}
	if len(w.calls) != 0 {
		t.Fatalf("ran %q", w.calls)
	}
}

func TestRecipeStateNeverHoldsASecretAndFormatIsChecked(t *testing.T) {
	w := newRecipeWorld(t)
	res := w.mustApply(ActionRecipeInstall, "demo-tool")
	raw, _ := os.ReadFile(recipeStatePath)
	if strings.Contains(string(raw), "token") || strings.Contains(strings.Join(res.Entry.Commands, ""), "token") {
		t.Fatalf("a secret setting reached the state or the journal: %s", raw)
	}
	if err := os.WriteFile(recipeStatePath, []byte(`{"format": 99, "recipes": {}}`), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := w.apply(ActionRecipeRemove, "demo-tool"); err == nil || !strings.Contains(err.Error(), "99") {
		t.Fatalf("a newer format must be refused by name: %v", err)
	}
}

func TestEveryRecipeCommandBelongsToABlock(t *testing.T) {
	shipped, err := recipes.NewRegistry("demo-package") // before the world moves the write root
	if err != nil {
		t.Fatal(err)
	}
	w := newRecipeWorld(t)
	r := NewRegistry()
	env := pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=debian\nVERSION_CODENAME=bookworm\n")}}}
	if err := RegisterRecipeActions(r, RecipeHost{Env: env, Recipes: shipped}); err != nil {
		t.Fatal(err)
	}
	check := func(reg *Registry, name string) {
		for _, id := range []string{ActionRecipeInstall, ActionRecipeConfigure, ActionRecipeRemove, ActionRecipeTakeOver} {
			if rec, ok := shipped.Get(name); ok && id == ActionRecipeTakeOver {
				if _, container := rec.Stack(); container {
					continue // a container recipe is not taken over, which its own test proves
				}
			}
			if rec, ok := shipped.Get(name); ok && id == ActionRecipeConfigure {
				if _, release := rec.Release(); release {
					continue // a release has nothing to set up, which its own test proves
				}
			}
			plan, err := reg.Describe(id, []string{name}, nil)
			if err != nil {
				t.Fatalf("%s %s: %v", id, name, err)
			}
			for _, c := range plan.Commands {
				if !isBlockCommand(c) {
					t.Errorf("%s of %s runs %q, which is no block", id, name, c.Display())
				}
			}
		}
	}
	for _, name := range shipped.Names() {
		check(r, name)
	}
	check(w.runner.Registry, w.recipe.Name)
}

// isBuiltinBlockCommand reports whether the built-in step c is one of a block.
func isBuiltinBlockCommand(c Command) bool {
	if c.Argv[0] == stepReleaseInstall || c.Argv[0] == stepReleaseRemove {
		return true
	}
	if c.Argv[0] == stepRouteApply {
		return isProxyVerb(c.Argv) // a reverse proxy stack goes and comes with the files of the routes
	}
	return slicesContains(stackStepNames, c.Argv[0]) ||
		slicesContains([]string{stepFileWrite, stepFileRemove, stepFolderCreate, stepRecipeState, stepTailscaleLogout}, c.Argv[0])
}

// isBlockCommand reports whether c is what a block of a recipe runs: a file, state, sign-out or CrowdSec reader step of qhost, the sign-in of the TailscaleUp
// block, cscli with collections of the fixed table, a systemctl verb for a service block, or the non-interactive apt-get line of the package manager layer.
func isBlockCommand(c Command) bool {
	const aptHead = "env DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=a apt-get"
	switch {
	case c.Builtin && (c.Argv[0] == stepCrowdSecReaderAdd || c.Argv[0] == stepCrowdSecReaderDelete), c.Argv[0] == "cscli":
		return isCrowdSecBlockCommand(c)
	case c.Builtin:
		return isBuiltinBlockCommand(c)
	case c.Argv[0] == "docker":
		// a reverse proxy stack goes with its containers and network, and leaves no network of its range behind
		return strings.Contains(c.Display(), " down --remove-orphans") && slicesContains(c.Argv, "compose") || strings.HasPrefix(c.Display(), "docker network rm ")
	case c.Argv[0] == qhostProgram:
		// the Stack block binds its folder as a source, and with --enable-deploy sets up the service and the area first
		return slicesContains([]string{"source add", "deploy-service setup", "area on"}, strings.Join(c.Argv[1:3], " "))
	case c.Argv[0] == "modprobe":
		return len(c.Argv) == 3 && c.Argv[1] == "--" // the KernelModule block
	case c.Argv[0] == "tailscale":
		// the TailscaleUp block: the key comes on standard input, never as an argument
		return strings.Join(c.Argv[:3], " ") == "tailscale up --auth-key=file:/dev/stdin" && len(c.Secret) > 0
	case c.Argv[0] == "systemctl", c.Argv[0] == "find", c.Argv[0] == "rm", c.Argv[0] == "rmdir":
		return isHostBlockCommand(c)
	}
	return len(c.Argv) > 4 && strings.Join(c.Argv[:4], " ") == aptHead
}

// isHostBlockCommand reports whether c is the command of a Service, Unschedule or OwnData block.
func isHostBlockCommand(c Command) bool {
	switch {
	case c.Argv[0] == "find":
		return strings.HasPrefix(c.Display(), "find /etc/cron.daily -maxdepth 1 -name aide -exec chmod 0644 ")
	case c.Argv[0] == "rm", c.Argv[0] == "rmdir":
		return !slices.ContainsFunc(c.Argv[1:], func(a string) bool {
			return !strings.HasPrefix(a, "-") && !strings.HasPrefix(a, recipe.DataRoot+"qhost-")
		})
	case strings.HasSuffix(c.Argv[len(c.Argv)-1], ".timer"):
		return slicesContains([]string{"mask", "stop"}, c.Argv[1])
	}
	return slicesContains([]string{"enable", "disable", "try-restart", "try-reload-or-restart"}, c.Argv[1])
}

// isCrowdSecBlockCommand reports whether c is a reader step with its fixed cscli command or cscli with collections
// of the fixed table.
func isCrowdSecBlockCommand(c Command) bool {
	if c.Builtin {
		want := readerAddArgv
		if c.Argv[0] == stepCrowdSecReaderDelete {
			want = readerDeleteArgv
		}
		return len(c.Argv) > 2 && recipe.NamePattern.MatchString(c.Argv[1]) && slices.Equal(c.Argv[2:], want)
	}
	return len(c.Argv) > 3 && c.Argv[1] == "collections" && (c.Argv[2] == "install" || c.Argv[2] == "remove") &&
		!slices.ContainsFunc(c.Argv[3:], func(n string) bool { return !recipe.IsCrowdSecCollection(n) })
}

func (w *recipeWorld) aptCalls() []string {
	var out []string
	for _, c := range w.calls {
		if strings.HasPrefix(c, "env ") {
			out = append(out, c)
		}
	}
	return out
}

func TestRecipeInstallKeepsASharedPackageThatWasThere(t *testing.T) {
	w := newRecipeWorld(t)
	w.installed["demo-lib"] = "2.0"
	if d, err := recipe.Detect(context.Background(), pkgReader{w.env}, w.recipe, recipe.NewState()); err != nil || d.Status != recipe.Partial {
		t.Fatalf("detect: %+v %v", d, err)
	}
	res := w.mustApply(ActionRecipeInstall, "demo-tool")
	calls := w.aptCalls()
	if len(calls) != 1 || !strings.HasSuffix(calls[0], "install --no-upgrade -- demo-tool") {
		t.Fatalf("apt calls %q", calls)
	}
	if w.installed["demo-lib"] != "2.0" || w.installed["demo-tool"] == "" {
		t.Fatalf("packages %v", w.installed)
	}
	if e := w.state().Recipes["demo-tool"]; len(e.Packages) != 1 || e.Packages[0] != "demo-tool" {
		t.Fatalf("the entry must name only the package qhost installed: %+v", e)
	}
	if _, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if w.installed["demo-lib"] != "2.0" || len(w.installed) != 1 {
		t.Fatalf("undo touched a package it did not install: %v", w.installed)
	}
}

func TestRecipeRemoveLeavesPackagesQhostDidNotInstall(t *testing.T) {
	w := newRecipeWorld(t)
	w.installed["demo-lib"] = "2.0"
	w.mustApply(ActionRecipeInstall, "demo-tool")
	res := w.mustApply(ActionRecipeRemove, "demo-tool")
	if _, ok := w.installed["demo-tool"]; ok || w.installed["demo-lib"] != "2.0" {
		t.Fatalf("packages after remove: %v", w.installed)
	}
	if _, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.installed["demo-tool"]; !ok || w.installed["demo-lib"] != "2.0" {
		t.Fatalf("packages after the undo of the removal: %v", w.installed)
	}
}

func TestRecipeRemoveOfATakenOverToolOnlyEndsTheLead(t *testing.T) {
	w := newRecipeWorld(t)
	w.installed["demo-tool"], w.installed["demo-lib"] = "0.9", "0.9"
	w.sd.units[demoUnit] = [2]string{"active", "enabled"}
	w.mustApply(ActionRecipeTakeOver, "demo-tool")
	w.calls = nil
	w.mustApply(ActionRecipeRemove, "demo-tool")
	for _, c := range w.calls {
		if !strings.HasPrefix(c, "[builtin] recipe-state") {
			t.Fatalf("remove of a taken-over tool ran %q", c)
		}
	}
	if len(w.installed) != 2 || w.sd.units[demoUnit] != [2]string{"active", "enabled"} {
		t.Fatalf("the tool changed: %v %v", w.installed, w.sd.units)
	}
	if _, ok := w.state().Recipes["demo-tool"]; ok {
		t.Fatal("the entry stays")
	}
}

func TestRecipeEntryCarriesTheJournalIDsOfItsWriters(t *testing.T) {
	w := newRecipeWorld(t)
	inst := w.mustApply(ActionRecipeInstall, "demo-tool")
	if got := w.state().Recipes["demo-tool"].Journal; len(got) != 1 || got[0] != inst.Entry.ID {
		t.Fatalf("after install %v, want %s", got, inst.Entry.ID)
	}
	conf := w.mustApply(ActionRecipeConfigure, "demo-tool", "mode=loud")
	if got := w.state().Recipes["demo-tool"].Journal; len(got) != 2 || got[0] != inst.Entry.ID || got[1] != conf.Entry.ID {
		t.Fatalf("after configure %v", got)
	}
	w2 := newRecipeWorld(t)
	w2.installed["demo-tool"], w2.installed["demo-lib"] = "0.9", "0.9"
	take := w2.mustApply(ActionRecipeTakeOver, "demo-tool")
	if got := w2.state().Recipes["demo-tool"].Journal; len(got) != 1 || got[0] != take.Entry.ID {
		t.Fatalf("after take-over %v, want %s", got, take.Entry.ID)
	}
}

// onRocky turns the invented host into one of the RHEL family: the package manager is dnf and rpm lists
// what is installed.
func (w *recipeWorld) onRocky() {
	w.env.FS.(fstest.MapFS)["etc/os-release"] = &fstest.MapFile{Data: []byte("ID=rocky\nID_LIKE=\"rhel centos fedora\"\n")}
}

func TestRecipeInstallIsRefusedOnDnfBeforeAnyChange(t *testing.T) {
	w := newRecipeWorld(t)
	w.onRocky()
	_, err := w.apply(ActionRecipeInstall, "demo-tool")
	if err == nil || !strings.Contains(err.Error(), "not in the package sources of this system") || !strings.Contains(err.Error(), "EPEL") {
		t.Fatalf("install on dnf: %v", err)
	}
	if len(w.calls) != 0 || len(w.installed) != 0 {
		t.Fatalf("install on dnf changed something: %v %v", w.calls, w.installed)
	}
}

func TestRecipeTakeOverStaysPossibleOnDnf(t *testing.T) {
	w := newRecipeWorld(t)
	w.onRocky()
	w.installed["demo-tool"], w.installed["demo-lib"] = "0.9-1", "0.9-1"
	w.sd.units[demoUnit] = [2]string{"active", "enabled"}
	w.mustApply(ActionRecipeTakeOver, "demo-tool")
	if e := w.state().Recipes["demo-tool"]; e.Origin != recipe.OriginTakenOver {
		t.Fatalf("%+v", e)
	}
}

func TestRecipeInstallSentenceNotesPodmanAndOnlyThen(t *testing.T) {
	rocky := fstest.MapFS{"etc/os-release": {Data: []byte("ID=rocky\nID_LIKE=\"rhel fedora\"\n")}}
	for rpm, want := range map[string]bool{"podman-docker 0:1.0-1\n": true, "bash 0:5.1-1\n": false} {
		env := pkgmgr.Env{FS: rocky, Run: func(context.Context, string, ...string) ([]byte, error) { return []byte(rpm), nil }}
		reg, err := recipe.NewRegistry(recipes.DockerRecipe())
		if err != nil {
			t.Fatal(err)
		}
		plan, err := recipeActions{env: env, recipes: reg}.planInstall([]string{"docker"})
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(plan.Sentence, "Note: Podman is installed"); got != want {
			t.Errorf("%q: notice shown %v, want %v: %q", rpm, got, want, plan.Sentence)
		}
	}
}

func TestRecipeInstallRestartsTheServiceAfterItsFiles(t *testing.T) {
	w := newRecipeWorld(t)
	plan, err := w.runner.Registry.Describe(ActionRecipeInstall, []string{"demo-tool"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var verbs []string
	for _, c := range plan.Commands {
		switch {
		case c.Builtin && c.Argv[0] == stepFileWrite:
			verbs = append(verbs, "write")
		case c.Argv[0] == "systemctl":
			verbs = append(verbs, c.Argv[1])
		}
	}
	if got := strings.Join(verbs, " "); got != "write enable try-restart" {
		t.Fatalf("steps %q", got)
	}
	res := w.mustApply(ActionRecipeInstall, "demo-tool")
	if _, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatalf("undo with the restart part: %v", err)
	}
	if len(w.installed) != 0 || len(w.sd.units) != 0 {
		t.Fatalf("host after undo: %v %v", w.installed, w.sd.units)
	}
}

func TestRecipeFileInAFolderThePackageCreates(t *testing.T) {
	w := newRecipeWorld(t)
	w.pkgDir = filepath.Join(w.root, "etc/demo.d")
	for i, st := range w.recipe.Steps {
		if f, ok := st.(recipe.File); ok {
			f.Path = w.pkgDir + "/demo-tool.conf"
			w.recipe.Steps[i] = f
		}
	}
	reg, err := recipe.NewRegistry(w.recipe)
	if err != nil {
		t.Fatal(err)
	}
	r := NewRegistry()
	if err := RegisterRecipeActions(r, RecipeHost{Env: w.env, Services: hostservices.Reader{Exec: w.sd.show}, Recipes: reg}); err != nil {
		t.Fatal(err)
	}
	w.runner.Registry = r
	res := w.mustApply(ActionRecipeInstall, "demo-tool", "mode=loud")
	if w.file("etc/demo.d/demo-tool.conf") != "mode = loud\n" {
		t.Fatal("the file was not written")
	}
	if _, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if len(w.installed) != 0 || w.file("etc/demo.d/demo-tool.conf") != "" {
		t.Fatalf("host after undo: %v %q", w.installed, w.file("etc/demo.d/demo-tool.conf"))
	}
}

func TestFileWriteStillRefusesAMissingFolder(t *testing.T) {
	_, err := captureFile(filepath.Join(t.TempDir(), "gone", "x.conf"))
	var r *RefusedError
	if !errors.As(err, &r) || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("capture: %v", err)
	}
}
