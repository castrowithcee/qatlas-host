package programcheck

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

func check(t *testing.T, verify func(context.Context) (pkgmgr.Verification, error)) Check {
	t.Helper()
	return Check{Env: pkgmgr.Env{Now: func() time.Time { return start }}, Verify: verify, Result: filepath.Join(t.TempDir(), "result.json"), Group: os.Getgid(),
		Log: io.Discard, database: func() (bool, time.Time, error) { return false, start, nil }, limit: testwait.Scale(time.Minute), poll: time.Millisecond,
		giveUp: testwait.Scale(time.Minute)}
}

// runs makes the run and returns its result.
func (c Check) runs(t *testing.T, ctx context.Context) (Report, error) {
	t.Helper()
	runErr := c.Run(ctx)
	r, ok, err := Read(c.Result, start)
	if err != nil || !ok {
		t.Fatalf("result: %v, %v", ok, err)
	}
	return r, runErr
}

func TestARunTellsWhatItComparedAndWhatItMissed(t *testing.T) {
	changed := []pkgmgr.ChangedProgram{{Path: "/usr/bin/ls", Package: "demo", SHA256: sum}}
	database := &pkgmgr.DatabaseError{Text: "damaged"}
	for name, tc := range map[string]struct {
		v       pkgmgr.Verification
		err     error
		outcome Outcome
		reason  Reason
	}{
		"complete":    {pkgmgr.Verification{Changed: changed, Compared: 3}, nil, Complete, ""},
		"unread":      {pkgmgr.Verification{Changed: changed, Unread: 1}, nil, Incomplete, ReasonUnread},
		"too many":    {pkgmgr.Verification{Changed: changed, TooMany: true}, nil, Incomplete, ReasonTooMany},
		"complaint":   {pkgmgr.Verification{Changed: changed, Warning: "x"}, nil, Incomplete, ReasonWarning},
		"database":    {pkgmgr.Verification{Changed: changed}, database, Failed, ReasonDatabase},
		"unsupported": {pkgmgr.Verification{Changed: changed}, pkgmgr.ErrUnsupported, Failed, ReasonUnsupported},
	} {
		c := check(t, func(context.Context) (pkgmgr.Verification, error) { return tc.v, tc.err })
		r, err := c.runs(t, context.Background())
		if r.Outcome != tc.outcome || r.Reason != tc.reason || len(r.Programs) != 1 || r.Compared != tc.v.Compared || (err != nil) != (r.Reason == ReasonDatabase) {
			t.Errorf("%s: %+v, %v", name, r, err)
		}
	}
}

func TestTheResultSaysThatARunGoesOn(t *testing.T) {
	var c Check
	c = check(t, func(context.Context) (pkgmgr.Verification, error) {
		if r, ok, err := Read(c.Result, start); !ok || err != nil || r.Outcome != Started || !r.Finished.IsZero() {
			t.Errorf("during the run: %+v, %v, %v", r, ok, err)
		}
		return pkgmgr.Verification{}, nil
	})
	if r, err := c.runs(t, context.Background()); err != nil || r.Outcome != Complete {
		t.Errorf("%+v, %v", r, err)
	}
}

// The first comparison is ended by an installation that begins, the second one misses one between two looks.
func TestPackagesThatChangeStartTheComparisonAgain(t *testing.T) {
	var runs, busy, version atomic.Int64
	c := check(t, func(ctx context.Context) (pkgmgr.Verification, error) {
		switch runs.Add(1) {
		case 1:
			busy.Store(1)
			<-ctx.Done()
			version.Add(1)
			time.AfterFunc(5*time.Millisecond, func() { busy.Store(0) })
			return pkgmgr.Verification{Changed: []pkgmgr.ChangedProgram{{Path: "/usr/bin/new", SHA256: sum}}}, ctx.Err()
		case 2:
			version.Add(1)
			return pkgmgr.Verification{Changed: []pkgmgr.ChangedProgram{{Path: "/usr/bin/new", SHA256: sum}}}, nil
		}
		return pkgmgr.Verification{Compared: 7}, nil
	})
	c.database = func() (bool, time.Time, error) {
		return busy.Load() == 1, start.Add(time.Duration(version.Load())), nil
	}
	r, err := c.runs(t, context.Background())
	if err != nil || runs.Load() != 3 || r.Outcome != Complete || r.Compared != 7 || len(r.Programs) != 0 {
		t.Errorf("after %d comparisons: %+v, %v", runs.Load(), r, err)
	}
}

func TestARunNeverGoesOnForEver(t *testing.T) {
	hang := make(chan struct{})
	defer close(hang)
	waits := func(ctx context.Context) (pkgmgr.Verification, error) {
		<-ctx.Done()
		return pkgmgr.Verification{}, ctx.Err()
	}
	hangs := func(context.Context) (pkgmgr.Verification, error) { <-hang; return pkgmgr.Verification{}, nil }
	for name, tc := range map[string]struct {
		verify func(context.Context) (pkgmgr.Verification, error)
		busy   bool
		reason Reason
	}{
		"a slow tool":            {waits, false, ReasonTime},
		"a tool that cannot end": {hangs, false, ReasonTime},
		"packages all the time":  {waits, true, ReasonPackages},
	} {
		c := check(t, tc.verify)
		c.limit, c.giveUp = 20*time.Millisecond, time.Millisecond
		c.database = func() (bool, time.Time, error) { return tc.busy, start, nil }
		if r, err := c.runs(t, context.Background()); r.Outcome != Failed || r.Reason != tc.reason || err == nil {
			t.Errorf("%s: %+v, %v", name, r, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	c := check(t, func(ctx context.Context) (pkgmgr.Verification, error) { cancel(); return waits(ctx) })
	if r, err := c.runs(t, ctx); r.Outcome != Failed || r.Reason != ReasonStopped || err != nil {
		t.Errorf("a stopped unit: %+v, %v", r, err)
	}
}
