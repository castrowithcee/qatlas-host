package tui

import (
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
	"strconv"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/routefound"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// routeRow is one row of the list: a route of qhost, or one domain of a router of labels.
type routeRow struct {
	id kittui.ItemID
	// route is set for a route of qhost, with what labels do to it.
	route *routes.Route
	taken routefound.RouteStatus
	// found is set for a row of labels, with the state and reasons of its domain.
	found   *routefound.Found
	domain  string
	state   routefound.State
	reasons []routefound.Reason
}

// routeRows are the routes of qhost, then those from labels: one row for each domain, and one for labels that name none.
func routeRows(data routeRead) []routeRow {
	var out []routeRow
	for _, r := range data.routes {
		out = append(out, routeRow{id: kittui.ItemID(r.Domain), route: &r, domain: r.Domain, taken: data.labels.Route(r.Domain)})
	}
	for i, f := range data.labels.Found {
		add := func(domain string, state routefound.State, reasons []routefound.Reason) {
			out = append(out, routeRow{id: kittui.ItemID("label " + strconv.Itoa(i) + " " + domain), found: &f, domain: domain, state: state, reasons: reasons})
		}
		switch {
		case len(f.Status.Domains) > 0:
			for _, d := range f.Status.Domains {
				add(d.Domain, d.State, d.Reasons)
			}
		case len(f.Domains()) > 0 && !f.Unnamed():
			for _, d := range f.Domains() {
				add(routefound.Clip(d), f.Status.State, f.Status.Reasons)
			}
		default:
			add("", f.Status.State, f.Status.Reasons)
		}
	}
	return out
}

var routeStateText = map[routefound.State]struct {
	text kittui.TextID
	tone kittui.TextStyle
}{
	routefound.StateActive:   {textRtActive, kittui.StyleOK},
	routefound.StateInactive: {textRtInactive, kittui.StyleFail},
	routefound.StateUnknown:  {textRtUnknown, kittui.StyleWarn},
}

var routeTakenText = map[routefound.RouteState]struct {
	text kittui.TextID
	tone kittui.TextStyle
}{
	routefound.RouteReplaced: {textRtReplaced, kittui.StyleWarn},
	routefound.RouteBlocked:  {textRtBlocked, kittui.StyleFail},
}

func (m *Model) routeCells(r routeRow) []string {
	t, p := m.text, &m.sw.rt
	word := func(id kittui.TextID, tone kittui.TextStyle) string {
		if id == "" {
			return ""
		}
		s := t.Lookup(id)
		p.tones[s] = tone
		return s
	}
	if r.route != nil {
		s := routeTakenText[r.taken.State]
		return []string{r.domain, m.routeTarget(*r.route), t.Lookup(certText[r.route.Cert]), word(s.text, s.tone)}
	}
	s := routeStateText[r.state]
	target := textRtTargetLabels
	if r.found.Proxy == routefound.ProxyCaddy {
		target = textRtTargetCaddy
	}
	domain := r.domain
	if domain == "" {
		domain = t.Lookup(textRtNoDomain)
	}
	return []string{domain, t.Lookup(target, r.found.Owner()), "", word(s.text, s.tone)}
}

func (m *Model) fillRoutes() {
	p, t := &m.sw.rt, m.text
	marked := kittui.ItemID("")
	if p.list != nil {
		marked, _ = p.list.Selected()
	}
	if p.list == nil || p.lang != m.lang {
		tones := map[string]kittui.TextStyle{}
		tone := func(cell string) kittui.TextStyle {
			if s, ok := tones[cell]; ok {
				return s
			}
			return kittui.StyleText
		}
		l, err := kittui.NewList(kittui.ListSpec{Menu: true, Columns: []kittui.Column{{Title: textColRtDomain}, {Title: textColRtTarget, Flex: true},
			{Title: textColRtCert, Optional: true}, {Title: textColRtState, Tone: tone}}, Keys: listKeys(), Search: kittui.SearchNone, Empty: textRtEmpty},
			m.keys.Page(onRoutes), t)
		if err != nil {
			m.fail(err.Error())
			return
		}
		p.list, p.lang, p.tones = l, m.lang, tones
	}
	p.rows = routeRows(p.data)
	items := make([]kittui.ListItem, 0, len(p.rows))
	for _, r := range p.rows {
		items = append(items, kittui.ListItem{ID: r.id, Cells: m.routeCells(r)})
	}
	if err := p.list.SetItems(items); err != nil {
		m.fail(err.Error())
		return
	}
	if marked != "" {
		p.list.Select(marked)
	}
}

// markedRow is the row marked in the list.
func (m *Model) markedRow() (routeRow, bool) {
	p := &m.sw.rt
	if !p.read || p.list == nil {
		return routeRow{}, false
	}
	id, ok := p.list.Selected()
	if !ok {
		return routeRow{}, false
	}
	for _, r := range p.rows {
		if r.id == id {
			return r, true
		}
	}
	return routeRow{}, false
}

// routesView draws the list, the card of the marked row, what could not be read and what routes from labels are.
func (m *Model) routesView(width, height int) string {
	p, t := &m.sw.rt, m.text
	if p.read && p.lang != m.lang {
		m.fillRoutes()
	}
	if !p.read {
		if p.err != nil {
			c := m.failedCard("routes.read", t.Lookup(textCardRoutesRead), p.err.Error(), false)
			return strings.Join(m.cardsAbove(nil, []tuiparts.Card{c}, nil, width, height), "\n")
		}
		return strings.Join(m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textRtReading), width), "\n")
	}
	return m.cardsOver(p.list, m.routesCards(), width, height, func(height int) string { return m.routesBody(width, height) })
}

