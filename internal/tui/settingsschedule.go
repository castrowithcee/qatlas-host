package tui

import (
	"cmp"
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/window"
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

func (d scheduleDone) finish(m *Model, done func(string, ...string)) tea.Cmd {
	m.set.sched, m.set.window = d.ScheduleInfo, part{}
	done(m.text.Lookup(textDoneWindow))
	return tea.Batch(onPage(m, func() tea.Cmd { return m.loadPage(false) }), m.reloadNow())
}

// scheduleReadable says whether there is a schedule to show and to change.
func (m *Model) scheduleReadable() bool {
	return m.set.sched.Problem == "" && len(m.set.sched.Places) > 0
}

// readSchedule asks for the schedule; an error becomes the problem Settings shows.
func readSchedule(ctx context.Context, b Backend) ScheduleInfo {
	info, err := b.Schedule(ctx)
	if err != nil {
		return ScheduleInfo{Problem: err.Error()}
	}
	return info
}

// scheduleMsg carries a read of the schedule.
type scheduleMsg struct{ info ScheduleInfo }

func (msg scheduleMsg) applyTo(m *Model) { m.set.sched, m.set.schedRead = msg.info, true }

// readScheduleSetting reads the schedule off the event loop.
func (m *Model) readScheduleSetting() tea.Cmd {
	ctx, b := m.ctx, m.backend
	return func() tea.Msg { return scheduleMsg{readSchedule(ctx, b)} }
}

// The fields of Settings > Schedule.
const (
	fieldAnchor    = "schedule.anchor"
	fieldGap       = "schedule.gap"
	fieldDays      = "schedule.days"
	fieldDuration  = "schedule.duration"
	fieldZone      = "schedule.zone"
	fieldPlace     = "schedule.place."
	fieldSchedNone = "schedule.none"
)

var placeTexts = map[string]kittui.TextID{placeBackup: textPlaceBackup, placeDeployment: textPlaceDeployment, placeHostUpdates: textPlaceHostUpdates}

// deploymentPlace is the place of the schedule the window of the deploy services follows.
func (m *Model) deploymentPlace() SchedulePlace {
	for _, p := range m.set.sched.Places {
		if p.Name == placeDeployment {
			return p
		}
	}
	return SchedulePlace{}
}

// scheduleFields are the values of the schedule with its places below them, or one line on why there is none to change.
func (m *Model) scheduleFields() []kittui.FormField {
	s, t, dep := m.set.sched, m.text, m.deploymentPlace()
	if !m.scheduleReadable() {
		text := t.Lookup(textDetailLoading)
		if m.set.schedRead {
			text = t.Lookup(textScheduleProblem, cmp.Or(s.Problem, t.Lookup(textNoValue)))
		}
		return []kittui.FormField{{ID: fieldSchedNone, Kind: kittui.FieldReadOnly, Label: textPageSchedule, Value: kittui.FormValue{Text: text}}}
	}
	fields := []kittui.FormField{
		textField(fieldAnchor, textFieldAnchor, textHintAnchor, s.Places[0].Start),
		textField(fieldGap, textFieldGap, textHintGap, s.Gap),
		textField(fieldDays, textFieldDays, textHintScheduleDays, strings.Join(dep.Days, ",")),
		textField(fieldDuration, textFieldDuration, textHintScheduleLen, dep.Duration),
		textField(fieldZone, textFieldZone, textHintZone, s.Zone),
	}
	for _, p := range s.Places {
		parts := []string{p.Start, m.dayList(p.Days)}
		if p.Duration != "" {
			parts = append(parts, t.Lookup(textDetailDuration, p.Duration))
		}
		if !p.Set {
			parts = append(parts, t.Lookup(textScheduleNotSet))
		}
		f := kittui.FormField{ID: kittui.FieldID(fieldPlace + p.Name), Kind: kittui.FieldReadOnly, Label: placeTexts[p.Name],
			Value: kittui.FormValue{Text: strings.Join(parts, ", ")}}
		if f.Label == "" {
			f.LabelText = p.Name
		}
		fields = append(fields, f)
	}
	return fields
}

// scheduleChanges is the change of the schedule that v asks for: its parts that differ from the saved one in one question.
func (m *Model) scheduleChanges(v fieldValues) (changes []paneChange, problems []kittui.FormProblem) {
	if _, ok := v[fieldAnchor]; !ok || !m.scheduleReadable() {
		return nil, nil
	}
	s, dep := m.set.sched, m.deploymentPlace()
	var args ScheduleSetArgs
	var details []string
	c := paneChange{fields: []kittui.FieldID{fieldDays}}
	for _, part := range []struct {
		id, current string
		set         *string
		label       kittui.TextID
	}{{fieldAnchor, s.Places[0].Start, &args.Anchor, textFieldAnchor}, {fieldGap, s.Gap, &args.Gap, textFieldGap},
		{fieldDuration, dep.Duration, &args.Duration, textFieldDuration}, {fieldZone, s.Zone, &args.Zone, textFieldZone}} {
		c.fields = append(c.fields, kittui.FieldID(part.id))
		switch value := strings.TrimSpace(v[kittui.FieldID(part.id)].Text); {
		case value == part.current, sameDuration(value, part.current):
		case value == "":
			problems = append(problems, m.bad(part.id, textProblemRequired))
		default:
			*part.set = value
			details = append(details, m.changeLine(part.label, part.current, value))
		}
	}
	want := splitList(v[fieldDays].Text)
	switch {
	case strings.Join(want, ",") == strings.Join(dep.Days, ","), sameDays(want, dep.Days):
	case len(want) == 0:
		problems = append(problems, m.bad(fieldDays, textProblemRequired))
	default:
		args.Days = want
		details = append(details, m.changeLine(textFieldDays, m.dayList(dep.Days), m.dayList(want)))
	}
	if len(details) == 0 || len(problems) > 0 {
		return nil, problems
	}
	c.ask = func(then func()) { m.askSchedule(args, details, then) }
	return []paneChange{c}, nil
}

// sameDays and sameDuration tell whether a typed value is the one in force in another spelling, such as daily for the seven
// days the host names.
func sameDays(typed, current []string) bool {
	a, err := window.ParseDays(typed)
	b, err2 := window.ParseDays(current)
	return err == nil && err2 == nil && a == b
}

func sameDuration(typed, current string) bool {
	a, err := window.ParseDuration(typed)
	b, err2 := window.ParseDuration(current)
	return err == nil && err2 == nil && a == b
}

// askSchedule asks to change the schedule with the old and the new values.
func (m *Model) askSchedule(args ScheduleSetArgs, details []string, then func()) {
	m.askSetting(settingChange{title: textTitleSchedule, question: m.text.Lookup(textAskSchedule),
		consequence: m.text.Lookup(textWhatSchedule), details: details, op: opWindowSet,
		direct: func(b Backend) (any, error) {
			info, err := b.ScheduleSet(m.ctx, args)
			return scheduleDone{info}, err
		},
		args: scheduleSetArgv(args), decode: decodeSchedule, then: then})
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
