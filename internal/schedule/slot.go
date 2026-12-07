package schedule

import (
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/window"
)

// SlotEnd returns the end of the slot of the place name that holds now: the end of its own duration, or for a
// place without one the start of the next place that opens after it. It returns now when the slot does not hold
// now, so a task started outside its slot gets no time to wait.
func (s Schedule) SlotEnd(name string, now time.Time) (time.Time, error) {
	var own Place
	var others []Place
	for _, p := range s.Places() {
		if p.Name == name {
			own = p
		} else {
			others = append(others, p)
		}
	}
	if own.Name == "" {
		return time.Time{}, fmt.Errorf("unknown place %q", name)
	}
	// A place without a duration of its own lasts at most as long as any window can.
	span := own.Duration
	if span == 0 {
		span = window.MaxDuration
	}
	slot, ok, err := window.Window{Days: own.Days, Start: own.Start, Duration: span, Zone: s.Zone}.At(now)
	if err != nil || !ok {
		return now, err
	}
	if own.Duration > 0 {
		return slot.End, nil
	}
	end := time.Time{}
	for _, p := range others {
		next, err := window.Window{Days: p.Days, Start: p.Start, Duration: time.Minute, Zone: s.Zone}.Next(slot.Start)
		if err != nil {
			return now, err
		}
		if end.IsZero() || next.Start.Before(end) {
			end = next.Start
		}
	}
	return end, nil
}
