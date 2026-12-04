package servicetest

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

// Conflict finds none in a clean working copy.
func (c *copyOf) Conflict(context.Context) (gitrepo.Conflict, error) { return gitrepo.Conflict{}, nil }

func (c *copyOf) AbortConflict(context.Context, gitrepo.Conflict) error { return gitrepo.ErrNoConflict }
