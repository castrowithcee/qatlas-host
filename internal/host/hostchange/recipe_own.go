package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

const (
	partOwnRemove  = "own-remove"
	partOwnData    = "own-data-remove"
	partUnschedule = "unschedule"
	partReschedule = "reschedule"
)

// ownRemovePart removes the file at path that qhost wrote, as its state file records; any other file stays. ok is false
// where there is nothing of qhost to remove.
func ownRemovePart(path string, files *recipeFiles) (part recipePart, ok bool, err error) {
	st, err := readRecipeState()
	if err != nil {
		return recipePart{}, false, err
	}
	if _, ours := st.Files[path]; !ours {
		return recipePart{}, false, nil
	}
	run := &stackRun{}
	part = stackRemoveFilesPart([]string{path}, run, files)
	capture := part.plan.Capture
	part.plan.Capture = func(ctx context.Context) (json.RawMessage, error) {
		run.existing = existingOf([]string{path})
		return capture(ctx)
	}
	return part, true, nil
}

// ownRemoveParts removes the files and the data of qhost of the recipe.
func (a recipeActions) ownRemoveParts(rec recipe.Recipe, files *recipeFiles) ([]recipePart, error) {
	var parts []recipePart
	for _, s := range rec.Steps {
		switch st := s.(type) {
		case recipe.OwnFile:
			part, ok, err := ownRemovePart(st.Path, files)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			part.kind = partOwnRemove
			part.plan.Sentence = files.sentence(fmt.Sprintf("Remove %s, which qhost wrote. The journal keeps its content, so that undo can put it back.", st.Path), st.Path)
			parts = append(parts, part)
		case recipe.OwnData:
			parts = append(parts, ownDataPart(st))
		}
	}
	return parts, nil
}

// ownDataPart deletes the data that the tool made for qhost. It is not put back: it can be made anew.
func ownDataPart(d recipe.OwnData) recipePart {
	paths := make([]string, len(d.Files))
	for i, f := range d.Files {
		paths[i] = filepath.Join(d.Dir, f)
	}
	var existing []string
	var folder bool
	commands := func() []Command {
		var cmds []Command
		if len(existing) > 0 {
			cmds = append(cmds, Command{Argv: append([]string{"rm", "-f", "--"}, existing...)})
		}
		if folder {
			cmds = append(cmds, Command{Argv: []string{"rmdir", "--ignore-fail-on-non-empty", "--", d.Dir}})
		}
		return cmds
	}
	return recipePart{partOwnData, Plan{
		Sentence: fmt.Sprintf("Delete the data of qhost in %s. Undo does not bring it back: it is made again.", d.Dir),
		Commands: []Command{{Argv: append([]string{"rm", "-f", "--"}, paths...)}, {Argv: []string{"rmdir", "--ignore-fail-on-non-empty", "--", d.Dir}}},
		Capture: func(context.Context) (json.RawMessage, error) {
			existing = existingOf(paths)
			_, err := os.Lstat(d.Dir)
			folder = !errors.Is(err, fs.ErrNotExist)
			return json.RawMessage(noFileState), nil
		},
		Resolve: func(context.Context) ([]Command, error) { return commands(), nil },
		Check: func(context.Context) error {
			if left := existingOf(existing); len(left) > 0 {
				return fmt.Errorf("%s still exists after the removal", left[0])
			}
			return nil
		},
	}}
}

// timerState reads the states of a timer; a timer that does not exist has the load state not-found.
func (a recipeActions) timerState(ctx context.Context, unit string) (map[string]string, error) {
	out, err := a.env.Run(ctx, "systemctl", "show", "--property=LoadState,ActiveState,UnitFileState", "--", unit)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", unit, err)
	}
	p := map[string]string{}
	for line := range strings.Lines(string(out)) {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			p[k] = v
		}
	}
	return p, nil
}

func timerCommand(verb, unit string) Command {
	return Command{Argv: []string{"systemctl", verb, "--", unit}}
}

