package cli

import (
	"context"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
	"github.com/castrowithcee/qatlas-host/internal/tui"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

// Schedule reads the schedule as 'qhost schedule show' does. A schedule that cannot be read is the problem of the
// answer, not an error, so the schedule page can say why.
func (b *engineBackend) Schedule(_ context.Context) (tui.ScheduleInfo, error) {
	s, _, err := schedule.Read(schedulePaths())
	if err != nil {
		return tui.ScheduleInfo{Problem: scheduleFailure(err, "").Error()}, nil
	}
	return scheduleInfo(s), nil
}

// ScheduleSet writes the schedule, as 'sudo qhost schedule set' does; no deploy service is involved.
func (b *engineBackend) ScheduleSet(ctx context.Context, a tui.ScheduleSetArgs) (tui.ScheduleInfo, error) {
	if windowEuid() != 0 {
		return tui.ScheduleInfo{}, routeFailure(scheduleRootFailure())
	}
	var ch schedule.Change
	if err := parseScheduleChange(&ch, len(a.Days) > 0, strings.Join(a.Days, ","), a.Anchor, a.Gap, a.Duration, a.Zone); err != nil {
		return tui.ScheduleInfo{}, routeFailure(scheduleFailure(err, ""))
	}
	s, err := schedule.Set(schedulePaths(), ch)
	if err != nil {
		return tui.ScheduleInfo{}, routeFailure(scheduleFailure(err, "the schedule was not changed: "))
	}
	if attempted, err := moveHostUpdates(ctx, s); err != nil {
		_ = recordLocalCtx(ctx, control.LocalScheduleUpdates, err)
		return tui.ScheduleInfo{}, routeFailure(scheduleFailure(err, ""))
	} else if attempted {
		_ = recordLocalCtx(ctx, control.LocalScheduleUpdates, nil)
	}
	return scheduleInfo(s), nil
}

func scheduleInfo(s schedule.Schedule) tui.ScheduleInfo {
	info := tui.ScheduleInfo{Gap: window.FormatDuration(s.Gap), Zone: s.Zone}
	for _, p := range schedulePlaces(s) {
		sp := tui.SchedulePlace{Name: p.Name, Start: window.FormatStart(p.Start), Days: p.Days.Names(), Set: p.Set}
		if p.Duration > 0 {
			sp.Duration = window.FormatDuration(p.Duration)
		}
		info.Places = append(info.Places, sp)
	}
	return info
}