func (m *Model) routesBody(width, height int) string {
	p, t := &m.sw.rt, m.text
	tail := []string{""}
	if r, ok := m.markedRow(); ok {
		tail = append(tail, m.routeCard(r, width)...)
	}
	// The list takes its rows and the two lines of its head, no more, so the card stands right below it.
	listHeight := min(max(height-len(tail), min(7, height)), max(len(p.rows)+3, 4))
	p.list.SetFocused(m.focus() == kittui.ZoneRows)
	lines := append([]string{m.listView(p.list, width, listHeight, 0)}, tail...)
	// The explanation shows only as a whole, so a small screen does not end in the middle of a sentence.
	if explain := m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textRtExplain), width); len(p.data.labels.Found) > 0 && listHeight+len(tail)+len(explain) <= height {
		lines = append(lines, explain...)
	}
	return strings.Join(lines[:min(len(lines), max(height, 1))], "\n")
}

// routeCard says why the marked row has its state. A route of qhost that no labels touch has none.
func (m *Model) routeCard(r routeRow, width int) []string {
	if r.route != nil && r.taken.State == "" {
		return nil
	}
	t := m.text
	title := r.domain
	if title == "" {
		title = r.found.Owner()
	}
	return m.framed(title, "", width, 0, func(w int) []string {
		var out []string
		add := func(style kittui.TextStyle, text string) {
			out = append(out, m.wrapped(detailIndent, style, text, w)...)
		}
		reasons := func(style kittui.TextStyle, list []routefound.Reason) {
			for _, reason := range list {
				add(style, "· "+m.reasonSentence(reason))
			}
		}
		switch r.taken.State {
		case routefound.RouteReplaced:
			add(kittui.StyleText, t.Lookup(textRtDetailReplaced, r.taken.By.Owner()))
			return out
		case routefound.RouteBlocked:
			add(kittui.StyleText, t.Lookup(textRtDetailBlocked, r.taken.By.Owner()))
			reasons(kittui.StyleFail, r.taken.By.Status.Reasons)
			return out
		}
		f := r.found
		add(kittui.StyleText, t.Lookup(textRtDetailSource, f.Owner(), m.foundWhere(*f)))
		if f.Rule != "" {
			add(kittui.StyleHint, t.Lookup(textRtDetailRule, routefound.Clip(f.Rule)))
		}
		switch {
		case f.Proxy == routefound.ProxyCaddy:
			add(kittui.StyleHint, t.Lookup(textRtDetailCaddy))
		case r.state == routefound.StateActive:
			add(kittui.StyleOK, t.Lookup(textRtDetailActive))
		}
		reasons(routeStateText[r.state].tone, r.reasons)
		reasons(kittui.StyleHint, f.Status.Hints)
		if _, ok := m.routeInstead(); ok {
			add(kittui.StyleHint, t.Lookup(textRtDetailInstead))
		}
		return out
	})
}

func (m *Model) foundWhere(f routefound.Found) string {
	t, name := m.text, routefound.Clip(f.Container)
	switch {
	case f.Running && !f.InCompose:
		return t.Lookup(textRtInContainer, name)
	case f.Running:
		return t.Lookup(textRtInBoth, name)
	}
	return t.Lookup(textRtInCompose)
}
