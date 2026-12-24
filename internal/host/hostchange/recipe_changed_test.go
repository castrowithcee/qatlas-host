package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

const (
	demoConf   = "etc/demo-tool.conf"
	handEdit   = "mode = quiet\nlimit = 7\n"
	imageStack = "image-box"
)

func (w *recipeWorld) write(name, content string) {
	w.t.Helper()
	if err := os.WriteFile(filepath.Join(w.root, name), []byte(content), 0o640); err != nil {
		w.t.Fatal(err)
	}
}

// refused runs an action that must stop at files changed by hand before anything runs, and returns them.
func (w *recipeWorld) refused(action string, args ...string) []FileChange {
	w.t.Helper()
	calls := len(w.calls)
	_, err := w.apply(action, args...)
	var ref *RefusedError
	if !errors.As(err, &ref) || len(ref.Changed) == 0 || ref.Override != "" {
		w.t.Fatalf("%s was not refused for a changed file: %v", action, err)
	}
	for _, c := range ref.Changed {
		if !strings.Contains(ref.Msg, c.Path) {
			w.t.Errorf("the refusal does not name %s: %s", c.Path, ref.Msg)
		}
	}
	if len(w.calls) != calls {
		w.t.Errorf("something ran: %v", w.calls[calls:])
	}
	return ref.Changed
}

// asPreviousRelease takes what this release added out of the state file; without journal its entries go too.
func (w *recipeWorld) asPreviousRelease(journal bool) {
	w.t.Helper()
	data, err := json.Marshal(map[string]any{"format": 1, "recipes": w.state().Recipes})
	if err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(recipeStatePath, data, 0o640); err != nil {
		w.t.Fatal(err)
	}
	if journal {
		return
	}
	entries, _ := filepath.Glob(filepath.Join(w.root, "host", "journal", "*.json"))
	for _, e := range entries {
		if err := os.Remove(e); err != nil {
			w.t.Fatal(err)
		}
	}
}

// commit commits the files of a stack as they are, as a person may with the deploy service.
func (w *recipeWorld) commit(files ...string) {
	w.t.Helper()
	for i, f := range files {
		files[i] = strings.TrimPrefix(f, "srv/stacks/")
	}
	if err := stackService.Commit(context.Background(), recipe.StackRoot, files, false); err != nil {
		w.t.Fatal(err)
	}
}

// template changes what the demo recipe renders, as another release of qhost may.
func (w *recipeWorld) template(content string) {
	w.recipe.Templates.(fstest.MapFS)["demo.tmpl"].Data = []byte(content)
}

func TestConfigureAsksOnlyForAFileThatWasChanged(t *testing.T) {
	w := newRecipeWorld(t)
	w.mustApply(ActionRecipeInstall, "demo-tool")
	w.mustApply(ActionRecipeConfigure, "demo-tool", "mode=loud")

	w.write(demoConf, handEdit)
	got := w.refused(ActionRecipeConfigure, "demo-tool", "mode=loud")
	if len(got) != 1 || got[0].Remove || w.file(demoConf) != handEdit {
		t.Fatalf("%+v %q", got, w.file(demoConf))
	}
	if diff := strings.Join(got[0].Diff, "\n"); !strings.Contains(diff, "-limit = 7") || !strings.Contains(diff, "+mode = loud") {
		t.Errorf("diff %s", diff)
	}

	if err := os.Remove(filepath.Join(w.root, demoConf)); err != nil {
		t.Fatal(err)
	}
	w.mustApply(ActionRecipeConfigure, "demo-tool", "mode=quiet")
	if w.file(demoConf) != "mode = quiet\n" {
		t.Errorf("a missing file is not written new: %q", w.file(demoConf))
	}
}

func TestReplaceHoldsForTheShownContentOnlyAndUndoBringsItBack(t *testing.T) {
	w := newRecipeWorld(t)
	w.mustApply(ActionRecipeInstall, "demo-tool")
	w.write(demoConf, handEdit)
	shown := w.refused(ActionRecipeConfigure, "demo-tool", "mode=loud")[0]
	w.write(demoConf, handEdit+"more = 1\n")
	again := w.refused(ActionRecipeConfigure, "demo-tool", "mode=loud", shown.Option())[0]
	if again.Version == shown.Version {
		t.Fatal("the version does not change with the content")
	}
	res := w.mustApply(ActionRecipeConfigure, "demo-tool", "mode=loud", again.Option())
	if w.file(demoConf) != "mode = loud\n" || !strings.Contains(res.Entry.Sentence, "was made to "+w.root+"/"+demoConf+" by hand is given up") {
		t.Errorf("%q %s", w.file(demoConf), res.Entry.Sentence)
	}
	w.mustApply(ActionRecipeConfigure, "demo-tool", "mode=quiet")
	last, err := w.runner.Journal.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{last[0].ID, res.Entry.ID} {
		if undo, err := w.runner.Undo(context.Background(), id); err != nil || undo.Entry.Result != ResultApplied {
			t.Fatalf("%v %+v", err, undo.Entry)
		}
	}
	if w.file(demoConf) != handEdit+"more = 1\n" {
		t.Errorf("after the undo: %q", w.file(demoConf))
	}
	w.refused(ActionRecipeConfigure, "demo-tool", "mode=loud")
}

