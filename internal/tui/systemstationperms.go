package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/stationgate"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// Host > Control stations > Permissions shows what one station may run without an approval: every group of this
// program, its state and last day, and the runs of the station from the action log. It reads the files the gate of the
// host trusts, so it needs no sudo. It never shows the key this host holds of the station, and no field is filled from
// it: whoever takes over the host service could have swapped that key, so the fingerprint for a permission comes from
// the station itself.

// StationGrants reads what a control station holds of each group.
type StationGrants interface {
	Groups(station string) ([]stationgate.Held, error)
}

// stationBelowRows is what a long list leaves below it for the sentence of the marked row and the first runs.
const stationBelowRows = 8

// accessRow is the row of the access rights, which no permission ever covers; no group has a name like it.
const accessRow kittui.ItemID = "-access"

// stationView is the view of one station.
type stationView struct {
	id, role string
	list     *kittui.List
	held     map[kittui.ItemID]stationgate.Held
	gen      int
	read     bool
	err      error
	// runs and deploy are the two sources of what the station ran: the host log and the deploy services.
	runs      []control.HostLogEntry
	runsErr   error
	grants    StationStacks
	grantsErr error
	rows      map[kittui.ItemID]stationRow
}

type stationViewMsg struct {
	gen     int
	held    []stationgate.Held
	err     error
	runs    []control.HostLogEntry
	runsErr error
	stacks  StationStacks
	stacksE error
}

func newStationPermList(keys *kittui.Keymap, text kittui.Translator) (*kittui.List, error) {
	on := text.Lookup(textPermOn)
	expired, changed := text.Lookup(textPermExpired), text.Lookup(textPermKeyChanged)
	tone := func(cell string) kittui.TextStyle {
		switch cell {
		case on:
			return kittui.StyleOK
		case expired, changed:
			return kittui.StyleWarn
		}
		return kittui.StyleText
	}
	l, err := kittui.NewList(kittui.ListSpec{Menu: true, Columns: []kittui.Column{
		{Title: textColPermGroup}, {Title: textColState, Tone: tone}, {Title: textColPermUntil}},
		Keys: listKeys(), Search: kittui.SearchNone, Empty: textPermEmpty}, keys, text)
	if err != nil {
		return nil, err
	}
	l.SetFocused(true)
	return l, nil
}

// openStationPerms opens the view of the marked station and reads it.
func (m *Model) openStationPerms() tea.Cmd {
	s, ok := m.selectedStation()
	if !ok {
		return nil
	}
	list, err := newStationPermList(m.keys.Page(onStations), m.text)
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	m.sys.stn.open = &stationView{id: s.ID, role: s.Role, list: list}
	return m.readStationView()
}

// readStationView reads the permissions and the runs of the open station off the event loop.
func (m *Model) readStationView() tea.Cmd {
	v := m.sys.stn.open
	if v == nil {
		return nil
	}
	v.gen++
	gen, id, grants, log, ctx, b := v.gen, v.id, m.stationGrants, m.hostLog, m.ctx, m.backend
	return func() tea.Msg {
		msg := stationViewMsg{gen: gen, err: errNoHostStations, runsErr: errNoHostStations}
		msg.stacks, msg.stacksE = b.StationStacks(ctx, id)
		if grants != nil {
			msg.held, msg.err = grants.Groups(id)
		}
		if log != nil {
			var res control.HostLogListResult
			res, msg.runsErr = log.LogList(ctx, control.HostLogListArgs{Action: auditlog.OperationHostChange, Limit: control.HostLogMaxLimit})
			msg.runs = directRuns(res.Entries, id)
		}
		return msg
	}
}

func (msg stationViewMsg) applyTo(m *Model) {
	v := m.sys.stn.open
	if v == nil || v.gen != msg.gen {
		return
	}
	v.read, v.err, v.runs, v.runsErr = true, msg.err, msg.runs, msg.runsErr
	v.grants, v.grantsErr = msg.stacks, msg.stacksE
	if msg.err == nil {
		m.fillStationView(v, msg.held)
	}
}

func (m *Model) fillStationView(v *stationView, held []stationgate.Held) {
	t := m.text
	v.held = map[kittui.ItemID]stationgate.Held{}
	items := make([]kittui.ListItem, 0, len(held)+1)
	for _, h := range held {
		id, until := kittui.ItemID(h.Group), t.Lookup(textNoValue)
		v.held[id] = h
		switch {
		case h.State == stationgate.StateOff:
		case h.Expires == "":
			until = t.Lookup(textPermNoEnd)
		default:
			until = kittui.Escape(h.Expires)
		}
		items = append(items, kittui.ListItem{ID: id, Cells: []string{kittui.Escape(h.Group), m.permState(h.State), until}})
	}
	items = append(items, kittui.ListItem{ID: accessRow, Cells: []string{t.Lookup(textPermAccess), t.Lookup(textPermNever), t.Lookup(textNoValue)}})
	items = append(items, m.stationGrantRows(v)...)
	if err := v.list.SetItems(items); err != nil {
		m.fail(err.Error())
	}
}

