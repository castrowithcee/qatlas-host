package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/displayname"
)

// areaControl lists the hosts this host is coupled to as a control station, with the result of the latest query of
// the host service. It appears only while the purpose area control is on, between Deployment and Platform. The list
// only reads: the host service asks the hosts, a reload here asks them at once. The view of a host that gave this
// station the role propose also sends proposals and lists them (see controlproposals.go); nothing changes on that
// host until an administrator there applies one.
const areaControl kittui.AreaID = "control"

// HostsReader reads the coupled hosts from the host service; refresh asks the hosts now and waits for their answers.
type HostsReader interface {
	ControlHosts(ctx context.Context, refresh bool) (control.HostsResult, error)
}

func (h *HostChannel) ControlHosts(ctx context.Context, refresh bool) (res control.HostsResult, err error) {
	timeout := client.CallTimeout
	if refresh {
		timeout = control.HostsTimeout
	}
	err = client.Do(ctx, h.endpoint, timeout, control.HostsCommand, control.HostsArgs{Refresh: refresh}, &res)
	return res, err
}

// errNoHostsReader is the failure of an interface that was given no way to reach the host service.
var errNoHostsReader = errors.New("no host channel")

// controlState is what the area holds. areaSrc reads the choice of the purpose area; nil keeps the area hidden.
type controlState struct {
	areaSrc func() bool
	on      bool
	list    *kittui.List
	byID    map[kittui.ItemID]control.HostEntry
	entries []control.HostEntry // as read, to fill the list again after a change of language
	read    bool
	reading bool
	refresh bool // the read under way asks the hosts now
	err     error
	// open is the host whose view is shown, scrolled to top; total and rows are set by the drawing.
	open             bool
	openID           kittui.ItemID
	top, total, rows int
	props            ctlProps
	grp              ctlGroupWork
	route            string // the host the open route form is about
}

// controlHostsMsg carries a read of the hosts.
type controlHostsMsg struct {
	res control.HostsResult
	err error
}

func newHostList(keys *kittui.Keymap, text kittui.Translator) (*kittui.List, error) {
	tone := func(cell string) kittui.TextStyle {
		switch {
		case strings.HasPrefix(cell, text.Lookup(textCtlUnreachable)):
			return kittui.StyleFail
		case cell == text.Lookup(textCtlReachable):
			return kittui.StyleOK
		}
		return kittui.StyleWarn
	}
	l, err := kittui.NewList(kittui.ListSpec{Columns: []kittui.Column{
		{Title: textColCtlHost}, {Title: textColCtlState, Tone: tone},
		{Title: textColCtlKeySwap, Tone: func(cell string) kittui.TextStyle {
			if cell == text.Lookup(textCtlSwapOpen) {
				return kittui.StyleWarn
			}
			return kittui.StyleText
		}}, {Title: textColCtlFailing, Optional: true, Right: true, Tone: failingTone(text)}, {Title: textColCtlVersion, Optional: true},
		{Title: textColCtlCPU, Optional: true, Right: true}, {Title: textColCtlMemory, Optional: true, Right: true},
		{Title: textColCtlDisk, Optional: true, Right: true}, {Title: textColCtlChecked, Optional: true}, {Title: textColCtlRoute, Optional: true},
		{Title: textColCtlAlerts, Optional: true, Right: true}, {Title: textColCtlBackup, Optional: true, Dimmed: true, Tone: readingTone(text)},
		{Title: textColCtlUpdates, Optional: true, Dimmed: true, Flex: true, Tone: readingTone(text)}},
		Keys: listKeys(), Search: kittui.SearchByKey, Empty: textNoValue, NoGroup: textCtlNoGroup}, keys, text)
	if err == nil {
		l.SetFocused(true)
	}
	return l, err
}

// readControlArea reads the choice of the purpose area again.
func (m *Model) readControlArea() {
	if m.ctl.areaSrc != nil {
		m.ctl.on = m.ctl.areaSrc()
	}
}