// cronMode sets the mode of the cron script, and does nothing where there is none.
func cronMode(path string, mode uint32) Command {
	return Command{Argv: []string{"find", filepath.Dir(path), "-maxdepth", "1", "-name", filepath.Base(path),
		"-exec", "chmod", "0" + strconv.FormatUint(uint64(mode), 8), "{}", "+"}}
}

// offCommands switch off what u names; running says the timer runs now and is stopped.
func offCommands(u recipe.Unscheduled, running bool) []Command {
	var cmds []Command
	if u.Timer != "" {
		cmds = append(cmds, timerCommand("mask", u.Timer))
		if running {
			cmds = append(cmds, timerCommand("stop", u.Timer))
		}
	}
	if u.Cron != "" {
		cmds = append(cmds, cronMode(u.Cron, u.Mode&^0o111))
	}
	return cmds
}

// backCommands put back what u names as it was found.
func backCommands(u recipe.Unscheduled) []Command {
	var cmds []Command
	if u.Timer != "" {
		cmds = append(cmds, timerCommand("unmask", u.Timer))
		if u.Start {
			cmds = append(cmds, timerCommand("start", u.Timer))
		}
	}
	if u.Cron != "" {
		cmds = append(cmds, cronMode(u.Cron, u.Mode))
	}
	return cmds
}

// unscheduleState is the journal state of an unschedule part: what the change switches off, and whether the timer ran.
type unscheduleState struct {
	Off     recipe.Unscheduled `json:"off"`
	Running bool               `json:"running,omitempty"`
}

// unschedulePart switches off one schedule of the package. What is off already stays as it is, and what an earlier
// install of the recipe switched off stays recorded, so that removing still puts it back.
func (a recipeActions) unschedulePart(u recipe.Unschedule, run *recipeRun) []recipePart {
	if u.Backend != "" && u.Backend != pkgmgr.BackendName(a.env) {
		return nil
	}
	var st unscheduleState
	preview := recipe.Unscheduled{Timer: u.Timer, Cron: u.Cron, Mode: 0o755}
	what := "Mask the timer " + u.Timer + " of the package"
	if u.Cron != "" {
		what = "Set the cron script " + u.Cron + " of the package not executable, if there is one"
	}
	return []recipePart{{partUnschedule, Plan{
		Sentence: what + ", so that it does not run beside qhost. Removing the recipe puts it back.",
		Commands: offCommands(preview, false),
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			var err error
			if st, err = a.findSchedule(ctx, u); err != nil {
				return nil, err
			}
			run.unscheduled = append(run.unscheduled, recorded(st.Off, u, run.entry)...)
			return json.Marshal(st)
		},
		Resolve: func(context.Context) ([]Command, error) { return offCommands(st.Off, st.Running), nil },
		Check:   func(ctx context.Context) error { return a.checkOff(ctx, st.Off) },
	}}}
}

// findSchedule says what of the step is on and is switched off.
func (a recipeActions) findSchedule(ctx context.Context, u recipe.Unschedule) (unscheduleState, error) {
	var st unscheduleState
	if u.Timer != "" {
		p, err := a.timerState(ctx, u.Timer)
		if err == nil && !masked(p) {
			st.Off.Timer, st.Running = u.Timer, p["ActiveState"] == "active"
			st.Off.Start = st.Running
		}
		return st, err
	}
	switch info, err := os.Lstat(u.Cron); {
	case errors.Is(err, fs.ErrNotExist):
		st.Off.Cron, st.Off.Mode = u.Cron, 0o755 // as the package brings it
	case err != nil:
		return st, err
	case info.Mode().Perm()&0o111 != 0:
		st.Off.Cron, st.Off.Mode = u.Cron, uint32(info.Mode().Perm())
	}
	return st, nil
}

