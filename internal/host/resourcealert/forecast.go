package resourcealert

import (
	"slices"
	"time"
)

// Point is the mean of the used bytes of one hour, at the start of the hour.
type Point struct {
	Time      time.Time
	UsedBytes float64
}

// History is the hourly course of one file system, as the history store keeps it.
type History struct {
	Mount      string
	TotalBytes uint64
	Points     []Point
}

const (
	// A trend needs at least two days of hours, so a daily rhythm does not pass for growth, and looks back
	// two weeks at most, so an old trend does not outlive a change.
	minForecastPoints = 48
	minForecastSpan   = 48 * time.Hour
	forecastLookback  = 14 * 24 * time.Hour
	maxForecastDays   = 3650
	// The warning ends only when the estimate leaves the horizon by this factor. The estimate moves with every
	// hour, so a single limit would warn and clear in turns.
	forecastHysteresis = 1.15
)

// Predict estimates the days until a file system of total bytes is full, from its hourly points up to now.
// The slope is the Theil-Sen estimate, the median of the slopes between all pairs of points, which a spike
// of a few hours does not move, and the current level is the median offset along that line, so a spike at
// the end does not count either. ok is false for too little data. Without a rising trend, or when the
// estimate exceeds maxForecastDays, the result is maxForecastDays; a full disk gives 0.
func Predict(points []Point, total uint64, now time.Time) (days float64, ok bool) {
	var pts []Point
	for _, p := range points {
		if !p.Time.After(now) && now.Sub(p.Time) <= forecastLookback {
			pts = append(pts, p)
		}
	}
	if len(pts) < minForecastPoints || total == 0 {
		return 0, false
	}
	first := slices.MinFunc(pts, func(a, b Point) int { return a.Time.Compare(b.Time) }).Time
	last := slices.MaxFunc(pts, func(a, b Point) int { return a.Time.Compare(b.Time) }).Time
	if last.Sub(first) < minForecastSpan {
		return 0, false
	}
	hours := func(t time.Time) float64 { return t.Sub(first).Hours() }
	var slopes []float64
	for i, a := range pts {
		for _, b := range pts[i+1:] {
			if dx := hours(b.Time) - hours(a.Time); dx != 0 {
				slopes = append(slopes, (b.UsedBytes-a.UsedBytes)/dx)
			}
		}
	}
	slope := median(slopes)
	if slope <= 0 {
		return maxForecastDays, true
	}
	offsets := make([]float64, len(pts))
	for i, p := range pts {
		offsets[i] = p.UsedBytes - slope*hours(p.Time)
	}
	level := median(offsets) + slope*hours(now)
	return min(max((float64(total)-level)/slope/24, 0), maxForecastDays), true
}

func median(v []float64) float64 {
	slices.Sort(v)
	n := len(v)
	if n%2 == 1 {
		return v[n/2]
	}
	return (v[n/2-1] + v[n/2]) / 2
}

// EvaluateForecast checks the history of each file system and returns the transitions of the forecast
// subjects: a warning when the disk is forecast to fill within the horizon, and its end when it is not, with
// a margin. Too little data changes nothing, a file system missing from hist ends its warning, and so does
// switching the forecast off. A disk at critical level gets no forecast, as it is past the point it warns
// of, so a running warning ends then. Call it after Evaluate, which sets that level.
func (e *Evaluator) EvaluateForecast(now time.Time, hist []History) []Transition {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []Transition
	seen := map[Subject]bool{}
	horizon := float64(e.s.Forecast.HorizonDays)
	for _, h := range hist {
		sub := Subject{KindForecast, h.Mount}
		seen[sub] = true
		t := e.track(sub)
		next, days := t.level, t.value
		if !e.s.Forecast.Enabled || e.tracks[Subject{KindDisk, h.Mount}].isCritical() {
			next = LevelOK
		} else if d, ok := Predict(h.Points, h.TotalBytes, now); ok {
			days = d
			switch {
			case d < horizon:
				next = LevelWarning
			case d >= horizon*forecastHysteresis:
				next = LevelOK
			}
		}
		t.value = days
		if next != t.level {
			old := t.level
			t.level, t.since = next, now
			out = append(out, e.transition(sub, old, next, t.value, now))
		}
	}
	out = append(out, e.dropGone(now, seen, KindForecast)...)
	sortTransitions(out)
	return out
}

func (t *track) isCritical() bool { return t != nil && t.level == LevelCritical }
