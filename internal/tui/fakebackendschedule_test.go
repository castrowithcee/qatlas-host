package tui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/window"
)

// The schedule of a fakeBackend lives beside it: schedules holds what each fake reads, scheduleCalls what was set.
var (
	scheduleMu    sync.Mutex
	schedules     = map[*fakeBackend]ScheduleInfo{}
	scheduleCalls = map[*fakeBackend][]ScheduleSetArgs{}
)

// defaultSchedule is a schedule with anchor 01:00 and gap 2h, on the days of the fixture window.
func defaultSchedule() ScheduleInfo {
	days := []string{"sun"}
	return ScheduleInfo{Gap: "2h", Zone: "UTC", Places: []SchedulePlace{
		{Name: placeBackup, Start: "01:00", Days: days},
		{Name: placeDeployment, Start: "03:00", Days: days, Duration: "2h", Set: true},
		{Name: placeHostUpdates, Start: "05:00", Days: days}}}
}

func (f *fakeBackend) setSchedule(info ScheduleInfo) {
	scheduleMu.Lock()
	defer scheduleMu.Unlock()
	schedules[f] = info
}

func (f *fakeBackend) Schedule(context.Context) (ScheduleInfo, error) {
	scheduleMu.Lock()
	defer scheduleMu.Unlock()
	if info, ok := schedules[f]; ok {
		return info, nil
	}
	return defaultSchedule(), nil
}

func (f *fakeBackend) ScheduleSet(ctx context.Context, a ScheduleSetArgs) (ScheduleInfo, error) {
	if err := f.actCtx(ctx, "scheduleset", ""); err != nil {
		return ScheduleInfo{}, err
	}
	info, _ := f.Schedule(ctx)
	scheduleMu.Lock()
	defer scheduleMu.Unlock()
	scheduleCalls[f] = append(scheduleCalls[f], a)
	if info.Problem != "" {
		return ScheduleInfo{}, errors.New(info.Problem)
	}
	if a.Gap != "" {
		info.Gap = hostDuration(a.Gap)
	}
	if a.Zone != "" {
		info.Zone = a.Zone
	}
	for i := range info.Places {
		if len(a.Days) > 0 {
			days, _ := window.ParseDays(a.Days)
			info.Places[i].Days = days.Names()
		}
		if a.Duration != "" && info.Places[i].Name == placeDeployment {
			info.Places[i].Duration = hostDuration(a.Duration)
		}
	}
	anchor := info.Places[0].Start
	if a.Anchor != "" {
		anchor = a.Anchor
	}
	at, _ := time.Parse("15:04", anchor)
	gap, _ := time.ParseDuration(info.Gap)
	for i := range info.Places {
		info.Places[i].Start = at.Add(time.Duration(i) * gap).Format("15:04")
	}
	schedules[f] = info
	return info, nil
}

// hostDuration is s as the host spells it.
func hostDuration(s string) string {
	d, _ := window.ParseDuration(s)
	return window.FormatDuration(d)
}

func scheduleRowsJSON(info ScheduleInfo) string {
	var rows []string
	for _, p := range info.Places {
		status := scheduleNotSetStatus
		if p.Set {
			status = "deploy services follow it"
		}
		rows = append(rows, `{"place":"`+p.Name+`","start":"`+p.Start+`","days":"`+strings.Join(p.Days, ",")+`","duration":"`+p.Duration+
			`","zone":"`+info.Zone+`","gap":"`+info.Gap+`","status":"`+status+`"}`)
	}
	return "[" + strings.Join(rows, ",") + "]"
}
