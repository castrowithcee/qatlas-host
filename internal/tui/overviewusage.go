package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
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

// ovUsageState is the live reading of the load, the one source of the overview and the usage line. The stream
// runs while either shows, on every page; without it the section reads one measurement per refresh and says why.
type ovUsageState struct {
	shown  bool               // a display wants the stream
	live   bool               // the open stream has given a measurement
	cancel context.CancelFunc // set while a stream is open
	gen    int                // separates the messages of a stream that was closed
	cur    *control.HostUsageResult
	err    error
	reason kittui.TextID // why single reads replace the stream; empty while the stream is used
	lines  lineState     // the lines beside the values
}

// usageMsg is a measurement or the end of the stream of generation gen; single marks a read of one measurement.
type usageMsg struct {
	gen    int
	single bool
	res    control.HostUsageResult
	err    error
	done   bool
}

// syncUsage opens the stream when the overview or the usage line becomes visible and closes it when neither is.
func (m *Model) syncUsage() tea.Cmd {
	u := &m.ov.usage
	want := m.usageSrc != nil && (m.area == areaOverview || m.usageShown() || m.usagePageShown())
	switch {
	case want && !u.shown:
		u.shown, u.err, u.reason = true, nil, ""
		u.lines = lineState{}
		return m.openUsage()
	case !want && u.shown:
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
	u.live = false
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

// readUsage reads one measurement for the overview; the line has its own source in that case.
func (m *Model) readUsage() tea.Cmd {
	u := &m.ov.usage
	if m.area != areaOverview {
		return nil
	}
	ctx, src, gen := m.ctx, m.usageSrc, u.gen
	return func() tea.Msg {
		res, err := src.Usage(ctx)
		return usageMsg{gen: gen, single: true, res: res, err: err}
	}
}

// usageTick is the part of the periodic refresh that belongs to the load: single reads while the service has no
// stream, a new try of the stream after it broke or was refused, which also brings the line back to the service.
func (m *Model) usageTick() tea.Cmd {
	u := &m.ov.usage
	switch {
	case !u.shown || u.cancel != nil:
		return nil
	case u.reason == textUsageNoStream:
		return m.readUsage()
	}
	return m.openUsage()
}

// step applies the message; a measurement takes the own chain of the line and the end of the stream hands it back.
func (msg usageMsg) step(m *Model) tea.Cmd {
	next := msg.apply(m)
	return tea.Batch(next, m.ownUsageCmd())
}

func (msg usageMsg) apply(m *Model) tea.Cmd {
	u := &m.ov.usage
	if msg.gen != u.gen || !u.shown || msg.single && u.cancel != nil {
		return nil
	}
	if msg.err == nil && !msg.done && !msg.single {
		u.cur, u.err, u.reason, u.live = &msg.res, nil, "", true
		u.lines.record(msg.res)
		m.feedUsage(msg.res)
		return nil
	}
	if msg.single {
		if msg.err != nil {
			u.err = msg.err
			return nil
		}
		u.cur, u.err = &msg.res, nil
		u.lines.record(msg.res)
		return nil
	}
	// The stream ended. Only a service that cannot offer it again changes to single reads for good.
	u.cancel, u.live = nil, false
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

// Levels at which a value turns to a warning and to a failure, in percent.
const (
	usageWarnAt = 75
	usageFailAt = 90
)

// usageSection is the lines of the load, without a title: the section of the overview has it.
func (m *Model) usageSection(width int) []string {
	u := &m.ov.usage
	t := m.text
	var lines []string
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
		rows[0] = m.percentRow(textUsageCPU, *cur.CPUPercent, fmt.Sprintf("%.0f %%", *cur.CPUPercent), "cpu", 100)
	}
	if l := cur.Load; l != nil {
		// The line shows the load of one minute against the cores, which says nothing about the longer ones.
		text := fmt.Sprintf("%.2f %.2f %.2f", l.One, l.Five, l.Fifteen)
		if cur.Cores > 0 {
			rows[1] = m.percentRow(textUsageLoad, l.One/float64(cur.Cores)*100, t.Lookup(textUsageCores, text, cur.Cores), "load", float64(cur.Cores))
		} else {
			rows[1] = usageRow{label: t.Lookup(textUsageLoad), text: text}
		}
	}
	rows = append(rows, m.memoryRow(textUsageMemory, "memory", cur.Memory), m.memoryRow(textUsageSwap, "swap", cur.Swap))
	for _, fs := range cur.Filesystems {
		label := kittui.Escape(fs.Mount)
		if fs.TotalBytes == 0 {
			rows = append(rows, m.emptyRow(label))
			continue
		}
		rows = append(rows, m.sizedRow(label, "fs:"+fs.Mount, fs.UsedBytes, fs.TotalBytes))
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

// usageRow is one line of the section: a label, the value as text and, when the value has a series, its line.
type usageRow struct {
	label string
	frac  float64 // the value against its scale, for the warning levels
	text  string
	key   string  // the series of its line
	hi    float64 // the value at the top of its line; the bottom is 0
}

func (m *Model) emptyRow(label string) usageRow {
	return usageRow{label: label, text: m.text.Lookup(textNoValue)}
}

func (m *Model) percentRow(label kittui.TextID, percent float64, text, key string, hi float64) usageRow {
	return usageRow{label: m.text.Lookup(label), frac: percent / 100, text: text, key: key, hi: hi}
}

// memoryRow is empty for a value the host does not provide, as without swap.
func (m *Model) memoryRow(label kittui.TextID, key string, mem *usage.Memory) usageRow {
	if mem == nil || mem.TotalBytes == 0 {
		return m.emptyRow(m.text.Lookup(label))
	}
	return m.sizedRow(m.text.Lookup(label), key, mem.UsedBytes, mem.TotalBytes)
}

func (m *Model) sizedRow(label, key string, used, total uint64) usageRow {
	frac := float64(used) / float64(total)
	return usageRow{label: label, frac: frac, key: key, hi: float64(total),
		text: fmt.Sprintf("%s / %s  %.0f %%", humanSize(int64(used)), humanSize(int64(total)), frac*100)}
}

func (m *Model) usageRows(rows []usageRow, width int) []string {
	label, textW := 0, 0
	for _, r := range rows {
		label = max(label, lipgloss.Width(r.label))
		if r.key != "" {
			textW = max(textW, lipgloss.Width(r.text))
		}
	}
	label = min(label, max(width/3, 8))
	// The lines share one start, behind the widest text, and take what is left up to lineMaxCells.
	lineW := min(lineMaxCells, width-(2+label+2+textW+2))
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		line := "  " + kittui.Pad(kittui.Clip(r.label, label), label) + "  "
		if r.key == "" || lineW < lineMinCells {
			out = append(out, kittui.Clip(line+m.usageText(r), width))
			continue
		}
		text := m.usageText(r)
		line += text + strings.Repeat(" ", textW-lipgloss.Width(r.text)) + "  "
		line += m.styles.SparklineWith(m.ov.usage.lines[r.key], 0, r.hi, lineW, lineOptions)
		out = append(out, kittui.Clip(line, width))
	}
	return out
}

// lineOptions draw a single dot per measurement, coloured by its own value, so the line is no filled bar.
var lineOptions = kittui.ChartOptions{Fill: kittui.ChartLine, Color: kittui.ChartColorValue}

// usageText is the value of a row, in the style of its warning level.
func (m *Model) usageText(r usageRow) string {
	switch pct := r.frac * 100; {
	case r.key == "":
		return r.text
	case pct >= usageFailAt:
		return m.styles.Render(kittui.StyleFail, r.text)
	case pct >= usageWarnAt:
		return m.styles.Render(kittui.StyleWarn, r.text)
	}
	return r.text
}
