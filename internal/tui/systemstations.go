package tui

import (
	"context"
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlview"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// Host > Control stations lists the control stations that may ask this host read-only questions over SSH, with
// the fingerprint of their key and the time of their latest request. It reads them from the host service like the
// log page does, so it needs no sudo. Removing a station runs the root action control.remove through sudo with
// the same confirmation as every other change; pairing is in systemstationpair.go.

// HostStations reads the control stations of the host service.
type HostStations interface {
	StationList(ctx context.Context) (control.StationListResult, error)
}

func (h *HostChannel) StationList(ctx context.Context) (res control.StationListResult, err error) {
	err = client.Do(ctx, h.endpoint, client.CallTimeout, control.StationListCommand, nil, &res)
	return res, err
}

// errNoHostStations is the failure of an interface that was given no way to reach the host service.
var errNoHostStations = errors.New("no host channel")

// stationPage is what the page holds. gen separates the answers of a read that was overtaken.
type stationPage struct {
	list  *kittui.List
	byID  map[kittui.ItemID]control.StationInfo
	items []control.StationInfo
	gen   int
	// open is the view of one station, nil while the list shows.
	open *stationView
	// access are the instances with a switch for the answers about stacks; accessGen drops an overtaken read.
	access    []stationAccess
	accessGen int
	read      bool
	stale     bool
	err       error
}

// activeList is the list the page shows: the rows of the open view, else the stations.
func (p *stationPage) activeList() *kittui.List {
	if p.open != nil {
		return p.open.list
	}
	return p.list
}

// hostStationsMsg carries a read of the list.
type hostStationsMsg struct {
	gen int
	res control.StationListResult
	err error
}

func newStationList(keys *kittui.Keymap, text kittui.Translator) (*kittui.List, error) {
	l, err := kittui.NewList(kittui.ListSpec{Columns: []kittui.Column{
		{Title: textColStation}, {Title: textColRole}, {Title: textColFingerprint, Flex: true}, {Title: textColKeepsKeys, Optional: true}, {Title: textColLastAccess}},
		Keys: listKeys(), Search: kittui.SearchByKey, Empty: textStationsEmpty}, keys, text)
	if err != nil {
		return nil, err
	}
	l.SetFocused(true)
	return l, nil
}

// readStations reads the control stations of the host service off the event loop.
func (m *Model) readStations() tea.Cmd {
	p := &m.sys.stn
	if m.hostStations == nil {
		p.read, p.err = true, errNoHostStations
		return nil
	}
	p.gen++
	p.stale = false
	gen, h, ctx := p.gen, m.hostStations, m.ctx
	return func() tea.Msg {
		res, err := h.StationList(ctx)
		return hostStationsMsg{gen: gen, res: res, err: err}
	}
}

// applyTo takes a read of the list; a failed read keeps the list read before.
func (msg hostStationsMsg) applyTo(m *Model) {
	p := &m.sys.stn
	if msg.gen != p.gen {
		return
	}
	p.read, p.err = true, msg.err
	if msg.err == nil {
		p.items = msg.res.Stations
		m.fillStations()
		p.follow()
		m.fillBackupTargets() // the keys kept per target name the stations
	}
}

// follow keeps the open view on its station: it takes a new role, and closes when the station is gone.
func (p *stationPage) follow() {
	if p.open == nil {
		return
	}
	i := slices.IndexFunc(p.items, func(s control.StationInfo) bool { return s.ID == p.open.id })
	if i < 0 {
		p.open = nil
		return
	}
	p.open.role = p.items[i].Role
}

// fillStations sets the rows of the list from what was read last. The host service reports what it found in the
// key file, so every text is escaped before it is drawn; the key itself is never part of the answer.
func (m *Model) fillStations() {
	p, t := &m.sys.stn, m.text
	if p.byID == nil {
		p.byID = map[kittui.ItemID]control.StationInfo{}
	}
	clear(p.byID)
	shown := make([]string, len(p.items))
	for i, s := range p.items {
		shown[i] = kittui.Escape(s.ID)
	}
	items := make([]kittui.ListItem, len(p.items))
	for i, id := range uniqueIDs(shown) {
		s := p.items[i]
		last := t.Lookup(textStationNever)
		if s.LastAccess != nil {
			last = s.LastAccess.In(m.loc).Format("2006-01-02 15:04:05")
		}
		fingerprint := kittui.Escape(s.Fingerprint)
		if fingerprint == "" {
			fingerprint = t.Lookup(textNoValue)
		}
		keeps := t.Lookup(textNo)
		if s.KeepsBackupKeys {
			keeps = t.Lookup(textYes)
		}
		items[i] = kittui.ListItem{ID: id, Cells: []string{shown[i], controlview.RoleWord(t, s.Role), fingerprint, keeps, last}}
		p.byID[id] = s
	}
	if err := p.list.SetItems(items); err != nil {
		m.failure = t.Lookup(kittui.TextError, err.Error())
	}
}

// stationKeysFile is the key file that holds the stations of role.
func stationKeysFile(role string) string {
	a, ok := control.StationAccountOf(role)
	if !ok {
		a, _ = control.StationAccountOf(control.StationRoleRead)
	}
	return a.KeysFile()
}

// stationError is the sentence of a failed call to the host service.
func (m *Model) stationError(err error) string {
	t := m.text
	var remote *control.Error
	switch {
	case errors.Is(err, errNoHostStations):
		return t.Lookup(textStationNoChannel)
	case errors.Is(err, client.ErrNotRunning):
		return t.Lookup(textLogNotRunning)
	case errors.Is(err, client.ErrNoAccess),
		errors.As(err, &remote) && (remote.Code == control.CodeNotAdmin || remote.Code == control.CodeNoAccess):
		return t.Lookup(textLogNoAccess)
	case errors.As(err, &remote):
		return t.Lookup(textStationFailed, remote.Message)
	}
	return t.Lookup(textStationFailed, err.Error())
}

// stationsView draws the page in width by height cells.
func (m *Model) stationsView(width, height int) string {
	p, t := &m.sys.stn, m.text
	if p.open != nil {
		return m.permissionsView(p.open, width, height)
	}
	var head []string
	switch {
	case p.err != nil && len(p.items) == 0:
		lines := m.wrapped(detailMargin, kittui.StyleFail, m.stationError(p.err), width)
		return strings.Join(lines[:min(len(lines), height)], "\n")
	case !p.read:
		return m.line(detailMargin, kittui.StyleHint, t.Lookup(textStationReading), width)
	case p.err != nil:
		head = m.wrapped(detailMargin, kittui.StyleFail, m.stationError(p.err), width)
	case p.stale:
		head = m.wrapped(detailMargin, kittui.StyleWarn, t.Lookup(textStationStale), width)
	}
	if len(head) > 0 {
		head = append(head, "")
	}
	head = append(head, m.stationAccessLines(width)...)
	head = head[:min(len(head), max(height-minListRows, 0))]
	view := m.listView(p.list, width, max(height-len(head), 1), len(head))
	return strings.Join(append(head, view), "\n")
}

// selectedStation is the station under the cursor.
func (m *Model) selectedStation() (control.StationInfo, bool) {
	p := &m.sys.stn
	if !p.read {
		return control.StationInfo{}, false
	}
	id, ok := p.list.Selected()
	s, found := p.byID[id]
	return s, ok && found
}

// showStations reads the stations when the page opens for the first time and after a change from here.
func (m *Model) showStations() tea.Cmd {
	if p := &m.sys.stn; !p.read || p.stale {
		return tea.Batch(m.readStations(), m.readStationAccess(), m.readStationView())
	}
	return nil
}

// stationFooter are the own keys of the page.
func (m *Model) stationFooter(own, common, nav []kittui.Hint) []kittui.Hint {
	p := &m.sys.stn
	if p.open != nil {
		return m.permissionsFooter(own, common, nav)
	}
	if p.list.Searching() {
		return []kittui.Hint{{Action: actEnter, Label: textFilterKeep}, {Action: actBack, Label: textFilterClear}}
	}
	own = append(append(own, m.stationAccessHints()...), kittui.Hint{Action: actAdd, Label: textKeyInvite, Priority: 3}, kittui.Hint{Action: actPair, Label: controlview.TextKeyPair, Priority: 3},
		kittui.Hint{Action: actStationRekey, Label: controlview.TextKeyRekey, Priority: 3})
	if len(p.items) == 0 {
		return append(own, common...)
	}
	own = append(own, kittui.Hint{Action: actSearch, Label: kittui.TextKeySearch, Priority: 1})
	if _, ok := m.selectedStation(); ok {
		own = append(own, kittui.Hint{Action: actEnter, Label: textKeyPermissions, Priority: 3},
			kittui.Hint{Action: actRemove, Label: textKeyRemove, Priority: 3})
	}
	if p.list.Query() != "" {
		own = append(own, kittui.Hint{Action: actBack, Label: textFilterClear})
	}
	return append(append(own, common...), nav...)
}

func (m *Model) stationButtons() []kittui.Hint {
	if m.sys.stn.open != nil {
		return m.permissionsButtons()
	}
	out := []kittui.Hint{pageButton(actAdd, textKeyInvite), pageButton(actPair, controlview.TextKeyPair), pageButton(actStationRekey, controlview.TextKeyRekey)}
	if len(m.sys.stn.access) > 0 {
		out = append(out, pageButton(actStationAccess, textKeyStationAccess))
	}
	if _, ok := m.selectedStation(); ok {
		out = append(out, pageButton(actEnter, textKeyPermissions), dangerButton(actRemove, textKeyRemove))
	}
	return out
}

// askStationRemove asks to remove the station under the cursor. The undo of the journal brings it back, so the
// question names no loss; the confirming answer is red all the same, because the station is shut out at once.
func (m *Model) askStationRemove() tea.Cmd {
	s, ok := m.selectedStation()
	if !ok {
		m.warn(m.text.Lookup(textChooseOne))
		return nil
	}
	m.askHost(hostAsk{id: hostchange.ActionControlRemove, args: []string{s.ID}, danger: true,
		question: m.text.Lookup(textAskStationRemove, kittui.Escape(s.ID), stationKeysFile(s.Role))}, nil)
	return nil
}
