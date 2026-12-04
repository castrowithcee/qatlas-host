package tui

import (
	"context"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func (f *fakeBackend) Changelog(ctx context.Context, args control.ChangelogArgs) (control.ChangelogResult, error) {
	stack := args.Stack
	f.mu.Lock()
	f.changelogArgs = append(f.changelogArgs, args)
	f.mu.Unlock()
	f.count("changelog")
	f.noteEngine(ctx, "changelog", stack)
	if err := f.fail("changelog", stack); err != nil {
		return control.ChangelogResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if res, ok := f.changelogs[stack]; ok {
		// Like the service, major items only on request; like the backend, none otherwise.
		res.Items = slices.DeleteFunc(slices.Clone(res.Items), func(it control.ChangelogInfo) bool {
			return (it.Kind == control.ChangelogKindMajor) != args.Major
		})
		return res, nil
	}
	return control.ChangelogResult{Stack: stack}, nil
}

func (f *fakeBackend) Update(ctx context.Context, args control.UpdateRunArgs) (control.UpdateRunResult, error) {
	var res control.UpdateRunResult
	f.mu.Lock()
	f.updateArgs = append(f.updateArgs, args)
	f.mu.Unlock()
	f.count("update.call")
	for _, stack := range args.Stacks {
		if err := f.actCtx(ctx, "update", stack); err != nil {
			return control.UpdateRunResult{}, err
		}
		f.mu.Lock()
		run, ok := f.updateRuns[stack]
		f.mu.Unlock()
		if !ok {
			run = control.StackUpdateRun{Name: stack, Steps: []control.UpdateStepInfo{{Variable: "APP_VERSION", From: "1.4.2",
				To: "1.5.0", Run: "20261031T100000Z-" + stack, Result: "succeeded"}}}
		}
		res.Stacks = append(res.Stacks, run)
	}
	return res, nil
}

// updateOf are the arguments of an update of one stack to the version the rules allow.
func updateOf(stack string) control.UpdateRunArgs {
	return control.UpdateRunArgs{Stacks: []string{stack}}
}
