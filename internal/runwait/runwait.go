// Package runwait lets a restart of a deploy service wait for the run that is in progress. A restart during a run
// cuts it off in the middle, and the stack then stays paused until a person resumes it.
package runwait

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	// Limit bounds the wait for the runs before a restart of the deploy service.
	Limit = 10 * time.Minute
	// look is the time between two looks. Two in a row must find no run, because the run of a commit made just
	// before starts only with the next poll.
	look = 500 * time.Millisecond
)

// Wait returns once the deploy service at ep has no run in progress, or does not run itself. After limit it
// returns a failure that names the stack that still runs, or that the service did not tell.
func Wait(ctx context.Context, ep localipc.ServiceEndpoint, limit time.Duration, notice io.Writer) error {
	return wait(ctx, ep, limit, notice, false)
}

// WaitAnswered is Wait for a restart that repairs or updates the service: a service that does not answer has no
// run known to be cut off, and holding the restart back would keep it broken, so it returns at once.
func WaitAnswered(ctx context.Context, ep localipc.ServiceEndpoint, limit time.Duration, notice io.Writer) error {
	return wait(ctx, ep, limit, notice, true)
}

func wait(ctx context.Context, ep localipc.ServiceEndpoint, limit time.Duration, notice io.Writer, silentIsIdle bool) error {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	stack, told := "", false
	for idle := 0; ; {
		var res control.StatusResult
		err := client.Do(ctx, ep, 2*time.Second, control.StatusCommand, nil, &res)
		var remote *control.Error
		switch {
		case errors.Is(err, client.ErrNotRunning), errors.Is(err, client.ErrNoAccess), errors.As(err, &remote):
			return nil
		case err != nil && silentIsIdle:
			return nil
		case err != nil:
			idle = 0
		default:
			if stack = runningStack(res); stack != "" {
				idle = 0
				if !told {
					told = true
					_, _ = fmt.Fprintf(notice, "Waiting for the run of the stack %s to end, because the deploy service has to restart.\n", stack)
				}
			} else if idle++; idle == 2 {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return stillRunning(stack, ctx.Err())
		case <-time.After(look):
		}
	}
}

// Busy looks once and names the stack with a run in progress at the deploy service at ep. It is empty when no run
// works, and also when the service does not answer, because then no restart cuts a run off that is known.
func Busy(ctx context.Context, ep localipc.ServiceEndpoint) string {
	var res control.StatusResult
	if client.Do(ctx, ep, 2*time.Second, control.StatusCommand, nil, &res) != nil {
		return ""
	}
	return runningStack(res)
}

// runningStack names a stack with a run in progress, empty when none has one.
func runningStack(res control.StatusResult) string {
	for _, s := range res.Engine.Stacks {
		if s.ActiveRun != "" {
			return s.Name
		}
	}
	return ""
}

func stillRunning(stack string, cause error) error {
	if stack == "" {
		return &cli.Failure{Code: output.CodeUnreachable, Message: "the deploy service does not tell whether a run is in progress, so it was not restarted",
			Cause: cause, NextStep: "Run 'qhost doctor' to find the cause, then run the command again."}
	}
	return &cli.Failure{Code: output.CodeRuntime, Cause: cause,
		Message:  fmt.Sprintf("the deploy service has to restart, and a run of the stack %s is still in progress", stack),
		NextStep: fmt.Sprintf("Run the command again when the run has ended, see 'qhost stack runs %s'; 'sudo qhost stack cancel %s' ends it.", stack, stack)}
}
