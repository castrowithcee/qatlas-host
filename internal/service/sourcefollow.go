package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

// followAnswer maps an error of the follow commands to a fixed answer; the text of git or of a path is never
// passed on.
func followAnswer(err error) error {
	switch {
	case errors.Is(err, gitrepo.ErrHeadMoved):
		return control.NewError(control.CodeHeadMoved, "the branch moved since the preview; nothing was changed, run the preview again")
	case errors.Is(err, gitrepo.ErrRemoteMoved):
		return control.NewError(control.CodeHeadMoved, "the remote branch moved since the preview; nothing was changed, run the preview again")
	case errors.Is(err, gitrepo.ErrNothingToFollow):
		return control.NewError(control.CodeInvalid, "the branch has no commits the remote branch lacks; the poll follows it by itself")
	case errors.Is(err, gitrepo.ErrOperationOpen):
		return control.NewError(control.CodeInvalid, "a merge, rebase, cherry-pick or revert is open in the working copy; 'sudo qhost source abort <id|path>' aborts it, nothing was changed")
	case errors.Is(err, engine.ErrLocalChanges):
		return control.NewError(control.CodeLocalChanges, "a stack the move touches has local changes; commit or discard them first ('qhost source changes' lists them), nothing was changed")
	case errors.Is(err, gitrepo.ErrResetRefused):
		return control.NewError(control.CodeLocalChanges, "a local change that is not committed would be overwritten; commit or discard it first, nothing was changed")
	case errors.Is(err, gitrepo.ErrNotOnRemote):
		return control.NewError(control.CodeInvalid, "the branch is not at the remote commit any more, so the follow cannot be taken back; nothing was changed")
	case errors.Is(err, gitrepo.ErrNoSuchKept):
		return control.NewError(control.CodeNotFound, "there is no such kept ref; 'qhost source log' lists them")
	case errors.Is(err, gitrepo.ErrNothingToUndo):
		return control.NewError(control.CodeInvalid, "the branch has the kept commits already; nothing was changed")
	}
	return changesAnswer(err)
}

func followCommits(plan engine.FollowPlan) []control.SourceFollowCommit {
	out := make([]control.SourceFollowCommit, len(plan.Commits))
	for i, c := range plan.Commits {
		out[i] = control.SourceFollowCommit{ID: c.ID, Author: printable(c.Author), Date: c.Date.Format(time.RFC3339), Subject: printable(c.Subject)}
	}
	return out
}

// followHandler previews, or with head and remote carries out, the follow of the remote. Only root reaches it.
func followHandler(eng *sourceSet) control.Command {
	return changing(func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a control.SourceFollowRemoteArgs
		if err := decodeArgs(raw, &a); err != nil {
			return nil, err
		}
		preview := a.Head == "" && a.Remote == ""
		if !preview && (!commitIDRe.MatchString(a.Head) || !commitIDRe.MatchString(a.Remote)) {
			return nil, control.NewError(control.CodeInvalid, "head and remote must both be full commit ids, or both empty for the preview")
		}
		e, err := eng.folderEngine(a.Path)
		if err != nil {
			return nil, err
		}
		var plan engine.FollowPlan
		var ref string
		if preview {
			plan, err = e.CheckFollowRemote(ctx)
		} else {
			ref, plan, err = e.FollowRemote(ctx, a.Head, a.Remote)
		}
		if err != nil {
			return nil, followAnswer(err)
		}
		return control.SourceFollowRemoteResult{Path: a.Path, Head: plan.Head, Remote: plan.Remote, Commits: followCommits(plan),
			Truncated: plan.Truncated, Redeploy: append([]string{}, printableAll(plan.Redeploy)...), Followed: !preview, Ref: ref}, nil
	})
}

// followUndoHandler takes a follow back. Only root reaches it.
func followUndoHandler(eng *sourceSet) control.Command {
	return changing(func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a control.SourceFollowUndoArgs
		if err := decodeArgs(raw, &a); err != nil {
			return nil, err
		}
		if !strings.HasPrefix(a.Ref, gitrepo.KeptRefPrefix) || !commitIDRe.MatchString(a.Head) {
			return nil, control.NewError(control.CodeInvalid, "name a kept ref and the full commit id of the head")
		}
		e, err := eng.folderEngine(a.Path)
		if err != nil {
			return nil, err
		}
		if err := e.UndoFollow(ctx, a.Ref, a.Head); err != nil {
			return nil, followAnswer(err)
		}
		return control.SourceFollowUndoResult{Path: a.Path, Ref: a.Ref}, nil
	})
}

// keptRefs lists the kept refs of the source for source.log, at most limit.
func keptRefs(ctx context.Context, e *engine.Engine, limit int) ([]control.SourceKeptRef, error) {
	refs, err := e.KeptRefs(ctx)
	if err != nil {
		return nil, err
	}
	refs = refs[:min(len(refs), limit)]
	out := make([]control.SourceKeptRef, len(refs))
	for i, k := range refs {
		out[i] = control.SourceKeptRef{Ref: k.Ref, Commit: k.Commit, Date: k.Date.Format(time.RFC3339), Subject: printable(k.Subject)}
	}
	return out, nil
}
