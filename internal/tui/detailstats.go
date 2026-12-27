package tui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The Resource use section shows the stored history of the container resources of a stack: in the stack detail
// the whole stack and each container, in the container detail that container, over a period the person picks.
// Both views share one read and one period. The service keeps the values; the interface only reads them, when a
// detail opens, on reload and when the period changes, and drops an answer that is not the one asked for last.

// statsPeriods are the periods the key cycles through; statsDefaultPeriod is the one shown first (7 days).
var statsPeriods = []struct {
	seconds int64
	text    kittui.TextID
}{
	{86400, textStatsP24h}, {7 * 86400, textStatsP7d}, {30 * 86400, textStatsP30d}, {90 * 86400, textStatsP90d},
}

const (
	statsDefaultPeriod = 1
	// statsWarnPercent is the use of a limit from which a line shows in the warning tone.
	statsWarnPercent = 80
	// statsHourSlack is how far the oldest value may lie after the start of the period before the view says
	// that the data does not reach back that far: the hourly values are only one per hour.
	statsHourSlack = 2 * time.Hour
)

// statsState is the last answer for one stack and period. period is an index of statsPeriods.
type statsState struct {
	// step counts the periods taken from the default one.
	step, gen     int
	engine, stack string
	seconds       int64
	loaded        bool
	noMetrics     bool
	res           control.ContainerStatsResult
}

type statsMsg struct {
	gen           int
	engine, stack string
	seconds       int64
	res           control.ContainerStatsResult
	err           error
}

// statsTarget is the engine and the own stack that the shown detail has values for.
func (m *Model) statsTarget() (engine, stack string, ok bool) {
	switch {
	case m.area == areaDetail:
		if r, found := m.rows[m.chosen]; found {
			return r.engine, r.name, true
		}
	case m.area == areaContainers && m.ctv.open && m.ctv.stack != "":
		return m.ctv.engine, m.ctv.stack, true
	}
	return "", "", false
}

// readStats reads the history of the stack of the shown detail off the event loop; a backend without it shows no
// section.
func (m *Model) readStats() tea.Cmd {
	b, ok := m.backend.(ContainerStatsBackend)
	engine, stack, shown := m.statsTarget()
	if !ok || !shown {
		return nil
	}
	s := &m.ct.stats
	s.gen++
	ctx, gen, secs := m.engineCtx(engine), s.gen, statsPeriods[(s.step+statsDefaultPeriod)%len(statsPeriods)].seconds
	return func() tea.Msg {
		res, err := b.ContainerStats(ctx, control.ContainerStatsArgs{Stack: stack, Seconds: secs})
		return statsMsg{gen: gen, engine: engine, stack: stack, seconds: secs, res: res, err: err}
	}
}

func (msg statsMsg) applyTo(m *Model) {
	s := &m.ct.stats
	if msg.gen != s.gen {
		return
	}
	var remote *control.Error
	s.engine, s.stack, s.seconds = msg.engine, msg.stack, msg.seconds
	s.loaded, s.noMetrics, s.res = false, false, control.ContainerStatsResult{}
	switch {
	case msg.err == nil:
		s.loaded, s.res = true, msg.res
	case errors.As(msg.err, &remote) && remote.Code == control.CodeNoMetrics:
		s.loaded, s.noMetrics = true, true
	}
}

// statsShown reports whether the shown detail has an answer for its stack and the period now chosen.
func (m *Model) statsShown() bool {
	engine, stack, ok := m.statsTarget()
	s := &m.ct.stats
	return ok && s.loaded && s.engine == engine && s.stack == stack && s.seconds == statsPeriods[(s.step+statsDefaultPeriod)%len(statsPeriods)].seconds
}

// nextStatsPeriod takes the next period and reads again; ok is false where no section is shown.
func (m *Model) nextStatsPeriod() (tea.Cmd, bool) {
	if !m.statsShown() {
		return nil, false
	}
	s := &m.ct.stats
	s.step++
	return m.readStats(), true
}

// openNextStatsPeriod is nextStatsPeriod as a key of the detail, which takes the key where no section shows.
func (m *Model) openNextStatsPeriod() tea.Cmd {
	cmd, _ := m.nextStatsPeriod()
	return cmd
}

// statsHints is the key of the period while a Resource use section shows.
func (m *Model) statsHints() []kittui.Hint {
	if !m.statsShown() {
		return nil
	}
	return []kittui.Hint{{Action: actStatsPeriod, Label: textKeyStatsPeriod, Priority: 3}}
}

func statsKeys() []kittui.Action {
	return []kittui.Action{act(actStatsPeriod, kittui.LevelLetter, textKeyStatsPeriod, "W")}
}

// actStatsPeriod changes the period of the Resource use section in the stack detail and the container detail.
const actStatsPeriod kittui.ActionID = "statsperiod"

