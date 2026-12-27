package hostchange

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// recipeCut is a host for the action of a recipe. A stack that was stopped or started is not part of its state: an undo
// leaves a stack that is back stopped, as its sentence says.
func recipeCut(w *recipeWorld, f *fakeStacks, action string, args ...string) cutHost {
	h := voluntary(w.runner, w.root, action, "", args...)
	h.state = func(t *testing.T) string {
		out := fmt.Sprintln(w.installed, w.sd.units)
		for _, dir := range []string{"etc", "qhost-etc", "srv"} {
			if p := filepath.Join(w.root, dir); f == nil || dir != "srv" {
				if _, err := os.Stat(p); err == nil {
					out += folders(t, p) + files(t, p)
				}
			}
		}
		if f != nil {
			out += fmt.Sprintln(f.bound, f.committed)
			if _, err := os.Stat(f.root); err == nil {
				out += folders(t, f.root) + files(t, f.root)
			}
		}
		return out
	}
	return h
}

// ownCut is recipeCut that also sees the schedules.
func ownCut(w *recipeWorld, action string) cutHost {
	h := recipeCut(w, nil, action, "demo-tool")
	files := h.state
	h.state = func(t *testing.T) string { return files(t) + fmt.Sprintln(w.timers.units) }
	return h
}

// ownCutHosts are the hosts for a tool with a schedule of its package and files of qhost.
func ownCutHosts() map[string]func(t *testing.T) cutHost {
	return map[string]func(t *testing.T) cutHost{
		"recipe.install, a schedule": func(t *testing.T) cutHost {
			return ownCut(ownWorld(t), ActionRecipeInstall)
		},
		"recipe.take-over, a schedule": func(t *testing.T) cutHost {
			w := ownWorld(t)
			w.installed["demo-tool"], w.installed["demo-lib"] = "1.0-1", "1.0-1"
			w.timers.units[demoTimer] = [2]string{"active", "enabled"}
			return ownCut(w, ActionRecipeTakeOver)
		},
		"recipe.remove, a schedule": func(t *testing.T) cutHost {
			w := ownWorld(t)
			w.mustApply(ActionRecipeInstall, "demo-tool")
			return ownCut(w, ActionRecipeRemove)
		},
	}
}

func recipeCutHosts() map[string]func(t *testing.T) cutHost {
	return map[string]func(t *testing.T) cutHost{
		"recipe.install": func(t *testing.T) cutHost {
			return recipeCut(newRecipeWorld(t), nil, ActionRecipeInstall, "demo-tool", "mode=loud")
		},
		"recipe.install, a package there": func(t *testing.T) cutHost {
			w := newRecipeWorld(t)
			w.installed["demo-lib"] = "0.9"
			return recipeCut(w, nil, ActionRecipeInstall, "demo-tool", "mode=loud")
		},
		"recipe.configure": func(t *testing.T) cutHost {
			w := newRecipeWorld(t)
			w.mustApply(ActionRecipeInstall, "demo-tool", "mode=quiet")
			return recipeCut(w, nil, ActionRecipeConfigure, "demo-tool", "mode=loud")
		},
		"recipe.correct": func(t *testing.T) cutHost {
			w := newRecipeWorld(t)
			w.mustApply(ActionRecipeInstall, "demo-tool", "mode=loud")
			w.newRelease(recipe.Correction{}, nil)
			w.template("# better\nmode = {{.mode}}\n")
			return recipeCut(w, nil, ActionRecipeCorrect, "demo-tool")
		},
		"recipe.correct, a package missing": func(t *testing.T) cutHost {
			w := newRecipeWorld(t)
			w.mustApply(ActionRecipeInstall, "demo-tool", "mode=loud")
			delete(w.installed, "demo-lib")
			w.newRelease(recipe.Correction{Setup: true}, nil)
			return recipeCut(w, nil, ActionRecipeCorrect, "demo-tool")
		},
		"recipe.remove": func(t *testing.T) cutHost {
			w := newRecipeWorld(t)
			w.mustApply(ActionRecipeInstall, "demo-tool", "mode=quiet")
			return recipeCut(w, nil, ActionRecipeRemove, "demo-tool")
		},
		"recipe.take-over": func(t *testing.T) cutHost {
			w := mergeWorld(t)
			w.installed["merge-tool-distro"] = "1.0"
			mkfile(t, filepath.Join(w.root, "etc/merge.json"), "{\n  \"data-root\": \"/data\"\n}\n", 0o640)
			return recipeCut(w, nil, ActionRecipeTakeOver, "merge-tool")
		},
		"recipe.install, signed in":   func(t *testing.T) cutHost { return loginCut(t, false) },
		"recipe.configure, signed in": func(t *testing.T) cutHost { return loginCut(t, true) },
		"recipe.install, CrowdSec":    func(t *testing.T) cutHost { return crowdsecCut(t, ActionRecipeInstall) },
		"recipe.configure, CrowdSec":  func(t *testing.T) cutHost { return crowdsecCut(t, ActionRecipeConfigure) },
		"recipe.take-over, CrowdSec":  func(t *testing.T) cutHost { return crowdsecCut(t, ActionRecipeTakeOver) },
	}
}

