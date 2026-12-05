package tui

import (
	"context"
	"errors"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
)

// HostUsage reads the load of the host from the host service.
type HostUsage interface {
	// UsageStream calls each with every measurement of the stream until ctx ends, each fails or the service ends it.
	UsageStream(ctx context.Context, each func(control.HostUsageResult) error) error
	// Usage reads one measurement.
	Usage(ctx context.Context) (control.HostUsageResult, error)
}

// UsageStream implements HostUsage with the tick of every live display of the load.
func (h *HostChannel) UsageStream(ctx context.Context, each func(control.HostUsageResult) error) error {
	return client.StreamUsage(ctx, h.endpoint, int(liveLoadEvery/time.Second), each)
}

// Usage implements HostUsage.
func (h *HostChannel) Usage(ctx context.Context) (res control.HostUsageResult, err error) {
	err = client.Do(ctx, h.endpoint, client.CallTimeout, control.HostUsageCommand, nil, &res)
	return res, err
}

// ovUsageState is the live reading of the load. The stream runs only while the overview is shown; without it the
// section reads one measurement per refresh and says why.
type ovUsageState struct {
	shown  bool
	cancel context.CancelFunc // set while a stream is open
	gen    int                // separates the messages of a stream that was closed
	cur    *control.HostUsageResult
	err    error
	reason kittui.TextID // why single reads replace the stream; empty while the stream is used
	lines  lineState     // the lines beside the bars
}

// usageMsg is a measurement or the end of the stream of generation gen; single marks a read of one measurement.
type usageMsg struct {
	gen    int
	single bool
	res    control.HostUsageResult
	err    error
	done   bool
}

// syncUsage opens the stream when the overview becomes visible and closes it when it is left.
func (m *Model) syncUsage() tea.Cmd {
	u := &m.ov.usage
	visible := m.area == areaOverview && m.usageSrc != nil
	switch {
	case visible && !u.shown:
		u.shown, u.err, u.reason = true, nil, ""
		u.lines = lineState{visit: u.lines.visit + 1}
		return tea.Batch(m.openUsage(), m.readLines())
	case !visible && u.shown:
		u.shown = false
		m.closeUsage()
	}
	return nil
}

func (m *Model) closeUsage() {
	u := &m.ov.usage
	if u.cancel != nil {
		u.cancel()
		u.cancel = nil
	}
	u.gen++
}

// openUsage starts the stream. The goroutine reports through m.send, which Run sets to the program; the command
// itself returns at once.
func (m *Model) openUsage() tea.Cmd {
	u := &m.ov.usage
	u.gen++
	ctx, cancel := context.WithCancel(m.ctx)
	u.cancel = cancel
	gen, src, send := u.gen, m.usageSrc, m.send
	return func() tea.Msg {
		go func() {
			err := src.UsageStream(ctx, func(r control.HostUsageResult) error {
				if send != nil {
					send(usageMsg{gen: gen, res: r})
				}
				return ctx.Err()
			})
			if ctx.Err() == nil && send != nil {
				send(usageMsg{gen: gen, err: err, done: true})
			}
		}()
		return nil
	}
}

func (m *Model) readUsage() tea.Cmd {
	u := &m.ov.usage
	ctx, src, gen := m.ctx, m.usageSrc, u.gen
	return func() tea.Msg {
		res, err := src.Usage(ctx)
		return usageMsg{gen: gen, single: true, res: res, err: err}
	}
}

// usageTick is the part of the periodic refresh that belongs to the load: single reads while the stream is
// replaced, a new try of the stream after it broke.
func (m *Model) usageTick() tea.Cmd {
	u := &m.ov.usage
	switch {
	case !u.shown || u.cancel != nil:
		return nil
	case u.reason != "":
		return m.readUsage()
	}
	return m.openUsage()
}

// step applies the message; the end of the stream hands the line back its own chain.
func (msg usageMsg) step(m *Model) tea.Cmd {
	next := msg.apply(m)
	return tea.Batch(next, m.usageCmd())
}

func (msg usageMsg) apply(m *Model) tea.Cmd {
	u := &m.ov.usage
	if msg.gen != u.gen || !u.shown || msg.single && u.cancel != nil {
		return nil
	}
	if msg.err == nil && !msg.done {
		u.cur, u.err = &msg.res, nil
		u.lines.record(msg.res, m.now())
		m.feedUsage(msg.res)
		return nil
	}
	if msg.single {
		if msg.err != nil {
			u.err = msg.err
			return nil
		}
		u.cur, u.err = &msg.res, nil
		u.lines.record(msg.res, m.now())
		return nil
	}
	// The stream ended. Only a service that cannot offer it again changes to single reads for good.
	u.cancel = nil
	var remote *control.Error
	if errors.As(msg.err, &remote) {
		switch remote.Code {
		case control.CodeUnknownCommand:
			u.reason = textUsageNoStream
		case control.CodeBusy:
			u.reason = textUsageStreamsBusy
		}
	}
	if u.reason != "" {
		return m.readUsage()
	}
	u.err = msg.err
	return nil
}

// Levels at which a bar turns to a warning and to a failure, in percent.
const (
	usageWarnAt = 75
	usageFailAt = 90
)

