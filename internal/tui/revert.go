package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

// OpenOrders reads the changes that wait for a confirmation before their deadline. The interface runs without
// root, so the source is what every user may read: the timer files of the orders.
type OpenOrders func() ([]roothelper.OpenOrder, error)

// revertState holds the orders read last and whether the person was told at the start.
type revertState struct {
	list  []roothelper.OpenOrder
	noted bool
}

// revertMsg delivers the orders read.
type revertMsg struct {
	list []roothelper.OpenOrder
	err  error
}

// readRevert reads the orders again; without a source there is nothing to read.
func (m *Model) readRevert() tea.Cmd {
	read := m.orders
	if read == nil {
		return nil
	}
	return func() tea.Msg {
		list, err := read()
		return revertMsg{list: list, err: err}
	}
}

func (msg revertMsg) step(m *Model) tea.Cmd {
	// A failed read keeps what was read before: the orders do not vanish because a directory could not be listed.
	if msg.err == nil {
		m.rev.list = msg.list
	}
	m.noteRevert(msg.err == nil)
	return nil
}

// noteRevert tells the person once, at the start, about the change that waits for a confirmation. The notice joins
// one that is there already.
func (m *Model) noteRevert(read bool) {
	if m.rev.noted || !read {
		return
	}
	m.rev.noted = true
	if len(m.rev.list) == 0 {
		return
	}
	o, now := m.rev.list[0], m.now()
	text := m.text.Lookup(textRevertNoticeNow)
	if o.Unfinished {
		text = m.unfinishedText(o.At)
	} else if o.At.After(now) {
		text = m.text.Lookup(textRevertNotice, o.At.In(m.loc).Format(lastRunLayout))
	}
	text = m.text.Lookup(kittui.TextWarning, text)
	if m.notice != "" {
		text = m.notice + " " + text
	}
	m.notice = text
}

// revertLeft is the time to the deadline in words, rounded up to a minute; empty once the deadline passed.
func (m *Model) revertLeft(o roothelper.OpenOrder) string {
	d := o.At.Sub(m.now())
	switch {
	case d <= 0:
		return ""
	case d < time.Minute:
		return m.text.Lookup(textRevertLeftSec, int(d.Seconds())+1)
	}
	return m.text.Lookup(textRevertLeftMin, int((d+time.Minute-1)/time.Minute))
}

// unfinishedText says that a change does not stand, when the host takes it back and where to do that earlier.
func (m *Model) unfinishedText(at time.Time) string {
	return m.text.Lookup(textUnfinishedNotice, at.In(m.loc).Format(lastRunLayout))
}

// revertLines are the open orders as selectable lines of the overview. One that passed its deadline is being taken
// back, so it shows no remaining time.
func (m *Model) revertLines() []ovLine {
	var out []ovLine
	for _, o := range m.rev.list {
		if o.Unfinished {
			continue
		}
		l := ovLine{key: "revert:" + o.ID, label: m.text.Lookup(textRevertLine, o.Made.In(m.loc).Format(lastRunLayout)),
			mid: m.revertLeft(o), word: m.text.Lookup(textRevertConfirm), tone: kittui.StyleWarn, area: areaOverview}
		if l.mid == "" {
			l.word, l.tone = m.text.Lookup(textRevertNow), kittui.StyleHint
		}
		out = append(out, l)
	}
	return out
}

// unfinishedKey starts the key of an order whose change does not stand.
const unfinishedKey = "unfinished:"

// unfinishedLines are the open orders of changes that do not stand. They cannot be confirmed, so a line leads to the
// journal, where the change can be taken back.
func (m *Model) unfinishedLines() []ovLine {
	var out []ovLine
	for _, o := range m.rev.list {
		if !o.Unfinished {
			continue
		}
		l := ovLine{key: unfinishedKey + o.ID, label: m.text.Lookup(textRevertLine, o.Made.In(m.loc).Format(lastRunLayout)),
			mid:  m.text.Lookup(textUnfinishedAt, o.At.In(m.loc).Format(lastRunLayout)),
			word: m.text.Lookup(textUnfinishedOpen), tone: kittui.StyleFail, area: areaSystem}
		if m.revertLeft(o) == "" {
			l.mid = m.text.Lookup(textRevertNow)
		}
		out = append(out, l)
	}
	return out
}

// revertExplain is what happens to the changes of the group with the title, wrapped to the width.
func (m *Model) revertExplain(title kittui.TextID, width int) []string {
	text := textRevertExplain
	if title == textUnfinishedTitle {
		text = textUnfinishedExplain
	}
	return m.wrapped(2, kittui.StyleHint, m.text.Lookup(text), width)
}

// revertBlock is a group of open orders: its title, what happens to the changes and a line per order,
// as many of them as rows allow. The explanation drops out first.
func (m *Model) revertBlock(title kittui.TextID, lines []ovLine, rows, width, labelW int, sel string) ovBlock {
	explain := m.revertExplain(title, width)
	if rows < 1+len(explain)+1 {
		explain = nil
	}
	b := m.lineSection(title, "", lines, rows-1-len(explain), width, labelW, sel)
	// The explanation sits between the title and the lines.
	for i := range b.items {
		b.items[i].rect.Y += len(explain)
	}
	b.lines = append(b.lines[:1], append(explain, b.lines[1:]...)...)
	return b
}

// revertOpen asks for the confirmation of the selected order. An order past its deadline is being taken back already,
// so there is nothing left to confirm. One whose change does not stand leads to the journal instead.
func (m *Model) revertOpen(id string) tea.Cmd {
	for _, o := range m.rev.list {
		if o.ID != id {
			continue
		}
		if o.Unfinished {
			return m.openTab(areaHost, kittui.TabID(pageChanges))
		}
		if m.revertLeft(o) == "" {
			m.warn(m.text.Lookup(textRevertTooLate))
			return nil
		}
		t := m.text
		at := o.At.In(m.loc).Format(lastRunLayout)
		m.askChange(t.Lookup(textRevertAsk, o.Made.In(m.loc).Format(lastRunLayout)), t.Lookup(textRevertWhat, at), false, false, nil,
			[]string{"qhost host confirm " + id}, func() tea.Cmd { return m.runRevertConfirm(id) }, nil)
		return nil
	}
	return nil
}

func (m *Model) runRevertConfirm(id string) tea.Cmd {
	return m.runHost(HostRequest{Args: []string{"host", "confirm", id}, Terminal: true}, func(out []byte, err error) tea.Cmd {
		if err != nil {
			m.hostFailed(out, err, true)
		} else {
			m.result = m.text.Lookup(textRevertDone)
		}
		return tea.Batch(m.readRevert(), m.refreshGuide())
	})
}