// stackStatsSection is the section of the stack detail, nil while there is nothing to show.
func (m *Model) stackStatsSection(width int) []string {
	return m.statsSection(width, func(w int) []string {
		res := m.ct.stats.res
		out := m.statsSince(res, w)
		if res.Total == nil {
			return append(out, m.wrapped(detailIndent, kittui.StyleHint, m.text.Lookup(textStatsEmpty), w)...)
		}
		out = append(out, m.wrapped(detailIndent, kittui.StyleHint, m.text.Lookup(textStatsCPUNote), w)...)
		if res.UpperBound {
			out = append(out, m.wrapped(detailIndent, kittui.StyleHint, m.text.Lookup(textStatsUpper), w)...)
		}
		t := res.Total
		out = append(out, "", m.line(detailIndent, kittui.StyleActive, m.text.Lookup(textStatsTotal), w))
		out = append(out, m.statsResourceLines(detailIndent+2, w, t.Memory, t.CPU, t.Pids, false)...)
		for _, c := range res.Containers {
			out = append(out, "", m.line(detailIndent, kittui.StyleActive, c.Name, w))
			out = append(out, m.containerStatsLines(c, w)...)
		}
		return out
	})
}

// containerStatsSection is the section of the container detail, nil for a container that is not of an own stack.
func (m *Model) containerStatsSection(width int) []string {
	name := m.ctv.name
	return m.statsSection(width, func(w int) []string {
		res := m.ct.stats.res
		out := m.statsSince(res, w)
		for _, c := range res.Containers {
			if c.Name == name {
				out = append(out, m.wrapped(detailIndent, kittui.StyleHint, m.text.Lookup(textStatsCPUNote), w)...)
				return append(out, m.containerStatsLines(c, w)...)
			}
		}
		return append(out, m.wrapped(detailIndent, kittui.StyleHint, m.text.Lookup(textStatsEmpty), w)...)
	})
}

// statsSection frames the section with the chosen period in its title; a service whose database cannot be used
// says so instead.
func (m *Model) statsSection(width int, build func(width int) []string) []string {
	if !m.statsShown() {
		return nil
	}
	title := m.text.Lookup(textDetailStats, m.text.Lookup(statsPeriods[(m.ct.stats.step+statsDefaultPeriod)%len(statsPeriods)].text))
	return m.framed(title, "", width, 0, func(w int) []string {
		if m.ct.stats.noMetrics {
			return m.wrapped(detailIndent, kittui.StyleHint, m.text.Lookup(textStatsNoMetrics), w)
		}
		return build(w)
	})
}

// statsSince says that the values start later than the period does.
func (m *Model) statsSince(res control.ContainerStatsResult, width int) []string {
	if res.Oldest == nil || res.Oldest.Sub(res.From) <= statsHourSlack {
		return nil
	}
	return m.wrapped(detailIndent, kittui.StyleHint, m.text.Lookup(textStatsSince, res.Oldest.In(m.loc).Format(lastRunLayout)), width)
}

// containerStatsLines are the three resources of a container and, when a limit took hold, what it did.
func (m *Model) containerStatsLines(c control.ContainerStats, width int) []string {
	out := m.statsResourceLines(detailIndent+2, width, c.Memory, c.CPU, c.Pids, true)
	var parts []string
	if c.OOM > 0 {
		parts = append(parts, m.text.Lookup(textStatsOOM, c.OOM, c.OOMKills))
	}
	if c.PidsRefused > 0 {
		parts = append(parts, m.text.Lookup(textStatsRefused, c.PidsRefused))
	}
	if c.ThrottledPercent != nil && *c.ThrottledPercent > 0 {
		parts = append(parts, m.text.Lookup(textStatsThrottled, *c.ThrottledPercent))
	}
	if len(parts) > 0 {
		out = append(out, m.wrapped(detailIndent+2, kittui.StyleWarn, m.text.Lookup(textStatsReached, strings.Join(parts, ", ")), width)...)
	}
	return out
}

// statsResourceLines are the lines of memory, CPU and processes at an indent.
func (m *Model) statsResourceLines(indent, width int, mem, cpu, pids control.ResourceStats, limits bool) []string {
	t := m.text
	labels := []string{t.Lookup(textStatsMemory), t.Lookup(textStatsCPU), t.Lookup(textStatsPids)}
	pad := 0
	for _, l := range labels {
		pad = max(pad, len([]rune(l)))
	}
	format := []func(float64) string{func(v float64) string { return humanSize(int64(v)) }, cpuPercent, pidCount}
	var out []string
	for i, r := range []control.ResourceStats{mem, cpu, pids} {
		text := t.Lookup(textStatsValue, kittui.Pad(labels[i], pad), format[i](r.Peak), format[i](r.P95))
		style := kittui.StyleText
		if limits {
			text += m.statsLimit(r, format[i])
			if r.Utilization != nil && *r.Utilization >= statsWarnPercent {
				style = kittui.StyleWarn
			}
		}
		out = append(out, m.wrapped(indent, style, text, width)...)
	}
	return out
}

func (m *Model) statsLimit(r control.ResourceStats, format func(float64) string) string {
	if r.Limit == nil {
		return m.text.Lookup(textStatsNoLimit)
	}
	var used float64
	if r.Utilization != nil {
		used = *r.Utilization
	}
	return m.text.Lookup(textStatsLimit, format(*r.Limit), used)
}

func cpuPercent(v float64) string { return fmt.Sprintf("%.0f%%", v) }

func pidCount(v float64) string { return fmt.Sprintf("%.0f", v) }
