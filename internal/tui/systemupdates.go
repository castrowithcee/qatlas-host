package tui

import (
	"context"
	"errors"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// Host > Updates lists the software updates the host offers. It reads them directly like the other System
// pages, as the user of the interface and without sudo. Refreshing the list and installing updates run as root
// actions (systemupdatesapply.go), and so do the restart of the host after a confirmation (systemreboot.go) and the
// setup of the automatic updates (systemautoupdates.go).

// updatesPage is what the updates page holds. gen separates the answer of a read that was overtaken; read says an
// overview is held, err that the last read failed, noList names the package source whose list was never loaded.
type updatesPage struct {
	list    *kittui.List
	tones   map[string]kittui.TextStyle
	ov      pkgmgr.Overview
	auto    autoPage
	gen     int
	read    bool
	reading bool
	err     error
	noList  string
}

// updatesMsg carries a read of the updates.
type updatesMsg struct {
	gen  int
	ov   pkgmgr.Overview
	auto autoPage
	err  error
}

func newUpdatesList(keys *kittui.Keymap, text kittui.Translator, tones map[string]kittui.TextStyle) (*kittui.List, error) {
	tone := func(cell string) kittui.TextStyle {
		if s, ok := tones[cell]; ok {
			return s
		}
		return kittui.StyleText
	}
	l, err := kittui.NewList(kittui.ListSpec{Menu: true, Columns: []kittui.Column{
		{Title: textColPackage}, {Title: textColInstalled}, {Title: textColAvailable},
		{Title: textColStatus, Flex: true, Tone: tone}},
		Keys: listKeys(), Search: kittui.SearchByKey, Empty: textUpdEmpty}, keys, text)
	if err != nil {
		return nil, err
	}
	l.SetFocused(true)
	return l, nil
}

// readUpdates reads the updates off the event loop.
func (m *Model) readUpdates() tea.Cmd {
	p := &m.sys.upd
	read := m.updatesSrc
	if read == nil {
		read = func(ctx context.Context) (pkgmgr.Overview, error) { return pkgmgr.Read(ctx, pkgmgr.SystemEnv()) }
	}
	p.gen++
	p.reading = true
	gen, ctx, readAuto := p.gen, m.ctx, m.autoReader()
	return func() tea.Msg {
		ov, err := read(ctx)
		return updatesMsg{gen: gen, ov: ov, auto: readAuto(ctx), err: err}
	}
}

// applyUpdates takes a read. A failed read keeps what was read before.
func (m *Model) applyUpdates(msg updatesMsg) {
	p := &m.sys.upd
	if msg.gen != p.gen {
		return
	}
	p.reading, p.err, p.noList = false, msg.err, ""
	if noList := (*pkgmgr.NoListError)(nil); errors.As(msg.err, &noList) {
		p.err, p.noList = nil, noList.Source
	}
	if p.err != nil {
		return
	}
	p.ov, p.auto, p.read = msg.ov, msg.auto, true
	m.reboot = rebootState{r: msg.ov.Reboot, read: msg.ov.Supported}
	m.fillUpdates()
}

// fillUpdates sets the rows of the list from what was read last.
func (m *Model) fillUpdates() {
	p, t := &m.sys.upd, m.text
	clear(p.tones)
	security, normal := t.Lookup(textUpdSecurity), t.Lookup(textUpdNormal)
	p.tones[security] = kittui.StyleWarn
	names := make([]string, len(p.ov.Updates))
	for i, u := range p.ov.Updates {
		names[i] = u.Package
	}
	items := make([]kittui.ListItem, len(p.ov.Updates))
	for i, id := range uniqueIDs(names) {
		u := p.ov.Updates[i]
		status := normal
		switch {
		case u.Held:
			status = t.Lookup(textUpdHeld, m.heldReason(u.HeldReason))
			p.tones[status] = kittui.StyleHint
		case u.Security:
			status = security
		}
		items[i] = kittui.ListItem{ID: id, Cells: []string{u.Package, orNone(t, u.Installed), orNone(t, u.Available), status}}
	}
	if err := p.list.SetItems(items); err != nil {
		m.fail(err.Error())
	}
}

func orNone(t kittui.Translator, s string) string {
	if s == "" {
		return t.Lookup(textNoValue)
	}
	return s
}

// heldReason is the reason of a held package in words; a reason of another package manager shows as it is.
func (m *Model) heldReason(reason string) string {
	switch reason {
	case pkgmgr.HeldKeptBack:
		return m.text.Lookup(textUpdKeptBack)
	case pkgmgr.HeldPhased:
		return m.text.Lookup(textUpdPhased)
	}
	return reason
}

// ageText is how long ago the package list was refreshed, in the largest whole unit.
func (m *Model) ageText(d time.Duration) string {
	switch {
	case d < time.Hour:
		return m.text.Lookup(textUpdAgeMinutes, int(d.Minutes()))
	case d < 48*time.Hour:
		return m.text.Lookup(textUpdAgeHours, int(d.Hours()))
	}
	return m.text.Lookup(textUpdAgeDays, int(d.Hours()/24))
}

// oldListAge is the age from which a package list asks for a refresh: the sources offer new updates every few days.
const oldListAge = 7 * 24 * time.Hour

// updatesCards are the cards of the page: a package list that is missing, a restart that is due, an old list and what is
// wrong with the automatic updates.
func (m *Model) updatesCards() []tuiparts.Card {
	p, t := &m.sys.upd, m.text
	var cards []tuiparts.Card
	add := func(id string, title, text string, button kittui.Hint) {
		cards = append(cards, tuiparts.Card{ID: id, Kind: kittui.NoticeWarning, Title: title, Text: text, Button: button})
	}
	if p.err != nil {
		cards = append(cards, m.failedCard("updates.failed", t.Lookup(textCardUpdFailed), p.err.Error(), true))
	}
	refresh := pageButton(actUpdatesRefresh, textKeyUpdRefresh)
	if p.noList != "" {
		add("updates.nolist", t.Lookup(textCardUpdNoList, p.noList), t.Lookup(textCardUpdNoListDo), refresh)
	}
	if p.ov.Reboot.Required {
		add("updates.reboot", t.Lookup(textCardReboot), m.rebootNote(p.ov.Reboot), pageButton(actHostReboot, textKeyHostReboot))
	}
	if p.noList == "" && p.listOld() {
		add("updates.old", t.Lookup(textCardUpdOld, m.ageText(p.ov.ListAge)), t.Lookup(textCardUpdOldDo), refresh)
	}
	return append(cards, m.autoCards()...)
}

func (p *updatesPage) listOld() bool { return !p.ov.ListUpdated.IsZero() && p.ov.ListAge >= oldListAge }

// updatesHead are the calm lines above the list: the automatic updates and the age of the package list, unless a card
// says it.
func (m *Model) updatesHead(width int) []string {
	p, t := &m.sys.upd, m.text
	head := m.autoLines(width)
	switch {
	case p.noList != "" || p.listOld():
	case p.ov.ListUpdated.IsZero():
		head = append(head, m.line(detailMargin, kittui.StyleText, t.Lookup(textUpdAgeUnknown), width))
	default:
		head = append(head, m.line(detailMargin, kittui.StyleText, t.Lookup(textUpdAge, m.ageText(p.ov.ListAge)), width))
	}
	return append(head, "")
}

// updatesList is the list the page shows, nil while there is none to show.
func (s *systemState) updatesList() *kittui.List {
	if s.upd.read && s.upd.ov.Supported {
		return s.upd.list
	}
	return nil
}

// updatesView draws the updates page in width by height cells.
func (m *Model) updatesView(width, height int) string {
	p, t := &m.sys.upd, m.text
	var lines []string
	switch {
	case p.err != nil && !p.read:
		card := m.failedCard("updates.failed", t.Lookup(textCardUpdFailed), p.err.Error(), false)
		lines = m.cardsAbove(nil, []tuiparts.Card{card}, nil, width, height)
	case !p.read:
		lines = m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textUpdReading), width)
	case !p.ov.Supported:
		lines = m.wrapped(detailMargin, kittui.StyleText, t.Lookup(textUpdUnsupported), width)
	case p.noList != "":
		lines = m.cardsAbove(nil, m.updatesCards(), m.updatesHead(width), width, height)
	default:
		head := m.cardsAbove(p.list, m.updatesCards(), m.updatesHead(width), width, height)
		return strings.Join(append(head, m.listView(p.list, width, max(height-len(head), 1), len(head))), "\n")
	}
	return strings.Join(lines[:min(len(lines), height)], "\n")
}

