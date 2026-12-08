package cli

import (
	"context"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
)

// updatesHost is the host the automatic updates are read and written on; tests point it at an invented one.
var updatesHost = hostchange.DefaultAutoHost

// schedulePlaces lists the places of s with the updates of the host marked once qhost has set them up.
func schedulePlaces(s schedule.Schedule) []schedule.Place {
	return s.PlacesWith(updatesHost().TimerDropInExists())
}

// moveHostUpdates moves the timer of the automatic updates, if qhost set them up, to the time of the place in s.
// attempted is true when the timer was touched; the caller records that in the action log.
func moveHostUpdates(ctx context.Context, s schedule.Schedule) (attempted bool, err error) {
	for _, p := range s.Places() {
		if p.Name == schedule.PlaceHostUpdates {
			attempted, err = updatesHost().Reschedule(ctx, p.Days.Names(), p.Start, s.Zone)
		}
	}
	if err != nil {
		err = fmt.Errorf("the schedule was changed, but the time of the automatic updates was not moved: %w", err)
	}
	return attempted, err
}
