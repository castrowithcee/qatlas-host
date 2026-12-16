package hostchange

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// fakeVault is the vault of the host service as the recipe steps see it.
type fakeVault struct {
	values   map[string]string
	deleted  []string
	ready    error
	storeErr error
}

func (v *fakeVault) Ready(context.Context) error { return v.ready }
func (v *fakeVault) Store(_ context.Context, rec, key, value string) error {
	if v.storeErr != nil {
		return v.storeErr
	}
	v.values[recipe.SecretName(rec, key)] = value
	return nil
}
func (v *fakeVault) Delete(_ context.Context, rec, key string) error {
	v.deleted = append(v.deleted, recipe.SecretName(rec, key))
	delete(v.values, recipe.SecretName(rec, key))
	return nil
}

// crowdsecWorld wraps the recipe world with a recipe that has the CrowdSec steps, an invented cscli and a vault.
type crowdsecWorld struct {
	*recipeWorld
	vault       *fakeVault
	bouncers    map[string]bool
	collections []string
	keys        []string
	reloads     int
	addFails    bool
	printed     string // what 'bouncers add' prints instead of a fresh key, when set
}

const demoSec = "demo-sec"

func (w *crowdsecWorld) Run(ctx context.Context, c Command) ([]byte, error) {
	switch {
	case c.Builtin && (c.Argv[0] == stepCrowdSecReaderAdd || c.Argv[0] == stepCrowdSecReaderDelete):
		w.calls = append(w.calls, c.Display())
		return nil, runCrowdSecStep(ctx, c)
	case c.Argv[0] == "cscli" && c.Argv[2] == "install":
		w.calls = append(w.calls, c.Display())
		for _, n := range c.Argv[3:] {
			if !slices.Contains(w.collections, n) {
				w.collections = append(w.collections, n)
			}
		}
		return nil, nil
	case c.Argv[0] == "cscli" && c.Argv[2] == "remove":
		w.calls = append(w.calls, c.Display())
		w.collections = slices.DeleteFunc(w.collections, func(n string) bool { return slices.Contains(c.Argv[3:], n) })
		return nil, nil
	case c.Argv[0] == "systemctl" && c.Argv[1] == "try-reload-or-restart":
		w.calls = append(w.calls, c.Display())
		w.reloads++
		return nil, nil
	}
	return w.recipeWorld.Run(ctx, c)
}

// cscli answers the calls the built-in steps and the checks make; without the package there is no cscli.
func (w *crowdsecWorld) cscli(_ context.Context, args ...string) ([]byte, []byte, error) {
	if _, ok := w.installed["demo-tool"]; !ok {
		return nil, nil, &exec.Error{Name: "cscli", Err: exec.ErrNotFound}
	}
	switch strings.Join(args, " ") {
	case "bouncers list -o json":
		var list []cscliItem
		for n := range w.bouncers {
			list = append(list, cscliItem{Name: n})
		}
		out, err := json.Marshal(list)
		return out, nil, err
	case "collections list -o json":
		var list []cscliItem
		for _, n := range w.collections {
			list = append(list, cscliItem{Name: n})
		}
		out, err := json.Marshal(map[string][]cscliItem{"collections": list})
		return out, nil, err
	case "bouncers add qhost-reader -o raw":
		key := rand.Text()
		if w.printed != "" {
			key = w.printed
		}
		if w.addFails {
			return []byte(key), []byte("cscli failed after printing " + key), errors.New("exit status 1")
		}
		if w.bouncers["qhost-reader"] {
			return nil, []byte("unable to create bouncer: bouncer qhost-reader already exists"), errors.New("exit status 1")
		}
		w.bouncers["qhost-reader"] = true
		w.keys = append(w.keys, key)
		return []byte(key), nil, nil
	case "bouncers delete qhost-reader":
		delete(w.bouncers, "qhost-reader")
		return nil, nil, nil
	}
	return nil, nil, fmt.Errorf("unexpected cscli %v", args)
}

