package tui

import (
	"context"
	"errors"
	"net/netip"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// The section of the blocked addresses lists what fail2ban and CrowdSec block now, as `qhost software bans` does: the
// host service reads them, without root for the person. Lifting a ban is a change of the host as root, so it ends in
// the question of a root action with the exact command. Every name and address in the list comes from those tools and
// is untrusted: it is shown escaped and given to the action as an argument, never put into a command line.

const (
	// actUnban lifts the ban of the address marked on Security > Firewall > Blocked addresses.
	actUnban kittui.ActionID = "unban"
	// actShowBans opens that section from the number of bans on Security > Assessment.
	actShowBans kittui.ActionID = "showbans"
)

// banKeys are the actions of the section and of the way to it: u lifts a ban, b shows the bans.
func banKeys() []kittui.Action {
	return []kittui.Action{act(actUnban, kittui.LevelLetter, textKeyBanLift, "u"), act(actShowBans, kittui.LevelLetter, textKeyShowBans, "b")}
}

// BanLister reads the blocked addresses from the host service. A HostProposals that also implements it makes the
// section list them; HostChannel does.
type BanLister interface {
	Bans(ctx context.Context) (control.SoftwareBansResult, error)
}

func (h *HostChannel) Bans(ctx context.Context) (res control.SoftwareBansResult, err error) {
	err = client.Do(ctx, h.endpoint, client.CallTimeout, control.HostSoftwareBansCommand, nil, &res)
	return res, err
}

// banState is what the section holds. gen separates the answer of a read that was overtaken.
type banState struct {
	list    *kittui.List
	byID    map[kittui.ItemID]control.SoftwareBan
	res     control.SoftwareBansResult
	gen     int
	read    bool
	reading bool
	// problem is why the last read failed, in words; empty while it did not.
	problem string
}

type bansMsg struct {
	gen int
	res control.SoftwareBansResult
	err error
}

func (msg bansMsg) applyTo(m *Model) { m.applyBans(msg) }

func (m *Model) newBanList() (*kittui.List, error) {
	l, err := kittui.NewList(kittui.ListSpec{Columns: []kittui.Column{
		{Title: textBanColTool}, {Title: textBanColJail, Optional: true}, {Title: textBanColAddress, Flex: true},
		{Title: textBanColSince, Optional: true}, {Title: textBanColEnds, Optional: true}},
		Keys: listKeys(), Search: kittui.SearchByKey, Empty: textBanEmpty}, m.keys.Page(onFirewall), m.text)
	if err != nil {
		return nil, err
	}
	l.SetFocused(m.zone == kittui.ZoneRows)
	return l, nil
}

// showBans reads the section when it opens and nothing was read yet.
func (m *Model) showBans() tea.Cmd {
	if m.sec.bn.read {
		return nil
	}
	return m.readBans()
}

// readBans reads the list from the host service off the event loop.
func (m *Model) readBans() tea.Cmd {
	p := &m.sec.bn
	r, ok := m.hostProps.(BanLister)
	if !ok {
		p.problem = m.text.Lookup(textAnoNoChannel)
		return nil
	}
	if p.list == nil {
		l, err := m.newBanList()
		if err != nil {
			p.problem = m.serviceProblem(err, textBanFailed)
			return nil
		}
		p.list, p.byID = l, map[kittui.ItemID]control.SoftwareBan{}
	}
	p.gen++
	p.reading = true
	gen, ctx := p.gen, m.ctx
	return func() tea.Msg {
		res, err := r.Bans(ctx)
		return bansMsg{gen: gen, res: res, err: err}
	}
}

func (m *Model) applyBans(msg bansMsg) {
	p := &m.sec.bn
	if msg.gen != p.gen {
		return
	}
	p.reading = false
	if msg.err != nil {
		p.problem = m.serviceProblem(msg.err, textBanFailed)
		return
	}
	// The ID of a row is its place in the list: the names of the tools are untrusted and may hold characters no ID can.
	before, marked := m.selectedBan()
	p.problem, p.read, p.res = "", true, msg.res
	clear(p.byID)
	items := make([]kittui.ListItem, 0, len(msg.res.Bans))
	mark := kittui.ItemID("")
	for i, b := range msg.res.Bans {
		id := kittui.ItemID("b" + strconv.Itoa(i))
		p.byID[id] = b
		items = append(items, kittui.ListItem{ID: id, Cells: m.banCells(b)})
		if marked && b == before {
			mark = id
		}
	}
	if err := p.list.SetItems(items); err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return
	}
	if mark != "" {
		p.list.Select(mark)
	}
	// The Assessment shows the same number: keep it in step with what was just read.
	if b := &m.sec.as.bans; b.known && !b.failed {
		b.n = len(msg.res.Bans)
	}
}

