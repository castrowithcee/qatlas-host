package filecheck

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/quiet"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// Check is one run on this host.
type Check struct {
	Env  pkgmgr.Env
	Aide Aide
	// Config is the path of the configuration, Dir the state folder.
	Config, Dir string
	// Group may read the result.
	Group int
	// Host is asked for the changes that qhost made after since.
	Host func(since time.Time) (Host, error)
	// Changing says whether qhost changes the host right now, and when it did last.
	Changing func() (bool, time.Time, error)
	// LeaveOut are folders that are not looked at, such as those of the stacks: containers write there, and Git knows the rest.
	LeaveOut func() []string
	// Log takes one line for what the result does not say.
	Log io.Writer

	// Tests replace the rest.
	limit, poll, giveUp time.Duration
	packages            func() (bool, time.Time, error)
}

const (
	pollEvery = 5 * time.Second
	giveUp    = 20 * time.Second
)

// Run looks for changes once and writes the result. Without the configuration, so without the recipe, it does nothing. The
// result says from the start that the run is not over, so a run that is cut off never leaves the look of a good one; the
// changes that are open stay in it.
func (c Check) Run(ctx context.Context) error {
	if _, err := os.Lstat(c.Config); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	c.defaults()
	s := store{c.Dir}
	last := Report{}
	if o, err := s.readOpen(); err == nil {
		last = o.Report
	}
	r := last
	r.Started, r.Finished, r.Outcome, r.Reason = c.now(), time.Time{}, Started, ""
	if err := s.writeResult(recipes.AideResultFile, c.Group, r); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeoutCause(ctx, c.limit, quiet.ErrLimit)
	defer cancel()
	started := r.Started
	got, err := quiet.Run(ctx, quiet.Watch{State: c.changing, Poll: c.poll, GiveUp: c.giveUp}, func(ctx context.Context) (Report, error) {
		return c.once(ctx, s, started)
	})
	if err != nil {
		// Somebody may have accepted a change meanwhile.
		if o, openErr := s.readOpen(); openErr == nil {
			r.Open, r.Groups = o.Report.Open, o.Report.Groups
		}
		r.Outcome, r.Reason = Failed, reasonOf(ctx, err)
	} else {
		r = got
	}
	r.Finished = c.now()
	if writeErr := s.writeResult(recipes.AideResultFile, c.Group, r); writeErr != nil {
		return errors.Join(err, writeErr)
	}
	fmt.Fprintf(c.Log, "%s %s: %d files compared, %d changes explained by updates or by qhost and taken over, %d open in %d groups, %d files not read\n",
		r.Outcome, r.Reason, r.Compared, r.Explained, r.Open, len(r.Groups), r.Unread)
	// A stop of the unit is no failed service, which the host service would report.
	if r.Reason == ReasonStopped {
		return nil
	}
	return err
}

func (c *Check) defaults() {
	if c.limit == 0 {
		c.limit, c.poll, c.giveUp = Limit, pollEvery, giveUp
	}
	if c.packages == nil {
		c.packages = func() (bool, time.Time, error) { return pkgmgr.FileDatabase(c.Env) }
	}
}

func (c Check) now() time.Time { return c.Env.Now().UTC().Truncate(time.Second) }

// changing joins the package manager and qhost.
func (c Check) changing() (bool, time.Time, error) {
	busy, at, err := c.packages()
	if err != nil || c.Changing == nil {
		return busy, at, err
	}
	own, ownAt, err := c.Changing()
	if ownAt.After(at) {
		at = ownAt
	}
	return busy || own, at, err
}

func reasonOf(ctx context.Context, err error) Reason {
	stage := &stageError{}
	switch {
	case ctx.Err() != nil && !errors.Is(context.Cause(ctx), quiet.ErrLimit):
		return ReasonStopped
	case errors.Is(err, quiet.ErrChanging):
		return ReasonChanging
	case ctx.Err() != nil || errors.Is(err, quiet.ErrLimit):
		return ReasonTime
	case errors.As(err, &stage):
		return stage.reason
	case errors.Is(err, pkgmgr.ErrUnsupported), errors.As(err, new(*pkgmgr.DatabaseError)):
		return ReasonDatabase
	}
	return ReasonState
}

// once lets AIDE read the files and stores what it means. When the configuration changed since, AIDE also reads them with the
// one from before: only that tells a new file from one that is looked at for the first time, and a deleted one from one
// that is not looked at any more. It comes second, so that a file which appears in between is found by it and reported.
func (c Check) once(ctx context.Context, s store, started time.Time) (Report, error) {
	config, err := os.ReadFile(c.Config)
	if err != nil {
		return Report{}, err
	}
	config = append(config, c.leftOut(string(config))...)
	scanned := s.file(recipes.AideScanFile)
	unread, err := c.scan(ctx, string(config), scanned)
	if err != nil {
		return Report{}, err
	}
	compare := scanned
	before, first, err := s.readBefore()
	if err != nil {
		return Report{}, err
	}
	if !first && before.Config != string(config) {
		compare = s.file(recipes.AideOldScanFile)
		defer os.Remove(compare)
		if unread, err = c.scan(ctx, before.Config, compare); err != nil {
			return Report{}, err
		}
	}
	unlock, err := s.lock()
	if err != nil {
		return Report{}, err
	}
	defer unlock()
	r := round{Check: c, store: s, started: started, config: string(config), before: before, scanned: scanned, unread: unread}
	if first {
		return r.baseline(ctx)
	}
	return r.compare(ctx, compare)
}

// readBefore returns what is known from the run before. The stored state counts only as a whole: its database is the last
// thing that the first run writes.
func (s store) readBefore() (k *known, first bool, err error) {
	if _, err := os.Lstat(s.file(databaseFile)); errors.Is(err, fs.ErrNotExist) {
		return nil, true, nil
	}
	k, err = s.readKnown()
	return k, false, err
}
