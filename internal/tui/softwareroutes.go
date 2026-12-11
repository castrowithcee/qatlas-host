package tui

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/routefound"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// The Routes page of the Software area lists the routes from a domain to an app that qhost leads for the reverse proxy,
// and shows the Traefik labels that stacks and containers carry already, which qhost never changes. n adds a route to a
// service of a stack and d removes the marked one, both through the question of a root action as every change does.

// softwarePage is a sub-tab of the area: its tab ID. The recipes keep the ID the area has always had.
type softwarePage string

const (
	swRecipes softwarePage = "software"
	swRoutes  softwarePage = "routes"
)

// onRoutes is the page of the key table of the Routes page.
const onRoutes = string(areaSoftware) + "/" + string(swRoutes)

func softwareTabs() []kittui.Tab {
	return []kittui.Tab{{ID: kittui.TabID(swRecipes), Title: textPageRecipes}, {ID: kittui.TabID(swRoutes), Title: textPageRoutes}}
}

// screenTab is the sub-tab of a screen that is an area of its own: the area, or the page of Software.
func (m *Model) screenTab() kittui.TabID {
	if m.area == areaSoftware && m.sw.page == swRoutes {
		return kittui.TabID(swRoutes)
	}
	if m.area == areaNetwork && m.ts.nw.page == netAddresses {
		return kittui.TabID(netAddresses)
	}
	return kittui.TabID(m.area)
}

// submitSoftwareForm submits the forms that set up software of the host: a recipe, a route and the hub of the own
// VPN.
func (m *Model) submitSoftwareForm(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	switch f.kind {
	case formRoute:
		return m.submitRoute(f, v)
	case formVPNSetup:
		return m.submitVPNSetup(f, v)
	case formVPNJoin:
		return m.submitVPNJoin(f, v)
	case formVPNInvite, formVPNAccept, formVPNRemove, formVPNCopy, formVPNDevice:
		return m.submitVPNHubForm(f, v)
	case formVPNTakeOver:
		return m.submitVPNTakeOver(f, v)
	case formVPNMoveExport, formVPNMoveImport:
		return m.submitVPNMove(f, v)
	case formNSDomain:
		return m.submitNetDomain(f, v)
	}
	return m.submitRecipe(f, v)
}

// softwarePageAction gives a key of an action to the page of Software shown.
func (m *Model) softwarePageAction(id kittui.ActionID) (tea.Cmd, bool) {
	if m.sw.page == swRoutes {
		return m.routeAction(id)
	}
	return m.softwareAction(id)
}

func (m *Model) routesShown() bool { return m.area == areaSoftware && m.sw.page == swRoutes }

// formRoute is the form that adds a route.
const formRoute formKind = formResources + 1

const (
	fieldRtDomain  = "domain"
	fieldRtTarget  = "target"
	fieldRtCert    = "cert"
	fieldRtStack   = "stack"
	fieldRtService = "service"
	fieldRtPort    = "port"
)

// routeRead is what one read of the page finds: the routes, the labels found and what could not be read.
type routeRead struct {
	routes []routes.Route
	found  []routefound.Found
	notes  []string
}

type routeState struct {
	// src reads the page; nil reads nothing, as in tests.
	src     func(context.Context) (routeRead, error)
	gen     int
	reading bool
	read    bool
	err     error
	data    routeRead
	list    *kittui.List
	lang    i18n.Lang
}

type routeMsg struct {
	gen   int
	found routeRead
	err   error
}

func (msg routeMsg) applyTo(m *Model) {
	p := &m.sw.rt
	if msg.gen != p.gen {
		return
	}
	p.reading, p.err = false, msg.err
	if msg.err != nil {
		return
	}
	p.read, p.data = true, msg.found
	m.fillRoutes()
}

// routesReadTimeout bounds one read, so that a service that hangs never holds the page.
const routesReadTimeout = 90 * time.Second

// backendFound reads the stacks and containers through the service channel.
type backendFound struct{ b Backend }

func (f backendFound) Stacks(ctx context.Context) ([]control.StacksResult, error) {
	r, err := f.b.Stacks(ctx)
	return []control.StacksResult{r}, err
}

func (f backendFound) Containers(ctx context.Context) ([]control.ContainerGroup, error) {
	l, err := f.b.Containers(ctx)
	return l.Groups, err
}

func (f backendFound) Container(ctx context.Context, name string) (control.ContainerDetail, error) {
	return f.b.Container(ctx, name)
}

// readRoutesSystem reads the list of routes without root and the labels found through the service.
func readRoutesSystem(b Backend) func(context.Context) (routeRead, error) {
	return func(ctx context.Context) (routeRead, error) {
		ctx, cancel := context.WithTimeout(ctx, routesReadTimeout)
		defer cancel()
		data, err := routes.ReadFile(filepath.Join(recipe.StackRoot, routes.ListRel))
		if err != nil {
			return routeRead{}, err
		}
		l, err := routes.Decode(data)
		if err != nil {
			return routeRead{}, err
		}
		res := routefound.Collect(ctx, backendFound{b})
		return routeRead{routes: l.Routes, found: res.Found, notes: res.Notes}, nil
	}
}

