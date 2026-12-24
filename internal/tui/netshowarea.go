package tui

import (
	"context"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// The tab Addresses of the Network area shows what the host looks like on the network and whether its domains are set
// up for it: interfaces with their addresses, routes, the public address and, for each domain, whether its DNS record
// points to this host and when its certificate ends. It reads without root and changes nothing about the network. The
// only things it writes are the list of domains entered by hand and the switch of the lookup of the public address,
// both as a question of a root action, like every change of the host.

// netPage is a sub-tab of the Network area: its tab ID.
type netPage string

const (
	netVPN       netPage = "network"
	netAddresses netPage = "addresses"
)

// onNetAddresses is the page of the key table of the tab.
const onNetAddresses = string(areaNetwork) + "/" + string(netAddresses)

// formNSDomain is the form that adds a domain by hand.
const formNSDomain formKind = 916

const fieldNSDomain = "domain"

func networkTabs() []kittui.Tab {
	return []kittui.Tab{{ID: kittui.TabID(netVPN), Title: textNetTabVPN}, {ID: kittui.TabID(netAddresses), Title: textNetTabAddresses}}
}

// netShowState is what the interface knows of the network display.
type netShowState struct {
	page netPage
	// src reads, and check, where set, then checks the domains that src only named; a nil src reads nothing, as in tests.
	src   func(context.Context) (netshow.Report, error)
	check func(context.Context, netshow.Report) netshow.Report
	// reading is set while a read or its checks run, again when something changed meanwhile, so that another follows.
	reading, again bool
	gen            int
	loaded         bool
	rep            netshow.Report
	// err is the last failed read; the report of the read before stays shown.
	err  error
	list *kittui.List
	lang i18n.Lang
}

// netShowMsg is what a read found; unchecked says that the checks of the domains follow.
type netShowMsg struct {
	gen       int
	rep       netshow.Report
	err       error
	unchecked bool
}

func netPageOf(tab kittui.TabID) netPage {
	if netPage(tab) == netAddresses {
		return netAddresses
	}
	return netVPN
}

// readNetShow reads and checks off the event loop, unless a read is under way: with many domains the checks can take
// minutes, and starting over on every visit would never end them.
func (m *Model) readNetShow() tea.Cmd {
	p, ctx := &m.ts.nw, m.ctx
	if p.src == nil || p.reading {
		return nil
	}
	p.reading = true
	p.gen++
	gen, src, unchecked := p.gen, p.src, p.check != nil
	return func() tea.Msg {
		rep, err := src(ctx)
		return netShowMsg{gen, rep, err, unchecked && err == nil}
	}
}

// step shows what was read. The names alone show only before the first checks ended; after that the last results stay
// until the new ones are there.
func (msg netShowMsg) step(m *Model) tea.Cmd {
	p := &m.ts.nw
	if msg.gen != p.gen {
		return nil
	}
	p.err = msg.err
	if msg.err == nil && !(msg.unchecked && p.loaded) {
		p.rep, p.loaded = msg.rep, true
		m.fillNetDomains()
	}
	if msg.unchecked {
		ctx, check := m.ctx, p.check
		return func() tea.Msg { return netShowMsg{gen: msg.gen, rep: check(ctx, msg.rep)} }
	}
	p.reading = false
	if p.again {
		p.again = false
		return m.readNetShow()
	}
	return nil
}

// selectNetTab shows the page of a sub-tab and reads what it shows.
func (m *Model) selectNetTab(tab kittui.TabID) tea.Cmd {
	m.ts.nw.page = netPageOf(tab)
	m.setZone(kittui.ZoneSubtabs)
	return m.readOwnArea()
}

// networkView draws the page of the Network area that is shown.
func (m *Model) networkView(width, height int) string {
	if m.ts.nw.page == netAddresses {
		return m.netShowView(width, height)
	}
	return m.tailscaleView(width, height)
}

func (m *Model) netShowView(width, height int) string {
	p, t := &m.ts.nw, m.text
	if !p.loaded {
		line := m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textNSReading), width)
		if p.err != nil {
			line = m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(kittui.TextError, t.Lookup(textNSFailed, p.err.Error())), width)
		}
		return strings.Join(line[:min(len(line), height)], "\n")
	}
	if p.lang != m.lang {
		m.fillNetDomains()
	}
	var stale []string
	if p.err != nil {
		stale = m.wrapped(detailMargin, kittui.StyleWarn, t.Lookup(textNSStale), width)
	}
	listHeight := min(max(len(p.rep.Domains)+3, 5), max(height/2, 5))
	top := m.netShowPanels(width)
	room := max(height-listHeight-len(stale), 0)
	top = top[:min(len(top), room)]
	if p.list != nil {
		p.list.SetFocused(m.focus() == kittui.ZoneRows)
	}
	lines := append(append(stale, top...), m.listView(p.list, width, listHeight, len(stale)+len(top)))
	return strings.Join(lines[:min(len(lines), max(height, 1))], "\n")
}