func newCrowdSecWorld(t *testing.T) *crowdsecWorld {
	t.Helper()
	w := newRecipeWorld(t)
	rec := recipe.Recipe{
		Name: demoSec, Title: recipe.Text{EN: "Demo sec", DE: "Demo-Sec"}, Summary: recipe.Text{EN: "A demo.", DE: "Ein Demo."},
		Settings: []recipe.Setting{{Key: "collections", Kind: tui.FieldChoice, Choices: []string{"ssh"}, Default: "ssh",
			Label: recipe.Text{EN: "Watch", DE: "Überwachen"}, Help: recipe.Text{EN: "What.", DE: "Was."}}},
		Steps: []recipe.Step{
			recipe.Package{Names: []string{"demo-tool"}},
			recipe.Service{Unit: demoUnit},
			recipe.CrowdSecCollections{Setting: "collections"},
			recipe.CrowdSecReader{},
			recipe.Verify{Units: []string{demoUnit}},
		},
	}
	reg, err := recipe.NewRegistry(rec)
	if err != nil {
		t.Fatal(err)
	}
	r := NewRegistry()
	if err := RegisterRecipeActions(r, RecipeHost{Env: w.env, Services: hostservices.Reader{Exec: w.sd.show}, Recipes: reg}); err != nil {
		t.Fatal(err)
	}
	c := &crowdsecWorld{recipeWorld: w, vault: &fakeVault{values: map[string]string{}}, bouncers: map[string]bool{}}
	w.runner.Registry, w.runner.Exec, w.runner.Vault = r, c, c.vault
	old := cscli
	cscli = c.cscli
	t.Cleanup(func() { cscli = old })
	return c
}

// leaks returns where a value shows: the journal, the state file, the displayed commands or the result.
func (w *crowdsecWorld) leaks(res Result, value string) []string {
	var where []string
	files, _ := filepath.Glob(filepath.Join(w.root, "host", "journal", "*"))
	for _, f := range append(files, recipeStatePath) {
		if b, _ := os.ReadFile(f); strings.Contains(string(b), value) {
			where = append(where, f)
		}
	}
	entry, _ := json.Marshal(res.Entry)
	if strings.Contains(string(entry), value) {
		where = append(where, "the result")
	}
	if strings.Contains(strings.Join(w.calls, "\n"), value) {
		where = append(where, "a displayed command")
	}
	return where
}

const readerVaultName = "recipe-demo-sec-lapi-reader-key"

func TestCrowdSecInstallHandsTheReaderKeyToTheVaultOnly(t *testing.T) {
	w := newCrowdSecWorld(t)
	res := w.mustApply(ActionRecipeInstall, demoSec)
	if len(w.keys) != 1 || w.vault.values[readerVaultName] != w.keys[0] || !w.bouncers["qhost-reader"] {
		t.Fatalf("keys %d, vault %d entries, bouncers %v", len(w.keys), len(w.vault.values), w.bouncers)
	}
	if where := w.leaks(res, w.keys[0]); len(where) > 0 {
		t.Fatalf("the key shows in %v", where)
	}
	want := []string{
		"systemctl enable --now -- " + demoUnit,
		"cscli collections install crowdsecurity/sshd",
		"systemctl try-reload-or-restart -- crowdsec.service",
		"[builtin] crowdsec-reader-add demo-sec cscli bouncers add qhost-reader -o raw",
	}
	var got []string
	for _, c := range res.Entry.Commands {
		if strings.HasPrefix(c, "systemctl") || strings.Contains(c, "cscli") {
			got = append(got, c)
		}
	}
	if !slices.Equal(got, want) || !strings.Contains(res.Entry.Sentence, "'cscli bouncers add qhost-reader -o raw'") ||
		!strings.Contains(res.Entry.Sentence, readerVaultName) {
		t.Fatalf("commands %q\nsentence %q", res.Entry.Commands, res.Entry.Sentence)
	}
	if !slices.Equal(w.collections, []string{"crowdsecurity/sshd"}) || w.reloads != 1 {
		t.Fatalf("collections %v reloads %d", w.collections, w.reloads)
	}
}

func TestCrowdSecInstallReplacesABouncerLeftFromBefore(t *testing.T) {
	w := newCrowdSecWorld(t)
	w.bouncers["qhost-reader"] = true
	w.vault.values[readerVaultName] = "left-" + rand.Text()
	w.mustApply(ActionRecipeInstall, demoSec)
	if len(w.keys) != 1 || w.vault.values[readerVaultName] != w.keys[0] {
		t.Fatalf("the left bouncer was not replaced: keys %d", len(w.keys))
	}
}

func TestCrowdSecInstallRefusesWhenTheVaultCannotTakeTheKey(t *testing.T) {
	for name, set := range map[string]func(*crowdsecWorld){
		"no vault":     func(w *crowdsecWorld) { w.runner.Vault = nil },
		"vault locked": func(w *crowdsecWorld) { w.vault.ready = errors.New("the vault is locked") },
	} {
		w := newCrowdSecWorld(t)
		set(w)
		_, err := w.apply(ActionRecipeInstall, demoSec)
		var refused *RefusedError
		if !errors.As(err, &refused) || !strings.Contains(err.Error(), "vault of the host service") {
			t.Errorf("%s: %v", name, err)
		}
		if len(w.calls) != 0 || len(w.installed) != 0 {
			t.Errorf("%s: something ran: %v", name, w.calls)
		}
	}
}

