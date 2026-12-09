package tui

import (
	"context"
	"errors"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The Unusual activity page lists what the security watch of the host service found, newest first. The list is read
// from the host service, which an administrator may do without root. Marking the origin of an entry as known changes
// the list the service keeps, so it runs `sudo qhost host security known` after the question with the exact command.

// AnomalyReader reads the anomalies of the security watch from the host service. A HostProposals that also implements
// it makes the page show them; HostChannel does.
type AnomalyReader interface {
	Anomalies(ctx context.Context) (control.HostSecurityResult, error)
}

func (h *HostChannel) Anomalies(ctx context.Context) (res control.HostSecurityResult, err error) {
	err = client.Do(ctx, h.endpoint, client.CallTimeout, control.HostSecurityCommand, control.HostSecurityArgs{}, &res)
	return res, err
}

// anomalyState is what the page holds. gen separates the answer of a read that was overtaken.
type anomalyState struct {
	list    *kittui.List
	byID    map[kittui.ItemID]control.HostAnomaly
	items   []control.HostAnomaly
	gen     int
	read    bool
	reading bool
	// problem is why the last read failed, in words; empty while it did not.
	problem string
}

type anomaliesMsg struct {
	gen int
	res control.HostSecurityResult
	err error
}

func (msg anomaliesMsg) applyTo(m *Model) { m.applyAnomalies(msg) }

func newAnomalyList(keys *kittui.Keymap, text kittui.Translator) (*kittui.List, error) {
	no := text.Lookup(textNo)
	l, err := kittui.NewList(kittui.ListSpec{Columns: []kittui.Column{
		{Title: textColTime}, {Title: textAnoColWhat}, {Title: textColUser},
		{Title: textAnoColFrom, Flex: true},
		{Title: textAnoColKnown, Tone: func(cell string) kittui.TextStyle {
			if cell == no {
				return kittui.StyleWarn
			}
			return kittui.StyleText
		}}},
		Keys: listKeys(), Search: kittui.SearchByKey, Empty: textAnoEmpty}, keys, text)
	if err != nil {
		return nil, err
	}
	l.SetFocused(true)
	return l, nil
}

// showAnomalies reads the page when it opens and nothing was read yet.
func (m *Model) showAnomalies() tea.Cmd {
	if m.sec.an.read {
		return nil
	}
	return m.readAnomalies()
}

// readAnomalies reads the list off the event loop.
func (m *Model) readAnomalies() tea.Cmd {
	p := &m.sec.an
	r, ok := m.hostProps.(AnomalyReader)
	if !ok {
		p.problem = m.text.Lookup(textAnoNoChannel)
		return nil
	}
	if p.list == nil {
		l, err := newAnomalyList(m.keys.Page(onAnomalies), m.text)
		if err != nil {
			p.problem = m.anomalyProblem(err)
			return nil
		}
		p.list, p.byID = l, map[kittui.ItemID]control.HostAnomaly{}
	}
	p.gen++
	p.reading = true
	gen, ctx := p.gen, m.ctx
	return func() tea.Msg {
		res, err := r.Anomalies(ctx)
		return anomaliesMsg{gen: gen, res: res, err: err}
	}
}

func (m *Model) applyAnomalies(msg anomaliesMsg) {
	p := &m.sec.an
	if msg.gen != p.gen {
		return
	}
	p.reading = false
	if msg.err != nil {
		p.problem = m.anomalyProblem(msg.err)
		return
	}
	p.problem, p.read, p.items = "", true, msg.res.Anomalies
	clear(p.byID)
	items := make([]kittui.ListItem, 0, len(p.items))
	for _, a := range p.items {
		id := kittui.ItemID(strconv.FormatInt(a.ID, 10))
		p.byID[id] = a
		items = append(items, kittui.ListItem{ID: id, Cells: m.anomalyCells(a)})
	}
	if err := p.list.SetItems(items); err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
	}
}

// anomalyProblem is why the read failed, in words a person without admin training understands.
func (m *Model) anomalyProblem(err error) string {
	t := m.text
	var remote *control.Error
	switch {
	case errors.Is(err, client.ErrNotRunning):
		return t.Lookup(textAnoNotRunning)
	case errors.As(err, &remote) && (remote.Code == control.CodeNotAdmin || remote.Code == control.CodeNoAccess):
		return t.Lookup(textAnoNotAdmin)
	case errors.As(err, &remote):
		return t.Lookup(textAnoFailed, kittui.Escape(remote.Message))
	}
	return t.Lookup(textAnoFailed, kittui.Escape(err.Error()))
}

