package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// stackRemoveParts takes the stack down and removes the files the recipe wrote, then lets the deploy service
// commit that. The stack folder stays, with whatever else is in it: the data of the stack is not the recipe's to
// delete.
func stackRemoveParts(rec recipe.Recipe, files *recipeFiles) []recipePart {
	st, _ := rec.Stack()
	names := stackNames(st)
	run := &stackRun{}
	paths := st.Paths(rec.Name)
	stop := Plan{
		Sentence: fmt.Sprintf("Stop the containers of the stack %s through the deploy service. The stack is marked as stopped; no "+
			"container and no volume is deleted.", rec.Name),
		Commands: []Command{stackCommand(stepStackStop, rec.Name, nil)},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			run.existing = existingOf(paths)
			before, err := committedBeforeRemoval(ctx, rec.Name, names, filesOf(run.existing, rec.Name))
			if err != nil {
				return nil, err
			}
			return json.Marshal(before)
		},
	}
	commit := stackCommitPart(rec.Name, names)
	if p, ok := proxyOf(rec.Name); ok {
		commit = proxyLeavePart(commit, p, names)
	}
	return []recipePart{{partStackHead, stop}, stackRemoveFilesPart(paths, run, files), commit}
}

func existingOf(paths []string) []string {
	var out []string
	for _, p := range paths {
		if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
			out = append(out, p)
		}
	}
	return out
}

// filesOf turns paths of the stack folder of the recipe into file names.
func filesOf(paths []string, name string) []string {
	var out []string
	for _, p := range paths {
		out = append(out, p[len(recipe.StackDir(name))+1:])
	}
	return out
}

// stackRemoveFilesPart removes the files that are there, each only as the check of the files read it; the journal keeps
// their content for the undo.
func stackRemoveFilesPart(paths []string, run *stackRun, files *recipeFiles) recipePart {
	var preview []Command
	for _, p := range paths {
		files.list = append(files.list, &recipeFile{path: p})
		preview = append(preview, Command{Argv: []string{stepFileRemove, p}, Builtin: true})
	}
	var states []removeState
	return recipePart{partStackFiles, Plan{
		Sentence: files.sentence("Remove the files the recipe wrote to the stack folder. The journal keeps their content, so that undo can put them back.", paths...),
		Commands: preview,
		Resolve:  func(context.Context) ([]Command, error) { return files.removeCommands(run.existing) },
		Capture: func(context.Context) (json.RawMessage, error) {
			states = []removeState{}
			for _, p := range run.existing {
				st, err := captureRemove(p, false)
				if err != nil {
					return nil, err
				}
				states = append(states, st)
			}
			return json.Marshal(states)
		},
		Seal: func(context.Context) (json.RawMessage, error) {
			kept, err := sealRemoved(states)
			if err != nil {
				return nil, err
			}
			return json.Marshal(kept)
		},
		Check: func(context.Context) error {
			for _, p := range run.existing {
				if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
					return fmt.Errorf("%s still exists after the removal", p)
				}
			}
			return nil
		},
	}}
}

// inverseStackFiles puts the removed files back, each as it was.
func inverseStackFiles(prev json.RawMessage) (Plan, error) {
	var states []removeState
	if err := decodeState(prev, &states); err != nil {
		return Plan{}, err
	}
	plan := Plan{Sentence: "Put the removed files of the stack back as they were."}
	for _, st := range states {
		raw, err := json.Marshal(st)
		if err != nil {
			return Plan{}, err
		}
		p, err := inverseRemove(raw)
		if err != nil {
			return Plan{}, err
		}
		plan.Commands = append(plan.Commands, p.Commands...)
		plan.Redact = append(plan.Redact, p.Redact...)
	}
	return plan, nil
}