func TestCrowdSecFailedReaderTakesTheInstallBack(t *testing.T) {
	for name, set := range map[string]func(*crowdsecWorld){
		"vault fails": func(w *crowdsecWorld) { w.vault.storeErr = errors.New("the vault is locked") },
		"cscli fails": func(w *crowdsecWorld) { w.addFails = true },
		"no key":      func(w *crowdsecWorld) { w.printed = "Error: no\nkey here" },
	} {
		w := newCrowdSecWorld(t)
		set(w)
		res, err := w.apply(ActionRecipeInstall, demoSec)
		if err != nil || res.Entry.Result != ResultRestored {
			t.Fatalf("%s: %v %+v", name, err, res.Entry)
		}
		if len(w.bouncers) != 0 || len(w.installed) != 0 || len(w.vault.values) != 0 {
			t.Errorf("%s: left behind bouncers %v packages %v vault %d", name, w.bouncers, w.installed, len(w.vault.values))
		}
		for _, k := range w.keys {
			if where := w.leaks(res, k); len(where) > 0 {
				t.Errorf("%s: the key shows in %v", name, where)
			}
		}
	}
}

func TestCrowdSecFailedAddHidesWhatCscliPrinted(t *testing.T) {
	w := newCrowdSecWorld(t)
	w.addFails, w.printed = true, rand.Text()
	res, _ := w.apply(ActionRecipeInstall, demoSec)
	if strings.Contains(res.Entry.Error, w.printed) || !strings.Contains(res.Entry.Error, "cscli failed after printing "+DefaultSecretLabel) {
		t.Fatalf("error %q", res.Entry.Error)
	}
}

func TestCrowdSecUndoAndRemoveDeleteTheReader(t *testing.T) {
	w := newCrowdSecWorld(t)
	res := w.mustApply(ActionRecipeInstall, demoSec)
	undone, err := w.runner.Undo(context.Background(), res.Entry.ID)
	if err != nil || undone.Entry.Result != ResultApplied || len(w.bouncers) != 0 || len(w.vault.values) != 0 ||
		!slices.Contains(undone.Entry.Commands, "[builtin] crowdsec-reader-delete demo-sec cscli bouncers delete qhost-reader") {
		t.Fatalf("undo: %v %+v bouncers %v vault %d", err, undone.Entry, w.bouncers, len(w.vault.values))
	}
	if len(w.installed) != 0 || !slices.Equal(w.collections, []string{"crowdsecurity/sshd"}) {
		t.Fatalf("undo of the install: packages %v collections %v", w.installed, w.collections)
	}

	w.mustApply(ActionRecipeInstall, demoSec)
	removed := w.mustApply(ActionRecipeRemove, demoSec)
	if len(w.bouncers) != 0 || len(w.vault.values) != 0 || !slices.Equal(w.vault.deleted, []string{readerVaultName, readerVaultName}) {
		t.Fatalf("remove: bouncers %v vault %v", w.bouncers, w.vault.deleted)
	}
	// The undo of a removal brings the packages back, but not the key, which nobody knows anymore.
	if _, err := w.runner.Undo(context.Background(), removed.Entry.ID); err != nil || len(w.bouncers) != 0 {
		t.Fatalf("undo of the removal: %v %v", err, w.bouncers)
	}
}

func TestCrowdSecConfigureInstallsOnlyMissingCollectionsAndItsUndoRemovesThem(t *testing.T) {
	w := newCrowdSecWorld(t)
	w.mustApply(ActionRecipeInstall, demoSec)
	w.calls, w.reloads = nil, 0
	w.mustApply(ActionRecipeConfigure, demoSec)
	if w.reloads != 0 || len(w.keys) != 1 || slices.ContainsFunc(w.calls, func(c string) bool { return strings.Contains(c, "cscli") }) {
		t.Fatalf("configure with everything there: calls %q keys %d", w.calls, len(w.keys))
	}
	w.collections = nil
	res := w.mustApply(ActionRecipeConfigure, demoSec)
	if !slices.Equal(w.collections, []string{"crowdsecurity/sshd"}) || w.reloads != 1 {
		t.Fatalf("configure: collections %v reloads %d", w.collections, w.reloads)
	}
	if _, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil || len(w.collections) != 0 || w.reloads != 2 {
		t.Fatalf("undo: %v collections %v reloads %d", err, w.collections, w.reloads)
	}
}

