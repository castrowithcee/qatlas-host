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
// and in the same list the routes from Traefik labels that stacks and containers carry already, each with its state.
// qhost never changes labels. n adds a route to a service of a stack and d removes the marked one, both through the question of a root action as every change does.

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

// routeRead is what one read of the page finds: the routes of qhost and the routes from labels.
type routeRead struct {
	routes []routes.Route
	labels routefound.Result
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
	rows    []routeRow
	// tones are the colours of the words of the state column.
	tones map[string]kittui.TextStyle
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
		return routeRead{routes: l.Routes, labels: routefound.Collect(ctx, backendFound{b})}, nil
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
	open, handled := p.list.Update(msg)
	if open != "" {
		return m.addRouteInstead(), true
	}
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
	if _, ok := m.routeInstead(); ok {
		hints = append(hints, kittui.Hint{Action: actEnter, Label: textKeyRtInstead, Priority: 3})
	}
	return hints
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
		return m.openForm(m.routeForm(routePrefill{})), true
	case actRemove:
		if r, ok := m.markedRoute(); ok {
			m.askRouteRemove(r)
			return nil, true
		}
	}
	return nil, false
}

// routePrefill is what the form of a route starts with.
type routePrefill struct{ domain, stack, service, port string }

func (m *Model) routeForm(with routePrefill) *settingsForm {
	f := m.newSettingsForm(formRoute, textTitleRoute, []kittui.FormField{
		textField(fieldRtDomain, textFieldRtDomain, textHintRtDomain, with.domain),
		{ID: fieldRtTarget, Kind: kittui.FieldChoice, Label: textFieldRtTarget, Hint: textHintRtTarget,
			Choices: []kittui.Choice{choice(routes.KindStack, textRtChoiceStack), choice(routes.KindHost, textRtChoiceHost)}},
		textField(fieldRtStack, textFieldRtStack, textHintRtStack, with.stack),
		textField(fieldRtService, textFieldRtService, textHintRtService, with.service),
		textField(fieldRtPort, textFieldRtPort, textHintRtPort, with.port),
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
	a.lead = append(m.newRouteWarning(m.sw.rt.data.labels, strings.ToLower(domain)), a.lead...)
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
