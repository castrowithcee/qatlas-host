package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/security/assess"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The Assessment page of the Security area lists what needs attention on the host, most urgent first, each finding
// with a sentence on why it matters. The score stands in the frame above the list and never without it. Reading as
// a user shows what that user can see, and says which checks need root; reading with root asks first and shows the
// exact sudo command, as the Firewall page does.

// secAssess is the Assessment page, the first tab of the area.
const secAssess securityPage = "assess"

// assessArgs are the arguments of the public command that reads the assessment with sudo.
var assessArgs = []string{"security", "assess", "--output", "json"}

// assessReadTimeout is how long the checks of the host may take.
const assessReadTimeout = 30 * time.Second

// assessLayout is how the time of the last check is shown.
const assessLayout = "2006-01-02 15:04"

// groupAccepted is the group of the accepted findings; the open ones stand in the group of their urgency.
const groupAccepted = "accepted"

func urgencyGroup(u assess.Urgency) string { return string(u) }

// assessState is what the page holds. src runs the checks as the user the interface runs as; nil reads nothing, as in
// tests.
type assessState struct {
	src     func(context.Context, Backend) assess.Report
	rep     assess.Report
	read    bool
	reading bool
	bans    banCount
	list    *kittui.List
	lang    i18n.Lang
}

// BanReader counts the addresses the ban tools block now, as the host service reads them. A HostProposals that also
// implements it makes the page show the count; HostChannel does.
type BanReader interface {
	BanCount(ctx context.Context) (int, error)
}

func (h *HostChannel) BanCount(ctx context.Context) (int, error) {
	var res control.SoftwareBansResult
	err := client.Do(ctx, h.endpoint, client.CallTimeout, control.HostSoftwareBansCommand, nil, &res)
	return len(res.Bans), err
}

// banCount is the number of bans the page shows; known is false without a way to ask, failed when the host service
// did not answer.
type banCount struct {
	n             int
	known, failed bool
}

type assessMsg struct {
	rep  assess.Report
	bans banCount
}

func (msg assessMsg) applyTo(m *Model) {
	s := &m.sec.as
	s.rep, s.bans, s.read, s.reading = msg.rep, msg.bans, true, false
	m.fillAssess()
}

// readAssessSystem runs the checks in this process, as 'qhost security assess' does: with root it also reads what only
// root can read, without it those checks say so.
func readAssessSystem(ctx context.Context, b Backend) assess.Report {
	ctx, cancel := context.WithTimeout(ctx, assessReadTimeout)
	defer cancel()
	return assess.Run(ctx, assess.SystemEnv(func(ctx context.Context) firewall.Report { return readFirewallSystem(ctx, b) }))
}

// readAssess runs the checks off the event loop.
func (m *Model) readAssess() tea.Cmd {
	s := &m.sec.as
	if s.src == nil || s.reading {
		return nil
	}
	s.reading = true
	src, ctx, b := s.src, m.ctx, m.backend
	bans, _ := m.hostProps.(BanReader)
	return func() tea.Msg {
		msg := assessMsg{rep: src(ctx, b)}
		if bans != nil && slices.ContainsFunc(msg.rep.Checks, func(c assess.Check) bool { return c.ID == "ban-tool" && c.State == assess.StateOK }) {
			n, err := bans.BanCount(ctx)
			msg.bans = banCount{n: n, known: true, failed: err != nil}
		}
		return msg
	}
}

// showAssess reads the page when it opens and nothing was read yet.
func (m *Model) showAssess() tea.Cmd {
	if m.sec.as.read {
		return nil
	}
	return m.readAssess()
}

