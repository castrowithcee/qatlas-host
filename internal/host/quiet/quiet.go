// Package quiet runs a long look at the files of the host only while nothing changes them: while packages are installed,
// files are new before the database of the package manager knows them.
package quiet

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	// ErrChanging: the host changed all the time.
	ErrChanging = errors.New("packages are being installed")
	// ErrLimit is the cause of a context whose time is over, and the error of a look that does not end.
	ErrLimit = errors.New("the time of the run is over")
)

// Watch knows when the host changes.
type Watch struct {
	// State says whether the host changes right now and when it changed last.
	State func() (busy bool, changed time.Time, err error)
	// Poll is how often a run looks at State, GiveUp how long a look that was told to end may hold back the result.
	Poll, GiveUp time.Duration
}

// Run waits until nothing changes and repeats look until nothing changed meanwhile.
func Run[T any](ctx context.Context, w Watch, look func(ctx context.Context) (T, error)) (T, error) {
	for {
		since, err := w.wait(ctx)
		if err != nil {
			var none T
			return none, err
		}
		v, err := once(ctx, w, since, look)
		if !errors.Is(err, ErrChanging) {
			return v, err
		}
	}
}

// wait returns when the host changed last, as soon as it does not change now.
func (w Watch) wait(ctx context.Context) (time.Time, error) {
	for {
		busy, changed, err := w.State()
		if err != nil || !busy {
			return changed, err
		}
		select {
		case <-ctx.Done():
			return time.Time{}, ErrChanging
		case <-time.After(w.Poll):
		}
	}
}

// once looks once and ends early with ErrChanging when the host changes. A look that does not end, such as one at a broken
// disk, is left behind.
func once[T any](ctx context.Context, w Watch, since time.Time, look func(ctx context.Context) (T, error)) (T, error) {
	type outcome struct {
		v   T
		err error
	}
	var none T
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	done := make(chan outcome, 1)
	go func() {
		v, err := look(ctx)
		done <- outcome{v, err}
	}()
	moved := func() bool {
		busy, changed, err := w.State()
		return err != nil || busy || !changed.Equal(since)
	}
	tick := time.NewTicker(w.Poll)
	defer tick.Stop()
	for {
		select {
		case o := <-done:
			if ctx.Err() == nil && moved() {
				return none, ErrChanging
			}
			return o.v, o.err
		case <-tick.C:
			if moved() {
				cancel(ErrChanging)
			}
		case <-ctx.Done():
			tick.Stop()
			select {
			case o := <-done:
				if errors.Is(context.Cause(ctx), ErrChanging) {
					return none, ErrChanging
				}
				return o.v, errors.Join(ctx.Err(), o.err)
			case <-time.After(w.GiveUp):
				return none, fmt.Errorf("the look at the files does not end: %w", ErrLimit)
			}
		}
	}
}
