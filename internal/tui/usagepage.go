package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/hostusage"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The page Usage of Monitoring draws the load of the host: the live readings of the usage line, and, for the values
// the host service stores, their history.

// pageUsage is the System page of the load of the host, the first page of Monitoring.
const pageUsage systemPage = "usage"

// actOpenUsage is the click on a value of the usage line; it has no key, the tab of the page is the way there.
const actOpenUsage kittui.ActionID = "openusage"

// metricLoad is the one value the page shows that the usage line does not: the stored history has it.
const metricLoad = "load"

// usageMetrics are the values of the page in the order of their chips; all but metricLoad are IDs of the usage line.
var usageMetrics = []string{hostusage.CPU, metricLoad, hostusage.Memory, hostusage.Swap, hostusage.Disk, hostusage.GPU, hostusage.Network}

type usagePeriod struct {
	title kittui.TextID
	span  time.Duration // zero is live
}

var usagePeriods = []usagePeriod{{textUsagePeriodLive, 0}, {textUsagePeriodHour, time.Hour},
	{textUsagePeriodDay, 24 * time.Hour}, {textUsagePeriodWeek, 7 * 24 * time.Hour}}

// usagePeriodDefault is the period the page opens on: the last hour.
const usagePeriodDefault = 1

// UsageHistory reads the stored history of the load from the host service. A HostProposals that also implements it
// makes the page Usage show it; HostChannel does.
type UsageHistory interface {
	UsageHistory(ctx context.Context, args control.HostUsageHistoryArgs) (control.HostUsageHistoryResult, error)
}

// UsageHistory implements UsageHistory.
func (h *HostChannel) UsageHistory(ctx context.Context, args control.HostUsageHistoryArgs) (res control.HostUsageHistoryResult, err error) {
	err = client.Do(ctx, h.endpoint, client.CallTimeout, control.HostUsageHistoryCommand, args, &res)
	return res, err
}

// usagePage is what the page holds. step counts the periods from the default one. res is the history of the period
// shown, nil until read; err is why it could not be read. gen separates the answer of a read that was overtaken.
type usagePage struct {
	metric  string
	step    int
	res     *control.HostUsageHistoryResult
	err     error
	reading bool
	gen     int
	live    []usageReading
	top     int // the first line shown of the charts
	rows    int // the lines the charts have room for
	total   int
}

func (p *usagePage) shownMetric() string {
	if p.metric == "" {
		return hostusage.CPU
	}
	return p.metric
}

func (p *usagePage) period() usagePeriod {
	return usagePeriods[(p.step+usagePeriodDefault)%len(usagePeriods)]
}

// liveOnly tells that the host stores no history of the metric.
func liveOnly(metric string) bool { return metric == hostusage.GPU || metric == hostusage.Network }

func (m *Model) usagePageShown() bool { return m.area == areaSystem && m.sys.page == pageUsage }

// historyOff tells that the last read was refused because the history is off or cannot be used.
func (p *usagePage) historyOff() bool {
	var remote *control.Error
	return errors.As(p.err, &remote) && remote.Code == control.CodeNoHistory
}

// historyHint tells that the page shows the hint that leads to the setting of the history.
func (m *Model) historyHint() bool {
	p := &m.sys.use
	return p.period().span > 0 && !liveOnly(p.shownMetric()) && p.historyOff()
}

type usageHistoryMsg struct {
	gen  int
	span time.Duration
	res  control.HostUsageHistoryResult
	err  error
}

// readUsageHistory reads the history of the period shown off the event loop; live reads none.
func (m *Model) readUsageHistory() tea.Cmd {
	p := &m.sys.use
	p.gen++
	span := p.period().span
	if span == 0 {
		p.res, p.err, p.reading = nil, nil, false
		return nil
	}
	p.reading = true
	gen, ctx, now := p.gen, m.ctx, m.now()
	h, ok := m.hostProps.(UsageHistory)
	args := control.HostUsageHistoryArgs{From: now.Add(-span).UTC().Format(time.RFC3339), To: now.UTC().Format(time.RFC3339)}
	return func() tea.Msg {
		if !ok {
			return usageHistoryMsg{gen: gen, span: span, err: errors.New("no host service")}
		}
		res, err := h.UsageHistory(ctx, args)
		return usageHistoryMsg{gen: gen, span: span, res: res, err: err}
	}
}

func (msg usageHistoryMsg) applyTo(m *Model) {
	p := &m.sys.use
	if msg.gen != p.gen || !m.usagePageShown() || msg.span != p.period().span {
		return
	}
	p.reading, p.err, p.res = false, msg.err, nil
	if msg.err == nil {
		p.res = &msg.res
	}
}