// readHosts reads the hosts off the event loop. A read under way is not started twice; refresh asks the hosts.
func (m *Model) readHosts(refresh bool) tea.Cmd {
	c := &m.ctl
	if c.reading {
		return nil
	}
	if m.hosts == nil {
		c.read, c.err = true, errNoHostsReader
		return nil
	}
	c.reading, c.refresh = true, refresh
	h, ctx := m.hosts, m.ctx
	return func() tea.Msg {
		res, err := h.ControlHosts(ctx, refresh)
		return controlHostsMsg{res, err}
	}
}

// applyTo takes a read; a failed read keeps the hosts read before. An area that was switched off leaves the screen.
func (msg controlHostsMsg) applyTo(m *Model) {
	c := &m.ctl
	c.reading, c.refresh, c.read, c.err = false, false, true, msg.err
	if msg.err != nil {
		return
	}
	c.on = msg.res.AreaOn
	if m.areaHidden(m.area) {
		m.area, m.ov.from = areaOverview, ""
		return
	}
	m.fillHosts(msg.res.Hosts)
}

// refillHosts builds the list anew, after a change of language, and sets the rows from what was read.
func (m *Model) refillHosts() {
	l, err := newHostList(m.keys.Page(string(areaControl)+"/"+string(areaControl)), m.text)
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return
	}
	mem := remember(m.ctl.list)
	m.ctl.list = l
	if m.ctl.entries != nil {
		m.fillHosts(m.ctl.entries)
		mem.restore(l)
	}
}

// controlPosition is the counter of the list shown, empty elsewhere.
func (m *Model) controlPosition() string {
	if m.area != areaControl || m.ctl.open {
		return ""
	}
	return m.ctl.list.Position()
}

// controlInput is the input focus of the area: a list takes text while it searches.
func (m *Model) controlInput() kittui.InputFocus {
	if m.ctl.open {
		return kittui.InputNavigation
	}
	return m.ctl.list.Input()
}

// showControl reads the hosts when the area opens.
func (m *Model) showControl() tea.Cmd { return m.readHosts(false) }

// controlWord is the state of a host in the words of the list; an unreachable host names its cause in short.
func (m *Model) controlWord(h control.HostEntry) string {
	t := m.text
	switch h.State {
	case control.HostReachable:
		return t.Lookup(textCtlReachable)
	case control.HostUnreachable:
		short, _, _ := controlReason(h.Reason)
		return t.Lookup(textCtlUnreachable) + ": " + t.Lookup(short)
	}
	return t.Lookup(textCtlNotChecked)
}

// controlReason is the short cause, the explanation and the next step of a reason of the host service.
func controlReason(reason string) (short, why, next kittui.TextID) {
	switch reason {
	case "no-connection":
		return textCtlShortNoConn, textCtlWhyNoConn, textCtlNextNoConn
	case "host-key":
		return textCtlShortHostKey, textCtlWhyHostKey, textCtlNextHostKey
	case "rejected":
		return textCtlShortReject, textCtlWhyReject, textCtlNextReject
	case "invalid-answer":
		return textCtlShortInvalid, textCtlWhyInvalid, textCtlNextInvalid
	case "timeout":
		return textCtlShortTimeout, textCtlWhyTimeout, textCtlNextTimeout
	case control.CodeRelayMissing:
		return textCtlShortRelayMissing, textCtlWhyRelayMissing, textCtlNextRelayMissing
	case control.CodeRelayDenied:
		return textCtlShortRelayDenied, textCtlWhyRelayDenied, textCtlNextRelayDenied
	case control.CodeRelayNotFound:
		return textCtlShortRelayNotFound, textCtlWhyRelayNotFound, textCtlNextRelayNotFound
	case control.CodeRelayUnreachable:
		return textCtlShortRelayDown, textCtlWhyRelayDown, textCtlNextRelayDown
	}
	return textCtlShortOther, textCtlWhyOther, textCtlNextTimeout
}