func stackCutHosts() map[string]func(t *testing.T) cutHost {
	return map[string]func(t *testing.T) cutHost{
		"recipe.install, stack": func(t *testing.T) cutHost {
			w, f := newStackWorld(t)
			return recipeCut(w, f, ActionRecipeInstall, demoStack)
		},
		"recipe.install, stack beside another": func(t *testing.T) cutHost {
			w, f := newStackWorld(t)
			if err := errors.Join(f.add(), os.Mkdir(filepath.Join(f.root, "other-stack"), 0o750)); err != nil {
				t.Fatal(err)
			}
			return recipeCut(w, f, ActionRecipeInstall, demoStack)
		},
		"recipe.configure, stack": func(t *testing.T) cutHost {
			w, f := newStackWorld(t)
			w.mustApply(ActionRecipeInstall, demoStack)
			return recipeCut(w, f, ActionRecipeConfigure, demoStack, "greet=2")
		},
		"recipe.configure, stack changed by hand": func(t *testing.T) cutHost {
			w, f := newStackWorld(t)
			w.mustApply(ActionRecipeInstall, demoStack)
			w.write(demoEnv, handEnv)
			shown := w.refused(ActionRecipeConfigure, demoStack, "greet=2")
			return recipeCut(w, f, ActionRecipeConfigure, demoStack, "greet=2", shown[0].Option())
		},
		"recipe.correct, stack": func(t *testing.T) cutHost {
			w := newImageWorld(t)
			w.recipe.Templates.(fstest.MapFS)["c"].Data = []byte("services:\n  app:\n    image: acme/app:1.5.0\n    command: {{.mode}}\n  job:\n    image: ${JOB}\n")
			w.newRelease(recipe.Correction{}, nil)
			return recipeCut(w, currentFake, ActionRecipeCorrect, imageStack)
		},
		"recipe.remove, stack": func(t *testing.T) cutHost {
			w, f := newStackWorld(t)
			w.mustApply(ActionRecipeInstall, demoStack)
			return recipeCut(w, f, ActionRecipeRemove, demoStack)
		},
		"recipe.install, module": func(t *testing.T) cutHost {
			w, _ := newModuleWorld(t, moduleRocky9)
			return recipeCut(w, currentFake, ActionRecipeInstall, demoStack)
		},
		"recipe.remove, module": func(t *testing.T) cutHost {
			w, _ := newModuleWorld(t, moduleRocky9)
			w.mustApply(ActionRecipeInstall, demoStack)
			return recipeCut(w, currentFake, ActionRecipeRemove, demoStack)
		},
		"recipe.install, proxy": func(t *testing.T) cutHost {
			w, f, _ := newSwitchWorld(t)
			w.mustApply(ActionRecipeRemove, recipe.TraefikRecipeName)
			return recipeCut(w, f, ActionRecipeInstall, recipe.CaddyRecipeName)
		},
		"recipe.remove, proxy": func(t *testing.T) cutHost {
			w, f, _ := newSwitchWorld(t)
			return recipeCut(w, f, ActionRecipeRemove, recipe.TraefikRecipeName)
		},
		"proxy.switch": func(t *testing.T) cutHost {
			w, f, _ := newSwitchWorld(t)
			return recipeCut(w, f, ActionProxySwitch, recipe.CaddyRecipeName)
		},
	}
}

// loginExec plays a client that is signed in to the network that the last sign-in named.
type loginExec struct {
	*loginWorld
	network string
}

func (e *loginExec) Run(ctx context.Context, c Command) ([]byte, error) {
	switch {
	case c.Argv[0] == stepTailscaleLogout:
		e.network = ""
	case c.Argv[0] == "tailscale":
		e.network = c.Argv[len(c.Argv)-1]
	}
	return e.loginWorld.Run(ctx, c)
}

// loginCut signs a new host in, or one that is signed in at another server. The undo cannot sign it in there again, so
// from the sign-in on the host counts as before when it is signed out.
func loginCut(t *testing.T, before bool) cutHost {
	l := newLoginWorld(t)
	e := &loginExec{loginWorld: l}
	l.runner.Exec = e
	tailscaleState = func(context.Context) (recipe.TailscaleStatus, error) {
		if e.network == "" {
			return recipe.TailscaleStatus{State: recipe.TailscaleNeedsLogin}, nil
		}
		return recipe.TailscaleStatus{State: recipe.TailscaleConnected, Network: e.network}, nil
	}
	action := ActionRecipeInstall
	if before {
		if res, err := l.applyWithKey(ActionRecipeInstall, "demo-vpn", "login-server=https://one.example.org"); err != nil || res.Entry.Result != ResultApplied {
			t.Fatalf("%+v %v", res.Entry, err)
		}
		action = ActionRecipeConfigure
	}
	h := recipeCut(l.recipeWorld, nil, action, "demo-vpn", "login-server=https://two.example.org")
	h.with = func(ctx context.Context) context.Context {
		return WithRecipeSecrets(ctx, map[string]string{"auth-key": demoAuthKey})
	}
	state, ups := h.state, len(l.ups)
	h.state = func(t *testing.T) string {
		on := e.network != ""
		if before && len(l.ups) > ups {
			on = !on
		}
		return state(t) + fmt.Sprintln("signed in", on)
	}
	return h
}

func crowdsecCut(t *testing.T, action string) cutHost {
	w := newCrowdSecWorld(t)
	switch action {
	case ActionRecipeConfigure:
		w.mustApply(ActionRecipeInstall, demoSec)
		w.collections = []string{"crowdsecurity/linux"}
	case ActionRecipeTakeOver:
		w.installed["demo-tool"] = "1.0-1"
	}
	h := recipeCut(w.recipeWorld, nil, action, demoSec)
	state := h.state
	h.state = func(t *testing.T) string {
		out := state(t) + fmt.Sprintln(w.bouncers, len(w.vault.values))
		if action == ActionRecipeConfigure { // the undo of an install leaves the collections with the configuration
			slices.Sort(w.collections)
			out += fmt.Sprintln(w.collections)
		}
		return out
	}
	return h
}