// checkOff says that what off names is switched off.
func (a recipeActions) checkOff(ctx context.Context, off recipe.Unscheduled) error {
	if off.Timer != "" {
		p, err := a.timerState(ctx, off.Timer)
		if err == nil && !masked(p) {
			err = fmt.Errorf("%s is not masked after the change", off.Timer)
		}
		return err
	}
	if off.Cron != "" {
		if info, err := os.Lstat(off.Cron); err == nil && info.Mode().Perm()&0o111 != 0 {
			return fmt.Errorf("%s is still executable after the change", off.Cron)
		}
	}
	return nil
}

func masked(timer map[string]string) bool {
	return timer["LoadState"] == "masked" || timer["UnitFileState"] == "masked"
}

// recorded is what the state file keeps of a step: what this change switched off, or what an earlier one did.
func recorded(off recipe.Unscheduled, u recipe.Unschedule, old *recipe.Entry) []recipe.Unscheduled {
	if old != nil {
		for _, o := range old.Unscheduled {
			if off.Timer == "" && u.Timer != "" && o.Timer == u.Timer {
				off.Timer, off.Start = o.Timer, o.Start
			}
			if off.Cron == "" && u.Cron != "" && o.Cron == u.Cron {
				off.Cron, off.Mode = o.Cron, o.Mode
			}
		}
	}
	if off.Timer == "" && off.Cron == "" {
		return nil
	}
	return []recipe.Unscheduled{off}
}

// scheduleParts are the parts of an install for an Unschedule step. A Merge step only merges on a take-over and the
// data of OwnData the tool makes itself, so neither has one.
func (a recipeActions) scheduleParts(s recipe.Step, run *recipeRun) []recipePart {
	if u, ok := s.(recipe.Unschedule); ok {
		return a.unschedulePart(u, run)
	}
	return nil
}

// inverseOwn is inversePart for the parts of this file that can be taken back.
func inverseOwn(ps recipePartState) (Plan, error) {
	switch ps.Kind {
	case partUnschedule:
		return inverseUnschedule(ps.State)
	case partReschedule:
		return inverseReschedule(ps.State)
	}
	return inverseStackFiles(ps.State)
}

// reschedulePart puts back the schedules that the recipe switched off. A timer of a package that qhost installed goes
// with the package and is not started again.
func reschedulePart(run *recipeRun) recipePart {
	var list []recipe.Unscheduled
	back := func() []Command {
		var cmds []Command
		for _, u := range list {
			cmds = append(cmds, backCommands(u)...)
		}
		return cmds
	}
	return recipePart{partReschedule, Plan{
		Sentence: "Put back the daily check of the package as it was found before qhost switched it off.",
		Capture: func(context.Context) (json.RawMessage, error) {
			list = nil
			if run.entry != nil {
				for _, u := range run.entry.Unscheduled {
					u.Start = u.Start && !run.installedByQhost()
					list = append(list, u)
				}
			}
			return json.Marshal(list)
		},
		Resolve: func(context.Context) ([]Command, error) { return back(), nil },
	}}
}

// inverseUnschedule puts back what an unschedule part switched off.
func inverseUnschedule(prev json.RawMessage) (Plan, error) {
	var st unscheduleState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	if !st.Off.Valid() {
		return Plan{}, errors.New("the recorded schedule is not valid")
	}
	return Plan{Sentence: "Put back the schedule of the package as it was.", Commands: backCommands(st.Off)}, nil
}

// inverseReschedule switches off again what a removal put back.
func inverseReschedule(prev json.RawMessage) (Plan, error) {
	var list []recipe.Unscheduled
	if err := decodeState(prev, &list); err != nil {
		return Plan{}, err
	}
	plan := Plan{Sentence: "Switch off the schedule of the package again."}
	for _, u := range list {
		if !u.Valid() {
			return Plan{}, errors.New("the recorded schedule is not valid")
		}
		plan.Commands = append(plan.Commands, offCommands(u, u.Start)...)
	}
	return plan, nil
}
