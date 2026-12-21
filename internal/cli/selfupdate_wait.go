package cli

import (
	"context"
	"io"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/runwait"
)

// waitNoRuns returns once no deploy service of the host, the system one and every rootless instance, has a run in
// progress, because the update restarts them. Where none is set up, it returns at once. After the limit it returns
// the failure that names the stack, and nothing was changed.
func (h selfUpdateHost) waitNoRuns(ctx context.Context, notice io.Writer) error {
	wait := h.waitNoRun
	if wait == nil {
		wait = func(ctx context.Context, ep localipc.ServiceEndpoint, notice io.Writer) error {
			return runwait.WaitAnswered(ctx, ep, runwait.Limit, notice)
		}
	}
	var eps []localipc.ServiceEndpoint
	if h.deployInstalled() {
		eps = append(eps, serviceEndpoint())
	}
	if list, err := deploysetup.Instances(h.root); err == nil {
		for _, inst := range list {
			eps = append(eps, inst.Endpoint())
		}
	}
	for _, ep := range eps {
		if err := wait(ctx, ep, notice); err != nil {
			return err
		}
	}
	return nil
}
