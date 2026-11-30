package engine

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// BackupSpaceChecker is implemented by a Deployer that can look at the space for a backup before a run. A run
// asks it before the stack is stopped, so the look does not lengthen the downtime.
type BackupSpaceChecker interface {
	// BackupSpace returns a warning when a backup follows and the space for it is low, empty otherwise. It
	// never blocks the run for long; the run goes on whatever it answers.
	BackupSpace(ctx context.Context, stack stacks.Stack, backup bool) string
}

// planBackup tells whether a backup follows in this run and puts the space warning of the deployer, if any,
// into the run log.
func (r *run) planBackup(ctx context.Context) bool {
	planned := r.deployed != ""
	if p, ok := r.e.cfg.Deployer.(BackupPlanner); ok && planned {
		planned = p.WillBackup(r.st)
	}
	if c, ok := r.e.cfg.Deployer.(BackupSpaceChecker); ok {
		if w := c.BackupSpace(ctx, r.st, planned); w != "" {
			r.log.Step("backup space")
			r.log.Printf("warning: %s", w)
		}
	}
	return planned
}
