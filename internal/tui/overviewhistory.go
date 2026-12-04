package tui

import (
	"context"
	"math"
	"time"

	tea "charm.land/bubbletea/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// UsageHistory reads the stored history of the load, the last hour at one point per minute. A HostUsage that
// also implements it makes the overview draw a line beside each bar; HostChannel does.
type UsageHistory interface {
	UsageHistory(ctx context.Context) (control.HostUsageHistoryResult, error)
}

// UsageHistory implements UsageHistory.
func (h *HostChannel) UsageHistory(ctx context.Context) (res control.HostUsageHistoryResult, err error) {
	args := control.HostUsageHistoryArgs{Resolution: "minute"}
	err = client.Do(ctx, h.endpoint, client.CallTimeout, control.HostUsageHistoryCommand, args, &res)
	return res, err
}

// metricFilesystem is the metric of the history that has one series per mount.
const metricFilesystem = "filesystem_used_bytes"

// The longest line, in minutes, and the width in cells below which a line is not drawn.
const (
	sparkMinutes  = 60
	sparkMinWidth = 8
)

// sparkCells is the width of a line that spans sparkMinutes: Unicode draws two minutes per cell, ASCII one.
func sparkCells(c kittui.CharsetMode) int {
	if c == kittui.CharsetUnicode {
		return (sparkMinutes + 1) / 2
	}
	return sparkMinutes
}

// spark is the series of one value, one mean per minute. first is the minute (unix time over 60) of vals[0];
// a minute without a value holds NaN. n counts the measurements in the last minute, which is still open.
type spark struct {
	first int64
	vals  []float64
	n     int
}

func (s *spark) add(minute int64, v float64) {
	last := s.first + int64(len(s.vals)) - 1
	switch {
	case len(s.vals) == 0:
		s.first, s.vals, s.n = minute, []float64{v}, 1
	case minute == last:
		i := len(s.vals) - 1
		s.vals[i] = (s.vals[i]*float64(s.n) + v) / float64(s.n+1)
		s.n++
	case minute > last:
		for ; last+1 < minute; last++ {
			s.vals = append(s.vals, math.NaN())
		}
		s.vals, s.n = append(s.vals, v), 1
	}
	if drop := len(s.vals) - sparkMinutes; drop > 0 {
		s.vals, s.first = s.vals[drop:], s.first+int64(drop)
	}
}

// lineState holds the lines beside the bars of one visit of the overview.
type lineState struct {
	visit  int  // separates the answer of an earlier visit
	off    bool // the history is off, unreadable or not offered
	series map[string]*spark
}

// lineKey names a value in the lines; it is the metric of the history, with the mount for a file system.
func lineKey(metric, mount string) string {
	if mount == "" {
		return metric
	}
	return metric + "\x00" + mount
}

func (l *lineState) put(key string, minute int64, v float64) {
	if l.series == nil {
		l.series = map[string]*spark{}
	}
	s := l.series[key]
	if s == nil {
		s = &spark{}
		l.series[key] = s
	}
	s.add(minute, v)
}

// record adds a measurement of the stream to the minute it was taken in.
func (l *lineState) record(r control.HostUsageResult, now time.Time) {
	minute := now.Unix() / 60
	if r.CPUPercent != nil {
		l.put(lineKey("cpu_percent", ""), minute, *r.CPUPercent)
	}
	if r.Load != nil {
		l.put(lineKey("load_one", ""), minute, r.Load.One)
	}
	if r.Memory != nil {
		l.put(lineKey("memory_used_bytes", ""), minute, float64(r.Memory.UsedBytes))
	}
	if r.Swap != nil {
		l.put(lineKey("swap_used_bytes", ""), minute, float64(r.Swap.UsedBytes))
	}
	for _, fs := range r.Filesystems {
		l.put(lineKey(metricFilesystem, fs.Mount), minute, float64(fs.UsedBytes))
	}
}

// histMsg is the answer of the one read of the history in the visit.
type histMsg struct {
	visit int
	res   control.HostUsageHistoryResult
	err   error
}

// readLines asks for the history once per visit. Refreshes and reloads never come here.
func (m *Model) readLines() tea.Cmd {
	l := &m.ov.usage.lines
	src, ok := m.usageSrc.(UsageHistory)
	if !ok {
		l.off = true
		return nil
	}
	ctx, visit := m.ctx, l.visit
	return func() tea.Msg {
		res, err := src.UsageHistory(ctx)
		return histMsg{visit: visit, res: res, err: err}
	}
}

func (msg histMsg) step(m *Model) tea.Cmd {
	u := &m.ov.usage
	if msg.visit != u.lines.visit || !u.shown {
		return nil
	}
	if msg.err != nil {
		u.lines.off = true
		return nil
	}
	for _, s := range msg.res.Series {
		key := lineKey(s.Metric, s.Mount)
		old := u.lines.series[key]
		delete(u.lines.series, key)
		for _, p := range s.Points {
			if p.Mean != nil {
				u.lines.put(key, p.Time/60, *p.Mean)
			}
		}
		// What the stream measured before the answer came follows the history.
		if old != nil {
			for i, v := range old.vals {
				if !math.IsNaN(v) {
					u.lines.put(key, old.first+int64(i), v)
				}
			}
		}
	}
	return nil
}
