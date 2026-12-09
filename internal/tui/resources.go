package tui

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/resourcealert"
)

// The page Alerts of Monitoring shows the thresholds, hold times and the disk forecast of the watch for scarce
// resources, as the host service keeps them. They are read from the host service without root and changed with
// `sudo qhost host resource-alert-settings set`, as the settings of the usage history are.

// pageResources is the System page of the settings of the watch for scarce resources.
const pageResources systemPage = "resources"

// ResourceAlerts reads the settings of the watch for scarce resources and the situations it reports from the host
// service. A HostProposals that also implements it makes the page Alerts show the settings, and a HostAlerts that
// does makes the Overview name the situations; HostChannel does both.
type ResourceAlerts interface {
	ResourceAlertSettings(ctx context.Context) (control.HostResourceAlertSettings, error)
	ResourceAlerts(ctx context.Context) (control.HostResourceAlertsResult, error)
}

// ResourceAlertSettings implements ResourceAlerts.
func (h *HostChannel) ResourceAlertSettings(ctx context.Context) (res control.HostResourceAlertSettings, err error) {
	err = client.Do(ctx, h.endpoint, client.CallTimeout, control.HostResourceAlertsSettingsCommand, nil, &res)
	return res, err
}

// ResourceAlerts implements ResourceAlerts.
func (h *HostChannel) ResourceAlerts(ctx context.Context) (res control.HostResourceAlertsResult, err error) {
	err = client.Do(ctx, h.endpoint, client.CallTimeout, control.HostResourceAlertsCommand, nil, &res)
	return res, err
}

// resourcePage is what the page holds. cur is the last read, nil until one worked. broken holds the message of the
// host service when the settings file cannot be used. editing is the row a form is open for.
type resourcePage struct {
	cur     *control.HostResourceAlertSettings
	broken  string
	err     error
	list    *kittui.List
	editing resourcealert.Kind
	reading bool
	gen     int
}

// resourceRows are the rows of the page in order: the four rules and the forecast.
var resourceRows = []resourcealert.Kind{resourcealert.KindDisk, resourcealert.KindInodes, resourcealert.KindMemory,
	resourcealert.KindLoad, resourcealert.KindForecast}

type resourcesMsg struct {
	gen    int
	set    control.HostResourceAlertSettings
	broken string
	err    error
}

// showResources reads the settings when the page opens and they are neither read nor being read.
func (m *Model) showResources() tea.Cmd {
	p := &m.sys.res
	if p.cur == nil && p.broken == "" && !p.reading {
		return m.readResources()
	}
	return nil
}

// readResources reads the settings off the event loop.
func (m *Model) readResources() tea.Cmd {
	p := &m.sys.res
	p.gen++
	p.reading = true
	gen, ctx := p.gen, m.ctx
	r, ok := m.hostProps.(ResourceAlerts)
	return func() tea.Msg {
		if !ok {
			return resourcesMsg{gen: gen, err: errors.New("no host service")}
		}
		set, err := r.ResourceAlertSettings(ctx)
		msg := resourcesMsg{gen: gen, set: set, err: err}
		var remote *control.Error
		if errors.As(err, &remote) {
			msg.broken = remote.Message
		}
		return msg
	}
}

func (msg resourcesMsg) applyTo(m *Model) {
	p := &m.sys.res
	if msg.gen != p.gen {
		return
	}
	p.reading, p.err, p.broken = false, msg.err, msg.broken
	if msg.err != nil {
		p.cur = nil
	} else {
		p.cur = &msg.set
	}
	m.fillResources()
}

// resourceName is the name of a row.
func (m *Model) resourceName(k resourcealert.Kind) string { return m.text.Lookup(resourceNames[k]) }

// fillResources builds the list from the settings read last, keeping cursor and search of the list before it.
func (m *Model) fillResources() {
	p, t := &m.sys.res, m.text
	l, err := kittui.NewList(kittui.ListSpec{Columns: []kittui.Column{
		{Title: textColResource}, {Title: textColResWarning, Right: true}, {Title: textColResCritical, Right: true},
		{Title: textColResHold, Right: true}}, Keys: listKeys(), Search: kittui.SearchByKey, Empty: textResEmpty}, m.keys.Page(onResources), t)
	if err == nil {
		var items []kittui.ListItem
		if p.cur != nil {
			for _, k := range resourceRows {
				items = append(items, kittui.ListItem{ID: kittui.ItemID(k), Cells: m.resourceCells(k, *p.cur)})
			}
		}
		err = refill(&p.list, l, items)
	}
	if err != nil {
		m.failure = t.Lookup(kittui.TextError, err.Error())
	}
}

// resourceCells are the cells of a row: its name, the two thresholds and the hold time.
func (m *Model) resourceCells(k resourcealert.Kind, s control.HostResourceAlertSettings) []string {
	none := m.text.Lookup(textNoValue)
	if k == resourcealert.KindForecast {
		if !s.Forecast.Enabled {
			return []string{m.resourceName(k), m.text.Lookup(textHistOff), none, none}
		}
		return []string{m.resourceName(k), m.text.Lookup(textResDays, s.Forecast.HorizonDays), none, none}
	}
	r := resourceRule(k, s)
	unit := " %"
	if k == resourcealert.KindLoad {
		unit = "x"
	}
	return []string{m.resourceName(k), formatThreshold(r.Warning) + unit, formatThreshold(r.Critical) + unit, formatHold(r.DurationSeconds)}
}

func resourceRule(k resourcealert.Kind, s control.HostResourceAlertSettings) resourcealert.Rule {
	switch k {
	case resourcealert.KindDisk:
		return s.Disk
	case resourcealert.KindInodes:
		return s.Inodes
	case resourcealert.KindMemory:
		return s.Memory
	}
	return s.Load
}

func formatThreshold(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// formatHold is a hold time as the flags of qhost take it: 5m, 1h30m, 10s, 0s.
func formatHold(seconds int) string {
	s := (time.Duration(seconds) * time.Second).String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}