// netShowPanels are the panels over the list: the interfaces, the routes and the public address, then what the page does.
func (m *Model) netShowPanels(width int) []string {
	t, r := m.text, m.ts.nw.rep
	out := m.framed(t.Lookup(textNSIfaces), "", width, 0, func(w int) []string {
		var lines []string
		for _, i := range r.Interfaces {
			state := textNSIfaceDown
			if i.Up {
				state = textNSIfaceUp
			}
			addrs := make([]string, len(i.Addrs))
			for j, a := range i.Addrs {
				addrs[j] = a.String()
			}
			list := strings.Join(addrs, ", ")
			if list == "" {
				list = t.Lookup(textNSNoAddr)
			}
			lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, i.Name+" ("+t.Lookup(state)+"): "+list, w)...)
		}
		return lines
	})
	if len(r.Routes) > 0 {
		out = append(out, m.framed(t.Lookup(textNSRoutes), "", width, 0, func(w int) []string {
			var lines []string
			for _, rt := range r.Routes {
				text := t.Lookup(textNSRoute, rt.Dest.String(), rt.Iface)
				if rt.Default {
					text = t.Lookup(textNSRouteDefault, rt.Gateway.String(), rt.Iface)
				}
				lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, text, w)...)
			}
			return lines
		})...)
	}
	out = append(out, m.netPublicPanel(width)...)
	return append(out, m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textNSExplain), width)...)
}

func (m *Model) netPublicPanel(width int) []string {
	t, p := m.text, m.ts.nw.rep.Public
	state, body, style := textNSStOff, t.Lookup(textNSPublicOff), kittui.StyleText
	if p.Enabled {
		state = textNSStOn
		switch {
		case p.Err != "":
			body, style = t.Lookup(textNSPublicFailed, p.URL, p.Err), kittui.StyleWarn
		default:
			body = t.Lookup(textNSPublicOn, p.Addr.String(), p.URL)
		}
	}
	return m.framed(t.Lookup(textNSPublic), t.Lookup(state), width, 0, func(w int) []string {
		return m.wrapped(detailIndent, style, body, w)
	})
}

// fillNetDomains puts the domains of the report into the list, keeping the marked one.
func (m *Model) fillNetDomains() {
	p, t := &m.ts.nw, m.text
	marked := kittui.ItemID("")
	if p.list != nil {
		marked, _ = p.list.Selected()
	}
	if p.list == nil || p.lang != m.lang {
		l, err := kittui.NewList(kittui.ListSpec{Columns: []kittui.Column{{Title: textNSColDomain}, {Title: textNSColSource},
			{Title: textNSColDNS}, {Title: textNSColCert, Flex: true}}, Keys: listKeys(), Search: kittui.SearchNone, Empty: textNSEmpty},
			m.keys.Page(onNetAddresses), t)
		if err != nil {
			m.failure = t.Lookup(kittui.TextError, err.Error())
			return
		}
		p.list, p.lang = l, m.lang
	}
	items := make([]kittui.ListItem, 0, len(p.rep.Domains))
	for _, d := range p.rep.Domains {
		items = append(items, kittui.ListItem{ID: kittui.ItemID(d.Name), Cells: []string{d.Name, m.netSources(d), t.Lookup(netDNSText[d.DNS]), m.netCertText(d)}})
	}
	if err := p.list.SetItems(items); err != nil {
		m.failure = t.Lookup(kittui.TextError, err.Error())
		return
	}
	if marked != "" {
		p.list.Select(marked)
	}
}