func TestReplaceArgumentIsChecked(t *testing.T) {
	w := newRecipeWorld(t)
	w.mustApply(ActionRecipeInstall, "demo-tool")
	for _, a := range []string{OptionReplaceChanged, OptionReplaceChanged + "all", OptionReplaceChanged + strings.Repeat("0", 32) + ":etc/x",
		OptionReplaceChanged + "0:/etc/x"} {
		if _, err := w.apply(ActionRecipeConfigure, "demo-tool", a); !errors.As(err, new(*ArgumentError)) {
			t.Errorf("%s: %v", a, err)
		}
	}
	w.installed["demo-tool"] = "1"
	if _, err := w.apply(ActionRecipeTakeOver, "demo-tool", OptionReplaceChanged+strings.Repeat("0", 32)+":/etc/x"); err == nil {
		t.Error("a take-over takes the option, although it writes no file")
	}
}

func TestInstallAgainAfterARemovalUsesTheFilesThatStayed(t *testing.T) {
	w := newRecipeWorld(t)
	w.mustApply(ActionRecipeInstall, "demo-tool", "mode=loud")
	w.write(demoConf, handEdit)
	w.mustApply(ActionRecipeRemove, "demo-tool") // the file stays, so the removal loses nothing
	if w.file(demoConf) != handEdit {
		t.Fatalf("after the removal: %q", w.file(demoConf))
	}
	shown := w.refused(ActionRecipeInstall, "demo-tool")
	w.mustApply(ActionRecipeInstall, "demo-tool", shown[0].Option())
	w.mustApply(ActionRecipeRemove, "demo-tool")
	w.mustApply(ActionRecipeInstall, "demo-tool", "mode=loud")
	if w.file(demoConf) != "mode = loud\n" {
		t.Errorf("%q", w.file(demoConf))
	}
}

func TestStateOfThePreviousReleaseIsProvedByTheJournal(t *testing.T) {
	w := newRecipeWorld(t)
	w.mustApply(ActionRecipeInstall, "demo-tool")
	w.asPreviousRelease(true)
	w.template("# new\nmode = {{.mode}}\n")
	w.mustApply(ActionRecipeConfigure, "demo-tool", "mode=loud")
	if w.file(demoConf) != "# new\nmode = loud\n" || len(w.state().Files) != 1 {
		t.Fatalf("%q %+v", w.file(demoConf), w.state())
	}
	w.asPreviousRelease(true)
	w.write(demoConf, handEdit)
	w.refused(ActionRecipeConfigure, "demo-tool", "mode=loud")
}

func TestStateOfThePreviousReleaseWithoutAJournalIsComparedWithTheTemplate(t *testing.T) {
	w := newRecipeWorld(t)
	w.mustApply(ActionRecipeInstall, "demo-tool", "mode=loud")
	w.asPreviousRelease(false)
	w.template(recipe.Head + "mode = {{.mode}}\n")
	w.write(demoConf, "# Written by qhost.\nmode = loud\n") // the head of the previous release
	w.mustApply(ActionRecipeConfigure, "demo-tool", "mode=quiet")
	if w.file(demoConf) != recipe.Head+"mode = quiet\n" {
		t.Fatalf("%q", w.file(demoConf))
	}
	w.asPreviousRelease(false)
	w.write(demoConf, "# Written by qhost.\nmode = loud\n") // not what the stored settings give
	w.refused(ActionRecipeConfigure, "demo-tool", "mode=quiet")
}

func TestTakenOverToolKeepsAFileThatQhostNeverWrote(t *testing.T) {
	w := newRecipeWorld(t)
	w.installed["demo-tool"], w.installed["demo-lib"] = "1", "1"
	w.sd.units[demoUnit] = [2]string{"active", "enabled"}
	w.write(demoConf, "mine\n")
	w.mustApply(ActionRecipeTakeOver, "demo-tool")
	w.refused(ActionRecipeConfigure, "demo-tool")
}

// meddler changes the host right before the first command that contains step.
type meddler struct {
	w    *recipeWorld
	step string
	do   func()
}

func (m *meddler) Run(ctx context.Context, c Command) ([]byte, error) {
	if m.do != nil && strings.Contains(c.Display(), m.step) {
		m.do()
		m.do = nil
	}
	return m.w.Run(ctx, c)
}

