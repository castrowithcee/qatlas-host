package hostchange

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/toolrelease/toolreleasetest"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

const demoRelease = "demo-release"

// releaseWorld is an invented host whose recipe is the release of a tool. Its administrator demo has a home below root.
type releaseWorld struct {
	*recipeWorld
	server *toolreleasetest.Server
	home   string
}

func newReleaseWorld(t *testing.T) releaseWorld {
	s := toolreleasetest.New(t)
	s.Publish(t, "v1.0.0", nil)
	w := newRecipeWorld(t, func(r *recipe.Recipe) {
		*r = recipe.Recipe{Name: demoRelease, Title: recipe.Text{EN: "Demo", DE: "Demo"}, Summary: recipe.Text{EN: "A demo.", DE: "Ein Demo."},
			Settings: []recipe.Setting{{Key: "user", Kind: tui.FieldText,
				Label: recipe.Text{EN: "User", DE: "Benutzer"}, Help: recipe.Text{EN: "User.", DE: "Benutzer."}}},
			Steps: []recipe.Step{s.Release()}}
	})
	home := filepath.Join(w.root, "home/demo")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	host := w.env.FS.(fstest.MapFS)
	host["etc/passwd"] = &fstest.MapFile{Data: []byte("root:x:0:0::/root:/bin/sh\ndemo:x:1000:1000::" + home + ":/bin/sh\n")}
	host["etc/group"] = &fstest.MapFile{Data: []byte("sudo:x:27:demo\ndemo:x:1000:\n")}
	recipes, env := releaseRecipes, releaseEnv
	reg, err := recipe.NewRegistry(w.recipe)
	if err != nil {
		t.Fatal(err)
	}
	releaseRecipes, releaseEnv = func() *recipe.Registry { return reg }, func() pkgmgr.Env { return w.env }
	t.Cleanup(func() { releaseRecipes, releaseEnv = recipes, env })
	return releaseWorld{w, s, home}
}

func (w releaseWorld) homeState(t *testing.T) string { return folders(t, w.home) + files(t, w.home) }