var netDNSText = map[netshow.DNSState]kittui.TextID{"": textNSChecking, netshow.DNSHere: textNSDNSHere, netshow.DNSElsewhere: textNSDNSElsewhere,
	netshow.DNSNone: textNSDNSNone, netshow.DNSFailed: textNSDNSFailed}

func (m *Model) netSources(d netshow.Domain) string {
	var parts []string
	for _, s := range d.Sources {
		id := textNSSrcRoute
		if s == netshow.SourceManual {
			id = textNSSrcManual
		}
		parts = append(parts, m.text.Lookup(id))
	}
	return strings.Join(parts, ", ")
}

func (m *Model) netCertText(d netshow.Domain) string {
	t, day := m.text, d.NotAfter.In(m.loc).Format(time.DateOnly)
	switch d.Cert {
	case "":
		return t.Lookup(textNSChecking)
	case netshow.CertOK:
		return t.Lookup(textNSCertOK, day)
	case netshow.CertExpired:
		return t.Lookup(textNSCertExpired, day)
	case netshow.CertOtherName:
		return t.Lookup(textNSCertOther)
	}
	return t.Lookup(textNSCertNone)
}

// netShowKey is a key of the content of the tab: the list moves, esc leads up from it.
func (m *Model) netShowKey(id kittui.ActionID, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	p := &m.ts.nw
	if m.area != areaNetwork || p.page != netAddresses || m.focus() != kittui.ZoneRows || m.formShown() {
		return nil, false
	}
	if !p.loaded || p.list == nil {
		if id == actBack || id == actUp {
			m.setZone(m.above())
			return nil, true
		}
		return nil, false
	}
	_, handled := p.list.Update(msg)
	if !handled && (id == actUp || id == actBack) {
		m.setZone(m.above())
		return nil, true
	}
	return nil, handled
}

// markedNetDomain is the domain marked in the list.
func (m *Model) markedNetDomain() (netshow.Domain, bool) {
	p := &m.ts.nw
	if !p.loaded || p.list == nil {
		return netshow.Domain{}, false
	}
	id, ok := p.list.Selected()
	if !ok {
		return netshow.Domain{}, false
	}
	i := slices.IndexFunc(p.rep.Domains, func(d netshow.Domain) bool { return d.Name == string(id) })
	if i < 0 {
		return netshow.Domain{}, false
	}
	return p.rep.Domains[i], true
}

func (m *Model) netShowHints() []kittui.Hint {
	if !m.ts.nw.loaded {
		return nil
	}
	hints := []kittui.Hint{{Action: actAdd, Label: textKeyNSAdd, Priority: 3}}
	if d, ok := m.markedNetDomain(); ok && slices.Contains(d.Sources, netshow.SourceManual) {
		hints = append(hints, kittui.Hint{Action: actRemove, Label: textKeyNSRemove, Priority: 3})
	}
	label := textKeyNSPublicOn
	if m.ts.nw.rep.Public.Enabled {
		label = textKeyNSPublicOff
	}
	return append(hints, kittui.Hint{Action: actEdit, Label: label, Priority: 3})
}

// netShowAction runs a key of the tab; handled is false for a key it has no action for.
func (m *Model) netShowAction(id kittui.ActionID) (tea.Cmd, bool) {
	if !m.ts.nw.loaded {
		return nil, false
	}
	switch id {
	case actAdd:
		return m.openForm(m.netDomainForm()), true
	case actRemove:
		if d, ok := m.markedNetDomain(); ok && slices.Contains(d.Sources, netshow.SourceManual) {
			m.askHost(hostAsk{id: hostchange.ActionNetworkDomainRemove, args: []string{d.Name}, question: m.text.Lookup(textAskNSRemove, d.Name),
				then: m.netShowDone}, nil)
			return nil, true
		}
	case actEdit:
		m.askNetPublic(!m.ts.nw.rep.Public.Enabled)
		return nil, true
	}
	return nil, false
}