// banToolName is the name of a blocking tool as its makers write it.
func banToolName(tool string) string {
	if tool == control.BanToolCrowdSec {
		return "CrowdSec"
	}
	return tool
}

// banCells are the cells of a row: tool, jail or scenario, address, start and end.
func (m *Model) banCells(b control.SoftwareBan) []string {
	return []string{kittui.Escape(banToolName(b.Tool)), kittui.Escape(b.Jail), kittui.Escape(b.Address), m.banTime(b.Since, textNoValue), m.banTime(b.Until, textBanNoEnd)}
}

// banTime is a time of a ban in the local zone; none says what the column shows where the tool gives no time.
func (m *Model) banTime(t *time.Time, none kittui.TextID) string {
	if t == nil {
		return m.text.Lookup(none)
	}
	return t.In(m.loc).Format("2006-01-02 15:04")
}

// selectedBan is the entry under the cursor.
func (m *Model) selectedBan() (control.SoftwareBan, bool) {
	p := &m.sec.bn
	if !p.read || p.list == nil {
		return control.SoftwareBan{}, false
	}
	id, ok := p.list.Selected()
	b, found := p.byID[id]
	return b, ok && found
}

// banLiftable says whether qhost lifts the ban: CrowdSec bans of a range are not, because cscli matches a range by
// what it contains and never exactly.
func banLiftable(b control.SoftwareBan) bool {
	if b.Tool != control.BanToolCrowdSec {
		return b.Tool == control.BanToolFail2ban
	}
	a, err := netip.ParseAddr(b.Address)
	return err == nil && a.Zone() == ""
}

// banLiftOffered says whether lifting is offered for the marked ban.
func (m *Model) banLiftOffered() bool {
	b, ok := m.selectedBan()
	return ok && banLiftable(b) && !m.sec.bn.list.Searching()
}

// bansHints are the keys of the section.
func (m *Model) bansHints() []kittui.Hint {
	if !m.banLiftOffered() {
		return nil
	}
	return []kittui.Hint{{Action: actUnban, Label: textKeyBanLift, Priority: 3}}
}

// bansAction is the action of a key of the section; nil for a key that is none there.
func (m *Model) bansAction(id kittui.ActionID) func() tea.Cmd {
	if id == actUnban && m.banLiftOffered() {
		return m.askBanLift
	}
	return nil
}

// askBanLift asks to lift the ban of the marked address. The question names the address and the tool; the dialog
// shows the exact command. The jail and the address go to the action as its arguments, which it checks again.
func (m *Model) askBanLift() tea.Cmd {
	b, ok := m.selectedBan()
	if !ok || !m.banLiftOffered() {
		return nil
	}
	t := m.text
	a := hostAsk{id: hostchange.ActionFail2banUnban, args: []string{b.Jail, b.Address}, then: func(bool) tea.Cmd { return m.readBans() },
		question: t.Lookup(textAskBanLiftF2b, kittui.Escape(b.Address), kittui.Escape(b.Jail)),
		lead:     []kittui.DialogLine{{Text: t.Lookup(textBanLeadF2b), Style: kittui.StyleHint}}}
	if b.Tool == control.BanToolCrowdSec {
		a.id, a.args = hostchange.ActionCrowdSecUnban, []string{b.Address}
		a.question = t.Lookup(textAskBanLiftCS, kittui.Escape(b.Address))
		a.lead = []kittui.DialogLine{{Text: t.Lookup(textBanLeadCS), Style: kittui.StyleHint}}
	}
	m.askHost(a, nil)
	return nil
}