// usagePageTick reads the history again with the periodic refresh while the page shows one.
func (m *Model) usagePageTick() tea.Cmd {
	if !m.usagePageShown() || m.sys.use.reading {
		return nil
	}
	return m.readUsageHistory()
}

func (m *Model) stepUsagePeriod() tea.Cmd {
	m.sys.use.step++
	return m.showUsagePeriod()
}

// showUsagePeriod forgets the history of the period shown before and reads that of the chosen one.
func (m *Model) showUsagePeriod() tea.Cmd {
	p := &m.sys.use
	p.res, p.err, p.top = nil, nil, 0
	return m.readUsageHistory()
}

func (m *Model) showUsageMetric(metric string) {
	m.sys.use.metric, m.sys.use.top = metric, 0
}

func (m *Model) stepUsageMetric(by int) {
	i := slices.Index(usageMetrics, m.sys.use.shownMetric())
	m.showUsageMetric(usageMetrics[(i+by+len(usageMetrics))%len(usageMetrics)])
}

// usageTyped takes the keys that move on the page; up at the first line is left to the navigation.
func (m *Model) usageTyped(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	p := &m.sys.use
	id, ok := m.pageKeys().Match(msg, kittui.InputNavigation)
	switch {
	case !ok:
		return nil, false
	case id == actLeft:
		m.stepUsageMetric(-1)
	case id == actRight:
		m.stepUsageMetric(1)
	case id == actEnter && m.historyHint():
		return m.openHistorySetting(), true
	case id == actUp && p.top == 0:
		return nil, false
	case id == actUp, id == actDown, id == actPageUp, id == actPageDown, id == actFirst, id == actLast:
		p.top = scrolled(p.top, p.total, p.rows, id)
	default:
		return nil, false
	}
	return nil, true
}

func (m *Model) usageAction(id kittui.ActionID) func() tea.Cmd {
	if id == actStatsPeriod && !liveOnly(m.sys.use.shownMetric()) {
		return m.stepUsagePeriod
	}
	return nil
}

// usageButtons are the actions of the page.
func (m *Model) usageButtons() []kittui.Hint {
	var out []kittui.Hint
	if !liveOnly(m.sys.use.shownMetric()) {
		out = append(out, pageButton(actStatsPeriod, textKeyStatsPeriod))
	}
	if m.historyHint() {
		out = append(out, pageButton(actEnter, textKeyHistorySetting))
	}
	return out
}

// usageFooter is the key line of the page; on the sub-tab line the arrows step the pages instead.
func (m *Model) usageFooter(own, common []kittui.Hint) []kittui.Hint {
	if m.focus() == kittui.ZoneRows {
		own = append(own, kittui.Hint{Action: actLeft, Label: textKeyPrevValue, Priority: 3},
			kittui.Hint{Action: actRight, Label: textKeyNextValue, Priority: 3})
	}
	return append(own, common...)
}

// openHistorySetting shows Settings > Host, which holds the setting of the history, or General while the host
// service has not answered and there is no such page.
func (m *Model) openHistorySetting() tea.Cmd {
	page := pageHost
	if m.pageHidden(page) {
		page = pageGeneral
	}
	return m.showTab(areaPlatform, kittui.TabID(page), false)
}

// usageBarAction is what a click on a value of the usage line triggers; none where Monitoring is hidden.
func (m *Model) usageBarAction() kittui.ActionID {
	if slices.ContainsFunc(m.shownAreas(), func(a kittui.Area) bool { return a.ID == areaMonitoring }) {
		return actOpenUsage
	}
	return ""
}

// openUsagePage shows the page with the value of the usage line that was clicked.
func (m *Model) openUsagePage(metric string) tea.Cmd {
	m.sel.Clear()
	m.showUsageMetric(metric)
	return m.showTab(areaMonitoring, kittui.TabID(pageUsage), false)
}

// usageClick is a click on a chip of the page or on the hint to the setting of the history.
func (m *Model) usageClick(res kittui.MouseResult) tea.Cmd {
	m.setZone(kittui.ZoneRows)
	kind, value, _ := strings.Cut(res.Item, ":")
	switch kind {
	case "metric":
		m.showUsageMetric(value)
	case "period":
		if i := slices.IndexFunc(usagePeriods, func(u usagePeriod) bool { return string(u.title) == value }); i >= 0 {
			m.sys.use.step = (i - usagePeriodDefault + len(usagePeriods)) % len(usagePeriods)
			return m.showUsagePeriod()
		}
	case "history":
		return m.openHistorySetting()
	}
	return nil
}
