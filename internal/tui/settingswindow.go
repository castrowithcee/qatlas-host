package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The window page lists every deploy service with the window that applies to it and where that window comes from:
// the host window, which every service without an own one follows, or an own window. Changing the host window
// reaches no service; an own window is set and reset on the instance the person chose with the instance key.
// Every change is a root action like the other settings, so it runs as the command `window set` or `window reset`.

// windowRead is what one deploy service answered to the read of its window.
type windowRead struct {
	engine string
	res    control.WindowResult
	err    error
}

// windowList is what the services answered to the read of their windows.
type windowList []windowRead

// windowAnswer is the answer of the read of the window page: the windows and the schedule of the host.
type windowAnswer struct {
	windows windowList
	sched   ScheduleInfo
}

// readWindows asks each deploy service for its window; an empty engine asks the one service there is.
func readWindows(ctx context.Context, b Backend, engines []string) windowList {
	out := make(windowList, len(engines))
	for i, e := range engines {
		c := ctx
		if e != "" {
			c = WithEngine(ctx, e)
		}
		res, err := b.Window(c)
		out[i] = windowRead{engine: e, res: res, err: err}
	}
	return out
}

// windowEngines are the deploy services the page shows: one entry with an empty engine when none is known.
func (m *Model) windowEngines() []string {
	if e := m.engines(); len(e) > 0 {
		return e
	}
	return []string{""}
}

// windowTarget is the deploy service the own window actions concern: the chosen instance, else the only one, else
// the system engine. The commands name it explicitly, so they never fall back to the host window.
func (m *Model) windowTarget() string {
	if e := m.settingsEngine(); e != "" {
		return e
	}
	if e := m.engines(); len(e) == 1 {
		return e[0]
	}
	return control.EngineSystem
}

// windowOf is what the page read for an engine.
func (m *Model) windowOf(engine string) (windowRead, bool) {
	for _, w := range m.set.windows {
		if w.engine == engine || w.engine == "" {
			return w, true
		}
	}
	return windowRead{}, false
}

// hostWindowBase is the window the host window form starts from: what a service that follows the host shows; zero
// while none does, so that every part the person fills counts as a change.
func (m *Model) hostWindowBase() control.WindowResult {
	for _, w := range m.set.windows {
		if w.err == nil && w.res.Origin == control.WindowOriginHost {
			return w.res
		}
	}
	return control.WindowResult{}
}

func (m *Model) originText(origin string) string {
	if origin == control.WindowOriginOwn {
		return m.text.Lookup(textWindowOriginOwn)
	}
	return m.text.Lookup(textWindowOriginHost)
}

// windowLines are the lines of the window page while it has no form: why it shows nothing yet.
func (m *Model) windowLines(width, height int) []string {
	return m.partLines(m.set.window, width)
}

// openOwnWindowForm opens the form of the own window of an engine, after the question about the changes of the
// host window form that is open behind it.
func (m *Model) openOwnWindowForm(engine string) tea.Cmd {
	if m.needInstance() {
		return nil
	}
	w, ok := m.windowOf(engine)
	if !ok || w.err != nil {
		m.warn(m.text.Lookup(textWindowNotRead))
		return nil
	}
	return m.leaveForm(func() tea.Cmd {
		f := m.windowFields(formWindow, textTitleWindowOwn, w.res)
		if f != nil {
			f.engine, f.titleArg = engine, engine
		}
		return m.openForm(f)
	})
}

// windowFields is a window form holding the values of base.
// extra are fields after the window ones.
func (m *Model) windowFields(kind formKind, title kittui.TextID, base control.WindowResult, extra ...kittui.FormField) *settingsForm {
	return m.newSettingsForm(kind, title, append([]kittui.FormField{
		textField("days", textFieldDays, textHintDays, strings.Join(base.Days, ",")),
		textField("start", textFieldStart, textHintStart, base.Start),
		textField("duration", textFieldDuration, textHintDuration, base.Duration),
		textField("zone", textFieldZone, textHintZone, base.Zone),
	}, extra...))
}

