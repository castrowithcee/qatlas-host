package doctor

import (
	"context"
	"os"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/runwait"
)

// restart waits for the run of a deploy service to end and restarts the unit.
func (e Env) restart(ctx context.Context, service string) error {
	if err := e.waitNoRun(ctx, service); err != nil {
		return err
	}
	return e.runner()(ctx, "systemctl", "restart", service)
}

// waitNoRun holds a restart of the unit back while a deploy service works on a run: the system service or an
// instance of the template. Any other unit has no run to cut off.
func (e Env) waitNoRun(ctx context.Context, unit string) error {
	ep, ok := deploysetup.UnitEndpoint(unit)
	if !ok {
		return nil
	}
	if e.WaitNoRun != nil {
		return e.WaitNoRun(ctx, ep)
	}
	return runwait.WaitAnswered(ctx, ep, runwait.Limit, os.Stderr)
}
