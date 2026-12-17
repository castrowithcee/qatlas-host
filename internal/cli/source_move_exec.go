package cli

import (
	"context"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// executeMove moves the project, or takes back what it did, and reports either.
func executeMove(c *cobra.Command, program *cobracli.Program, state *notRunning, res control.SourceMoveResult) error {
	m, err := attemptMove(c, state, res)
	if err != nil {
		return err
	}
	return m.report(program.Format())
}

// attemptMove moves the project, or takes back what it did. An error means nothing was changed; otherwise the
// run says how it ended: cause nil is moved, remaining empty is taken back, else the way back is incomplete.
func attemptMove(c *cobra.Command, state *notRunning, res control.SourceMoveResult) (*moveRun, error) {
	m := &moveRun{c: c, ctx: c.Context(), res: res, path: res.Path, into: res.Into, target: res.Target,
		folder: filepath.Base(res.Path), project: res.NewProject, wasRunning: len(res.Running) > 0, state: state}
	if err := m.check(); err != nil {
		return nil, err
	}
	before, err := m.runIDs()
	if err != nil {
		return nil, folderFailure("cannot read the runs of the stack "+m.project+"; nothing was changed", err)
	}
	m.ignore = readFileState(filepath.Join(m.path, ".gitignore"))
	if err := m.forward(before); err != nil {
		m.cause = err
		// The way back runs to its end even when the command is interrupted.
		m.ctx = context.WithoutCancel(m.ctx)
		m.rollback()
	}
	recordMove(context.WithoutCancel(c.Context()), m.failedStep, m.cause)
	return m, nil
}
