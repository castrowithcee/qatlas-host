package controlview

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/displayname"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// View lists the hosts this station is coupled to, with the result of the latest query. The list only reads: the
// station asks the hosts, a reload here asks them at once. The view of a host that gave this station the role propose
// also sends proposals and lists them (see proposals.go); nothing changes on that host until an administrator there
// applies one.
type View struct {
	Shell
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
	dev              ctlDevice
	route            string // the host the open route form is about
	// keys are those of Build; mv is the page of a move over the view, follows the moves it knows.
	keys    *kittui.Keymap
	mv      *moveUI
	moveGen int
	follows map[string]*moveFollow
}

// New is the view in sh. Build comes before it is drawn.
func New(sh Shell) *View { return &View{Shell: sh} }

// errNoHostsReader is the failure of an interface that was given no way to reach the control station.
var errNoHostsReader = errors.New("no host channel")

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
	l, err := kittui.NewList(kittui.ListSpec{Menu: true, Columns: []kittui.Column{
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
		Keys: tuiparts.ListKeys(), Search: kittui.SearchByKey, Empty: textNoValue, NoGroup: textCtlNoGroup}, keys, text)
	if err == nil {
		l.SetFocused(true)
	}
	return l, err
}

// Read reads the hosts off the event loop. A read under way is not started twice; refresh asks the hosts. An open host that
// let this station in since the view opened gives its proposals now.
func (m *View) Read(refresh bool) tea.Cmd {
	if h, ok := m.openHostEntry(); ok && canPropose(h) && m.props.host == "" {
		return tea.Batch(m.startProposals(), m.readHosts(refresh))
	}
	return m.readHosts(refresh)
}

func (m *View) readHosts(refresh bool) tea.Cmd {
	if m.reading {
		return nil
	}
	h, ctx := m.Source(), m.Ctx()
	if h == nil {
		m.read, m.err = true, errNoHostsReader
		return nil
	}
	m.reading, m.refresh = true, refresh
	return func() tea.Msg {
		res, err := h.ControlHosts(ctx, refresh)
		return m.Deliver(func() { m.take(res, err) })
	}
}

// Reload asks the hosts now and reads the proposals of the open one.
func (m *View) Reload() tea.Cmd {
	if m.mv != nil {
		return tea.Batch(m.Read(true), m.moveReload())
	}
	return tea.Batch(m.Read(true), m.readProposals(), m.readDirect())
}

// take takes a read; a failed read keeps the hosts read before. A control station that was switched off leaves the screen.
func (m *View) take(res control.HostsResult, err error) {
	m.reading, m.refresh, m.read, m.err = false, false, true, err
	if err != nil || m.AreaOn(res.AreaOn) {
		return
	}
	m.fillHosts(res.Hosts)
	m.buildMoveList()
}

// Build makes the list with the keys and the text in force, after a change of language too, and sets the rows again
// from what was read.
func (m *View) Build(keys *kittui.Keymap, text kittui.Translator) error {
	l, err := newHostList(keys, text)
	if err != nil {
		return err
	}
	was := m.list
	m.list, m.keys = l, keys
	if m.entries != nil {
		mem := tuiparts.Remember(was)
		m.fillHosts(m.entries)
		mem.Restore(l)
	}
	m.buildMoveList()
	return nil
}

// SetFocused says the list has the focus.
func (m *View) SetFocused(on bool) {
	if m.list != nil {
		m.list.SetFocused(on)
	}
	if m.mv != nil && m.mv.list != nil {
		m.mv.list.SetFocused(on)
	}
}

// Open reports whether a text covers the list: the view of a host or a page of a move that is one.
func (m *View) Open() bool {
	if m.mv != nil {
		return m.mv.text()
	}
	return m.open
}

// Input is the input focus of the view: a list takes text while it searches.
func (m *View) Input() kittui.InputFocus {
	if m.mv != nil && m.mv.list != nil {
		return m.mv.list.Input()
	}
	if m.mv != nil || m.open {
		return kittui.InputNavigation
	}
	return m.list.Input()
}

