package service

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

// restoreFilesHandler commits files of a bound stack folder as an earlier commit has them.
func restoreFilesHandler(eng *sourceSet) control.Command {
	return changing(func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a control.SourceRestoreFilesArgs
		if err := decodeArgs(raw, &a); err != nil {
			return nil, err
		}
		if len(a.Files) == 0 || len(a.Files) > control.MaxDiscardPaths {
			return nil, control.NewError(control.CodeInvalid, "name between one and 200 files to restore")
		}
		if !commitIDRe.MatchString(a.Commit) {
			return nil, control.NewError(control.CodeInvalid, "the commit must be a full commit id")
		}
		e, err := eng.folderEngine(a.Path)
		if err != nil {
			return nil, err
		}
		commit, err := e.RestoreFiles(ctx, a.Commit, a.Files, committer(a.SudoUID))
		if errors.Is(err, gitrepo.ErrNoCommit) {
			return nil, control.NewError(control.CodeNotFound, "the repository does not have the commit with the earlier state any more; nothing was committed")
		}
		if err != nil {
			return nil, commitAnswer(err)
		}
		return control.SourceRestoreFilesResult{Path: a.Path, Commit: commit}, nil
	})
}
