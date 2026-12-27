package programcheck

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/quiet"
)

const (
	// Limit ends a run with a result of its own, before the unit does (TimeoutStartSec=).
	Limit = time.Hour
	// MaxRun is the longest time a run can take with the limits of the unit.
	MaxRun = 80 * time.Minute
	// packagePoll is how often a run looks for an installation of packages.
	packagePoll = 5 * time.Second
	// giveUp is how long a tool that was told to end may hold back the result.
	giveUp = 20 * time.Second
)

// Check is one run on this host.
type Check struct {
	Env    pkgmgr.Env
	Verify func(ctx context.Context) (pkgmgr.Verification, error)
	// Result is the path of the result.
	Result string
	// Group may read the result.
	Group int
	// Log takes one line for what the result does not say.
	Log io.Writer

	// Tests replace the rest.
	database            func() (busy bool, changed time.Time, err error)
	limit, poll, giveUp time.Duration
}

// NewCheck is the run of the unit, whose result the group may read; tool runs the programs of the package manager.
func NewCheck(env pkgmgr.Env, tool pkgmgr.VerifyTool, group int, log io.Writer) Check {
	return Check{Env: env, Result: ResultPath, Group: group, Log: log, limit: Limit, poll: packagePoll, giveUp: giveUp,
		Verify:   func(ctx context.Context) (pkgmgr.Verification, error) { return pkgmgr.VerifyPrograms(ctx, env, tool) },
		database: func() (bool, time.Time, error) { return pkgmgr.FileDatabase(env) }}
}

// Run compares the programs once and writes the result. The result says from the start that the run is not over, so a run
// that is cut off never leaves the look of a good one.
func (c Check) Run(ctx context.Context) error {
	r := Report{Started: c.Env.Now().UTC().Truncate(time.Second), Outcome: Started}
	if err := write(c.Result, c.Group, r); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeoutCause(ctx, c.limit, quiet.ErrLimit)
	defer cancel()
	v, err := c.compare(ctx)
	r.Finished = c.Env.Now().UTC().Truncate(time.Second)
	r.Compared, r.WithoutSums, r.Programs = v.Compared, v.WithoutSums, programs(v.Changed)
	r.Outcome, r.Reason = judge(ctx, v, err)
	if writeErr := write(c.Result, c.Group, r); writeErr != nil {
		return writeErr
	}
	fmt.Fprintf(c.Log, "%s %s: %d programs compared, %d differ, %d not read, %d packages without checksums; %q\n",
		r.Outcome, r.Reason, v.Compared, len(v.Changed), v.Unread, v.WithoutSums, v.Warning)
	// Neither a stop of the unit nor an unknown package manager is a failed service, which the host service would report.
	if r.Reason == ReasonStopped || r.Reason == ReasonUnsupported {
		return nil
	}
	return err
}

func judge(ctx context.Context, v pkgmgr.Verification, err error) (Outcome, Reason) {
	switch {
	case ctx.Err() != nil && !errors.Is(context.Cause(ctx), quiet.ErrLimit):
		return Failed, ReasonStopped
	case errors.Is(err, quiet.ErrChanging):
		return Failed, ReasonPackages
	case ctx.Err() != nil || errors.Is(err, quiet.ErrLimit):
		return Failed, ReasonTime
	case errors.Is(err, pkgmgr.ErrUnsupported):
		return Failed, ReasonUnsupported
	case err != nil:
		return Failed, ReasonDatabase
	case v.Unread > 0:
		return Incomplete, ReasonUnread
	case v.TooMany:
		return Incomplete, ReasonTooMany
	case !v.Complete():
		return Incomplete, ReasonWarning
	}
	return Complete, ""
}

// compare repeats the comparison until no package changed meanwhile.
func (c Check) compare(ctx context.Context) (pkgmgr.Verification, error) {
	return quiet.Run(ctx, quiet.Watch{State: c.database, Poll: c.poll, GiveUp: c.giveUp}, c.Verify)
}
