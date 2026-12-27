package tui

import (
	"fmt"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
	"math"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/hostusage"
)

// usageChartMin is the least height of a chart in rows.
const usageChartMin = 3

var usageNames = map[string]kittui.TextID{hostusage.CPU: textUsageCPU, metricLoad: textUsageLoad,
	hostusage.Memory: textUsageMemory, hostusage.Swap: textUsageSwap, hostusage.Disk: textUsageDisk,
	hostusage.GPU: textUsageGPU, hostusage.Network: textUsageNetwork}

type usageChip struct{ item, label string }

// usagePanel is one chart: its series, its name and how a value of it reads; hi is the top of its scale, zero for
// the highest value shown.
type usagePanel struct {
	key, name string
	hi        float64
	format    func(float64) string
}

// usageView draws the page: the values and periods as chips, a hint where the history is missing and a chart per
// series of the chosen value. Charts that do not fit scroll.
func (m *Model) usageView(width, height int) string {
	var cards []tuiparts.Card
	if p := &m.sys.use; p.period().span != 0 && !liveOnly(p.shownMetric()) && !m.historyHint() && p.err != nil {
		c := m.pageCard("usage.history", kittui.NoticeWarning, textCardUsage, m.text.Lookup(textUsageHistoryUnread))
		c.Button = reloadButton()
		cards = []tuiparts.Card{c}
	}
	return m.cardsOver(nil, cards, width, height, func(height int) string { return m.usageBody(width, height) })
}

func (m *Model) usageBody(width, height int) string {
	p := &m.sys.use
	metric := p.shownMetric()
	var lines []string
	var targets []kittui.Target
	chips := func(list []usageChip, active string) {
		line, ts := m.chipLine(list, active, width, len(lines))
		lines, targets = append(lines, line), append(targets, ts...)
	}
	var values []usageChip
	for _, id := range usageMetrics {
		values = append(values, usageChip{"metric:" + id, m.text.Lookup(usageNames[id])})
	}
	chips(values, "metric:"+metric)
	if liveOnly(metric) {
		lines = append(lines, m.line(detailIndent, kittui.StyleHint, m.text.Lookup(textUsageLiveOnly), width))
	} else {
		var periods []usageChip
		for _, u := range usagePeriods {
			periods = append(periods, usageChip{"period:" + string(u.title), m.text.Lookup(u.title)})
		}
		chips(periods, "period:"+string(p.period().title))
		if note, style := m.usageNote(); note != "" {
			if m.historyHint() {
				targets = append(targets, kittui.Target{Rect: kittui.Rect{X: detailIndent, Y: len(lines), Width: max(width-detailIndent, 1), Height: 1}, Item: "history",
					Tip: m.keyTip(textTipHistory, actEnter)})
			}
			lines = append(lines, m.line(detailIndent, style, note, width))
		}
	}
	lines = append(lines, "")
	// The chips stay where they are; the wheel scrolls the charts from anywhere on the page.
	area := m.scrollArea(&p.view)
	rows := max(height-len(lines), 0)
	m.parts = append(m.parts, mousePart{rect: kittui.Rect{Width: width, Height: height}, targets: targets, click: m.usageClick, scroll: area.Wheel})
	if rows > 0 {
		body := m.usagePanels(metric, area.ContentWidth(width), rows)
		lines = append(lines, m.scrollPart(area, body, nil, width, rows, len(lines)))
	}
	return strings.Join(lines[:min(len(lines), height)], "\n")
}

// usageNote is the line about the history of the period shown, empty when the chart shows it or live is chosen.
func (m *Model) usageNote() (string, kittui.TextStyle) {
	p := &m.sys.use
	switch {
	case p.period().span == 0:
		return "", kittui.StyleHint
	case m.historyHint():
		return m.text.Lookup(textUsageHistoryOff), kittui.StyleText
	case p.err != nil:
		return "", kittui.StyleHint
	case p.res == nil:
		return m.text.Lookup(textUsageHistoryReading), kittui.StyleHint
	}
	return "", kittui.StyleHint
}

// chipLine draws chips side by side, the active one in brackets so it reads without colour too.
func (m *Model) chipLine(chips []usageChip, active string, width, y int) (string, []kittui.Target) {
	var b strings.Builder
	var targets []kittui.Target
	x := 1
	b.WriteString(" ")
	for _, c := range chips {
		text := " " + c.label + " "
		if c.item == active {
			text = m.styles.Render(kittui.StyleActive, "["+c.label+"]")
		}
		w := lipgloss.Width(text)
		if x+w <= width {
			targets = append(targets, kittui.Target{Rect: kittui.Rect{X: x, Y: y, Width: w, Height: 1}, Item: c.item})
		}
		b.WriteString(text)
		x += w
	}
	return kittui.Clip(b.String(), width), targets
}

// usagePanels are the lines of the charts of metric, sized to share room rows.
func (m *Model) usagePanels(metric string, width, room int) []string {
	panels := m.panelsOf(metric)
	if len(panels) == 0 {
		return []string{m.line(detailIndent, kittui.StyleHint, m.text.Lookup(usageEmpty(metric)), width)}
	}
	// Each panel is a title, the chart, an axis and a blank line.
	rows := max(room/len(panels)-3, usageChartMin)
	var lines []string
	for _, panel := range panels {
		lines = append(lines, m.usagePanelLines(panel, width, rows)...)
	}
	return lines
}