// reloadAssess reads again: as root in this process, otherwise with root after the question that shows the exact
// sudo command.
func (m *Model) reloadAssess() tea.Cmd {
	if m.euid() == 0 {
		return m.readAssess()
	}
	t := m.text
	m.askSudo(sudoAsk{title: textTitleReadRoot, question: t.Lookup(textAskAssess), consequence: t.Lookup(textWhatAssess), args: assessArgs,
		done: func(r sudoRun) tea.Cmd {
			var rep assess.Report
			if r.decode(&rep) && !rep.CheckedAt.IsZero() {
				m.msgs.Settle("read.assess")
				m.sec.as.rep, m.sec.as.read = rep, true
				m.fillAssess()
			} else {
				m.failAs("read.assess", r.problem)
			}
			return nil
		}})
	return nil
}

// assessDone reads again with root after a change: the page shows the new state.
func (m *Model) assessDone(bool) tea.Cmd {
	return m.runHost(HostRequest{Args: assessArgs}, func(out []byte, err error) tea.Cmd {
		r := sudoRun{out: out}
		var rep assess.Report
		if err == nil && r.decode(&rep) && !rep.CheckedAt.IsZero() {
			m.sec.as.rep, m.sec.as.read = rep, true
			m.fillAssess()
		}
		return nil
	})
}

// findings are the rows of the list: the open findings, the accepted ones, and the acceptances no finding matched,
// which stand with their ID so that they can be withdrawn.
func (s *assessState) findings() []assess.Finding {
	out := slices.Concat(s.rep.Findings, s.rep.Accepted)
	for _, u := range s.rep.Unmatched {
		out = append(out, assess.Finding{ID: u.ID, Subject: u.ID, Accepted: &assess.Accepted{Reason: u.Reason, Time: u.Time}})
	}
	return out
}

// selectedFinding is the finding under the cursor; false on a group row or before the first read.
func (m *Model) selectedFinding() (assess.Finding, bool) {
	s := &m.sec.as
	if !s.read || s.list == nil {
		return assess.Finding{}, false
	}
	id, ok := s.list.Selected()
	if !ok {
		return assess.Finding{}, false
	}
	i := slices.IndexFunc(s.findings(), func(f assess.Finding) bool { return f.ID == string(id) })
	if i < 0 {
		return assess.Finding{}, false
	}
	return s.findings()[i], true
}

// fillAssess sets the rows of the list from the last read, in the language of the interface.
func (m *Model) fillAssess() {
	s, t := &m.sec.as, m.text
	marked := kittui.ItemID("")
	if s.list != nil {
		marked, _ = s.list.Selected()
	}
	if s.list == nil || s.lang != m.lang {
		l, err := m.newAssessList()
		if err != nil {
			m.fail(err.Error())
			return
		}
		s.list, s.lang = l, m.lang
	}
	var items []kittui.ListItem
	for _, f := range s.findings() {
		group, note := urgencyGroup(f.Urgency), t.Lookup(textAsNoFix)
		if f.Fix != nil {
			note = t.Lookup(textAsFixable)
		}
		if f.Accepted != nil {
			group, note = groupAccepted, kittui.Escape(f.Accepted.Reason)
		}
		items = append(items, kittui.ListItem{ID: kittui.ItemID(f.ID), Group: group, Cells: []string{kittui.Escape(m.findingSubject(f)), note}})
	}
	groups := make([]kittui.ListGroup, 0, 4)
	for _, g := range []struct {
		key   string
		title kittui.TextID
	}{{urgencyGroup(assess.Critical), textAsCritical}, {urgencyGroup(assess.Important), textAsImportant}, {urgencyGroup(assess.Note), textAsNote}, {groupAccepted, textAsAccepted}} {
		groups = append(groups, kittui.ListGroup{Key: g.key, Title: t.Lookup(g.title)})
	}
	for _, step := range []func() error{func() error { return s.list.SetItems(items) }, func() error { return s.list.SetGroups(groups) }} {
		if err := step(); err != nil {
			m.fail(err.Error())
			return
		}
	}
	// Without a mark the cursor starts on the first finding as drawn, which is the first item: the list orders its
	// own groups by the order of SetGroups only once drawn.
	switch {
	case marked != "":
		s.list.Select(marked)
	case len(items) > 0:
		s.list.Select(items[0].ID)
	}
}

