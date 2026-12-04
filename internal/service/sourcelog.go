package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

// logBudget bounds the encoded commits of one answer, well below control.MaxResponseBytes.
const logBudget = 512 << 10

// historyAnswer maps an error of the history commands to a fixed answer.
func historyAnswer(err error) error {
	switch {
	case errors.Is(err, gitrepo.ErrCommitNotFound):
		return control.NewError(control.CodeNotFound, "the commit is not in the history of the stack folder")
	case errors.Is(err, gitrepo.ErrBadCommitID):
		return control.NewError(control.CodeInvalid, "the commit must be a hexadecimal commit id of at least 7 digits")
	}
	return changesAnswer(err)
}

// logCommit masks the foreign text of a commit.
func logCommit(c gitrepo.Commit) control.SourceLogCommit {
	out := control.SourceLogCommit{
		ID: c.ID, Author: printable(c.Author), Date: c.Date.Format(time.RFC3339), Subject: printable(c.Subject),
		Paths: make([]control.SourceLogPath, len(c.Paths)), PathsTruncated: c.PathsTruncated,
	}
	for i, p := range c.Paths {
		out.Paths[i] = control.SourceLogPath{Path: shown(p.Path, false), Kind: string(p.Kind)}
	}
	return out
}

// fitPaths drops paths from the end of a commit that alone exceeds the budget.
func fitPaths(c *control.SourceLogCommit) {
	for encodedLen(*c) > logBudget && len(c.Paths) > 0 {
		c.Paths = c.Paths[:len(c.Paths)/2]
		c.PathsTruncated = true
	}
}

func logHandler(eng *sourceSet) control.Command {
	return reading(func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a control.SourceLogArgs
		if err := decodeArgs(raw, &a); err != nil {
			return nil, err
		}
		if a.Limit == 0 {
			a.Limit = control.DefaultLogLimit
		}
		if a.Limit < 1 || a.Limit > control.MaxLogLimit {
			return nil, control.NewError(control.CodeInvalid, "the limit must be between 1 and 200")
		}
		e, err := eng.folderEngine(a.Path)
		if err != nil {
			return nil, err
		}
		commits, truncated, err := e.History(ctx, a.Limit)
		if err != nil {
			return nil, historyAnswer(err)
		}
		res := control.SourceLogResult{Path: a.Path, Commits: make([]control.SourceLogCommit, 0, len(commits)), Truncated: truncated}
		if res.Kept, err = keptRefs(ctx, e, a.Limit); err != nil {
			return nil, historyAnswer(err)
		}
		used := 0
		for _, c := range commits {
			entry := logCommit(c)
			if len(res.Commits) == 0 {
				fitPaths(&entry)
			}
			if used += encodedLen(entry); used > logBudget {
				res.Truncated = true
				break
			}
			res.Commits = append(res.Commits, entry)
		}
		return res, nil
	})
}

// showHandler is root's alone because the diff shows file contents.
func showHandler(eng *sourceSet) control.Command {
	return changing(func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a control.SourceShowArgs
		if err := decodeArgs(raw, &a); err != nil {
			return nil, err
		}
		e, err := eng.folderEngine(a.Path)
		if err != nil {
			return nil, err
		}
		text, truncated, err := e.ShowCommit(ctx, a.Commit)
		if err != nil {
			return nil, historyAnswer(err)
		}
		diff, truncated := shownDiff(text, truncated)
		return control.SourceShowResult{Path: a.Path, Commit: shown(a.Commit, false), Diff: diff, Truncated: truncated}, nil
	})
}
