package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

// mergeAnswer maps an error of source.merge-remote to a fixed answer; the text of git or of a path is never passed
// on, and a conflict or secret names its places, never contents.
func mergeAnswer(err error) error {
	var conflict *gitrepo.MergeConflictError
	var secrets *gitrepo.SecretsError
	var refused *gitrepo.RemoteRejectedError
	switch {
	case errors.As(err, &conflict):
		files := make([]string, len(conflict.Files))
		for i, f := range conflict.Files {
			files[i] = strconv.Quote(printable(f))
		}
		more := ""
		if conflict.More {
			more = " and more"
		}
		return control.NewError(control.CodeInvalid, fmt.Sprintf(
			"the remote branch and the local commits change the same files differently: %s%s; nothing was pushed or changed; resolve each file by hand",
			strings.Join(files, ", "), more))
	case errors.As(err, &secrets):
		return secretsRefusal(secrets.Scan, "nothing was pushed or changed")
	case errors.Is(err, gitrepo.ErrGitTooOld):
		return control.NewError(control.CodeInvalid, "git is older than 2.38 and cannot merge without a working copy; nothing was changed; use 'sudo qhost source follow-remote <id|path>' instead")
	case errors.Is(err, gitrepo.ErrNothingToMerge):
		return control.NewError(control.CodeInvalid, "the branch contains the remote branch already, so there is nothing to merge; nothing was changed")
	case errors.Is(err, engine.ErrUnreadable):
		return control.NewError(control.CodeUnreadable, "a stack the merge touches does not load, so nothing was pushed or changed: "+
			strings.TrimPrefix(printable(err.Error()), "the stack cannot be read: "))
	case errors.Is(err, gitrepo.ErrMergedNotFollowed):
		return control.NewError(control.CodeLocalChanges, "the merge is pushed, but a local change that is not committed would be overwritten, so the branch did not move; commit or discard it, the poll then follows")
	case errors.Is(err, gitrepo.ErrPushRejected):
		return control.NewError(control.CodePushRejected, "the remote branch moved and the merge could not be pushed on top of it; nothing was changed, run the preview again")
	case errors.As(err, &refused):
		return control.NewError(control.CodePushRejected, refusedText(refused)+"; nothing was changed"+wayPushRemote)
	case strings.HasPrefix(err.Error(), "push failed"):
		return pushFailure(err, "nothing was changed")
	}
	return followAnswer(err)
}

// mergeHandler previews, or with head and remote carries out, the merge of the remote. Only root reaches it.
func mergeHandler(eng *sourceSet) control.Command {
	return changing(func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a control.SourceMergeRemoteArgs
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
		var commit string
		if preview {
			plan, err = e.CheckMergeRemote(ctx)
		} else {
			commit, plan, err = e.MergeRemote(ctx, a.Head, a.Remote)
		}
		if err != nil {
			return nil, mergeAnswer(err)
		}
		return control.SourceMergeRemoteResult{Path: a.Path, Head: plan.Head, Remote: plan.Remote, Commits: followCommits(plan),
			Truncated: plan.Truncated, Redeploy: append([]string{}, printableAll(plan.Redeploy)...), Merged: !preview, Commit: commit}, nil
	})
}