func (m *Model) controlChecked(h control.HostEntry) string {
	if h.CheckedAt == nil {
		return m.text.Lookup(textCtlNever)
	}
	return h.CheckedAt.In(m.loc).Format("2006-01-02 15:04:05")
}

// controlHostLabel is how a host is called in the list and in its view: the display name it gave itself with the
// name this station knows it by beside it, or that name alone when the host gave none or both are the same. The
// display name is content of another host, already checked when it was received, and is escaped again here.
func controlHostLabel(h control.HostEntry) string {
	if h.DisplayName == "" || h.DisplayName == h.Name {
		return kittui.Escape(h.Name)
	}
	return displayname.Label(kittui.Escape(h.DisplayName), kittui.Escape(h.Name))
}

// fillHosts sets the rows of the list. Every text comes from another host, already cleaned by the host service, and
// is escaped again before it is drawn.
func (m *Model) fillHosts(hosts []control.HostEntry) {
	c, t := &m.ctl, m.text
	c.byID, c.entries = map[kittui.ItemID]control.HostEntry{}, hosts
	names := make([]string, len(hosts))
	for i, h := range hosts {
		names[i] = h.Name
	}
	none, na := t.Lookup(textNoValue), t.Lookup(textCtlNotAvail)
	items := make([]kittui.ListItem, len(hosts))
	grouped := false
	for i, id := range uniqueIDs(names) {
		h := hosts[i]
		version, cpu, mem, disk := none, none, none, none
		if h.Version.Available {
			version = kittui.Escape(h.Version.Value)
		}
		if h.Usage.Available {
			cpu, mem, disk = usedShares(h.Usage.Value, none)
		}
		alerts := na
		if h.Alerts.Available {
			alerts = fmt.Sprint(len(h.Alerts.Value))
		}
		swap := none
		if h.KeySwapOpen {
			swap = t.Lookup(textCtlSwapOpen)
		}
		grouped = grouped || h.Group != ""
		items[i] = kittui.ListItem{ID: id, Group: h.Group, SearchText: h.Group, Cells: []string{controlHostLabel(h), m.controlWord(h), swap, m.failingCell(h), version, cpu, mem, disk, m.controlChecked(h), m.wayWord(h.Route), alerts, m.backupCell(h), m.updatesCell(h)}}
		c.byID[id] = h
	}
	if err := c.list.SetItems(items); err != nil {
		m.failure = t.Lookup(kittui.TextError, err.Error())
	}
	c.list.SetGrouped(grouped) // flat while no host has a group
}

// controlError is the sentence of a failed read.
func (m *Model) controlError(err error) string {
	t := m.text
	var remote *control.Error
	switch {
	case errors.Is(err, errNoHostsReader):
		return t.Lookup(textCtlNoChannel)
	case errors.Is(err, client.ErrNotRunning):
		return t.Lookup(textLogNotRunning)
	case errors.Is(err, client.ErrNoAccess),
		errors.As(err, &remote) && (remote.Code == control.CodeNotAdmin || remote.Code == control.CodeNoAccess):
		return t.Lookup(textLogNoAccess)
	case errors.As(err, &remote):
		return t.Lookup(textCtlFailed, remote.Message)
	}
	return t.Lookup(textCtlFailed, err.Error())
}