// Covered reports whether the view of a host, a move or a profile to send covers the list.
func (m *View) Covered() bool { return m.mv != nil || m.open }

// Paste gives a paste of the terminal to the search of the shown list.
func (m *View) Paste(text string) {
	switch {
	case m.mv != nil && m.mv.list != nil:
		m.mv.list.Paste(text)
	case m.mv == nil && !m.open:
		m.list.Paste(text)
	}
}

// controlWord is the state of a host in the words of the list; an unreachable host names its cause in short.
func (m *View) controlWord(h control.HostEntry) string {
	t := m.Text()
	switch h.State {
	case control.HostReachable:
		return t.Lookup(textCtlReachable)
	case control.HostWaiting:
		return t.Lookup(textCtlWaiting) + ": " + m.admissionWord(h.Admission)
	case control.HostUnreachable:
		return m.unreachableWord(h.Reason)
	}
	return t.Lookup(textCtlNotChecked)
}

func (m *View) unreachableWord(reason string) string {
	short, _, _ := controlReason(reason)
	return m.Text().Lookup(textCtlUnreachable) + ": " + m.Text().Lookup(short)
}

// reasonText is the explanation and the next step of a reason of the host service.
func (m *View) reasonText(reason string) (why, next string) {
	t := m.Text()
	_, w, n := controlReason(reason)
	if w == textCtlWhyOther {
		return t.Lookup(w, kittui.Escape(reason)), t.Lookup(n)
	}
	return t.Lookup(w), t.Lookup(n)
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

func (m *View) controlChecked(h control.HostEntry) string {
	if h.CheckedAt == nil {
		return m.Text().Lookup(textCtlNever)
	}
	return h.CheckedAt.In(m.Loc()).Format("2006-01-02 15:04:05")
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
func (m *View) fillHosts(hosts []control.HostEntry) {
	t := m.Text()
	m.byID, m.entries = map[kittui.ItemID]control.HostEntry{}, hosts
	names := make([]string, len(hosts))
	for i, h := range hosts {
		names[i] = h.Name
	}
	none, na := t.Lookup(textNoValue), t.Lookup(textCtlNotAvail)
	items := make([]kittui.ListItem, len(hosts))
	grouped := false
	for i, id := range tuiparts.UniqueIDs(names) {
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
		m.byID[id] = h
	}
	if err := m.list.SetItems(items); err != nil {
		m.Fail(err)
	}
	m.list.SetGrouped(grouped) // flat while no host has a group
}

// controlError is the sentence of a failed read.
func (m *View) controlError(err error) string {
	t := m.Text()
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

// Draw draws the list of the hosts, or the view of the host opened from it.
func (m *View) Draw(width, height int) string {
	m.ScrollNote("")
	t := m.Text()
	if m.mv != nil {
		return m.drawMove(width, height)
	}
	if m.open {
		return m.controlHostView(width, height)
	}
	var head []string
	switch {
	case m.err != nil && len(m.byID) == 0:
		lines := m.wrapped(detailMargin, kittui.StyleFail, m.controlError(m.err), width)
		return strings.Join(lines[:min(len(lines), height)], "\n")
	case !m.read:
		return m.line(detailMargin, kittui.StyleHint, t.Lookup(textCtlReading), width)
	case m.err != nil:
		head = m.wrapped(detailMargin, kittui.StyleFail, m.controlError(m.err)+" "+t.Lookup(textCtlStale), width)
	case m.refresh:
		head = m.wrapped(detailMargin, kittui.StyleWarn, t.Lookup(textCtlAsking), width)
	}
	if slices.ContainsFunc(m.entries, func(h control.HostEntry) bool { return h.KeySwapOpen }) {
		head = append(head, m.wrapped(detailMargin, kittui.StyleWarn, t.Lookup(textCtlSwapList), width)...)
	}
	if slices.ContainsFunc(m.entries, waiting) {
		head = append(head, m.wrapped(detailMargin, kittui.StyleWarn, t.Lookup(textCtlWaitList), width)...)
	}
	if m.drives() {
		head = append(head, m.wrapped(detailMargin, kittui.StyleWarn, t.Lookup(textMoveOnlyWhileOpen), width)...)
	}
	if len(head) > 0 {
		head = append(head, "")
	}
	note := append([]string{""}, m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textCtlBackground), width)...)
	if len(m.byID) == 0 {
		lines := append(append(head, m.wrapped(detailMargin, kittui.StyleText, t.Lookup(textCtlEmpty), width)...), note...)
		return strings.Join(lines[:min(len(lines), height)], "\n")
	}
	if height-len(head)-len(note) < minListRows {
		note = nil
	}
	rows := max(height-len(head)-len(note), 1)
	return strings.Join(append(append(head, m.ListView(m.list, width, rows, len(head))), note...), "\n")
}

// Update gives a key to the list, which opens its host on enter; handled is false where the list takes none.
func (m *View) Update(msg tea.KeyPressMsg) (cmd tea.Cmd, handled bool) {
	if m.mv != nil {
		return m.moveUpdate(msg)
	}
	open, handled := m.list.Update(msg)
	return m.openHost(open), handled
}

// Act runs an action the list has a key for, as Update does.
func (m *View) Act(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	if cmd, handled := m.moveAction(id); handled {
		return cmd, true
	}
	if m.mv != nil {
		if m.mv.list == nil {
			return nil, false
		}
		open, handled := m.mv.list.Act(id)
		m.keepProfileTicks()
		return m.openListed(open), handled
	}
	open, handled := m.list.Act(id)
	return m.openHost(open), handled
}

// Click takes a click on the list.
func (m *View) Click(res kittui.MouseResult) tea.Cmd {
	if m.mv != nil {
		return m.moveClick(res)
	}
	open, _ := m.list.Click(res)
	return m.openHost(open)
}

// selectedHost is the host under the cursor.
func (m *View) selectedHost() (control.HostEntry, bool) {
	id, ok := m.list.Selected()
	h, found := m.byID[id]
	return h, ok && found
}

// openHost shows the view of the host id of the list.
func (m *View) openHost(id kittui.ItemID) tea.Cmd {
	if _, ok := m.byID[id]; ok {
		m.open, m.openID, m.top = true, id, 0
		return m.startProposals()
	}
	return nil
}

// Close leaves the view; the proposals read for it are dropped, and so is any answer still on its way.
func (m *View) Close() {
	m.open, m.openID, m.top, m.mv = false, "", 0, nil
	m.props = ctlProps{gen: m.props.gen + 1}
}

// Escape is Esc: it closes the view of a host, else it leaves the list as in every list.
func (m *View) Escape(msg tea.KeyPressMsg) {
	if m.mv != nil && m.mv.list != nil {
		if _, handled := m.mv.list.Update(msg); handled {
			return
		}
	}
	if m.StepBack() {
		return
	}
	m.Back(m.list, msg)
}

// Footer is the key line of the area.
func (m *View) Footer(common []kittui.Hint) []kittui.Hint {
	if m.mv != nil {
		return m.moveFooter(common)
	}
	if m.open {
		back := kittui.Hint{Action: actBack, Label: kittui.TextKeyBack, Priority: 1}
		return append(append(append([]kittui.Hint{back}, m.Hints()...), common...), tuiparts.ScrollHints()...)
	}
	hints := m.controlHostHints()
	if m.mover() != nil {
		hints = append(hints, kittui.Hint{Action: ActCtlMoves, Label: textKeyMoves, Priority: 3})
	}
	return tuiparts.ListHints(m.list, len(m.byID), tuiparts.TextKeyDetails, append(hints, common...))
}

// Scroll moves the open view by a scroll key; it leads to the tab line from the top.
func (m *View) Scroll(id kittui.ActionID) {
	if u := m.mv; u != nil {
		if id == actUp && u.top <= 0 {
			m.Leave()
			return
		}
		u.top = tuiparts.Scrolled(u.top, u.total, u.rows, id)
		return
	}
	if id == actUp && m.top <= 0 {
		m.Leave()
		return
	}
	m.top = tuiparts.Scrolled(m.top, m.total, m.rows, id)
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
