package hostchange

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// newModuleWorld is a stack world on the host of osRelease with the container recipe demo-box, which needs the kernel
// module wireguard on RHEL 9.
func newModuleWorld(t *testing.T, osRelease string) (*recipeWorld, string) {
	t.Helper()
	w, _ := newStackWorld(t)
	if err := os.Mkdir(filepath.Join(w.root, "etc", "modules-load.d"), 0o750); err != nil {
		t.Fatal(err)
	}
	reg, err := recipe.NewRegistry(recipe.Recipe{
		Name: demoStack, Title: recipe.Text{EN: "Demo box", DE: "Demo-Box"}, Summary: recipe.Text{EN: "A box.", DE: "Eine Box."},
		Steps: []recipe.Step{
			recipe.KernelModule{Name: "wireguard", RHELMajors: []string{"9"}},
			recipe.Stack{Files: []recipe.StackFile{{Name: "compose.yaml", Template: "c"}}},
		},
		Templates: fstest.MapFS{"c": {Data: []byte("name: demo-box\n")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	env := w.env
	env.FS = fstest.MapFS{"etc/os-release": {Data: []byte(osRelease)}}
	r := NewRegistry()
	if err := RegisterRecipeActions(r, RecipeHost{Env: env, Services: hostservices.Reader{Exec: w.sd.show}, Recipes: reg}); err != nil {
		t.Fatal(err)
	}
	w.runner.Registry = r
	return w, recipe.ModulePath("wireguard")
}

const (
	moduleRocky9  = "ID=rocky\nVERSION_ID=9.5\n"
	moduleRocky10 = "ID=rocky\nVERSION_ID=10.0\n"
)

func loads(calls []string) bool { return slices.Contains(calls, "modprobe -- wireguard") }

func TestKernelModuleIsWrittenAndLoadedOnRHEL9(t *testing.T) {
	w, path := newModuleWorld(t, moduleRocky9)
	plan, err := w.runner.Registry.Preview(ActionRecipeInstall, []string{demoStack})
	if err != nil || !strings.Contains(plan.Sentence, path) || !strings.Contains(plan.Sentence, "never unloads") ||
		!strings.Contains(commandsText(plan.Commands), "modprobe -- wireguard") {
		t.Fatalf("the plan does not name the module: %v %q", err, plan.Sentence)
	}
	install := w.mustApply(ActionRecipeInstall, demoStack)
	if b, err := os.ReadFile(path); err != nil || string(b) != recipe.Head+"wireguard\n" || !loads(w.calls) {
		t.Fatalf("after the install: %q %v, calls %q", b, err, w.calls)
	}
	if _, ok := w.state().Files[path]; !ok {
		t.Fatal("the state file does not record the module file")
	}
	if _, err := w.runner.Undo(context.Background(), install.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the undo of the install left the module file: %v", err)
	}
}

func TestKernelModuleRemovalAndItsUndo(t *testing.T) {
	w, path := newModuleWorld(t, moduleRocky9)
	w.mustApply(ActionRecipeInstall, demoStack)
	w.calls = nil
	remove := w.mustApply(ActionRecipeRemove, demoStack)
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) || strings.Contains(strings.Join(w.calls, " "), "modprobe") {
		t.Fatalf("the removal must take the file and unload nothing: %v %q", err, w.calls)
	}
	if _, err := w.runner.Undo(context.Background(), remove.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the undo did not put the module file back: %v", err)
	}
}

// An install of an earlier release has no module file: configure brings it.
func TestKernelModuleComesWithConfigure(t *testing.T) {
	w, path := newModuleWorld(t, moduleRocky9)
	w.mustApply(ActionRecipeInstall, demoStack)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	w.calls = nil
	w.mustApply(ActionRecipeConfigure, demoStack)
	if _, err := os.Stat(path); err != nil || !loads(w.calls) {
		t.Fatalf("configure did not bring the module: %v %q", err, w.calls)
	}
}

func TestKernelModuleLeavesAForeignFile(t *testing.T) {
	w, path := newModuleWorld(t, moduleRocky9)
	const foreign = "# mine\nwireguard\n"
	if err := os.WriteFile(path, []byte(foreign), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := w.apply(ActionRecipeInstall, demoStack); err == nil || !strings.Contains(err.Error(), "move it away") {
		t.Fatalf("the install must refuse the foreign file: %v", err)
	}
	if b, _ := os.ReadFile(path); string(b) != foreign || loads(w.calls) {
		t.Fatalf("the refused install touched the host: %q %q", b, w.calls)
	}
}

func TestNoKernelModuleElsewhere(t *testing.T) {
	for _, osRelease := range []string{"ID=debian\nVERSION_CODENAME=bookworm\n", "ID=ubuntu\nVERSION_CODENAME=noble\n", moduleRocky10} {
		w, path := newModuleWorld(t, osRelease)
		for _, id := range []string{ActionRecipeInstall, ActionRecipeConfigure, ActionRecipeRemove} {
			plan, err := w.runner.Registry.Describe(id, []string{demoStack}, nil)
			if err != nil || strings.Contains(plan.Sentence, "module") || strings.Contains(commandsText(plan.Commands), "modules-load") ||
				strings.Contains(commandsText(plan.Commands), "modprobe") {
				t.Fatalf("%q: the plan of %s names the module: %v %q", osRelease, id, err, plan.Sentence)
			}
		}
		w.mustApply(ActionRecipeInstall, demoStack)
		w.mustApply(ActionRecipeRemove, demoStack)
		if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) || loads(w.calls) {
			t.Fatalf("%q: a module step ran: %v %q", osRelease, err, w.calls)
		}
	}
}
