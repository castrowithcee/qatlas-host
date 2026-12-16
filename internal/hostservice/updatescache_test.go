package hostservice

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

func testUpdatesCache(read func(context.Context) (pkgmgr.Overview, error)) (*updatesCache, *time.Time) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c := newUpdatesCache(context.Background(), func() time.Time { return now }, slog.New(slog.NewTextHandler(io.Discard, nil)), read)
	c.wait = testwait.Scale(10 * time.Second)
	return c, &now
}

func overviewOf(security, other int) pkgmgr.Overview {
	ov := pkgmgr.Overview{Supported: true, Reboot: pkgmgr.Reboot{Required: true}}
	for range security {
		ov.Updates = append(ov.Updates, pkgmgr.Update{Package: "a", Security: true})
	}
	for range other {
		ov.Updates = append(ov.Updates, pkgmgr.Update{Package: "b"})
	}
	return ov
}

func TestUpdatesAreCountedAndKeptForFiveMinutes(t *testing.T) {
	var reads atomic.Int32
	c, now := testUpdatesCache(func(context.Context) (pkgmgr.Overview, error) { reads.Add(1); return overviewOf(2, 3), nil })
	for range 2 {
		res, err := c.get(context.Background())
		if err != nil || !res.Supported || res.Open != 5 || res.Security != 2 || !res.RebootRequired {
			t.Fatalf("res = %+v, err = %v", res, err)
		}
	}
	if reads.Load() != 1 {
		t.Fatalf("reads = %d", reads.Load())
	}
	*now = now.Add(updatesFresh)
	if _, err := c.get(context.Background()); err != nil || reads.Load() != 2 {
		t.Fatalf("reads = %d, err = %v", reads.Load(), err)
	}
}

func TestAnUnsupportedHostHasNoCounts(t *testing.T) {
	c, _ := testUpdatesCache(func(context.Context) (pkgmgr.Overview, error) { return pkgmgr.Overview{}, nil })
	if res, err := c.get(context.Background()); err != nil || res != (control.HostUpdatesResult{}) {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
}

func TestAFailedReadingAnswersAFixedErrorAndIsNotKept(t *testing.T) {
	var reads atomic.Int32
	c, _ := testUpdatesCache(func(context.Context) (pkgmgr.Overview, error) {
		reads.Add(1)
		return pkgmgr.Overview{}, errors.New("apt: /var/lib/secret/path broke")
	})
	for range 2 {
		_, err := c.get(context.Background())
		var ce *control.Error
		if !errors.As(err, &ce) || ce.Code != control.CodeUpdatesFailed || ce.Message != "the open updates could not be read" {
			t.Fatalf("err = %v", err)
		}
	}
	if reads.Load() != 2 {
		t.Fatalf("reads = %d", reads.Load())
	}
}

// A slow reading makes the question fail with the busy code, runs on once, and the next question has its result.
func TestASlowReadingAnswersBusyAndFinishesInTheBackground(t *testing.T) {
	var reads atomic.Int32
	release := make(chan struct{})
	c, _ := testUpdatesCache(func(context.Context) (pkgmgr.Overview, error) {
		reads.Add(1)
		<-release
		return overviewOf(1, 0), nil
	})
	c.wait = 20 * time.Millisecond // the wait that ends is the thing tested
	for range 2 {
		_, err := c.get(context.Background())
		var ce *control.Error
		if !errors.As(err, &ce) || ce.Code != control.CodeUpdatesBusy {
			t.Fatalf("err = %v", err)
		}
	}
	close(release)
	testwait.Until(t, 10*time.Second, "the reading to be kept", func() bool {
		res, err := c.get(context.Background())
		return err == nil && res.Open == 1
	})
	if reads.Load() != 1 {
		t.Fatalf("reads = %d", reads.Load())
	}
}

// A host whose package manager always answers slowly keeps showing the last count while the next reading runs.
func TestASlowReadingAnswersTheOlderCountMeanwhile(t *testing.T) {
	var reads atomic.Int32
	release := make(chan struct{})
	defer close(release)
	c, now := testUpdatesCache(func(context.Context) (pkgmgr.Overview, error) {
		if reads.Add(1) > 1 {
			<-release
		}
		return overviewOf(1, 0), nil
	})
	if _, err := c.get(context.Background()); err != nil {
		t.Fatal(err)
	}
	c.wait = 20 * time.Millisecond // the wait that ends is the thing tested
	*now = now.Add(updatesFresh)
	if res, err := c.get(context.Background()); err != nil || res.Open != 1 {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	*now = now.Add(updatesStale)
	var ce *control.Error
	if _, err := c.get(context.Background()); !errors.As(err, &ce) || ce.Code != control.CodeUpdatesBusy {
		t.Fatalf("err = %v", err)
	}
}
