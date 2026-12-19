package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// folderChangesLimit bounds the reading of one folder, below the time the command line gives a deploy service
// among several, so that a busy folder does not cost the answer of the others.
const folderChangesLimit = 8 * time.Second

// changesAllHandler lists the grouped local changes of every bound folder. The folders are read at the same
// time, and one that fails says so in its own entry.
func changesAllHandler(eng *sourceSet) control.Command {
	return reading(func(ctx context.Context, raw json.RawMessage) (any, error) {
		var none struct{}
		if err := decodeArgs(raw, &none); err != nil {
			return nil, err
		}
		sources := eng.sources()
		res := control.SourceChangesAllResult{Folders: make([]control.SourceFolderChanges, len(sources))}
		var wg sync.WaitGroup
		for i, src := range sources {
			wg.Go(func() { res.Folders[i] = folderChanges(ctx, src) })
		}
		wg.Wait()
		used := 0
		for i := range res.Folders {
			f := &res.Folders[i]
			for n, g := range f.Groups {
				if used += encodedLen(g); used > changesBudget {
					f.Groups, res.Truncated = f.Groups[:n], true
					break
				}
			}
		}
		return res, nil
	})
}

func folderChanges(ctx context.Context, src *source) control.SourceFolderChanges {
	out := control.SourceFolderChanges{ID: src.conf.ID, Path: src.conf.Path, Groups: []control.SourceChangeGroup{}}
	ctx, cancel := context.WithTimeout(ctx, folderChangesLimit)
	defer cancel()
	all, err := src.eng.GroupedChanges(ctx)
	if err != nil {
		out.Error = changesAnswer(err).Error()
		if errors.Is(ctx.Err(), context.DeadlineExceeded) && !errors.Is(err, engine.ErrBusy) {
			out.Error = "the working copy could not be read in time; try again"
		}
		return out
	}
	out.Head, out.Operation = all.Head, all.Operation
	for _, g := range all.Groups {
		out.Groups = append(out.Groups, changeGroup(g, all.Operation))
	}
	return out
}

func changeGroup(g engine.ChangeGroup, operation string) control.SourceChangeGroup {
	out := control.SourceChangeGroup{State: g.State, Stacks: make([]string, len(g.Stacks)), Files: make([]control.SourceChange, len(g.Changes))}
	for i, name := range g.Stacks {
		out.Stacks[i] = printable(name)
	}
	for i, c := range g.Changes {
		out.Files[i] = control.SourceChange{Path: shown(c.Path, false), Kind: c.Kind, Stack: printable(c.Stack)}
	}
	out.Reason, out.Detail = heldText(g, operation)
	out.Ready = out.Reason == ""
	return out
}

// heldText is the reason a group is not ready with its sentence, both empty for a group that is.
func heldText(g engine.ChangeGroup, operation string) (reason, detail string) {
	by := printable(g.HeldBy)
	switch g.Held {
	case engine.HeldConflict:
		if by == "" {
			return control.ChangesHeldConflict, "the folder has an open " + operation
		}
		return control.ChangesHeldConflict, by + " has an unresolved merge"
	case engine.HeldRun:
		return control.ChangesHeldRun, "the stack " + by + " has an active run"
	case engine.HeldUnreadable:
		return control.ChangesHeldUnreadable, "the stack " + by + " does not load: " + printable(strings.TrimPrefix(g.Cause, "stack "+g.HeldBy+": "))
	case engine.HeldNotRegular:
		return control.ChangesHeldNotRegular, by + " is not a regular file"
	case engine.HeldSecret:
		return control.ChangesHeldSecret, by + " looks like a secret and would be pushed"
	}
	if len(g.Changes) > control.MaxDiscardPaths {
		return control.ChangesHeldTooMany, fmt.Sprintf("%d files are more than the %d one commit takes", len(g.Changes), control.MaxDiscardPaths)
	}
	return "", ""
}
