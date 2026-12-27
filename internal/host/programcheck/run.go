package programcheck

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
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

var (
	errPackages = errors.New("packages are being installed")
	errLimit    = errors.New("the time of the run is over")
)

// Run compares the programs once and writes the result. The result says from the start that the run is not over, so a run
// that is cut off never leaves the look of a good one.
func (c Check) Run(ctx context.Context) error {
	r := Report{Started: c.Env.Now().UTC().Truncate(time.Second), Outcome: Started}
	if err := write(c.Result, c.Group, r); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeoutCause(ctx, c.limit, errLimit)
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
	case ctx.Err() != nil && !errors.Is(context.Cause(ctx), errLimit):
		return Failed, ReasonStopped
	case errors.Is(err, errPackages):
		return Failed, ReasonPackages
	case ctx.Err() != nil || errors.Is(err, errLimit):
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

// compare repeats the comparison until no package changed meanwhile. While packages change, files are new before the
// database knows them.
func (c Check) compare(ctx context.Context) (pkgmgr.Verification, error) {
	for {
		since, err := c.quiet(ctx)
		if err != nil {
			return pkgmgr.Verification{}, err
		}
		v, err := c.once(ctx, since)
		if !errors.Is(err, errPackages) {
			return v, err
		}
	}
}

// quiet waits until no package changes and returns when the database changed last.
func (c Check) quiet(ctx context.Context) (time.Time, error) {
	for {
		busy, changed, err := c.database()
		if err != nil || !busy {
			return changed, err
		}
		select {
		case <-ctx.Done():
			return time.Time{}, errPackages
		case <-time.After(c.poll):
		}
	}
}

// once compares once and ends early with errPackages when packages change. A tool that does not end, such as one that reads
// a broken disk, is left behind.
func (c Check) once(ctx context.Context, since time.Time) (pkgmgr.Verification, error) {
	type outcome struct {
		v   pkgmgr.Verification
		err error
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	done := make(chan outcome, 1)
	go func() {
		v, err := c.Verify(ctx)
		done <- outcome{v, err}
	}()
	moved := func() bool {
		busy, changed, err := c.database()
		return err != nil || busy || !changed.Equal(since)
	}
	tick := time.NewTicker(c.poll)
	defer tick.Stop()
	for {
		select {
		case o := <-done:
			if ctx.Err() == nil && moved() {
				return pkgmgr.Verification{}, errPackages
			}
			return o.v, o.err
		case <-tick.C:
			if moved() {
				cancel(errPackages)
			}
		case <-ctx.Done():
			tick.Stop()
			select {
			case o := <-done:
				if errors.Is(context.Cause(ctx), errPackages) {
					return pkgmgr.Verification{}, errPackages
				}
				return o.v, errors.Join(ctx.Err(), o.err)
			case <-time.After(c.giveUp):
				return pkgmgr.Verification{}, fmt.Errorf("the comparison does not end: %w", errLimit)
			}
		}
	}
}