// serviceProblem is why a read of the host service failed, in words a person without admin training understands;
// failed is the text for any other reason.
func (m *Model) serviceProblem(err error, failed kittui.TextID) string {
	t := m.text
	var remote *control.Error
	switch {
	case errors.Is(err, client.ErrNotRunning):
		return t.Lookup(textAnoNotRunning)
	case errors.As(err, &remote) && (remote.Code == control.CodeNotAdmin || remote.Code == control.CodeNoAccess):
		return t.Lookup(textAnoNotAdmin)
	case errors.As(err, &remote):
		return t.Lookup(failed, kittui.Escape(remote.Message))
	}
	return t.Lookup(failed, kittui.Escape(err.Error()))
}

// banNotes are the sentences above the list for the states of the tools, as the warnings of `qhost software bans`.
func (m *Model) banNotes() (warn, hint []string) {
	t, res := m.text, m.sec.bn.res
	installed := 0
	for _, tl := range res.Tools {
		if tl.State != control.BanStateNotInstalled {
			installed++
		}
	}
	if installed == 0 {
		hint = append(hint, t.Lookup(textBanNoTool))
	}
	blocking := 0
	for _, tl := range res.Tools {
		name := banToolName(tl.Tool)
		switch tl.State {
		case control.BanStateNotInstalled:
			if installed > 0 {
				hint = append(hint, t.Lookup(textBanNotInstalled, name))
			}
		case control.BanStateNotRunning:
			warn = append(warn, t.Lookup(textBanNotRunning, name))
		case control.BanStateNoReadKey:
			warn = append(warn, t.Lookup(textBanNoReadKey, name))
		case control.BanStateVaultLocked:
			warn = append(warn, t.Lookup(textBanVaultLocked, name))
		}
		if tl.State != control.BanStateNotInstalled && tl.State != control.BanStateNotRunning {
			blocking++
		}
	}
	if blocking > 1 {
		hint = append(hint, t.Lookup(textBanBoth))
	}
	if res.Skipped > 0 {
		warn = append(warn, t.Lookup(textBanSkipped, res.Skipped))
	}
	if res.Truncated {
		warn = append(warn, t.Lookup(textBanTruncated))
	}
	return warn, hint
}

// bansView draws the section: the notes on the tools, the list, and under it why the marked row cannot be lifted, or
// what the list is while there is room.
func (m *Model) bansView(width, height int) string {
	p, t := &m.sec.bn, m.text
	if !p.read {
		var lines []string
		switch {
		case p.problem != "":
			lines = m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(kittui.TextError, p.problem), width)
		case p.reading:
			lines = []string{m.line(detailIndent, kittui.StyleHint, t.Lookup(textSecReading), width)}
		default:
			lines = []string{m.line(detailIndent, kittui.StyleHint, t.Lookup(textFwNotRead), width)}
		}
		return strings.Join(lines[:min(len(lines), height)], "\n")
	}
	warn, hint := m.banNotes()
	var top, bottom []string
	for _, w := range warn {
		top = append(top, m.wrapped(detailMargin, kittui.StyleWarn, w, width)...)
	}
	for _, h := range hint {
		top = append(top, m.wrapped(detailMargin, kittui.StyleHint, h, width)...)
	}
	if p.problem != "" {
		top = append(top, m.wrapped(detailMargin, kittui.StyleFail, t.Lookup(kittui.TextError, p.problem), width)...)
	}
	if b, ok := m.selectedBan(); ok && !banLiftable(b) {
		bottom = m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textBanRange), width)
	} else {
		bottom = m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textBanExplain), width)
	}
	if height-minListRows < len(top)+len(bottom)+1 {
		bottom = nil
	}
	if height-minListRows < len(top) {
		top = top[:max(height-minListRows, 0)]
	}
	if len(bottom) > 0 {
		bottom = append([]string{""}, bottom...)
	}
	view := m.listView(p.list, width, height-len(top)-len(bottom), len(top))
	return strings.Join(append(append(top, view), bottom...), "\n")
}

// bansFooter is the key line of the section.
func (m *Model) bansFooter(common, nav []kittui.Hint) []kittui.Hint {
	p := &m.sec.bn
	if !p.read {
		return append(common, nav...)
	}
	if p.list.Searching() {
		return m.listFooter(p.list, len(p.res.Bans), textKeyBanLift, nil, nil)
	}
	own := m.bansHints()
	if len(p.byID) > 0 {
		own = append(own, kittui.Hint{Action: actSearch, Label: kittui.TextKeySearch, Priority: 1})
	}
	return append(append(own, common...), nav...)
}
