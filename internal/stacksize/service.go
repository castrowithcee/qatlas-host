package stacksize

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// Timing of the quiet cycle and of the measurement before a backup.
const (
	// DefaultInterval is how often the quiet cycle measures every stack.
	DefaultInterval = 6 * time.Hour
	// stackLimit bounds the measurement of one stack as a whole; the trees and engine calls have their own limits.
	stackLimit = 2 * time.Minute
	// runLimit bounds what a run waits for its measurement before the backup.
	runLimit = 45 * time.Second
)

// Service measures stacks one after the other, never in parallel, and keeps the last result of each. A nil
// *Service measures nothing: Warn is empty and Run returns at once.
type Service struct {
	Measurer *Measurer
	Store    *Store
	Log      *slog.Logger
	// Interval is the time between two cycles; DefaultInterval when zero.
	Interval time.Duration
	// Stacks lists the stacks of the quiet cycle. It is set once the stack folders are open; nil measures none.
	Stacks func() []stacks.Stack

	sem chan struct{}
}

// New returns a service for the measurer and the store.
func New(m *Measurer, s *Store, log *slog.Logger) *Service {
	return &Service{Measurer: m, Store: s, Log: log, sem: make(chan struct{}, 1)}
}

// Measure measures st now and stores the result. It waits for a running measurement, and gives up when ctx
// ends. A result that could not be stored is still returned, with the error.
func (s *Service) Measure(ctx context.Context, st stacks.Stack) (control.StackSize, error) {
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	case <-ctx.Done():
		return control.StackSize{}, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, stackLimit)
	defer cancel()
	m := s.Measurer.Measure(ctx, st)
	var keep []string
	if s.Stacks != nil {
		for _, o := range s.Stacks() {
			keep = append(keep, o.Name)
		}
	}
	if !slices.Contains(keep, st.Name) {
		keep = nil // an unlisted stack must not make the store drop the others
	}
	return m, s.Store.Put(m, keep)
}

// Get returns the stored measurements, those of stack alone when it is not empty.
func (s *Service) Get(stack string) ([]control.StackSize, error) {
	all, err := s.Store.All()
	if err != nil {
		return nil, err
	}
	out := []control.StackSize{}
	for name, m := range all {
		if stack == "" || stack == name {
			out = append(out, m)
		}
	}
	sortSizes(out)
	return out, nil
}

// Warn measures st before its run and returns a warning when a backup follows and the space for it is below
// the expected size of the backup; empty otherwise. It never blocks the run for long and never fails it.
func (s *Service) Warn(ctx context.Context, st stacks.Stack, backup bool) string {
	if s == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, runLimit)
	defer cancel()
	m, err := s.Measure(ctx, st)
	if err != nil && m.Stack == "" {
		return ""
	}
	if !backup || !m.Low || m.Free == nil {
		return ""
	}
	return fmt.Sprintf("little space for the backup: %s free where backups are kept, the backup is expected to need %s%s",
		human(*m.Free), atLeast(m.Expected.AtLeast), human(m.Expected.Bytes))
}

func atLeast(b bool) string {
	if b {
		return "at least "
	}
	return ""
}

func human(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	f, suffix := float64(n), ""
	for _, s := range []string{"KiB", "MiB", "GiB", "TiB"} {
		f /= unit
		suffix = s
		if f < unit {
			break
		}
	}
	return fmt.Sprintf("%.1f %s", f, suffix)
}

// Run measures every stack of the quiet cycle, one after the other, then waits Interval, until ctx ends. The
// first cycle starts after one Interval: a stack gets measured at setup, at its runs and on request.
func (s *Service) Run(ctx context.Context) {
	if s == nil {
		return
	}
	every := s.Interval
	if every <= 0 {
		every = DefaultInterval
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		s.cycle(ctx)
	}
}

func (s *Service) cycle(ctx context.Context) {
	if s.Stacks == nil {
		return
	}
	for _, st := range s.Stacks() {
		if ctx.Err() != nil {
			return
		}
		if _, err := s.Measure(ctx, st); err != nil && s.Log != nil {
			s.Log.Warn("stack size cannot be stored", "stack", st.Name, "error", err.Error())
		}
	}
}

func sortSizes(l []control.StackSize) {
	slices.SortFunc(l, func(a, b control.StackSize) int { return strings.Compare(a.Stack, b.Stack) })
}