// controlView draws the list of the hosts, or the view of the host opened from it.
func (m *Model) controlView(width, height int) string {
	m.scrollNote = ""
	c, t := &m.ctl, m.text
	if c.open {
		return m.controlHostView(width, height)
	}
	var head []string
	switch {
	case c.err != nil && len(c.byID) == 0:
		lines := m.wrapped(detailMargin, kittui.StyleFail, m.controlError(c.err), width)
		return strings.Join(lines[:min(len(lines), height)], "\n")
	case !c.read:
		return m.line(detailMargin, kittui.StyleHint, t.Lookup(textCtlReading), width)
	case c.err != nil:
		head = m.wrapped(detailMargin, kittui.StyleFail, m.controlError(c.err)+" "+t.Lookup(textCtlStale), width)
	case c.refresh:
		head = m.wrapped(detailMargin, kittui.StyleWarn, t.Lookup(textCtlAsking), width)
	}
	for _, h := range c.entries {
		if h.KeySwapOpen {
			head = append(head, m.wrapped(detailMargin, kittui.StyleWarn, t.Lookup(textCtlSwapList), width)...)
			break
		}
	}
	if len(head) > 0 {
		head = append(head, "")
	}
	note := append([]string{""}, m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textCtlBackground), width)...)
	if len(c.byID) == 0 {
		lines := append(append(head, m.wrapped(detailMargin, kittui.StyleText, t.Lookup(textCtlEmpty), width)...), note...)
		return strings.Join(lines[:min(len(lines), height)], "\n")
	}
	if height-len(head)-len(note) < minListRows {
		note = nil
	}
	rows := max(height-len(head)-len(note), 1)
	return strings.Join(append(append(head, m.listView(c.list, width, rows, len(head))), note...), "\n")
}

// selectedHost is the host under the cursor.
func (m *Model) selectedHost() (control.HostEntry, bool) {
	id, ok := m.ctl.list.Selected()
	h, found := m.ctl.byID[id]
	return h, ok && found
}

// openHost shows the view of the host id of the list.
func (m *Model) openHost(id kittui.ItemID) tea.Cmd {
	if _, ok := m.ctl.byID[id]; ok {
		m.ctl.open, m.ctl.openID, m.ctl.top = true, id, 0
		return m.startProposals()
	}
	return nil
}

// closeHost leaves the view; the proposals read for it are dropped, and so is any answer still on its way.
func (m *Model) closeHost() {
	m.ctl.open, m.ctl.openID, m.ctl.top = false, "", 0
	m.ctl.props = ctlProps{gen: m.ctl.props.gen + 1}
}

// controlBack is Esc: it closes the view of a host, else it leaves the list as in every list.
func (m *Model) controlBack(msg tea.KeyPressMsg) {
	if m.ctl.open {
		m.closeHost()
		return
	}
	m.back(m.ctl.list, msg)
}

// controlFooter is the key line of the area.
func (m *Model) controlFooter(common, nav []kittui.Hint) []kittui.Hint {
	if m.ctl.open {
		back := kittui.Hint{Action: actBack, Label: kittui.TextKeyBack, Priority: 1}
		return append(append(append([]kittui.Hint{back}, m.controlHints()...), common...), scrollHints()...)
	}
	return m.listFooter(m.ctl.list, len(m.ctl.byID), textKeyDetails, append(m.controlHostHints(), common...), nav)
}

// controlScroll moves the open view by a scroll key; it leads to the tab line from the top.
func (m *Model) controlScroll(id kittui.ActionID) {
	c := &m.ctl
	if id == actUp && c.top <= 0 {
		m.setZone(m.above())
		return
	}
	c.top = scrolled(c.top, c.total, c.rows, id)
}

func usedShares(u control.HostUsageResult, none string) (cpu, mem, disk string) {
	cpu, mem, disk = none, none, none
	if u.CPUPercent != nil {
		cpu = fmt.Sprintf("%.0f %%", *u.CPUPercent)
	}
	if u.Memory != nil && u.Memory.TotalBytes > 0 {
		mem = fmt.Sprintf("%d %%", 100*u.Memory.UsedBytes/u.Memory.TotalBytes)
	}
	for _, f := range u.Filesystems {
		if f.Mount == "/" && f.TotalBytes > 0 {
			disk = fmt.Sprintf("%d %%", 100*f.UsedBytes/f.TotalBytes)
		}
	}
	return cpu, mem, disk
}
