package deploysetup

import (
	"context"
	"os"
	"strings"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/runwait"
)

// waitNoRun holds a restart of a deploy service back while it works on a run.
func (h Host) waitNoRun(ctx context.Context, ep localipc.ServiceEndpoint) error {
	if h.WaitNoRun != nil {
		return h.WaitNoRun(ctx, ep)
	}
	return runwait.WaitAnswered(ctx, ep, runwait.Limit, os.Stderr)
}

// tryRestart is the step that restarts the deploy service unit if it runs, after the run it works on has ended.
func (h Host) tryRestart(unit string) Step {
	return Step{Command: "systemctl try-restart " + unit, do: func(ctx context.Context) error {
		if ep, ok := UnitEndpoint(unit); ok {
			if err := h.waitNoRun(ctx, ep); err != nil {
				return err
			}
		}
		return h.run(ctx, "systemctl", "try-restart", unit)
	}}
}

// UnitEndpoint is the channel of the deploy service unit: the system service or an instance of the template.
func UnitEndpoint(unit string) (localipc.ServiceEndpoint, bool) {
	unit = strings.TrimSuffix(unit, ".service")
	if unit == Service {
		return control.DeployEndpoint(), true
	}
	if user, ok := strings.CutPrefix(unit, Service+"@"); ok {
		if inst, err := NewInstance(user); err == nil {
			return inst.Endpoint(), true
		}
	}
	return localipc.ServiceEndpoint{}, false
}