func (m *Model) submitWindow(f *settingsForm, text func(string) string) tea.Cmd {
	days, start, duration, zone := text("days"), text("start"), text("duration"), text("zone")
	cur := m.hostWindowBase()
	if f.engine != "" {
		if w, ok := m.windowOf(f.engine); ok {
			cur = w.res
		}
	}
	args, details := m.windowChanges(cur, days, start, duration, zone)
	if f.engine == "" && m.askScheduleChange(f, args, details, text("anchor"), text("gap")) {
		return nil
	}
	if len(details) == 0 {
		// An own window is also a change when it only repeats the window that applies: it then stops following the host.
		if f.engine == "" || cur.Origin == control.WindowOriginOwn {
			f.problem(m.text.Lookup(textProblemNoChange), m.text.Lookup(textFormFix))
			return nil
		}
		args.Days, args.Start, args.Duration, args.Zone = splitList(days), start, duration, zone
		details = append(details, m.changeLine(textFieldDays, m.dayList(cur.Days), m.dayList(args.Days)), m.changeLine(textFieldStart, cur.Start, start),
			m.changeLine(textFieldDuration, cur.Duration, duration), m.changeLine(textFieldZone, cur.Zone, zone))
	}
	argv := windowSetArgv(args)
	if f.engine == "" {
		m.askSetting(settingChange{title: textTitleWindowHost, question: m.text.Lookup(textAskWindowHost),
			consequence: m.text.Lookup(textWhatWindowHost), details: details, op: opWindowSet,
			direct: func(b Backend) (any, error) { return b.HostWindowSet(m.ctx, args) },
			args:   argv, decode: decodeWindow})
		return nil
	}
	engine, ctx := f.engine, m.engineCtx(f.engine)
	m.askSetting(settingChange{title: textTitleWindowOwnSet, question: m.text.Lookup(textAskWindowOwn, engine),
		consequence: m.text.Lookup(textWhatWindowOwn), details: details, op: opWindowSet, name: engine,
		direct: func(b Backend) (any, error) { return b.WindowSet(ctx, args) },
		args:   withEngineFlag(argv, engine), decode: decodeWindow})
	return nil
}

// askWindowReset asks to let the chosen instance follow the host window again.
func (m *Model) askWindowReset() tea.Cmd {
	engine := m.windowTarget()
	w, ok := m.windowOf(engine)
	if !ok || w.err != nil {
		m.warn(m.text.Lookup(textWindowNotRead))
		return nil
	}
	if w.res.Origin != control.WindowOriginOwn {
		m.warn(m.text.Lookup(textWindowNoOwn, engine))
		return nil
	}
	ctx := m.engineCtx(engine)
	m.askSetting(settingChange{title: textTitleWindowReset, question: m.text.Lookup(textAskWindowReset, engine),
		consequence: m.text.Lookup(textWhatWindowReset), op: opWindowSet, name: engine,
		direct: func(b Backend) (any, error) { return b.WindowReset(ctx) },
		args:   withEngineFlag([]string{"window", "reset", "--output", "json"}, engine), decode: decodeWindow})
	return nil
}

var weekdayTexts = [...]kittui.TextID{textWeekdaySun, textWeekdayMon, textWeekdayTue, textWeekdayWed, textWeekdayThu, textWeekdayFri, textWeekdaySat}

var dayWords = map[string]time.Weekday{"mon": time.Monday, "tue": time.Tuesday, "wed": time.Wednesday,
	"thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday, "sun": time.Sunday}

// stamp formats a time with the weekday in the UI language.
func (m *Model) stamp(t time.Time) string {
	return m.text.Lookup(weekdayTexts[t.Weekday()]) + " " + t.Format("2006-01-02 15:04")
}

// dayList shows command day words in the UI language, lower case; an unknown word stays as given.
func (m *Model) dayList(days []string) string {
	out := make([]string, len(days))
	for i, d := range days {
		out[i] = d
		if wd, ok := dayWords[d]; ok {
			out[i] = strings.ToLower(m.text.Lookup(weekdayTexts[wd]))
		}
	}
	return strings.Join(out, ",")
}

// changeLine is a line of the confirmation with the value that applies now and the new one.
func (m *Model) changeLine(label kittui.TextID, old, now string) string {
	if old == "" {
		old = m.text.Lookup(textModeNone)
	}
	return m.text.Lookup(textChangeLine, m.text.Lookup(label), old, now)
}

// windowChanges are the values of the form that differ from the window cur, and a confirmation line for each.
func (m *Model) windowChanges(cur control.WindowResult, days, start, duration, zone string) (control.WindowSetArgs, []string) {
	var args control.WindowSetArgs
	var details []string
	if want := splitList(days); len(want) > 0 && strings.Join(want, ",") != strings.Join(cur.Days, ",") {
		args.Days = want
		details = append(details, m.changeLine(textFieldDays, m.dayList(cur.Days), m.dayList(want)))
	}
	for _, part := range []struct {
		value, current string
		set            *string
		label          kittui.TextID
	}{{start, cur.Start, &args.Start, textFieldStart}, {duration, cur.Duration, &args.Duration, textFieldDuration},
		{zone, cur.Zone, &args.Zone, textFieldZone}} {
		if part.value != "" && part.value != part.current {
			*part.set = part.value
			details = append(details, m.changeLine(part.label, part.current, part.value))
		}
	}
	return args, details
}

// windowSetArgv is the command line of window set for the values in args.
func windowSetArgv(args control.WindowSetArgs) []string {
	argv := []string{"window", "set"}
	if len(args.Days) > 0 {
		argv = append(argv, "--days", strings.Join(args.Days, ","))
	}
	for _, flag := range []struct{ name, value string }{{"--start", args.Start}, {"--duration", args.Duration}, {"--zone", args.Zone}} {
		if flag.value != "" {
			argv = append(argv, flag.name, flag.value)
		}
	}
	return append(argv, "--output", "json")
}