// anomalyCells are the cells of a row: time, what happened, user, where from or what, and whether the origin is known.
func (m *Model) anomalyCells(a control.HostAnomaly) []string {
	t := m.text
	what := a.Kind
	if _, ok := t.Find(textAnoKind + kittui.TextID(a.Kind)); ok {
		what = t.Lookup(textAnoKind + kittui.TextID(a.Kind))
	}
	var from []string
	for _, s := range []string{a.Address, a.Detail} {
		if s != "" {
			from = append(from, s)
		}
	}
	if a.Count > 0 {
		from = append(from, t.Lookup(textAnoAttempts, a.Count))
	}
	known := ""
	if a.Address != "" {
		known = t.Lookup(textNo)
		if a.Known {
			known = t.Lookup(textYes)
		}
	}
	return []string{a.Time.In(m.loc).Format("2006-01-02 15:04"), what, a.User, strings.Join(from, " "), known}
}

// securityList is the list of the page shown, nil where the page has none.
func (m *Model) securityList() *kittui.List {
	if m.sec.page != secAnomalies || !m.sec.an.read || m.sec.an.list == nil {
		return nil
	}
	return m.sec.an.list
}

// selectedAnomaly is the entry under the cursor.
func (m *Model) selectedAnomaly() (control.HostAnomaly, bool) {
	l := m.securityList()
	if l == nil {
		return control.HostAnomaly{}, false
	}
	id, ok := l.Selected()
	a, found := m.sec.an.byID[id]
	return a, ok && found
}

// knownOffered says whether marking is offered: the entry has an origin that is not known yet.
func (m *Model) knownOffered() bool {
	a, ok := m.selectedAnomaly()
	return ok && a.Address != "" && !a.Known && !m.sec.an.list.Searching()
}

// askKnown asks to mark the origin of the marked entry as known, with the exact sudo command.
func (m *Model) askKnown() tea.Cmd {
	a, ok := m.selectedAnomaly()
	if !ok || !m.knownOffered() {
		return nil
	}
	t := m.text
	m.askSudo(sudoAsk{title: textTitleKnown, question: t.Lookup(textAskKnown, kittui.Escape(a.Address)), consequence: t.Lookup(textWhatKnown),
		args: []string{"host", "security", "known", a.Address, "--output", "json"},
		done: func(r sudoRun) tea.Cmd {
			var res control.HostSecurityKnownResult
			if !r.decode(&res) || res.Address == "" {
				m.failure = t.Lookup(kittui.TextError, r.problem)
				return nil
			}
			m.result = t.Lookup(textAnoMarked, kittui.Escape(res.Address))
			return m.readAnomalies()
		}})
	return nil
}

// anomaliesView draws the page: the list, and under it what the watch does while there is room.
func (m *Model) anomaliesView(width, height int) string {
	p, t := &m.sec.an, m.text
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
	note := m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textAnoExplain), width)
	if height-minListRows < len(note)+1 {
		note = nil
	} else {
		note = append([]string{""}, note...)
	}
	view := m.listView(p.list, width, height-len(note), 0)
	return strings.Join(append([]string{view}, note...), "\n")
}

// anomaliesFooter is the key line of the page.
func (m *Model) anomaliesFooter(common, nav []kittui.Hint) []kittui.Hint {
	p := &m.sec.an
	if !p.read {
		return append(common, nav...)
	}
	if p.list.Searching() {
		return m.listFooter(p.list, len(p.items), textKeyKnown, nil, nil)
	}
	var own []kittui.Hint
	if m.knownOffered() {
		own = append(own, kittui.Hint{Action: actKnown, Label: textKeyKnown, Priority: 3})
	}
	if len(p.items) > 0 {
		own = append(own, kittui.Hint{Action: actSearch, Label: kittui.TextKeySearch, Priority: 1})
	}
	return append(append(own, common...), nav...)
}

// The System and Security areas share the keys of a list page; these route to the one that is shown.

// onSystemLists says whether the area shown takes its keys the way the System area does.
func (m *Model) onSystemLists() bool { return m.area == areaSystem || m.area == areaSecurity }

func (m *Model) sectionInput() kittui.InputFocus {
	if m.area != areaSecurity {
		return m.systemInput()
	}
	if l := m.securityList(); l != nil {
		return l.Input()
	}
	return kittui.InputNavigation
}

func (m *Model) sectionTyped(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if m.area != areaSecurity {
		return m.systemTyped(msg)
	}
	l := m.securityList()
	if l == nil {
		return nil, false
	}
	_, handled := l.Update(msg)
	return nil, handled
}

func (m *Model) sectionBack(msg tea.KeyPressMsg) tea.Cmd {
	if m.area != areaSecurity {
		return m.systemBack(msg)
	}
	if l := m.securityList(); l != nil {
		m.back(l, msg)
	}
	return nil
}

func (m *Model) sectionPosition() string {
	if m.area != areaSecurity {
		return m.systemPosition()
	}
	if l := m.securityList(); l != nil {
		return l.Position()
	}
	return ""
}