func (m *Model) newAssessList() (*kittui.List, error) {
	l, err := kittui.NewList(kittui.ListSpec{Menu: true, Columns: []kittui.Column{{Title: textColAsFinding}, {Title: textColAsNote, Flex: true, Optional: true, Dimmed: true}},
		Keys: listKeys(), Search: kittui.SearchNone, Empty: textAsEmpty, Outline: true}, m.keys.Page(onAssess), m.text)
	if err == nil {
		l.SetGrouped(true)
	}
	return l, err
}

// idPrefix is the part of a finding ID before the colon: the kind of the finding, whatever its subject.
func idPrefix(id string) string {
	p, _, _ := strings.Cut(id, ":")
	return p
}

// findingSubject says what the finding is about in the language of the interface; a finding this version has no text
// for shows the English subject of the report.
func (m *Model) findingSubject(f assess.Finding) string {
	id := textAsSubject + kittui.TextID(idPrefix(f.ID))
	if _, ok := m.text.Find(id); !ok {
		return f.Subject
	}
	_, arg, _ := strings.Cut(f.ID, ":")
	switch idPrefix(f.ID) {
	case "container-port":
		_, name, _ := strings.Cut(f.Subject, " of the container ")
		return m.text.Lookup(id, arg, name)
	case "updates.security":
		if f.Fix != nil {
			return m.text.Lookup(id, len(f.Fix.Args))
		}
		return f.Subject
	case "port-reason", "admin", "sudo-no-password", "bans.fixed", "bans.database":
		return m.text.Lookup(id, arg)
	}
	return m.text.Lookup(id)
}

// findingWhy is the sentence on why the finding matters, in the language of the interface.
func (m *Model) findingWhy(f assess.Finding) string {
	if s, ok := m.text.Find(textAsWhy + kittui.TextID(idPrefix(f.ID))); ok {
		return s
	}
	return f.Why
}

// listKey is a key of a card, or of the content of Software, of the Changes, or of the Assessment page.
func (m *Model) listKey(id kittui.ActionID, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if m.cardKey(id) {
		return nil, true
	}
	if cmd, handled := m.changesPageKey(id, msg); handled {
		return cmd, true
	}
	if cmd, handled := m.softwareKey(id, msg); handled {
		return cmd, true
	}
	if cmd, handled := m.netShowKey(id, msg); handled {
		return cmd, true
	}
	return m.assessKey(id, msg)
}

// assessKey is a key of the content of the page: the list moves and folds, esc leads up from it. handled is false for
// every other key, which takes the way of the screen.
func (m *Model) assessKey(id kittui.ActionID, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	s := &m.sec.as
	if m.area != areaSecurity || m.sec.page != secAssess || m.focus() != kittui.ZoneRows || m.formShown() {
		return nil, false
	}
	if id == actBack {
		m.setZone(m.above())
		return nil, true
	}
	if !s.read || s.list == nil {
		return nil, false
	}
	_, handled := s.list.Update(msg)
	if !handled && id == actUp {
		m.leaveTop()
		return nil, true
	}
	return nil, handled
}

// assessView draws the frame with the score and the counts, the list and the marked finding.
func (m *Model) assessView(width, height int) string {
	s, t := &m.sec.as, m.text
	if s.read && s.lang != m.lang {
		m.fillAssess()
	}
	if !s.read {
		state := ""
		if s.reading {
			state = t.Lookup(textSecReading)
		}
		lines := m.framed(t.Lookup(textPageAssess), state, width, 0, func(int) []string {
			return m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textAsNotRead), width)
		})
		return strings.Join(lines[:min(len(lines), height)], "\n")
	}
	s.list.SetFocused(m.focus() == kittui.ZoneRows)
	top := m.cardsAbove(s.list, m.assessCards(), m.assessSummary(width), width, height)
	detail := m.assessDetail(width)
	room := height - len(top)
	if room-len(detail) >= 4 {
		room -= len(detail)
	} else {
		detail = nil
	}
	view := m.listView(s.list, width, max(room, 1), len(top))
	return strings.Join(slices.Concat(top, strings.Split(view, "\n"), detail), "\n")
}