func TestAChangeBetweenTheCheckAndTheWriteIsNotLost(t *testing.T) {
	w := newRecipeWorld(t)
	w.mustApply(ActionRecipeInstall, "demo-tool")
	for name, do := range map[string]func(){
		"changed": func() { w.write(demoConf, handEdit) },
		"swapped": func() {
			w.write("etc/new", handEdit)
			if err := os.Rename(filepath.Join(w.root, "etc/new"), filepath.Join(w.root, demoConf)); err != nil {
				t.Error(err)
			}
		},
	} {
		w.write(demoConf, "mode = quiet\n")
		w.runner.Exec = &meddler{w: w, step: stepFileWrite, do: do}
		res, err := w.apply(ActionRecipeConfigure, "demo-tool", "mode=loud")
		if err != nil || res.Entry.Result == ResultApplied || w.file(demoConf) != handEdit {
			t.Errorf("%s: %v %+v %q", name, err, res.Entry, w.file(demoConf))
		}
	}
	// a file that somebody writes after qhost, before a later command fails, stays too
	w.write(demoConf, "mode = quiet\n")
	w.sd.stuck = true
	w.runner.Exec = &meddler{w: w, step: "systemctl", do: func() { w.write(demoConf, handEdit) }}
	if res, err := w.apply(ActionRecipeConfigure, "demo-tool", "mode=loud"); err != nil || res.Entry.Result == ResultApplied || w.file(demoConf) != handEdit {
		t.Errorf("after the write: %v %+v %q", err, res.Entry, w.file(demoConf))
	}
}

func TestAFileThatAppearsDuringTheInstallIsNotLost(t *testing.T) {
	w := newRecipeWorld(t)
	w.runner.Exec = &meddler{w: w, step: stepFileWrite, do: func() { w.write(demoConf, handEdit) }}
	res, err := w.apply(ActionRecipeInstall, "demo-tool")
	if err != nil || res.Entry.Result != ResultRestored || w.file(demoConf) != handEdit || len(w.installed) != 0 {
		t.Errorf("%v %+v %q", err, res.Entry, w.file(demoConf))
	}
}

// newImageWorld has a container recipe with an image in compose.yaml and one in .env, installed.
func newImageWorld(t *testing.T) *recipeWorld {
	t.Helper()
	w, _ := newStackWorld(t)
	box := demoRecipe(w.root)
	box.Name, box.Backends = imageStack, nil
	box.Settings = append(box.Settings[:1:1], recipe.Setting{Key: "job", Kind: tui.FieldText, Default: "acme/job:1.0.0", Label: box.Title, Help: box.Title})
	box.Steps = []recipe.Step{recipe.Stack{Files: []recipe.StackFile{{Name: "compose.yaml", Template: "c"}, {Name: ".env", Template: "e"}}}}
	box.Templates = fstest.MapFS{
		"c": {Data: []byte("services:\n  app:\n    image: acme/app:1.2.0\n    command: {{.mode}}\n  job:\n    image: ${JOB}\n")},
		"e": {Data: []byte("JOB={{.job}}\n")},
	}
	reg, err := recipe.NewRegistry(w.recipe, box)
	if err != nil {
		t.Fatal(err)
	}
	r := NewRegistry()
	if err := RegisterRecipeActions(r, RecipeHost{Env: w.env, Services: hostservices.Reader{Exec: w.sd.show}, Recipes: reg}); err != nil {
		t.Fatal(err)
	}
	w.runner.Registry = r
	w.mustApply(ActionRecipeInstall, imageStack)
	return w
}

func TestARaisedImageIsNoChangeByHandAndStays(t *testing.T) {
	const compose, env = "srv/stacks/image-box/compose.yaml", "srv/stacks/image-box/.env"
	for _, previous := range []bool{false, true} {
		w := newImageWorld(t)
		w.write(compose, strings.Replace(w.file(compose), "acme/app:1.2.0", "acme/app:1.4.0", 1))
		w.write(env, "JOB=acme/job:1.1.0\n")
		if previous {
			w.asPreviousRelease(false)
		}
		w.mustApply(ActionRecipeConfigure, imageStack, "mode=loud")
		if c := w.file(compose); !strings.Contains(c, "acme/app:1.4.0") || !strings.Contains(c, "command: loud") || w.file(env) != "JOB=acme/job:1.1.0\n" {
			t.Errorf("previous release %v: %s%s", previous, c, w.file(env))
		}
		w.mustApply(ActionRecipeConfigure, imageStack, "mode=quiet", "job=acme/job:2.0.0")
		if c := w.file(compose); !strings.Contains(c, "acme/app:1.4.0") || w.file(env) != "JOB=acme/job:2.0.0\n" {
			t.Errorf("the second time: %s%s", c, w.file(env))
		}
	}
}

