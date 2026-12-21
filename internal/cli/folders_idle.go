package cli

import (
	"context"
	"io"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/runwait"
)

// idleWait bounds the wait for the runs before a restart of the deploy service.
const idleWait = runwait.Limit

// waitForNoRun returns once the deploy service has no run in progress, or does not run itself.
func waitForNoRun(ctx context.Context, notice io.Writer) error {
	return waitForNoRunAt(ctx, targetOf(ctx).endpoint(), idleWait, notice)
}

func waitForNoRunAt(ctx context.Context, ep localipc.ServiceEndpoint, limit time.Duration, notice io.Writer) error {
	return runwait.Wait(ctx, ep, limit, notice)
}