// readRoutes reads off the event loop; it stays idle where no source is set.
func (m *Model) readRoutes() tea.Cmd {
	p := &m.sw.rt
	if p.src == nil {
		return nil
	}
	p.gen++
	p.reading = true
	gen, src, ctx := p.gen, p.src, m.ctx
	return func() tea.Msg {
		found, err := src(ctx)
		return routeMsg{gen: gen, found: found, err: err}
	}
}

// selectSoftwareTab shows the page of a sub-tab and reads what it shows.
func (m *Model) selectSoftwareTab(tab kittui.TabID) tea.Cmd {
	m.sw.page = softwarePageOf(tab)
	m.setZone(kittui.ZoneSubtabs)
	return m.readOwnArea()
}

func softwarePageOf(tab kittui.TabID) softwarePage {
	if softwarePage(tab) == swRoutes {
		return swRoutes
	}
	return swRecipes
}

func (m *Model) fillRoutes() {
	p, t := &m.sw.rt, m.text
	marked := kittui.ItemID("")
	if p.list != nil {
		marked, _ = p.list.Selected()
	}
	if p.list == nil || p.lang != m.lang {
		l, err := kittui.NewList(kittui.ListSpec{Columns: []kittui.Column{{Title: textColRtDomain}, {Title: textColRtTarget, Flex: true},
			{Title: textColRtCert}}, Keys: listKeys(), Search: kittui.SearchNone, Empty: textRtEmpty}, m.keys.Page(onRoutes), t)
		if err != nil {
			m.failure = t.Lookup(kittui.TextError, err.Error())
			return
		}
		p.list, p.lang = l, m.lang
	}
	items := make([]kittui.ListItem, 0, len(p.data.routes))
	for _, r := range p.data.routes {
		items = append(items, kittui.ListItem{ID: kittui.ItemID(r.Domain), Cells: []string{r.Domain, m.routeTarget(r), t.Lookup(certText[r.Cert])}})
	}
	if err := p.list.SetItems(items); err != nil {
		m.failure = t.Lookup(kittui.TextError, err.Error())
		return
	}
	if marked != "" {
		p.list.Select(marked)
	}
}

var certText = map[string]kittui.TextID{routes.CertACME: textRtCertACME, routes.CertInternal: textRtCertInternal}

func (m *Model) routeTarget(r routes.Route) string {
	if r.Target.Kind == routes.KindHost {
		return m.text.Lookup(textRtTargetHost, r.Target.Port)
	}
	return m.text.Lookup(textRtTargetStack, r.Target.Service, r.Target.Stack, r.Target.Port)
}

