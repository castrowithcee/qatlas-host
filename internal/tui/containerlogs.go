package tui

import (
	"context"
	"errors"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// clogTail is how many of the last lines the first read of a container log asks for.
const clogTail = 500

// containerLog is the output of one container, or of all containers of a stack, shown in the area it was
// opened from.
type containerLog struct {
	open bool
	// area is where the log was opened: the Containers area or the stack detail.
	area kittui.AreaID
	// name is the container, stack the stack whose containers are merged; exactly one is set.
	name, stack string
	// engine is where the container or stack runs, empty while one engine is shown.
	engine string
	view   *heldLogView
	loaded bool
	err    error
	// cursor is where the next read continues; zero until a line has arrived.
	cursor time.Time
	// busy is set while a read is under way, pending while the timer of the next read runs.
	busy, pending bool
	// gen tells the answers of a log that was left or reloaded from those of the current one.
	gen int
	// service marks the log of the service itself, shown in the Runs area: it has no container and no stack,
	// level is the minimum level it asks for (empty: all) and scursor the opaque cursor of its next read.
	service bool
	level   string
	scursor string
}

type containerLogMsg struct {
	gen int
	res control.ContainerLogsResult
	svc control.ServiceLogResult
	err error
}

type containerLogTickMsg struct{ gen int }

// clogShown reports whether a container log is what the active area shows.
func (m *Model) clogShown() bool { return m.clog.open && m.area == m.clog.area }

// openContainerLogs opens the log of the container the Containers area marks or shows, or of the stack the
// stack detail shows; ok is false when the key means nothing on this screen.
func (m *Model) openContainerLogs() (cmd tea.Cmd, ok bool) {
	switch {
	case m.area == areaContainers && m.ctv.open:
		return m.showContainerLog(m.ctv.name, "", m.ctv.engine), true
	case m.area == areaContainers:
		if ref, found := m.ctSelected(); found {
			return m.showContainerLog(ref.name, "", ref.engine), true
		}
	case m.area == areaDetail && m.pick == nil:
		if stack, found := m.detailStack(); found {
			return m.showContainerLog("", stack, m.chosenEngine()), true
		}
	}
	return nil, false
}

// serviceLogLevels are the minimum levels the level key cycles through; the first, empty, shows everything.
var serviceLogLevels = []string{"", control.LogLevelInfo, control.LogLevelWarn, control.LogLevelError}

// openServiceLog opens the log of the service from the Runs list; ok is false on any other screen.
func (m *Model) openServiceLog() (cmd tea.Cmd, ok bool) {
	if m.area != areaRuns || m.log.open || m.clog.open {
		return nil, false
	}
	view, err := m.newLogView(kittui.LogFilter{})
	if err != nil {
		m.fail(err.Error())
		return nil, true
	}
	m.clog = containerLog{open: true, area: m.area, service: true, view: view, gen: m.clog.gen + 1}
	return m.readContainerLog(), true
}

// cycleServiceLogLevel chooses the next minimum level and reads the log again from its last lines.
func (m *Model) cycleServiceLogLevel() tea.Cmd {
	l := &m.clog
	for i, v := range serviceLogLevels {
		if v == l.level {
			l.level = serviceLogLevels[(i+1)%len(serviceLogLevels)]
			break
		}
	}
	return m.reloadContainerLog(true)
}

// serviceLogArgs asks for the last entries of the period, or, once entries have arrived, for those after them.
func (m *Model) serviceLogArgs() control.ServiceLogArgs {
	l := &m.clog
	if l.scursor != "" {
		return control.ServiceLogArgs{Level: l.level, Cursor: l.scursor}
	}
	since, _ := l.view.Filter().Bounds(m.now())
	return control.ServiceLogArgs{Level: l.level, Since: since, Tail: clogTail}
}

// serviceLogText is the text of one entry: its level, the message and the attributes.
func serviceLogText(e control.ServiceLogEntry) string {
	var b strings.Builder
	b.WriteString(strings.ToUpper(e.Level))
	b.WriteByte(' ')
	b.WriteString(e.Message)
	for _, a := range e.Attrs {
		v := a.Value
		if v == "" || strings.ContainsAny(v, " \t\"=") {
			v = strconv.Quote(v)
		}
		b.WriteString(" " + a.Key + "=" + v)
	}
	return b.String()
}

// showContainerLog opens the log view and asks for the last lines.
func (m *Model) showContainerLog(name, stack, engine string) tea.Cmd {
	view, err := m.newLogView(kittui.LogFilter{})
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	m.clog = containerLog{open: true, area: m.area, name: name, stack: stack, engine: engine, view: view, gen: m.clog.gen + 1}
	return m.readContainerLog()
}

// closeContainerLog leaves the log; answers and timers still under way are dropped by the generation.
func (m *Model) closeContainerLog() { m.clog = containerLog{gen: m.clog.gen + 1} }

// containerLogArgs asks for the last lines of the period, or, once lines have arrived, for those after them.
func (m *Model) containerLogArgs() control.ContainerLogsArgs {
	l := &m.clog
	args := control.ContainerLogsArgs{Name: l.name, Stack: l.stack}
	if !l.cursor.IsZero() {
		args.Cursor = l.cursor
		return args
	}
	args.Since, args.Until = l.view.Filter().Bounds(m.now())
	args.Tail = clogTail
	return args
}

// readContainerLog starts a read; the caller has checked that none is under way.
func (m *Model) readContainerLog() tea.Cmd {
	l := &m.clog
	l.busy = true
	ctx, b, gen := m.engineCtx(l.engine), m.backend, l.gen
	if l.service {
		args := m.serviceLogArgs()
		return func() tea.Msg {
			res, err := b.ServiceLog(ctx, args)
			return containerLogMsg{gen: gen, svc: res, err: err}
		}
	}
	args := m.containerLogArgs()
	return func() tea.Msg {
		res, err := b.ContainerLogs(ctx, args)
		return containerLogMsg{gen: gen, res: res, err: err}
	}
}

// applyContainerLog takes a page: it appends its lines, reads the next page at once when the service holds
// more back, and otherwise leaves the next read to the timer.
func (m *Model) applyContainerLog(msg containerLogMsg) tea.Cmd {
	l := &m.clog
	if !l.open || msg.gen != l.gen {
		return nil
	}
	l.busy, l.loaded = false, true
	if l.err = msg.err; msg.err != nil {
		return nil
	}
	if l.service {
		lines := make([]kittui.LogLine, len(msg.svc.Entries))
		for i, e := range msg.svc.Entries {
			lines[i] = kittui.LogLine{Text: serviceLogText(e), Time: e.Time.In(m.loc)}
		}
		l.view.Append(lines...)
		if msg.svc.Cursor != "" {
			l.scursor = msg.svc.Cursor
		}
		if msg.svc.More {
			return m.readContainerLog()
		}
		return m.followContainerLog()
	}
	lines := make([]kittui.LogLine, len(msg.res.Lines))
	for i, ln := range msg.res.Lines {
		lines[i] = kittui.LogLine{Text: ln.Text, Time: ln.Time.In(m.loc)}
		if l.stack != "" {
			lines[i].Source = ln.Source
		}
	}
	l.view.Append(lines...)
	if !msg.res.Cursor.IsZero() {
		l.cursor = msg.res.Cursor
	}
	if msg.res.More {
		return m.readContainerLog()
	}
	return m.followContainerLog()
}

// followContainerLog arms the timer of the next read while the log is shown and following. At most one timer
// and one read exist at a time.
func (m *Model) followContainerLog() tea.Cmd {
	l := &m.clog
	if !m.clogShown() || l.err != nil || !l.view.Following() || l.busy || l.pending {
		return nil
	}
	l.pending = true
	gen := l.gen
	return m.after(logInterval, func(time.Time) tea.Msg { return containerLogTickMsg{gen: gen} })
}

// containerLogTick runs the read the timer stands for, if it is still wanted.
func (m *Model) containerLogTick(msg containerLogTickMsg) tea.Cmd {
	l := &m.clog
	if msg.gen != l.gen {
		return nil
	}
	l.pending = false
	if !m.clogShown() || l.err != nil || !l.view.Following() || l.busy {
		return nil
	}
	return m.readContainerLog()
}

// reloadContainerLog reads again after the person chose another period, or to retry after an error. A period
// starts over from the last lines; a retry continues where the log stopped.
func (m *Model) reloadContainerLog(fresh bool) tea.Cmd {
	l := &m.clog
	if fresh {
		l.view.Clear()
		l.cursor, l.scursor, l.err, l.loaded, l.busy, l.pending = time.Time{}, "", nil, false, false, false
		l.gen++
	} else if l.busy {
		return nil
	}
	return m.readContainerLog()
}

// containerLogKey takes a key while the log is shown; the log view keeps the rest of its keys to itself.
func (m *Model) containerLogKey(msg tea.KeyPressMsg) tea.Cmd {
	l := &m.clog
	if l.view.FilterOpen() {
		// The period form takes every key; only the forced quit passes.
		if m.pageKeys().Is(msg, actForceQuit, l.view.Input()) {
			return m.quit()
		}
		l.view.Update(msg)
		return m.afterContainerLogKey()
	}
	focus := l.view.Input()
	if focus == kittui.InputText && l.view.Update(msg) {
		return nil
	}
	if id, ok := m.pageKeys().Match(msg, focus); ok {
		if cmd, handled := m.navKey(id, msg, focus); handled {
			return cmd
		}
		switch id {
		case actQuit, actForceQuit:
			return m.quit()
		case actHelp:
			m.openHelp()
			return nil
		case actReload:
			return tea.Batch(m.reload(), m.reloadContainerLog(false))
		case actBack:
			if !l.view.Update(msg) {
				m.closeContainerLog()
			}
			return nil
		case actLogLevel:
			if l.service {
				return m.cycleServiceLogLevel()
			}
		case actSaveLog:
			m.saveOpenLog()
			return nil
		case actDiagnose:
			if l.service {
				return m.startDiagnose()
			}
		}
	}
	l.view.Update(msg)
	return m.afterContainerLogKey()
}

// afterContainerLogKey reads again for a period the person just chose, and starts the timer when a key
// switched following on.
func (m *Model) afterContainerLogKey() tea.Cmd {
	if _, changed := m.clog.view.TakeFilterChange(); changed {
		return m.reloadContainerLog(true)
	}
	return m.followContainerLog()
}

// containerLogErrorText says in the log why it could not be read.
func (m *Model) containerLogErrorText(err error) string {
	t := m.text
	var remote *control.Error
	if m.clog.service {
		if errors.Is(err, context.DeadlineExceeded) {
			return t.Lookup(kittui.TextError, t.Lookup(textErrCtLogSlow))
		}
		return m.errorText(err)
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return t.Lookup(kittui.TextError, t.Lookup(textErrCtLogSlow))
	case errors.As(err, &remote) && remote.Code == control.CodeNotFound:
		return t.Lookup(kittui.TextError, t.Lookup(textErrCtLogGone))
	case errors.As(err, &remote) && remote.Code == control.CodeNoSuchStack:
		return t.Lookup(kittui.TextError, t.Lookup(textErrCtLogStack))
	}
	return m.containerErrorText(err)
}

// containerLogPane draws the log: its title, a line for a failed read or a read still under way, and the view.
func (m *Model) containerLogPane(width, height int) string {
	l := &m.clog
	title, note := l.name, ""
	if l.stack != "" {
		title, note = l.stack, m.text.Lookup(textCtLogStack)
	}
	if l.service {
		title, note = m.text.Lookup(textSvcLogTitle), m.text.Lookup(textSvcLogLevelAll)
		if l.level != "" {
			note = m.text.Lookup(textSvcLogLevel) + " " + l.level
		}
	}
	lines := []string{"  " + m.styles.TitleLine(title, note, max(width-2, 1))}
	switch {
	case l.err != nil:
		lines = append(lines, m.cardsAbove(nil, []tuiparts.Card{m.failedCard("container.log", m.text.Lookup(textCardContainerLog), m.containerLogErrorText(l.err), false)}, nil, width, height-len(lines))...)
	case !l.loaded:
		lines = append(lines, m.line(2, kittui.StyleHint, m.text.Lookup(textLogLoading), width))
	}
	room := max(height-len(lines), 1)
	view, targets := l.view.View(m.styles, width, room)
	m.logPart(l.view.LogView, targets, width, room, len(lines))
	return strings.Join(lines, "\n") + "\n" + view
}
