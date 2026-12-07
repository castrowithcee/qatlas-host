package service

import (
	"bytes"
	"context"
	"log/slog"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// movingClock runs in real time from a chosen start, so the window and the line see the same time.
type movingClock struct {
	start time.Time
	base  time.Time
}

func (c movingClock) Now() time.Time                         { return c.base.Add(time.Since(c.start)) }
func (c movingClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// syncBuffer is a log buffer the service may write while the test reads.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// turnService is a window service of its own on the line name, at the local time at of the default window
// (03:00 for two hours), with only what takeTurn needs.
func turnService(t *testing.T, name string, at time.Time) (*windowService, *syncBuffer) {
	t.Helper()
	clock, logs := movingClock{start: time.Now(), base: at}, &syncBuffer{}
	w, err := newWindowService(t.TempDir(), "", 0, name, nil, clock, slog.New(slog.NewTextHandler(logs, nil)), nil)
	if err != nil {
		t.Fatal(err)
	}
	w.line.Poll = 5 * time.Millisecond
	return w, logs
}

func lineName() string { return "qhost-heavy-test-" + strconv.FormatUint(rand.Uint64(), 36) }

func localAt(hour, min, sec int) time.Time {
	return time.Date(2026, 6, 15, hour, min, sec, 0, time.Local)
}

func TestWindowsOfTwoServicesRunOneAfterAnother(t *testing.T) {
	name := lineName()
	first, _ := turnService(t, name, localAt(3, 0, 1))
	second, logs := turnService(t, name, localAt(3, 0, 1))
	release, ok := first.takeTurn(context.Background())
	if !ok {
		t.Fatal("the first window got no turn")
	}
	done := make(chan bool)
	var releaseSecond func()
	go func() {
		var ok bool
		releaseSecond, ok = second.takeTurn(context.Background())
		done <- ok
	}()
	for deadline := testwait.Deadline(5 * time.Second); second.status().WaitingFor != "window"; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the second window does not name the first as what it waits for: %+v", second.status())
		}
	}
	select {
	case <-done:
		t.Fatal("the second window began while the first held its turn")
	case <-time.After(50 * time.Millisecond):
	}
	release()
	if !<-done {
		t.Fatal("the second window got no turn")
	}
	defer releaseSecond()
	if w := second.status().WaitingFor; w != "" {
		t.Fatalf("the second window still waits for %q", w)
	}
	if out := logs.String(); !strings.Contains(out, "waited ") || !strings.Contains(out, "a run in a maintenance window") ||
		!strings.Contains(out, "turn in the line of heavy tasks began") {
		t.Fatalf("log:\n%s", out)
	}
}

func TestWindowEndEndsTheWaitWithANote(t *testing.T) {
	name := lineName()
	first, _ := turnService(t, name, localAt(3, 0, 1))
	release, _ := first.takeTurn(context.Background())
	defer release()
	late, logs := turnService(t, name, localAt(4, 59, 59).Add(800*time.Millisecond))
	start := time.Now()
	releaseLate, ok := late.takeTurn(context.Background())
	if !ok || time.Since(start) > 2*time.Second {
		t.Fatalf("ok %v after %s; want the run to go on at the end of its window", ok, time.Since(start))
	}
	releaseLate()
	out := logs.String()
	if !strings.Contains(out, "level=WARN") || !strings.Contains(out, "end of its slot") || strings.Contains(out, "turn in the line of heavy tasks began") {
		t.Fatalf("log:\n%s", out)
	}
	if w := late.status().WaitingFor; w != "" {
		t.Fatalf("the late window still waits for %q", w)
	}
}

func TestWindowThatStopsWhileWaitingDoesNotBegin(t *testing.T) {
	name := lineName()
	first, _ := turnService(t, name, localAt(3, 0, 1))
	release, _ := first.takeTurn(context.Background())
	defer release()
	second, _ := turnService(t, name, localAt(3, 0, 1))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, ok := second.takeTurn(ctx); ok {
		t.Fatal("a stopping service began its window")
	}
}

func TestWindowWithoutALineTakesNoTurn(t *testing.T) {
	w, err := newWindowService(t.TempDir(), "", 0, "", nil, movingClock{start: time.Now(), base: localAt(3, 0, 1)}, slog.New(slog.DiscardHandler), nil)
	if err != nil {
		t.Fatal(err)
	}
	release, ok := w.takeTurn(context.Background())
	if !ok || w.line != nil {
		t.Fatal("a service without a line waited")
	}
	release()
}
