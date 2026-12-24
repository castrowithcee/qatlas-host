package servicetest

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// RestorePaths finds the files of a clean working copy as they were committed.
func (c *copyOf) RestorePaths(context.Context, string, []string, []stacks.Stack, string) (string, error) {
	return "", gitrepo.ErrUnchanged
}