func TestReplacingAChangedStackFileNeverLowersItsImage(t *testing.T) {
	const compose = "srv/stacks/image-box/compose.yaml"
	w := newImageWorld(t)
	w.write(compose, strings.Replace(w.file(compose), "acme/app:1.2.0", "acme/app:1.4.0-alpine\n    user: demo", 1))
	shown := w.refused(ActionRecipeConfigure, imageStack)
	if diff := strings.Join(shown[0].Diff, "\n"); strings.Contains(diff, "-    image:") || !strings.Contains(diff, "-    user: demo") {
		t.Errorf("the diff shows an image that stays: %s", diff)
	}
	w.mustApply(ActionRecipeConfigure, imageStack, shown[0].Option())
	if c := w.file(compose); !strings.Contains(c, "acme/app:1.4.0-alpine") || strings.Contains(c, "user:") {
		t.Errorf("%s", c)
	}
}

func TestStackRemovalAsksForAChangedFile(t *testing.T) {
	const compose, env = "srv/stacks/image-box/compose.yaml", "srv/stacks/image-box/.env"
	w := newImageWorld(t)
	w.write(compose, strings.Replace(w.file(compose), "1.2.0", "1.4.0", 1))
	edited := w.file(env) + "EXTRA=" + sha256Hex([]byte(t.Name()))[:10] + "\n"
	w.write(env, edited)
	shown := w.refused(ActionRecipeRemove, imageStack)
	if len(shown) != 1 || !shown[0].Remove || !shown[0].Uncommitted || !strings.HasSuffix(shown[0].Path, ".env") || !strings.Contains(strings.Join(shown[0].Diff, "\n"), "-EXTRA="+hiddenValue) {
		t.Fatalf("%+v", shown)
	}
	if _, err := w.apply(ActionRecipeRemove, imageStack, shown[0].Option()); err == nil || !strings.Contains(err.Error(), "not committed") {
		t.Fatalf("an open change: %v", err)
	}
	w.commit(compose, env)
	res := w.mustApply(ActionRecipeRemove, imageStack, shown[0].Option())
	if w.file(env) != "" || w.file(compose) != "" || len(w.state().Files) != 0 {
		t.Errorf("after the removal: %q %+v", w.file(env), w.state())
	}
	if undo, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil || undo.Entry.Result != ResultApplied || w.file(env) != edited {
		t.Errorf("after the undo: %v %+v %q", err, undo.Entry, w.file(env))
	}
}

func TestAChangeDuringARemovalIsNotLost(t *testing.T) {
	const compose, env = "srv/stacks/image-box/compose.yaml", "srv/stacks/image-box/.env"
	w := newImageWorld(t)
	edited := w.file(env) + "EXTRA=1\n"
	w.runner.Exec = &meddler{w: w, step: stepFileRemove + " " + filepath.Join(w.root, env), do: func() { w.write(env, edited) }}
	late, err := w.apply(ActionRecipeRemove, imageStack)
	if err != nil || late.Entry.Result != ResultRestored || w.file(env) != edited || w.file(compose) == "" {
		t.Errorf("a change during the removal: %v %+v %q %q", err, late.Entry, w.file(env), w.file(compose))
	}
}

func TestSwitchProxyAsksForAChangedFileOfTheOldProxy(t *testing.T) {
	const compose = "srv/stacks/traefik/compose.yaml"
	w, _, _ := newSwitchWorld(t)
	written := w.file(compose)
	w.write(compose, written+"# mine\n")
	// An open change refuses the switch before anything changes, also with the option.
	open := w.refused(ActionProxySwitch, recipe.CaddyRecipeName)
	if again := w.refused(ActionProxySwitch, recipe.CaddyRecipeName, open[0].Option()); !again[0].Uncommitted || w.file(compose) != written+"# mine\n" {
		t.Fatalf("%+v", again)
	}
	// Discarded, the file is what was written and nothing is asked; committed, it is asked for.
	w.write(compose, written)
	if _, err := w.apply(ActionProxySwitch, recipe.CaddyRecipeName, "--replace-changed="+open[0].Version+":/nowhere"); err != nil {
		t.Fatalf("after the discard: %v", err)
	}
	w, _, _ = newSwitchWorld(t)
	w.write(compose, w.file(compose)+"# mine\n")
	w.commit(compose)
	shown := w.refused(ActionProxySwitch, recipe.CaddyRecipeName)
	if len(shown) != 1 || !shown[0].Remove {
		t.Fatalf("%+v", shown)
	}
	w.mustApply(ActionProxySwitch, recipe.CaddyRecipeName, shown[0].Option())
	if w.file(compose) != "" {
		t.Error("the old stack is still there")
	}
	for path := range w.state().Files {
		if !strings.Contains(path, "/caddy/") {
			t.Errorf("the state still holds %s", path)
		}
	}
}