// assessCards say which checks could not tell everything.
func (m *Model) assessCards() []tuiparts.Card {
	r, t := m.sec.as.rep, m.text
	var gaps []string
	for _, c := range r.Checks {
		if c.State != assess.StateOK && c.State != assess.StateFindings {
			gaps = append(gaps, fmt.Sprintf("%s (%s)", t.Lookup(textAsCheck+kittui.TextID(c.ID)), t.Lookup(textAsState+kittui.TextID(c.State))))
		}
	}
	if len(gaps) == 0 {
		return nil
	}
	card := tuiparts.Card{ID: "assess.gaps", Kind: kittui.NoticeWarning, Title: t.Lookup(textCardAsGaps), Text: t.Lookup(textAsGaps, strings.Join(gaps, ", "))}
	if !r.CheckedWithRoot && m.euid() != 0 {
		card.Text += " " + t.Lookup(textCardAsRoot)
		card.Button = reloadButton()
	}
	return []tuiparts.Card{card}
}

// assessSummary is the frame with the score, the open findings by urgency, and when and how the checks ran.
func (m *Model) assessSummary(width int) []string {
	r, t := m.sec.as.rep, m.text
	style := kittui.StyleText
	if r.Open.Critical > 0 {
		style = kittui.StyleFail
	} else if r.Open.Important > 0 {
		style = kittui.StyleWarn
	}
	return m.framed(t.Lookup(textPageAssess), t.Lookup(textAsScore, r.Score), width, 0, func(int) []string {
		with := t.Lookup(textAsWithoutRoot)
		if r.CheckedWithRoot {
			with = t.Lookup(textAsWithRoot)
		}
		out := []string{
			strings.Repeat(" ", detailIndent) + m.styles.Render(style, t.Lookup(textAsOpen, r.Open.Critical, r.Open.Important, r.Open.Note)),
			strings.Repeat(" ", detailIndent) + t.Lookup(textAsChecked, r.CheckedAt.In(m.loc).Format(assessLayout), with),
		}
		if b := m.sec.as.bans; b.known {
			id, args := textAsBans, []any{b.n}
			if b.failed {
				id, args = textAsBansFailed, nil
			}
			out = append(out, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(id, args...), width)...)
		}
		if !r.CheckedWithRoot && m.euid() != 0 && len(m.assessCards()) == 0 {
			out = append(out, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textAsNeedRoot), width)...)
		}
		return out
	})
}

// assessDetail is the frame of the marked finding: why it matters, what the fix does, and the reason it was accepted for.
func (m *Model) assessDetail(width int) []string {
	f, ok := m.selectedFinding()
	if !ok {
		return nil
	}
	t := m.text
	note := ""
	if f.Urgency != "" && f.Accepted == nil {
		note = t.Lookup(textAsUrgency + kittui.TextID(f.Urgency))
	}
	return m.framed(m.findingSubject(f), note, width, 0, func(w int) []string {
		var out []string
		if f.Why != "" {
			out = append(out, m.wrapped(detailIndent, kittui.StyleText, m.findingWhy(f), w)...)
		}
		switch {
		case f.Accepted != nil:
			out = append(out, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textAsAcceptedWhy, f.Accepted.Time.In(m.loc).Format(assessLayout), f.Accepted.Reason), w)...)
		case f.Fix != nil:
			out = append(out, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textAsFixWhat, fixCommand(f)), w)...)
		}
		return out
	})
}

// fixCommand is the host change that fixes the finding, as 'qhost host apply' takes it.
func fixCommand(f assess.Finding) string {
	return strings.Join(append([]string{f.Fix.Action}, f.Fix.Args...), " ")
}
