// Package schedule holds the schedule of the host: one anchor time for every planned task, in the order backup,
// deployment, updates of the host, one gap apart. The deployment place is the maintenance window that every deploy
// service reads (package window); the schedule always writes that window together with its own file.
package schedule

import (
	"time"

	"github.com/castrowithcee/qatlas-host/internal/window"
)

// Limits of the gap between two places. Whole minutes. The lower bound keeps a place from starting while the one
// before is surely still busy, the upper bound keeps the three places within 16 hours, so the places of one day
// never meet the next day's.
const (
	DefaultGap = 2 * time.Hour
	MinGap     = 15 * time.Minute
	MaxGap     = 8 * time.Hour
	minutesDay = 24 * 60
)

// Place names, in schedule order.
const (
	PlaceBackup      = "backup"
	PlaceDeployment  = "deployment"
	PlaceHostUpdates = "host-updates"
)

// Schedule is the setting. Days are the weekdays of the anchor; a place that falls after midnight lies on the
// next weekday. Duration is how long the deployment place stays open, Zone the clock all places use.
type Schedule struct {
	Days     window.Days
	Anchor   int // minutes after midnight
	Gap      time.Duration
	Duration time.Duration
	Zone     string
}

// Place is one slot of the schedule. Days are the weekdays it opens on. Set is false for a place no task uses
// yet. Duration is zero for a place that has no length of its own.
type Place struct {
	Name     string
	Start    int
	Days     window.Days
	Duration time.Duration
	Set      bool
}

// Default is the schedule of a host that never set one: the default window as deployment place.
func Default() Schedule { return FromWindow(window.Default(), DefaultGap) }

// FromWindow returns the schedule whose deployment place is w, with gap between the places.
func FromWindow(w window.Window, gap time.Duration) Schedule {
	anchor, shift := w.Start-int(gap/time.Minute), 0
	if anchor < 0 {
		anchor, shift = anchor+minutesDay, -1
	}
	return Schedule{Days: rotate(w.Days, shift), Anchor: anchor, Gap: gap, Duration: w.Duration, Zone: w.Zone}
}

// Deployment is the window of the deployment place, the one the deploy services read.
func (s Schedule) Deployment() window.Window {
	p := s.place(PlaceDeployment, 1)
	return window.Window{Days: p.Days, Start: p.Start, Duration: s.Duration, Zone: s.Zone}
}

// Places returns the three places in order, the ones for the backup and the updates of the host not yet in use.
func (s Schedule) Places() []Place { return s.PlacesWith(false, false) }

// PlacesWith is Places with the backup and the updates of the host marked as in use or not. The schedule cannot
// know it: the caller reads it from the host, which keeps Read free of side effects.
func (s Schedule) PlacesWith(backupSet, hostUpdatesSet bool) []Place {
	b := s.place(PlaceBackup, 0)
	b.Set = backupSet
	d := s.place(PlaceDeployment, 1)
	d.Duration, d.Set = s.Duration, true
	u := s.HostUpdates()
	u.Set = hostUpdatesSet
	return []Place{b, d, u}
}

// HostUpdates returns the place of the updates of the host.
func (s Schedule) HostUpdates() Place { return s.place(PlaceHostUpdates, 2) }

// ProgramCheck returns the start (minutes after midnight) of the comparison of the installed programs with their packages:
// after the updates of the host, by the gap but at most DefaultGap, so that it stays clear of the backup of the next day
// with every gap. It runs every day, also on those the schedule leaves out, and is no place of the schedule.
func (s Schedule) ProgramCheck() int {
	return (s.HostUpdates().Start + int(min(s.Gap, DefaultGap)/time.Minute)) % minutesDay
}

// FileCheck returns the start of the look for changed system files: half an hour after ProgramCheck, for which it waits in the
// line of heavy tasks when that takes longer.
func (s Schedule) FileCheck() int { return (s.ProgramCheck() + 30) % minutesDay }

func (s Schedule) place(name string, n int) Place {
	at := s.Anchor + n*int(s.Gap/time.Minute)
	return Place{Name: name, Start: at % minutesDay, Days: rotate(s.Days, at/minutesDay)}
}

// Check validates every part.
func (s Schedule) Check() error {
	if s.Gap < MinGap || s.Gap > MaxGap || s.Gap%time.Minute != 0 {
		return &window.InvalidError{Text: "the gap must be whole minutes from " + window.FormatDuration(MinGap) + " to " + window.FormatDuration(MaxGap)}
	}
	if s.Anchor < 0 || s.Anchor >= minutesDay {
		return &window.InvalidError{Text: "the anchor must be from 00:00 to 23:59"}
	}
	return s.Deployment().Validate()
}

// rotate moves every weekday of d by n days.
func rotate(d window.Days, n int) window.Days {
	var out window.Days
	for i := 0; i < 7; i++ {
		if d.Has(time.Weekday(i)) {
			out |= 1 << ((i + n + 7) % 7)
		}
	}
	return out
}

// Change names the parts of a schedule to replace; nil keeps the part.
type Change struct {
	Days     *window.Days
	Anchor   *int
	Gap      *time.Duration
	Duration *time.Duration
	Zone     *string
}

// Apply returns s with the named parts replaced, checked.
func (c Change) Apply(s Schedule) (Schedule, error) {
	if c.Days == nil && c.Anchor == nil && c.Gap == nil && c.Duration == nil && c.Zone == nil {
		return Schedule{}, &window.InvalidError{Text: "name at least one part of the schedule to change"}
	}
	if c.Zone != nil {
		z, err := window.ParseZone(*c.Zone)
		if err != nil {
			return Schedule{}, err
		}
		s.Zone = z
	}
	if c.Days != nil {
		s.Days = *c.Days
	}
	if c.Anchor != nil {
		s.Anchor = *c.Anchor
	}
	if c.Gap != nil {
		s.Gap = *c.Gap
	}
	if c.Duration != nil {
		s.Duration = *c.Duration
	}
	return s, s.Check()
}

// ParseGap reads a gap such as 2h, 90m or 1h30m within the limits of the gap.
func ParseGap(s string) (time.Duration, error) {
	d, err := window.ParseDuration(s)
	if err == nil && (d < MinGap || d > MaxGap) {
		err = &window.InvalidError{Text: "the gap must be whole minutes from " + window.FormatDuration(MinGap) + " to " + window.FormatDuration(MaxGap)}
	}
	return d, err
}