func usageEmpty(metric string) kittui.TextID {
	switch metric {
	case hostusage.Swap:
		return textUsageNoSwap
	case hostusage.GPU:
		return textUsageNoGPU
	}
	return textUsageNoValues
}

func percentText(v float64) string { return fmt.Sprintf("%.0f %%", v) }
func loadText(v float64) string    { return fmt.Sprintf("%.2f", v) }
func bytesText(v float64) string   { return humanSize(int64(v)) }
func rateText(v float64) string    { return humanSize(int64(v)) + "/s" }

// panelsOf are the charts of metric; none where the host has no such value.
func (m *Model) panelsOf(metric string) []usagePanel {
	p, name := &m.sys.use, m.text.Lookup(usageNames[metric])
	last := p.latest()
	switch metric {
	case hostusage.CPU:
		return []usagePanel{{key: "cpu", name: name, hi: 100, format: percentText}}
	case metricLoad:
		return []usagePanel{{key: metricLoad, name: name, format: loadText}}
	case hostusage.Memory:
		return []usagePanel{{key: "memory", name: name, hi: last.totals["memory"], format: bytesText}}
	case hostusage.Swap:
		if len(p.live) > 0 && last.totals["swap"] == 0 {
			return nil
		}
		return []usagePanel{{key: "swap", name: name, hi: last.totals["swap"], format: bytesText}}
	case hostusage.Disk:
		var out []usagePanel
		for _, mount := range p.seriesNames(seriesDisk) {
			key := seriesDisk + mount
			total := last.totals[key]
			if p.res != nil {
				if s, ok := historySeries(p.res, key); ok && total == 0 {
					total = float64(s.TotalBytes)
				}
			}
			out = append(out, usagePanel{key: key, name: kittui.Escape(mount), hi: total, format: bytesText})
		}
		return out
	case hostusage.GPU:
		var out []usagePanel
		for _, gpu := range p.seriesNames(seriesGPU) {
			out = append(out, usagePanel{key: seriesGPU + gpu, name: kittui.Escape(gpu), hi: 100, format: percentText})
		}
		return out
	}
	return []usagePanel{{key: seriesReceived, name: m.text.Lookup(textUsageReceived), format: rateText},
		{key: seriesSent, name: m.text.Lookup(textUsageSent), format: rateText}}
}

func (m *Model) usagePanelLines(panel usagePanel, width, rows int) []string {
	p := &m.sys.use
	chart := max(width-2*detailIndent, 1)
	columns := chart
	if m.charset == kittui.CharsetUnicode {
		columns *= 2
	}
	span := time.Duration(columns) * liveLoadEvery
	var curve usageCurve
	history := p.res != nil && p.period().span > 0 && !liveOnly(p.shownMetric())
	if history {
		curve, span = historyCurve(p.res, panel.key, columns), p.res.To.Sub(p.res.From)
	} else {
		curve = liveCurve(p.live, panel.key, columns)
	}
	hi := panel.hi
	if hi <= 0 {
		hi = math.Max(curve.peak, 1)
		if panel.key == metricLoad {
			hi = math.Max(hi, float64(p.latest().cores))
		}
		if math.IsNaN(hi) {
			hi = 1
		}
	}
	lines := []string{m.line(detailIndent, kittui.StyleActive, m.usageTitle(panel, curve), width)}
	for _, l := range m.styles.Chart(curve.values, 0, hi, chart, rows, kittui.ChartOptions{}) {
		lines = append(lines, strings.Repeat(" ", detailIndent)+l)
	}
	from, to := "-"+spanText(span), m.text.Lookup(textUsageNow)
	axis := from + strings.Repeat(" ", max(chart-lipgloss.Width(from)-lipgloss.Width(to), 1)) + to
	return append(lines, m.line(detailIndent, kittui.StyleHint, axis, width), "")
}

// usageTitle names the chart with its newest live value and the highest value shown.
func (m *Model) usageTitle(panel usagePanel, curve usageCurve) string {
	title := panel.name
	last := m.sys.use.latest()
	if v, ok := last.values[panel.key]; ok {
		title += "  " + panel.format(v)
		if total := last.totals[panel.key]; total > 0 {
			title += " / " + bytesText(total) + "  " + percentText(v/total*100)
		}
	}
	if !math.IsNaN(curve.peak) {
		title += "   " + m.text.Lookup(textUsagePeak, panel.format(curve.peak))
	}
	return title
}

// spanText is a duration in its largest whole unit.
func spanText(d time.Duration) string {
	switch {
	case d >= 48*time.Hour:
		return fmt.Sprintf("%d d", int(d.Round(time.Hour).Hours())/24)
	case d >= time.Hour:
		return fmt.Sprintf("%d h", int(d.Round(time.Hour).Hours()))
	}
	return fmt.Sprintf("%d min", int(d.Round(time.Minute).Minutes()))
}
