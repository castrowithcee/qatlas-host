package engine

import (
	"slices"
	"time"
)

// Span is a time in which qhost held the run slot of a stack, by a run or other work. End is zero while it does.
type Span struct{ Start, End time.Time }

// keepSpans bounds the spans kept per stack. What happened before the oldest of a full list counts as work.
const keepSpans = 32

// occupy marks the slot of the stack as taken by label. The caller holds mu.
func (e *Engine) occupy(name, label string) {
	e.active[name] = label
	spans := append(e.work[name], Span{Start: e.cfg.Clock.Now()})
	e.work[name] = slices.Clone(spans[max(len(spans)-keepSpans, 0):])
}

// occupyRun marks the slot of the stack as taken by the run id. The caller holds mu.
func (e *Engine) occupyRun(name, id string) {
	e.occupy(name, id)
	e.runs[name] = id
}

// vacate gives the slot of the stack up. The caller holds mu.
func (e *Engine) vacate(name string) {
	delete(e.active, name)
	if s := e.work[name]; len(s) > 0 && s[len(s)-1].End.IsZero() {
		s[len(s)-1].End = e.cfg.Clock.Now()
	}
}

// WorkedAt tells whether qhost held the slot of the stack at the time at, or gave it up at most slack before.
func (s Snapshot) WorkedAt(stack string, at time.Time, slack time.Duration) bool {
	return workedAt(s.Work[stack], at, slack)
}

func workedAt(spans []Span, at time.Time, slack time.Duration) bool {
	if len(spans) == keepSpans && at.Before(spans[0].Start) {
		return true
	}
	return slices.ContainsFunc(spans, func(s Span) bool {
		return !at.Before(s.Start) && (s.End.IsZero() || !at.After(s.End.Add(slack)))
	})
}

// startedSince tells whether work on the stack began after at.
func startedSince(spans []Span, at time.Time) bool {
	return len(spans) > 0 && spans[len(spans)-1].Start.After(at)
}