// routesKey is a key of the Routes page: the list moves, esc leads up from it.
func (m *Model) routesKey(id kittui.ActionID, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	p := &m.sw.rt
	if !p.read || p.list == nil {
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

func (m *Model) routeHints() []kittui.Hint {
	if !m.routesShown() {
		return nil
	}
	hints := []kittui.Hint{{Action: actAdd, Label: textKeyRtAdd, Priority: 3}}
	if _, ok := m.markedRoute(); ok {
		hints = append(hints, kittui.Hint{Action: actRemove, Label: textKeyRtRemove, Priority: 3})
	}
	return hints
}

func (m *Model) routeBarActions() []kittui.BarAction {
	var out []kittui.BarAction
	for _, h := range m.routeHints() {
		out = append(out, barButton(h.Action, h.Label))
	}
	return out
}

// markedRoute is the route marked in the list.
func (m *Model) markedRoute() (routes.Route, bool) {
	p := &m.sw.rt
	if !p.read || p.list == nil {
		return routes.Route{}, false
	}
	id, ok := p.list.Selected()
	if !ok {
		return routes.Route{}, false
	}
	i := slices.IndexFunc(p.data.routes, func(r routes.Route) bool { return r.Domain == string(id) })
	if i < 0 {
		return routes.Route{}, false
	}
	return p.data.routes[i], true
}

// routeAction is the action of a key on the Routes page.
func (m *Model) routeAction(id kittui.ActionID) (tea.Cmd, bool) {
	switch id {
	case actAdd:
		return m.openForm(m.routeForm()), true
	case actRemove:
		if r, ok := m.markedRoute(); ok {
			m.askRouteRemove(r)
			return nil, true
		}
	}
	return nil, false
}

func (m *Model) routeForm() *settingsForm {
	f := m.newSettingsForm(formRoute, textTitleRoute, []kittui.FormField{
		textField(fieldRtDomain, textFieldRtDomain, textHintRtDomain, ""),
		{ID: fieldRtTarget, Kind: kittui.FieldChoice, Label: textFieldRtTarget, Hint: textHintRtTarget,
			Choices: []kittui.Choice{choice(routes.KindStack, textRtChoiceStack), choice(routes.KindHost, textRtChoiceHost)}},
		textField(fieldRtStack, textFieldRtStack, textHintRtStack, ""),
		textField(fieldRtService, textFieldRtService, textHintRtService, ""),
		textField(fieldRtPort, textFieldRtPort, textHintRtPort, ""),
		{ID: fieldRtCert, Kind: kittui.FieldChoice, Label: textFieldRtCert, Hint: textHintRtCert,
			Choices: []kittui.Choice{choice(routes.CertACME, textRtCertACME), choice(routes.CertInternal, textRtCertInternal)}},
	})
	if f != nil {
		f.form.SetLead(textLeadRoute)
	}
	return f
}

func (m *Model) submitRoute(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t := m.text
	text := func(id string) string { return strings.TrimSpace(v[kittui.FieldID(id)].Text) }
	domain, stack, service, port, cert := text(fieldRtDomain), text(fieldRtStack), text(fieldRtService), text(fieldRtPort), string(v[fieldRtCert].Choice)
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		f.problems(m.bad(fieldRtPort, textProblemRtPort))
		return nil
	}
	a := hostAsk{id: hostchange.ActionRouteAdd, args: []string{domain, cert, routes.KindStack, stack, service, port},
		question: t.Lookup(textAskRtAdd, domain, service, stack, port), lead: m.routeLead(stack, textRtAddNote), then: m.routesDone}
	if string(v[fieldRtTarget].Choice) == routes.KindHost {
		gw, _ := routes.ProxyGateway()
		a.args = []string{domain, cert, routes.KindHost, port}
		a.question = t.Lookup(textAskRtAddHost, domain, port)
		a.lead = []kittui.DialogLine{{Text: t.Lookup(textRtAddHostNote, gw, routes.ProxySubnet, port)}}
	}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}

func (m *Model) askRouteRemove(r routes.Route) {
	a := hostAsk{id: hostchange.ActionRouteRemove, args: []string{r.Domain}, danger: true, question: m.text.Lookup(textAskRtRemove, r.Domain),
		lead: m.routeLead(r.Target.Stack, textRtRemoveNote), then: m.routesDone}
	if r.Target.Kind == routes.KindHost {
		a.lead = []kittui.DialogLine{{Text: m.text.Lookup(textRtRemoveHostNote, routes.ProxySubnet, r.Target.Port)}}
	}
	m.askHost(a, nil)
}

// routeLead are the lines above the commands: what the change does behind the scenes, and when it takes effect.
func (m *Model) routeLead(stack string, note kittui.TextID) []kittui.DialogLine {
	return []kittui.DialogLine{{Text: m.text.Lookup(note, stack, routes.NetworkName(stack))}}
}

func (m *Model) routesDone(bool) tea.Cmd { return m.readRoutes() }

// routesView draws the routes, the labels found and what the page does.
func (m *Model) routesView(width, height int) string {
	p, t := &m.sw.rt, m.text
	if p.read && p.lang != m.lang {
		m.fillRoutes()
	}
	if !p.read {
		line := m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textRtReading), width)
		if p.err != nil {
			line = m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(kittui.TextError, t.Lookup(textRtFailed, p.err.Error())), width)
		}
		return strings.Join(line[:min(len(line), height)], "\n")
	}
	tail := m.routeTail(width)
	// The list takes its rows and the two lines of its head, no more, so the labels found stand right below it.
	listHeight := min(max(height-len(tail), min(4, height)), max(len(p.data.routes)+3, 4))
	p.list.SetFocused(m.focus() == kittui.ZoneRows)
	lines := append([]string{m.listView(p.list, width, listHeight, 0)}, tail...)
	return strings.Join(lines[:min(len(lines), max(height, 1))], "\n")
}

// routeTail are the lines under the list: a blank line, the labels found, the notes and the explanation.
func (m *Model) routeTail(width int) []string {
	p, t := &m.sw.rt, m.text
	out := []string{""}
	if len(p.data.found) > 0 {
		out = append(out, m.framed(t.Lookup(textRtFoundTitle), t.Lookup(textRtFoundNote), width, 0, func(w int) []string {
			var lines []string
			for _, f := range p.data.found {
				lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, m.foundText(f), w)...)
			}
			return lines
		})...)
	}
	for _, n := range p.data.notes {
		out = append(out, m.wrapped(detailMargin, kittui.StyleWarn, n, width)...)
	}
	return append(out, m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textRtExplain), width)...)
}

func (m *Model) foundText(f routefound.Found) string {
	t := m.text
	where := t.Lookup(textRtInCompose)
	if f.Running && !f.InCompose {
		where = t.Lookup(textRtInContainer, f.Container)
	} else if f.Running {
		where = t.Lookup(textRtInBoth, f.Container)
	}
	name := f.Stack
	if f.Service != "" {
		name += "/" + f.Service
	}
	if f.Proxy == routefound.ProxyCaddy {
		return t.Lookup(textRtFoundCaddy, name, f.Rule, where)
	}
	if f.Rule == "" {
		return t.Lookup(textRtFoundEnable, name, f.Enable, where)
	}
	return t.Lookup(textRtFoundRule, name, f.Rule, where)
}
