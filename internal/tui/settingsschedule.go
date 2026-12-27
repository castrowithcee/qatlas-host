package tui

import (
	"context"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// ScheduleBackend is the part of the Backend for the schedule of the host. Schedule reads its file, or derives it
// from the host window while there is none; a file that cannot be read is the problem of the answer, not an error.
// ScheduleSet writes it as root, together with the host window, and answers the schedule as it is afterwards.
type ScheduleBackend interface {
	Schedule(ctx context.Context) (ScheduleInfo, error)
	ScheduleSet(ctx context.Context, args ScheduleSetArgs) (ScheduleInfo, error)
}

// Place names of the schedule, as 'qhost schedule show' prints them.
const (
	placeBackup      = "backup"
	placeDeployment  = "deployment"
	placeHostUpdates = "host-updates"
)

// SchedulePlace is one place of the schedule. Duration is empty for a place without a length of its own; Set says a
// task uses the place.
type SchedulePlace struct {
	Name, Start, Duration string
	Days                  []string
	Set                   bool
}

// ScheduleInfo is the schedule of the host: its places in order, the gap between them and the time zone.
type ScheduleInfo struct {
	Places    []SchedulePlace
	Gap, Zone string
	// Problem is why the schedule could not be read; the other fields are empty then.
	Problem string
}

// ScheduleSetArgs are the parts of the schedule to change; an empty part stays as it is.
type ScheduleSetArgs struct {
	Anchor, Gap, Duration, Zone string
	Days                        []string
}

// scheduleDone is the answer of a change of the schedule.
type scheduleDone struct{ ScheduleInfo }

// scheduleReadable says whether the page has a schedule to show and to change.
func (m *Model) scheduleReadable() bool {
	return m.set.sched.Problem == "" && len(m.set.sched.Places) > 0
}

// readSchedule asks for the schedule; an error becomes the problem the page shows.
func readSchedule(ctx context.Context, b Backend) ScheduleInfo {
	info, err := b.Schedule(ctx)
	if err != nil {
		return ScheduleInfo{Problem: err.Error()}
	}
	return info
}

func (m *Model) placeName(name string) string {
	id := map[string]kittui.TextID{placeBackup: textPlaceBackup, placeDeployment: textPlaceDeployment, placeHostUpdates: textPlaceHostUpdates}[name]
	if id == "" {
		return name
	}
	return m.text.Lookup(id)
}

// scheduleLines are the lines above the schedule form that show the schedule, or why it cannot be shown. They have
// no frame, so that the form keeps its room on a small screen.
func (m *Model) scheduleLines(width int) []string {
	s, t := m.set.sched, m.text
	if s.Problem != "" {
		return m.wrapped(detailIndent, m.formStyle(kittui.StyleFail), t.Lookup(textScheduleProblem, kittui.Escape(s.Problem)), width)
	}
	if len(s.Places) == 0 {
		return nil
	}
	lines := []string{m.line(detailIndent, kittui.StyleText, t.Lookup(textScheduleAnchor, t.Lookup(textScheduleTitle), s.Places[0].Start, s.Gap, s.Zone), width)}
	for _, p := range s.Places {
		parts := []string{t.Lookup(textScheduleLine, m.placeName(p.Name), p.Start, m.dayList(p.Days))}
		if p.Duration != "" {
			parts = append(parts, t.Lookup(textDetailDuration, p.Duration))
		}
		if !p.Set {
			parts = append(parts, t.Lookup(textScheduleNotSet))
		}
		lines = append(lines, m.line(detailIndent+2, kittui.StyleText, strings.Join(parts, ", "), width))
	}
	return lines
}

// scheduleSetArgv is the command line of schedule set for the values in args.
func scheduleSetArgv(args ScheduleSetArgs) []string {
	argv := []string{"schedule", "set"}
	if len(args.Days) > 0 {
		argv = append(argv, "--days", strings.Join(args.Days, ","))
	}
	for _, flag := range []struct{ name, value string }{{"--anchor", args.Anchor}, {"--gap", args.Gap},
		{"--duration", args.Duration}, {"--zone", args.Zone}} {
		if flag.value != "" {
			argv = append(argv, flag.name, flag.value)
		}
	}
	return append(argv, "--output", "json")
}

// decodeSchedule reads what `schedule set` prints: one row per place.
func decodeSchedule(r sudoRun) (any, bool) {
	var rows []struct {
		Place    string `json:"place"`
		Start    string `json:"start"`
		Days     string `json:"days"`
		Duration string `json:"duration"`
		Zone     string `json:"zone"`
		Gap      string `json:"gap"`
		Status   string `json:"status"`
	}
	if !r.decode(&rows) || len(rows) == 0 {
		return nil, false
	}
	info := ScheduleInfo{Gap: rows[0].Gap, Zone: rows[0].Zone}
	for _, p := range rows {
		info.Places = append(info.Places, SchedulePlace{Name: p.Place, Start: p.Start, Days: strings.Split(p.Days, ","),
			Duration: p.Duration, Set: p.Status != scheduleNotSetStatus})
	}
	return scheduleDone{info}, true
}

// scheduleNotSetStatus is the status 'schedule show' prints for a place without a task.
const scheduleNotSetStatus = "not set up yet"
