package cli

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math/rand/v2"
	"strconv"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/heavy"
)

func testHolder(t *testing.T, ready func() error) heavyHolder {
	t.Helper()
	line := heavy.Line{Name: "qhost-heavy-cli-" + strconv.FormatUint(rand.Uint64(), 36), Poll: 5 * time.Millisecond}
	return heavyHolder{line: line, ready: ready, log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		slotEnd: func(heavy.Kind, time.Time) (time.Time, error) { return time.Time{}, errors.New("no schedule") }}
}

func TestHoldIsReadyAtOnceWithAFreeLineAndReleasesAtTheEnd(t *testing.T) {
	ready := make(chan struct{}, 1)
	h := testHolder(t, func() error { ready <- struct{}{}; return nil })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- h.hold(ctx, heavy.HostUpdate, time.Now().Add(time.Minute)) }()
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("not ready with a free line")
	}
	other, err := h.line.Take(context.Background(), heavy.Backup, time.Now(), nil)
	if err != nil || other.Held() {
		t.Fatalf("the line is free while the hold runs: %+v, %v", other, err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	again, _ := h.line.Take(context.Background(), heavy.Backup, time.Now(), nil)
	defer again.Release()
	if !again.Held() {
		t.Fatal("the turn was not given back")
	}
}

func TestHoldWaitsForAnotherHolderUntilTheDeadline(t *testing.T) {
	ready := make(chan time.Time, 1)
	h := testHolder(t, func() error { ready <- time.Now(); return nil })
	other, _ := h.line.Take(context.Background(), heavy.Backup, time.Now(), nil)
	defer other.Release()
	start := time.Now()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = h.hold(ctx, heavy.HostUpdate, start.Add(300*time.Millisecond)) }()
	select {
	case at := <-ready:
		if at.Sub(start) < 250*time.Millisecond {
			t.Fatalf("ready after %s, before the deadline", at.Sub(start))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("not ready at the deadline")
	}
}

func TestHoldWithoutAKnownSlotDoesNotWait(t *testing.T) {
	ready := make(chan struct{}, 1)
	h := testHolder(t, func() error { ready <- struct{}{}; return nil })
	other, _ := h.line.Take(context.Background(), heavy.Backup, time.Now(), nil)
	defer other.Release()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = h.hold(ctx, heavy.HostUpdate, time.Time{}) }()
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("waited without a known slot")
	}
}

func TestHoldCommandRefusesAnUnknownKindAndABadTime(t *testing.T) {
	for _, args := range [][]string{{"heavy", "hold", "nap"}, {"heavy", "hold", "backup", "--until", "tomorrow"}} {
		if code, _, _ := run(t, args...); code == 0 {
			t.Errorf("%v succeeded", args)
		}
	}
}
