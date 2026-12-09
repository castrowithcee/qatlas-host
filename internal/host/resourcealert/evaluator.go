package resourcealert

import (
	"cmp"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/usage"
)

// Level is the state of a subject. A forecast has the levels ok and warning only.
type Level string

// The levels, from calm to severe.
const (
	LevelOK       Level = "ok"
	LevelWarning  Level = "warning"
	LevelCritical Level = "critical"
)

func (l Level) rank() int {
	switch l {
	case LevelWarning:
		return 1
	case LevelCritical:
		return 2
	}
	return 0
}

// Subject is one thing under watch. Mount is empty for memory and load.
type Subject struct {
	Kind  Kind   `json:"kind"`
	Mount string `json:"mount,omitempty"`
}

// Transition is a change of level of a subject, enough to word a message. Value and Threshold are percent,
// or a multiple of the cores for load, or days until full for a forecast (Threshold being the horizon, and
// Value capped at 3650). For a rise Threshold is the one of the new level, for a fall the one of the level
// that ended. Gone is set when the subject vanished from the measurement, which ends its level; Value is
// then the last one seen.
type Transition struct {
	Subject
	From      Level     `json:"from"`
	To        Level     `json:"to"`
	Value     float64   `json:"value"`
	Threshold float64   `json:"threshold"`
	Time      time.Time `json:"time"`
	Gone      bool      `json:"gone,omitempty"`
}

// Alert is an active situation. Value is the last one seen, and 0 right after a Restore until the next
// measurement.
type Alert struct {
	Subject
	Level     Level     `json:"level"`
	Since     time.Time `json:"since"`
	Value     float64   `json:"value"`
	Threshold float64   `json:"threshold"`
}

// track is the state of one subject. reach and below[i] hold since when the value is continuously at or
// above, or below, the threshold of warning (i=0) and critical (i=1); the zero time means it is not.
type track struct {
	level        Level
	since        time.Time
	value        float64
	reach, below [2]time.Time
}

// Evaluator holds the state of all subjects. It is safe for concurrent use.
type Evaluator struct {
	mu     sync.Mutex
	s      Settings
	tracks map[Subject]*track
}

// New returns an evaluator with every subject at ok.
func New(s Settings) (*Evaluator, error) {
	if err := s.Validate(); err != nil {
		return nil, fmt.Errorf("resource alert settings: %w", err)
	}
	return &Evaluator{s: s, tracks: map[Subject]*track{}}, nil
}

// SetSettings replaces the settings. Levels stay, but the running hold times start over, as they were
// counted against the old thresholds.
func (e *Evaluator) SetSettings(s Settings) error {
	if err := s.Validate(); err != nil {
		return fmt.Errorf("resource alert settings: %w", err)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.s = s
	for _, t := range e.tracks {
		t.reach, t.below = [2]time.Time{}, [2]time.Time{}
	}
	return nil
}

// Evaluate takes the measurement made at now and returns the transitions it causes, sorted by subject.
// A value the measurement lacks changes nothing, a file system that is gone ends its level.
func (e *Evaluator) Evaluate(now time.Time, u usage.Usage) []Transition {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []Transition
	seen := map[Subject]bool{}
	for _, r := range readings(u) {
		seen[r.Subject] = true
		t := e.track(r.Subject)
		rule := e.s.rule(r.Subject.Kind)
		old := t.level
		t.step(now, r.Value, rule)
		t.value = r.Value
		if t.level != old {
			t.since = now
			out = append(out, e.transition(r.Subject, old, t.level, r.Value, now))
		}
	}
	out = append(out, e.dropGone(now, seen, KindDisk, KindInodes)...)
	sortTransitions(out)
	return out
}

// Active lists the situations at warning or critical, sorted by subject.
func (e *Evaluator) Active() []Alert {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []Alert
	for s, t := range e.tracks {
		if t.level != LevelOK {
			out = append(out, Alert{s, t.level, t.since, t.value, e.threshold(s.Kind, t.level)})
		}
	}
	slices.SortFunc(out, func(a, b Alert) int { return compareSubjects(a.Subject, b.Subject) })
	return out
}

func (e *Evaluator) track(s Subject) *track {
	t := e.tracks[s]
	if t == nil {
		t = &track{level: LevelOK}
		e.tracks[s] = t
	}
	return t
}

// step feeds one value. A level above the current one needs its threshold held for the duration, and the
// current level ends only when its own threshold was undercut for the duration, so a value at a threshold
// does not flap.
func (t *track) step(now time.Time, v float64, r Rule) {
	thr := [2]float64{r.Warning, r.Critical}
	for i, th := range thr {
		if v >= th {
			if t.reach[i].IsZero() {
				t.reach[i] = now
			}
			t.below[i] = time.Time{}
		} else {
			if t.below[i].IsZero() {
				t.below[i] = now
			}
			t.reach[i] = time.Time{}
		}
	}
	held := func(since time.Time) bool { return !since.IsZero() && now.Sub(since) >= r.Duration() }
	if held(t.reach[1]) && t.level.rank() < 2 {
		t.level = LevelCritical
		return
	}
	if held(t.reach[0]) && t.level.rank() < 1 {
		t.level = LevelWarning
		return
	}
	for t.level.rank() > 0 && held(t.below[t.level.rank()-1]) {
		t.level = [...]Level{LevelOK, LevelWarning}[t.level.rank()-1]
	}
}

func (e *Evaluator) threshold(k Kind, l Level) float64 {
	if k == KindForecast {
		return float64(e.s.Forecast.HorizonDays)
	}
	if l == LevelCritical {
		return e.s.rule(k).Critical
	}
	return e.s.rule(k).Warning
}

// transition builds a transition; a fall names the threshold of the level that ended.
func (e *Evaluator) transition(s Subject, from, to Level, v float64, now time.Time) Transition {
	l := to
	if to.rank() < from.rank() {
		l = from
	}
	return Transition{Subject: s, From: from, To: to, Value: v, Threshold: e.threshold(s.Kind, l), Time: now}
}

// dropGone forgets the subjects of the kinds that are not in seen and ends the active ones.
func (e *Evaluator) dropGone(now time.Time, seen map[Subject]bool, kinds ...Kind) []Transition {
	var out []Transition
	for s, t := range e.tracks {
		if seen[s] || !slices.Contains(kinds, s.Kind) {
			continue
		}
		if t.level != LevelOK {
			tr := e.transition(s, t.level, LevelOK, t.value, now)
			tr.Gone = true
			out = append(out, tr)
		}
		delete(e.tracks, s)
	}
	return out
}

func compareSubjects(a, b Subject) int {
	return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Mount, b.Mount))
}

func sortTransitions(ts []Transition) {
	slices.SortFunc(ts, func(a, b Transition) int { return compareSubjects(a.Subject, b.Subject) })
}
