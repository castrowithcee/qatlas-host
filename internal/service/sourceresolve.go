package service

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

// fillOperation names the operation left open in the folder and, for a merge, the commits it is bound to. An
// open operation that cannot be read is left out: the list of changes is still right.
func fillOperation(ctx context.Context, e *engine.Engine, res *control.SourceChangesResult) {
	conflict, err := e.Conflict(ctx)
	if err != nil {
		return
	}
	res.Operation = conflict.Operation
	if conflict.Operation == gitrepo.OpMerge {
		if head, mergeHead, err := e.MergeState(ctx); err == nil {
			res.Head, res.MergeHead = head, mergeHead
		}
	}
}

// resolveAnswer maps an error of resolving or of the merge commit to a fixed answer; the text of git or of a path
// is never passed on. What commitAnswer knows (secrets, the push, a stack that does not load) it answers.
func resolveAnswer(err error) error {
	switch {
	case errors.Is(err, gitrepo.ErrNoConflict):
		return control.NewError(control.CodeNoConflict, "the folder has no open merge; nothing was changed")
	case errors.Is(err, gitrepo.ErrConflictChanged):
		return control.NewError(control.CodeConflictChanged, "the merge changed since it was read; nothing was changed, read the changes again")
	case errors.Is(err, gitrepo.ErrNotMerge):
		return control.NewError(control.CodeInvalid, "only an open merge can be resolved here; 'qhost source abort' takes the folder back to before the open operation")
	case errors.Is(err, gitrepo.ErrNotConflicted):
		return control.NewError(control.CodeNotChanged, "the path is not an unresolved conflict of the merge; nothing was changed, read the changes again")
	case errors.Is(err, gitrepo.ErrConflictMarkers):
		return control.NewError(control.CodeInvalid, "the file still has conflict markers; edit it first, nothing was changed")
	case errors.Is(err, gitrepo.ErrUnmerged):
		return control.NewError(control.CodeInvalid, "some files of the merge are still to be resolved; nothing was committed, resolve them first or abort the merge with 'qhost source abort'")
	}
	return commitAnswer(err)
}

func validTake(take string) bool {
	return take == string(gitrepo.TakeMine) || take == string(gitrepo.TakeTheirs) || take == string(gitrepo.TakeWorking)
}

func resolveHandler(eng *sourceSet) control.Command {
	return changing(func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a control.SourceResolveArgs
		if err := decodeArgs(raw, &a); err != nil {
			return nil, err
		}
		if !validTake(a.Take) {
			return nil, control.NewError(control.CodeInvalid, "take must be mine, theirs or working")
		}
		if !commitIDRe.MatchString(a.Head) || !commitIDRe.MatchString(a.MergeHead) {
			return nil, control.NewError(control.CodeInvalid, "head and merge head must be full commit ids")
		}
		e, err := eng.folderEngine(a.Path)
		if err != nil {
			return nil, err
		}
		if err := e.ResolveConflict(ctx, a.Head, a.MergeHead, a.File, gitrepo.Take(a.Take)); err != nil {
			return nil, resolveAnswer(err)
		}
		return control.SourceResolveResult{Path: a.Path, File: shown(a.File, false), Take: a.Take}, nil
	})
}

func commitMergeHandler(eng *sourceSet) control.Command {
	return changing(func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a control.SourceCommitMergeArgs
		if err := decodeArgs(raw, &a); err != nil {
			return nil, err
		}
		if !commitIDRe.MatchString(a.Head) || !commitIDRe.MatchString(a.MergeHead) {
			return nil, control.NewError(control.CodeInvalid, "head and merge head must be full commit ids")
		}
		e, err := eng.folderEngine(a.Path)
		if err != nil {
			return nil, err
		}
		commit, err := e.CommitMerge(ctx, a.Head, a.MergeHead, committer(a.SudoUID))
		if err != nil {
			return nil, resolveAnswer(err)
		}
		return control.SourceCommitMergeResult{Path: a.Path, Commit: commit}, nil
	})
}