// netShowDone reads again after a change; a read that began before it is followed by another.
func (m *Model) netShowDone(bool) tea.Cmd {
	m.ts.nw.again = m.ts.nw.reading
	return m.readNetShow()
}

func (m *Model) askNetPublic(on bool) {
	t, a := m.text, hostAsk{id: hostchange.ActionNetworkPublic, args: []string{"off"}, question: m.text.Lookup(textAskNSPublicOff), then: m.netShowDone}
	if on {
		a.args, a.question = []string{"on"}, t.Lookup(textAskNSPublicOn, netshow.DefaultPublicURL)
		a.lead = []kittui.DialogLine{{Text: t.Lookup(textNSPublicNote), Style: kittui.StyleHint}}
		if u := m.ts.nw.rep.State.PublicURL; u != "" {
			a.question = t.Lookup(textAskNSPublicOn, u)
		}
	}
	m.askHost(a, nil)
}

func (m *Model) netDomainForm() *settingsForm {
	f := m.newSettingsForm(formNSDomain, textTitleNSDomain, []kittui.FormField{textField(fieldNSDomain, textFieldNSDomain, textHintNSDomain, "")})
	if f != nil {
		f.form.SetLead(textLeadNSDomain)
	}
	return f
}

func (m *Model) submitNetDomain(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	domain, err := routes.ValidDomain(strings.TrimSpace(v[fieldNSDomain].Text))
	if err != nil {
		f.problems(kittui.FormProblem{Field: fieldNSDomain, Cause: err.Error(), NextStep: m.text.Lookup(textFormFix)})
		return nil
	}
	a := hostAsk{id: hostchange.ActionNetworkDomainAdd, args: []string{domain}, question: m.text.Lookup(textAskNSAdd, domain), then: m.netShowDone}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}

// netShowFooter is the key line of the tab.
func (m *Model) netShowFooter(common []kittui.Hint) []kittui.Hint {
	return append(m.netShowHints(), common...)
}

// netShowSection is what the Overview says of the domains: one line for each deviation of the last read. It is left
// out while nothing is wrong or nothing was read.
func (m *Model) netShowSection(_ []stackRow, _ bool) (ovSection, bool) {
	if !m.ts.nw.loaded {
		return ovSection{}, false
	}
	var lines []ovLine
	for _, d := range m.ts.nw.rep.Deviations(m.now()) {
		lines = append(lines, ovLine{key: "net:" + d.Domain + ":" + string(d.Kind), label: d.Domain, word: m.text.Lookup(netDeviationText[d.Kind]),
			tone: kittui.StyleWarn, area: areaNetwork})
	}
	if len(lines) == 0 {
		return ovSection{}, false
	}
	return ovSection{area: areaNetwork, title: textAreaNetwork, groups: []ovGroup{{rank: rankAttention, kind: ovLines, title: textOvTitleAttention, lines: lines}}}, true
}

var netDeviationText = map[netshow.Kind]kittui.TextID{
	netshow.DevDNSElsewhere: textNSOvElsewhere, netshow.DevDNSNone: textNSOvNone, netshow.DevDNSFailed: textNSOvFailed,
	netshow.DevCertExpired: textNSOvExpired, netshow.DevCertSoon: textNSOvSoon, netshow.DevCertOtherName: textNSOvOther,
	netshow.DevCertNone: textNSOvNoCert,
}

func (m *Model) networkButtons() []kittui.Hint {
	if m.ts.nw.page == netAddresses {
		return m.netShowHints()
	}
	return m.vpnHints()
}

func (m *Model) networkFooter(common []kittui.Hint) []kittui.Hint {
	if m.ts.nw.page == netAddresses {
		return m.netShowFooter(common)
	}
	return m.vpnFooter(common)
}

func (m *Model) networkPageAction(id kittui.ActionID) (tea.Cmd, bool) {
	if m.ts.nw.page == netAddresses {
		return m.netShowAction(id)
	}
	return m.vpnAction(id)
}