var permStates = map[string]kittui.TextID{
	stationgate.StateValid: textPermOn, stationgate.StateOff: textPermOff, stationgate.StateExpired: textPermExpired,
	stationgate.StateKeyChanged: textPermKeyChanged, stationgate.StateNotCoupled: textPermNotCoupled, stationgate.StateInvited: textPermInvited,
}

func (m *Model) permState(state string) string {
	if id, ok := permStates[state]; ok {
		return m.text.Lookup(id)
	}
	return kittui.Escape(state)
}

// markedPermission is the group of the marked row and what the station holds of it; false on the access row and
// before the view was read.
func (m *Model) markedPermission() (stationgate.Held, bool) {
	v := m.sys.stn.open
	if v == nil || v.err != nil {
		return stationgate.Held{}, false
	}
	id, ok := v.list.Selected()
	h, found := v.held[id]
	return h, ok && found
}

// canAllow reports whether the marked row can be switched on: only a station of the role propose runs anything, and
// what is on already is switched off first.
func (m *Model) canAllow() bool {
	if r, ok := m.markedStationRow(); ok {
		return r.offer && m.sys.stn.open.role == control.StationRolePropose
	}
	h, ok := m.markedPermission()
	return ok && m.sys.stn.open.role == control.StationRolePropose && h.State != stationgate.StateValid && slices.Contains(stationperms.Groups(), h.Group)
}

func (m *Model) canWithdraw() bool {
	if r, ok := m.markedStationRow(); ok {
		return !r.offer
	}
	h, ok := m.markedPermission()
	return ok && h.State != stationgate.StateOff
}

// permissionsFooter is the key line of the view.
func (m *Model) permissionsFooter(own, common []kittui.Hint) []kittui.Hint {
	if m.canAllow() {
		own = append(own, kittui.Hint{Action: actEnter, Label: textKeyPermOn, Priority: 3})
	}
	if m.canWithdraw() {
		own = append(own, kittui.Hint{Action: actRemove, Label: textKeyPermOff, Priority: 3})
	}
	own = append(own, kittui.Hint{Action: actBack, Label: kittui.TextKeyBack, Priority: 1})
	return append(own, common...)
}

func (m *Model) permissionsButtons() []kittui.Hint {
	var out []kittui.Hint
	if m.canAllow() {
		out = append(out, pageButton(actEnter, textKeyPermOn))
	}
	if m.canWithdraw() {
		out = append(out, pageButton(actRemove, textKeyPermOff))
	}
	return out
}

// permissionsView draws the view in width by height cells: the groups, what the marked one allows and the runs.
func (m *Model) permissionsView(v *stationView, width, height int) string {
	t := m.text
	title := m.line(detailMargin, kittui.StyleText, t.Lookup(textPermTitle, v.id), width)
	var out []string
	switch {
	case !v.read:
		out = []string{title, m.line(detailMargin, kittui.StyleHint, t.Lookup(textStationReading), width)}
	case v.err != nil:
		cards := append([]tuiparts.Card{m.failedCard("permissions.failed", t.Lookup(textCardPermFailed), v.err.Error(), false)}, m.stationMissing(v)...)
		out = m.cardsAbove(nil, cards, []string{title, ""}, width, height)
		out = append(out, m.stationRunLines(v, width)...)
	default:
		out = m.permissionRows(v, title, width, height)
	}
	lines := strings.Split(strings.Join(out, "\n"), "\n")
	return strings.Join(lines[:min(len(lines), height)], "\n")
}

// permissionRows are the title, the groups, what the marked one allows and the runs.
func (m *Model) permissionRows(v *stationView, title string, width, height int) []string {
	calm := []string{title}
	if v.role != control.StationRolePropose {
		calm = append(calm, m.wrapped(detailMargin, kittui.StyleHint, m.text.Lookup(textPermRoleRead), width)...)
	}
	head := m.cardsAbove(v.list, m.stationMissing(v), append(calm, ""), width, height)
	// The list takes its column titles, the line below them and a row for each entry; a long one scrolls and leaves
	// room for the sentence and the runs.
	view := m.listView(v.list, width, max(min(len(v.held)+len(v.rows)+3, height-len(head)-stationBelowRows), 4), len(head))
	out := append(append(head, view), "")
	out = append(out, m.permissionSentence(v, width)...)
	return append(append(out, ""), m.stationRunLines(v, width)...)
}

// permissionSentence says what the marked row allows, or why it cannot be allowed.
func (m *Model) permissionSentence(v *stationView, width int) []string {
	id, ok := v.list.Selected()
	if !ok {
		return nil
	}
	if r, ok := v.rows[id]; ok {
		return m.wrapped(detailIndent, kittui.StyleHint, m.stationRowSentence(r), width)
	}
	text := textPermAccessWhy
	if id != accessRow {
		text = permGroupText(string(id))
	}
	return m.wrapped(detailIndent, kittui.StyleHint, m.text.Lookup(text), width)
}

// permGroupText is the sentence of what a group allows.
func permGroupText(group string) kittui.TextID { return kittui.TextID("stationperm.group." + group) }