func (m *Model) usageSection(width int) []string {
	u := &m.ov.usage
	t := m.text
	lines := []string{"  " + m.styles.Render(kittui.StyleTitle, t.Lookup(textUsageTitle))}
	switch {
	case u.cur == nil && u.err != nil:
		return append(lines, m.wrapped(2, kittui.StyleWarn, t.Lookup(textUsageUnreachable, m.errorText(u.err)), width)...)
	case u.cur == nil && m.usageSrc == nil:
		return append(lines, "  "+m.styles.Render(kittui.StyleHint, kittui.Clip(t.Lookup(textUsageNoSource), max(width-2, 1))))
	case u.cur == nil:
		return append(lines, "  "+m.styles.Render(kittui.StyleHint, t.Lookup(textUsageLoading)))
	}
	cur := u.cur
	rows := []usageRow{m.emptyRow(m.text.Lookup(textUsageCPU)), m.emptyRow(m.text.Lookup(textUsageLoad))}
	if cur.CPUPercent != nil {
		rows[0] = m.percentRow(textUsageCPU, *cur.CPUPercent, fmt.Sprintf("%.0f %%", *cur.CPUPercent), lineKey("cpu_percent", ""), 100)
	}
	if l := cur.Load; l != nil {
		// The bar shows the load of one minute against the cores, which says nothing about the longer ones.
		text := fmt.Sprintf("%.2f %.2f %.2f", l.One, l.Five, l.Fifteen)
		if cur.Cores > 0 {
			rows[1] = m.percentRow(textUsageLoad, l.One/float64(cur.Cores)*100, t.Lookup(textUsageCores, text, cur.Cores), lineKey("load_one", ""), float64(cur.Cores))
		} else {
			rows[1] = usageRow{label: t.Lookup(textUsageLoad), text: text}
		}
	}
	rows = append(rows, m.memoryRow(textUsageMemory, "memory_used_bytes", cur.Memory), m.memoryRow(textUsageSwap, "swap_used_bytes", cur.Swap))
	for _, fs := range cur.Filesystems {
		label := kittui.Escape(fs.Mount)
		if fs.TotalBytes == 0 {
			rows = append(rows, m.emptyRow(label))
			continue
		}
		rows = append(rows, m.sizedRow(label, lineKey(metricFilesystem, fs.Mount), fs.UsedBytes, fs.TotalBytes))
	}
	lines = append(lines, m.usageRows(rows, width)...)
	switch {
	case u.reason != "":
		lines = append(lines, "  "+m.styles.Render(kittui.StyleHint, kittui.Clip(t.Lookup(u.reason, int(refreshInterval.Seconds())), max(width-2, 1))))
	case u.err != nil:
		lines = append(lines, m.wrapped(2, kittui.StyleWarn, t.Lookup(textUsageStale, m.errorText(u.err)), width)...)
	}
	return lines
}

// usageRow is one line of the section: a label, a bar when the value has a fraction, and the value as text.
type usageRow struct {
	label string
	frac  float64
	bar   bool
	text  string
	key   string  // the series of its line
	hi    float64 // the value at the top of its line; the bottom is 0
}

func (m *Model) emptyRow(label string) usageRow {
	return usageRow{label: label, text: m.text.Lookup(textNoValue)}
}

func (m *Model) percentRow(label kittui.TextID, percent float64, text, key string, hi float64) usageRow {
	return usageRow{label: m.text.Lookup(label), frac: percent / 100, bar: true, text: text, key: key, hi: hi}
}

// memoryRow is empty for a value the host does not provide, as without swap.
func (m *Model) memoryRow(label kittui.TextID, key string, mem *usage.Memory) usageRow {
	if mem == nil || mem.TotalBytes == 0 {
		return m.emptyRow(m.text.Lookup(label))
	}
	return m.sizedRow(m.text.Lookup(label), lineKey(key, ""), mem.UsedBytes, mem.TotalBytes)
}

func (m *Model) sizedRow(label, key string, used, total uint64) usageRow {
	frac := float64(used) / float64(total)
	return usageRow{label: label, frac: frac, bar: true, key: key, hi: float64(total),
		text: fmt.Sprintf("%s / %s  %.0f %%", humanSize(int64(used)), humanSize(int64(total)), frac*100)}
}

func (m *Model) usageRows(rows []usageRow, width int) []string {
	label, textW := 0, 0
	for _, r := range rows {
		label = max(label, lipgloss.Width(r.label))
		if r.bar {
			textW = max(textW, lipgloss.Width(r.text))
		}
	}
	label = min(label, max(width/3, 8))
	// The bars share one width, the room of the row with the longest text, so their ends stand in one column.
	bar := min(24, width-label-6-textW)
	// The line takes what the bar leaves, and is left out where that is too little.
	lineW := min(sparkCells(m.styles.Charset()), width-(2+label+2+bar+2+textW+2))
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		line := "  " + kittui.Pad(kittui.Clip(r.label, label), label) + "  "
		if r.bar && bar >= 6 {
			level := kittui.BarNormal
			switch pct := r.frac * 100; {
			case pct >= usageFailAt:
				level = kittui.BarCritical
			case pct >= usageWarnAt:
				level = kittui.BarWarn
			}
			line += m.styles.Bar(r.frac, level, bar) + "  "
			if lineW >= sparkMinWidth {
				line += kittui.Pad(r.text, textW) + "  " + m.usageLine(r, lineW)
				out = append(out, kittui.Clip(line, width))
				continue
			}
		}
		out = append(out, kittui.Clip(line+r.text, width))
	}
	return out
}

// usageLine draws the line of a row: the last minutes of its series, or a dimmed word where there is no history.
func (m *Model) usageLine(r usageRow, width int) string {
	l := &m.ov.usage.lines
	if l.off {
		return m.styles.Render(kittui.StyleHint, kittui.Clip(m.text.Lookup(textUsageNoHistory), width))
	}
	var vals []float64
	if s := l.series[r.key]; s != nil {
		vals = s.vals
	}
	return m.styles.Sparkline(vals, 0, r.hi, width)
}