func TestCrowdSecTakeOverGivesQhostItsReadAccessOnlyAndRemoveTakesItAway(t *testing.T) {
	w := newCrowdSecWorld(t)
	w.installed["demo-tool"] = "1.0"
	w.sd.units[demoUnit] = [2]string{"active", "enabled"}
	// A bouncer of that name left from an earlier install is replaced, since nobody knows its key.
	w.bouncers["qhost-reader"] = true
	res := w.mustApply(ActionRecipeTakeOver, demoSec)
	if len(w.calls) != 2 || w.calls[0] != "[builtin] crowdsec-reader-add demo-sec cscli bouncers add qhost-reader -o raw" ||
		!w.bouncers["qhost-reader"] || len(w.keys) != 1 || w.vault.values[readerVaultName] != w.keys[0] {
		t.Fatalf("calls %q bouncers %v keys %d", w.calls, w.bouncers, len(w.keys))
	}
	if where := w.leaks(res, w.keys[0]); len(where) > 0 {
		t.Fatalf("the read key shows in %v", where)
	}
	w.mustApply(ActionRecipeRemove, demoSec)
	if len(w.bouncers) != 0 || len(w.vault.values) != 0 || w.installed["demo-tool"] != "1.0" {
		t.Fatalf("remove of the taken-over tool: bouncers %v vault %v packages %v", w.bouncers, w.vault.values, w.installed)
	}
}

func TestCrowdSecTakeOverRefusesWhenTheVaultCannotTakeTheKey(t *testing.T) {
	w := newCrowdSecWorld(t)
	w.installed["demo-tool"] = "1.0"
	w.sd.units[demoUnit] = [2]string{"active", "enabled"}
	w.vault.ready = errors.New("the vault is locked")
	if _, err := w.apply(ActionRecipeTakeOver, demoSec); err == nil || !strings.Contains(err.Error(), "the vault is locked") {
		t.Fatalf("take-over with a locked vault: %v", err)
	}
	if len(w.calls) != 0 || len(w.bouncers) != 0 {
		t.Fatalf("calls %q bouncers %v", w.calls, w.bouncers)
	}
}

func TestCrowdSecReaderStepsTakeTheirFixedCommandOnly(t *testing.T) {
	w := newCrowdSecWorld(t)
	w.installed["demo-tool"] = "1.0"
	for _, argv := range [][]string{
		{stepCrowdSecReaderAdd, demoSec, "cscli", "bouncers", "add", "qhost-reader", "--key", "x"},
		{stepCrowdSecReaderDelete, demoSec, "cscli", "bouncers", "delete", "other"},
		{stepCrowdSecReaderAdd, "../x", "cscli", "bouncers", "add", "qhost-reader", "-o", "raw"},
		{stepCrowdSecReaderAdd},
	} {
		if err := runCrowdSecStep(withRecipeVault(context.Background(), w.vault), Command{Argv: argv, Builtin: true}); err == nil ||
			!strings.Contains(err.Error(), "wrong arguments") {
			t.Errorf("%v: %v", argv, err)
		}
	}
	if len(w.bouncers) != 0 || len(w.vault.values) != 0 {
		t.Fatal("a step with other arguments changed something")
	}
}

// The bouncer gets its key from the cscli of the package crowdsec, and one transaction of rpm may install it first.
func TestCrowdSecIsInstalledBeforeItsBouncerOnTheRHELFamily(t *testing.T) {
	rec := recipe.Recipe{Name: "demo-tool", Steps: []recipe.Step{recipe.Package{Names: []string{"demo-first", "demo-second"}, RPMOrdered: true}}}
	for osRelease, want := range map[string]int{"ID=rocky\nVERSION_ID=\"9.4\"\n": 2, "ID=debian\n": 1} {
		a := recipeActions{env: pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte(osRelease)}},
			Run: func(context.Context, string, ...string) ([]byte, error) { return nil, nil }}}
		install, err := a.pkgInstallPart(rec.Steps[0].(recipe.Package), &recipeRun{})
		if err != nil {
			t.Fatal(err)
		}
		again, err := a.inversePart(recipePartState{Kind: partPkgRemove, State: fmt.Appendf(nil, `{"names":["demo-first","demo-second"],"ordered":%t}`, want == 2)})
		if err != nil {
			t.Fatal(err)
		}
		for name, p := range map[string]Plan{"install": install.plan, "undo of a removal": again} {
			lines := strings.Split(commandLines(p), "\n")
			if len(lines) != want || !strings.Contains(lines[0], "demo-first") || !strings.Contains(lines[want-1], "demo-second") {
				t.Errorf("%s on %q: %q", name, osRelease, lines)
			}
		}
	}
}