func (w releaseWorld) put(name, body string) {
	w.t.Helper()
	p := filepath.Join(w.home, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		w.t.Fatal(err)
	}
	// A new file, since the old one may still run.
	if err := os.WriteFile(p+".new", []byte(body), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.Rename(p+".new", p); err != nil {
		w.t.Fatal(err)
	}
}

// refusedWith runs a change that must be refused with this text and change nothing.
func (w releaseWorld) refusedWith(text, action string, args ...string) {
	w.t.Helper()
	before, state := w.homeState(w.t), w.file("qhost-etc/recipes.json")
	if _, err := w.apply(action, args...); err == nil || !strings.Contains(err.Error(), text) {
		w.t.Errorf("%s %v: %v, want %q", action, args, err, text)
	}
	if w.homeState(w.t) != before || w.file("qhost-etc/recipes.json") != state {
		w.t.Errorf("%s %v changed the host", action, args)
	}
}

func (w releaseWorld) undo(id string) {
	w.t.Helper()
	if res, err := w.runner.Undo(w.t.Context(), id); err != nil || res.Entry.Result != ResultApplied {
		w.t.Fatalf("undo: %v %+v", err, res.Entry)
	}
}

const (
	releaseProgram = ".local/bin/demotool"
	releaseUnit    = ".config/systemd/user/demotool.service"
)

func (w releaseWorld) version() string {
	return strings.TrimPrefix(w.file("home/demo/"+releaseProgram), strings.TrimSuffix(toolreleasetest.Program(""), "\n"))
}

func TestReleaseIsInstalledForTheAdministratorAndTakenBack(t *testing.T) {
	w := newReleaseWorld(t)
	before := w.homeState(t)
	res := w.mustApply(ActionRecipeInstall, demoRelease)
	if w.version() != "v1.0.0\n" || w.file("home/demo/.local/share/man/man1/demotool.1") == "" {
		t.Fatalf("home:\n%s", w.homeState(t))
	}
	e := w.state().Recipes[demoRelease]
	if e.Origin != recipe.OriginInstalled || e.Version != "v1.0.0" || e.Settings["user"] != "demo" || len(e.Packages) != 0 {
		t.Fatalf("state %+v", e)
	}
	commands := strings.Join(res.Entry.Commands, "\n")
	if !strings.Contains(commands, "[builtin] tool-release-install demo-release demo v1.0.0 < the verified archive demotool_v1.0.0_linux_") {
		t.Fatalf("commands %s", commands)
	}
	w.refusedWith("led by qhost already", ActionRecipeInstall, demoRelease)
	w.refusedWith("nothing to set up", ActionRecipeConfigure, demoRelease, "user=demo")
	w.undo(res.Entry.ID)
	if after := w.homeState(t); after != before || len(w.state().Recipes) != 0 {
		t.Fatalf("after the undo:\n%s", changedLines(before, after))
	}
}

func TestReleaseWithoutAValidSignatureIsNotInstalled(t *testing.T) {
	for name, change := range map[string]func(map[string][]byte){
		"signature": func(a map[string][]byte) { a["checksums.txt"] = append(a["checksums.txt"], '\n') },
		"checksum": func(a map[string][]byte) {
			for n := range a {
				if strings.HasSuffix(n, ".tar.gz") {
					a[n] = append([]byte{0}, a[n]...)
				}
			}
		},
	} {
		w := newReleaseWorld(t)
		w.server.Publish(t, "v1.1.0", change)
		w.refusedWith("verify release", ActionRecipeInstall, demoRelease)
		if entries, _ := w.runner.Journal.List(); len(entries) != 0 || len(w.calls) != 0 {
			t.Errorf("%s: %d entries, commands %v", name, len(entries), w.calls)
		}
	}
}

func TestReleaseGoesToNoOtherAccount(t *testing.T) {
	w := newReleaseWorld(t)
	w.refusedWith("root or a system account", ActionRecipeInstall, demoRelease, "user=root")
	w.refusedWith("no such local user", ActionRecipeInstall, demoRelease, "user=eve")
	w.runner.SudoUID = 4711
	w.refusedWith("name the user with user=<name>", ActionRecipeInstall, demoRelease)
	w.runner.RevertAfter = 10 * time.Minute
	w.refusedWith("neither act as a user", ActionRecipeInstall, demoRelease, "user=demo")
	if w.server.Asked != 0 {
		t.Errorf("%d requests", w.server.Asked)
	}
	w.runner.SudoUID, w.runner.RevertAfter = 0, 0
	w.mustApply(ActionRecipeInstall, demoRelease) // root itself takes the only administrator
}

func TestAToolThatIsThereIsTakenOver(t *testing.T) {
	w := newReleaseWorld(t)
	w.refusedWith("is not there to take over", ActionRecipeTakeOver, demoRelease)
	w.put(releaseProgram, toolreleasetest.Program("v0.5.0"))
	before := w.homeState(t)
	w.refusedWith("take it over", ActionRecipeInstall, demoRelease)
	w.mustApply(ActionRecipeTakeOver, demoRelease)
	if e := w.state().Recipes[demoRelease]; e.Origin != recipe.OriginTakenOver || e.Version != "v0.5.0" || e.Settings["user"] != "demo" {
		t.Fatalf("state %+v", e)
	}
	w.put(releaseUnit, "[Service]\n")
	removed := w.mustApply(ActionRecipeRemove, demoRelease)
	if len(w.state().Recipes) != 0 {
		t.Fatal("qhost still leads it")
	}
	if err := os.RemoveAll(filepath.Join(w.home, ".config")); err != nil {
		t.Fatal(err)
	}
	if after := w.homeState(t); after != before {
		t.Fatalf("the tool changed:\n%s", changedLines(before, after))
	}
	w.undo(removed.Entry.ID)
	if w.state().Recipes[demoRelease].Origin != recipe.OriginTakenOver || w.server.Asked != 0 {
		t.Fatal("the undo does not only bring back the lead")
	}
}

func TestAFileThatIsNotTheToolStaysAsItIs(t *testing.T) {
	w := newReleaseWorld(t)
	w.put(releaseProgram, "#!/bin/sh\necho mine\n")
	w.refusedWith("take it over", ActionRecipeInstall, demoRelease)
	w.refusedWith("does not answer as demotool", ActionRecipeTakeOver, demoRelease)
	if err := os.Remove(filepath.Join(w.home, releaseProgram)); err != nil {
		t.Fatal(err)
	}
	w.put(".local/share/man/man1/demotool.1", "mine\n")
	w.refusedWith("does not overwrite it", ActionRecipeInstall, demoRelease)
}

func TestRemovalFollowsTheUpdatesOfTheToolAndItsUndoBringsTheSameVersionBack(t *testing.T) {
	w := newReleaseWorld(t)
	installed := w.mustApply(ActionRecipeInstall, demoRelease)
	w.server.Publish(t, "v1.1.0", nil)
	w.server.Publish(t, "v1.2.0", nil)
	w.put(releaseProgram, toolreleasetest.Program("v1.1.0")) // its own update
	w.put(".local/share/demotool/data", "kept\n")
	res := w.mustApply(ActionRecipeRemove, demoRelease)
	if w.version() != "" || w.file("home/demo/.local/share/man/man1/demotool.1") != "" || w.file("home/demo/.local/share/demotool/data") == "" || len(w.state().Recipes) != 0 {
		t.Fatalf("after the removal:\n%s", w.homeState(t))
	}
	w.undo(res.Entry.ID)
	if w.version() != "v1.1.0\n" || w.state().Recipes[demoRelease].Origin != recipe.OriginInstalled {
		t.Fatalf("after the undo: %q", w.version())
	}
	// The undo of the install removes the version of today too.
	w.undo(installed.Entry.ID)
	if w.version() != "" || len(w.state().Recipes) != 0 || w.file("home/demo/.local/share/demotool/data") == "" {
		t.Fatalf("after the undo of the install:\n%s", w.homeState(t))
	}
}

func TestAToolIsNotRemovedUnderItsServiceOrWhenItIsAnother(t *testing.T) {
	w := newReleaseWorld(t)
	res := w.mustApply(ActionRecipeInstall, demoRelease)
	w.put(releaseUnit, "[Service]\n")
	w.refusedWith("demotool service remove", ActionRecipeRemove, demoRelease)
	before := w.homeState(t)
	if _, err := w.runner.Undo(t.Context(), res.Entry.ID); err == nil || !strings.Contains(err.Error(), "demotool service remove") {
		t.Errorf("undo under the service: %v", err)
	}
	if err := os.Remove(filepath.Join(w.home, releaseUnit)); err != nil {
		t.Fatal(err)
	}
	w.put(releaseProgram, "#!/bin/sh\necho mine\n")
	w.refusedWith("does not answer as demotool", ActionRecipeRemove, demoRelease)
	w.put(releaseProgram, toolreleasetest.Program("v1.0.0"))
	w.put(releaseUnit, "[Service]\n")
	if after := w.homeState(t); after != before || len(w.state().Recipes) != 1 {
		t.Errorf("something changed:\n%s", changedLines(before, after))
	}
}

func TestALeadWithoutToolOrUserEnds(t *testing.T) {
	w := newReleaseWorld(t)
	w.mustApply(ActionRecipeInstall, demoRelease)
	if err := os.Remove(filepath.Join(w.home, releaseProgram)); err != nil {
		t.Fatal(err)
	}
	host := w.env.FS.(fstest.MapFS)
	passwd := host["etc/passwd"]
	host["etc/passwd"] = &fstest.MapFile{Data: []byte("root:x:0:0::/root:/bin/sh\n")}
	res := w.mustApply(ActionRecipeRemove, demoRelease)
	if len(w.state().Recipes) != 0 {
		t.Fatal("qhost still leads a tool whose user is gone")
	}
	w.undo(res.Entry.ID)
	host["etc/passwd"] = passwd
	w.mustApply(ActionRecipeRemove, demoRelease)
}

// releaseCut is a host for the action, on which the deadline that these actions refuse stands in for the end of a process
// at any point: the way back is the one of an undo.
func releaseCut(action string, prepare func(releaseWorld)) func(t *testing.T) cutHost {
	return func(t *testing.T) cutHost {
		w := newReleaseWorld(t)
		if prepare != nil {
			prepare(w)
		}
		d, _ := w.runner.Registry.Lookup(action)
		plan, r := d.Plan, NewRegistry()
		d.Plan = func(args []string, secret []byte) (Plan, error) {
			p, err := plan(args, secret)
			p.NoRevertAfter = ""
			return p, err
		}
		if err := r.Register(d); err != nil {
			t.Fatal(err)
		}
		w.runner.Registry = r
		h := recipeCut(w.recipeWorld, nil, action, demoRelease)
		state := h.state
		h.state = func(t *testing.T) string { return state(t) + w.homeState(t) }
		return h
	}
}

func releaseCutHosts() map[string]func(t *testing.T) cutHost {
	return map[string]func(t *testing.T) cutHost{
		"recipe.install, release": releaseCut(ActionRecipeInstall, nil),
		"recipe.install, release beside other tools": releaseCut(ActionRecipeInstall, func(w releaseWorld) {
			w.put(".local/bin/other", "mine")
		}),
		"recipe.remove, release":    releaseCut(ActionRecipeRemove, func(w releaseWorld) { w.mustApply(ActionRecipeInstall, demoRelease) }),
		"recipe.take-over, release": releaseCut(ActionRecipeTakeOver, func(w releaseWorld) { w.put(releaseProgram, toolreleasetest.Program("v0.5.0")) }),
	}
}
