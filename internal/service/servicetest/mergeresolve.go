package servicetest

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

// ResolveConflict and CommitMerge find no open merge in a clean working copy.
func (c *copyOf) ResolveConflict(context.Context, string, string, string, gitrepo.Take) error {
	return gitrepo.ErrNoConflict
}

func (c *copyOf) CommitMerge(context.Context, string, string, string) (string, error) {
	return "", gitrepo.ErrNoConflict
}

func (c *copyOf) MergeHead(context.Context) (string, error) { return "", gitrepo.ErrNoConflict }
