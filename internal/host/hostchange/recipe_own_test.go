package hostchange

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// schedules fake systemctl for timers and the commands on the files of a tool.
type schedules struct {
	// units is the active state and the unit file state of each timer that exists.
	units map[string][2]string
	// masked is the unit file state a timer had before it was masked.
	masked map[string]string
}

func (s *schedules) handles(c Command) bool {
	switch c.Argv[0] {
	case "find", "rm", "rmdir", "modprobe":
		return true
	case "systemctl":
		return strings.HasSuffix(c.Argv[len(c.Argv)-1], ".timer")
	}
	return false
}

func (w *recipeWorld) showTimer(unit string) []byte {
	u, ok := w.timers.units[unit]
	if !ok {
		return []byte("LoadState=not-found\nActiveState=inactive\nUnitFileState=\n")
	}
	load := "loaded"
	if u[1] == "masked" {
		load = "masked"
	}
	return []byte("LoadState=" + load + "\nActiveState=" + u[0] + "\nUnitFileState=" + u[1] + "\n")
}

func (w *recipeWorld) timerCall(verb, unit string) {
	u := w.timers.units[unit]
	switch verb {
	case "mask":
		if u[1] != "masked" {
			w.timers.masked[unit] = u[1]
		}
		u[1] = "masked"
	case "unmask":
		if was, ok := w.timers.masked[unit]; ok && u[1] == "masked" {
			u[1] = was
		}
	case "start":
		u[0] = "active"
	case "stop":
		u[0] = "inactive"
	}
	if u != [2]string{} {
		w.timers.units[unit] = u
	} else {
		delete(w.timers.units, unit)
	}
}

func (w *recipeWorld) scheduleCall(_ context.Context, c Command) error {
	last := c.Argv[len(c.Argv)-1]
	switch c.Argv[0] {
	case "systemctl":
		w.timerCall(c.Argv[1], last)
	case "find":
		mode, err := strconv.ParseUint(c.Argv[len(c.Argv)-3], 8, 32)
		if err != nil {
			return err
		}
		if err := os.Chmod(filepath.Join(c.Argv[1], c.Argv[5]), os.FileMode(mode)); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	case "rm":
		for _, p := range c.Argv[3:] {
			if err := os.Remove(p); err != nil {
				return err
			}
		}
	case "rmdir":
		if err := os.Remove(last); err != nil {
			return nil // not empty
		}
	}
	return nil
}

const demoTimer = "demo-check.timer"

// ownWorld is a demo tool with a schedule of its package, a configuration and data of qhost.
func ownWorld(t *testing.T) *recipeWorld {
	t.Helper()
	var cron, data, conf string
	old := recipe.DataRoot
	t.Cleanup(func() { recipe.DataRoot = old })
	w := newRecipeWorld(t, func(r *recipe.Recipe) {
		root := filepath.Dir(filepath.Clean(recipe.WriteRoot))
		cron, data, conf = root+"/etc/cron-demo", root+"/var/demo", root+"/etc/qhost-demo.conf"
		recipe.DataRoot = root + "/var/"
		r.Steps = []recipe.Step{
			recipe.Unschedule{Backend: "apt", Timer: demoTimer},
			recipe.Package{Names: []string{"demo-tool", "demo-lib"}},
			recipe.Unschedule{Backend: "apt", Cron: cron},
			recipe.OwnFile{Path: conf, Template: "demo.tmpl"},
			recipe.OwnData{Dir: data, Files: []string{"demo.db"}},
		}
		r.Templates = fstest.MapFS{"demo.tmpl": {Data: []byte("mode = {{.mode}}\n")}}
	})
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	w.timers = schedules{units: map[string][2]string{}, masked: map[string]string{}}
	return w
}

func (w *recipeWorld) there(name string) bool {
	_, err := os.Stat(filepath.Join(w.root, name))
	return err == nil
}

func TestInstallAndRemoveOfOwnFilesAndSchedules(t *testing.T) {
	w := ownWorld(t)
	w.mustApply(ActionRecipeInstall, "demo-tool")
	if got := w.timers.units[demoTimer][1]; got != "masked" {
		t.Fatalf("the timer is %q", got)
	}
	cron := filepath.Join(w.root, "etc/cron-demo")
	mode := func() os.FileMode {
		info, err := os.Stat(cron)
		if err != nil {
			t.Fatal(err)
		}
		return info.Mode().Perm()
	}
	if !w.there("etc/qhost-demo.conf") {
		t.Fatal("no configuration")
	}
	mkfile(t, cron, "#!/bin/sh\n", 0o644) // the package brought it and the change made it not executable
	mkfile(t, filepath.Join(w.root, "var/demo/demo.db"), "db", 0o600)

	res := w.mustApply(ActionRecipeRemove, "demo-tool")
	if w.there("etc/qhost-demo.conf") || w.there("var/demo") || w.timers.units[demoTimer][1] == "masked" {
		t.Fatalf("remove left something: %+v", w.timers)
	}
	if mode() != 0o755 {
		t.Fatalf("the cron script has the mode %o", mode())
	}

	if _, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if !w.there("etc/qhost-demo.conf") || mode() != 0o644 || w.timers.units[demoTimer][1] != "masked" {
		t.Fatalf("undo of the removal: %+v", w.timers)
	}
}

func TestTakeOverAddsAConfigurationAndRemoveRestoresTheRunningTimer(t *testing.T) {
	w := ownWorld(t)
	w.installed["demo-tool"], w.installed["demo-lib"] = "1.0-1", "1.0-1"
	w.timers.units[demoTimer] = [2]string{"active", "enabled"}
	w.mustApply(ActionRecipeTakeOver, "demo-tool")
	if w.timers.units[demoTimer] != [2]string{"inactive", "masked"} || !w.there("etc/qhost-demo.conf") {
		t.Fatalf("take over: %+v", w.timers)
	}
	mkfile(t, filepath.Join(w.root, "var/demo/other"), "theirs", 0o600)
	w.mustApply(ActionRecipeRemove, "demo-tool")
	if w.timers.units[demoTimer] != [2]string{"active", "enabled"} || w.there("etc/qhost-demo.conf") {
		t.Fatalf("remove: %+v", w.timers)
	}
	if !w.there("var/demo/other") || w.installed["demo-tool"] == "" {
		t.Fatal("remove deleted what is not of qhost")
	}
}

func TestATimerMaskedByTheAdminStaysMasked(t *testing.T) {
	w := ownWorld(t)
	w.timers.units[demoTimer] = [2]string{"inactive", "masked"} // by the admin
	w.mustApply(ActionRecipeInstall, "demo-tool")
	w.mustApply(ActionRecipeRemove, "demo-tool")
	if w.timers.units[demoTimer][1] != "masked" {
		t.Fatal("qhost unmasked a timer it did not mask")
	}
}