// updatesFooter are the keys of the updates page: its actions, the setup of the automatic updates and the search of
// its list.
func (m *Model) updatesFooter(own, common []kittui.Hint) []kittui.Hint {
	l := m.sys.updatesList()
	if l != nil && l.Searching() {
		return []kittui.Hint{{Action: actEnter, Label: textFilterKeep}, {Action: actBack, Label: textFilterClear}}
	}
	if l == nil {
		return append(own, common...)
	}
	own = append(append(own, m.sys.upd.updatesHints()...), kittui.Hint{Action: actSearch, Label: kittui.TextKeySearch, Priority: 1})
	if m.sys.upd.restartPackages() {
		own = append(own, kittui.Hint{Action: actRebootList, Label: textKeyRebootList, Priority: 3})
	}
	if m.reboot.read && m.reboot.r.Required {
		own = append(own, kittui.Hint{Action: actHostReboot, Label: textKeyHostReboot, Priority: 3})
	}
	if m.autoReady() {
		own = append(own, kittui.Hint{Action: actEdit, Label: textKeyAutoUpdates, Priority: 3})
	}
	if l.Query() != "" {
		own = append(own, kittui.Hint{Action: actBack, Label: textFilterClear})
	}
	return append(own, common...)
}

// applyTo takes a read of the updates.
func (msg updatesMsg) applyTo(m *Model) { m.applyUpdates(msg) }
