package service

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

// abortHandler aborts the open operation of a folder, bound to the conflict the caller read.
func abortHandler(eng *sourceSet) control.Command {
	return changing(func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a control.SourceAbortArgs
		if err := decodeArgs(raw, &a); err != nil {
			return nil, err
		}
		if len(a.Files) > control.MaxAbortPaths {
			return nil, control.NewError(control.CodeInvalid, "name at most 1000 files of the conflict")
		}
		e, err := eng.folderEngine(a.Path)
		if err != nil {
			return nil, err
		}
		files := slices.Clone(a.Files)
		slices.Sort(files)
		if err := e.AbortConflict(ctx, gitrepo.Conflict{Operation: a.Operation, Paths: files}); err != nil {
			return nil, changesAnswer(err)
		}
		return control.SourceAbortResult{Path: a.Path, Operation: a.Operation}, nil
	})
}
