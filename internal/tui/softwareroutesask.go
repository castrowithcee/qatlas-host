package tui

import (
	"context"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/routefound"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// What the labels mean for a change of the routes: the offer of a route in place of labels that do not work, and the
// lines of the questions.

// routeInstead is the form of a route that can stand in for the marked labels: they are at the Traefik of qhost, do not
// work there for one plain domain, and name a stack and a service that no route serves yet.
func (m *Model) routeInstead() (routePrefill, bool) {
	r, ok := m.markedRow()
	if !ok || r.found == nil || !r.found.Status.Own || r.state == routefound.StateActive || r.domain == "" ||
		strings.ContainsAny(r.domain, "*…") || r.found.Stack == "" || r.found.Service == "" {
		return routePrefill{}, false
	}
	for _, o := range m.sw.rt.data.routes {
		if o.Domain == r.domain {
			return routePrefill{}, false
		}
	}
	with := routePrefill{domain: r.domain, stack: r.found.Stack, service: r.found.Service}
	if r.found.Status.Port > 0 {
		with.port = strconv.Itoa(r.found.Status.Port)
	}
	return with, true
}

func (m *Model) addRouteInstead() tea.Cmd {
	with, ok := m.routeInstead()
	if !ok {
		return nil
	}
	return m.openForm(m.routeForm(with))
}

func labelsRead() bool {
	on, err := routes.LabelsOn(recipe.StackDir(recipe.TraefikRecipeName))
	return err == nil && on
}

func warnLines(texts ...string) []kittui.DialogLine {
	var out []kittui.DialogLine
	for _, s := range texts {
		out = append(out, kittui.DialogLine{Text: s, Style: kittui.StyleWarn})
	}
	return out
}

func (m *Model) unreadWarning(labels routefound.Result) []kittui.DialogLine {
	if len(labels.Notes) == 0 || !labelsRead() {
		return nil
	}
	return warnLines(m.text.Lookup(textRtWarnUnread, routefound.Clip(strings.Join(labels.Notes, ", "))))
}

// newRouteWarning says before a route is added that labels serve or take its domain already.
func (m *Model) newRouteWarning(labels routefound.Result, domain string) []kittui.DialogLine {
	t := m.text
	var text []string
	switch s := labels.NewRoute(domain); s.State {
	case routefound.RouteReplaced:
		text = append(text, t.Lookup(textRtWarnReplaced, s.By.Owner(), domain))
	case routefound.RouteBlocked:
		text = append(text, t.Lookup(textRtWarnBlocked, s.By.Owner(), domain, m.reasonSentences(s.By.Status.Reasons)))
	default:
		if f, ok := labels.Serving(domain); ok {
			text = append(text, t.Lookup(textRtWarnServing, f.Owner(), domain, routefound.Clip(f.Rule)))
		}
	}
	return append(warnLines(text...), m.unreadWarning(labels)...)
}

// caddyWarning names the domains that only labels lead to, which stop working with Caddy.
func (m *Model) caddyWarning(data routeRead) []kittui.DialogLine {
	active, open := data.labels.OnlyInLabels(data.routes)
	var text []string
	if len(active) > 0 {
		text = append(text, m.text.Lookup(textRtWarnCaddy, strings.Join(active, ", ")))
	}
	if len(open) > 0 {
		text = append(text, m.text.Lookup(textRtWarnCaddyOpen, strings.Join(open, ", ")))
	}
	return append(warnLines(text...), m.unreadWarning(data.labels)...)
}

// proposalLabelsMsg brings the labels that a proposed change is asked about.
type proposalLabelsMsg struct {
	gen  int
	d    hostProposalDetail
	data routeRead
	err  error
}

func (msg proposalLabelsMsg) applyTo(m *Model) {
	if msg.gen != m.sys.prop.viewGen || m.modal != nil {
		return
	}
	var lead []kittui.DialogLine
	switch {
	case msg.err != nil:
		lead = warnLines(m.text.Lookup(textRtWarnUnread, msg.err.Error()))
	case msg.d.change.Action == hostchange.ActionRouteAdd:
		lead = m.newRouteWarning(msg.data.labels, strings.ToLower(msg.d.change.Args[0]))
	default:
		lead = m.caddyWarning(msg.data)
	}
	if problem := m.confirmHostProposal(msg.d, "", lead); problem != "" {
		m.failure = m.text.Lookup(kittui.TextError, problem)
	}
}

// askProposal asks to apply the proposal, after a read of the labels where they matter for it.
func (m *Model) askProposal(d hostProposalDetail) tea.Cmd {
	if cmd := m.readLabelsFor(d); cmd != nil {
		return cmd
	}
	if problem := m.confirmHostProposal(d, "", nil); problem != "" {
		m.failure = m.text.Lookup(kittui.TextError, problem)
	}
	return nil
}

// readLabelsFor reads the labels before the question of a change that they matter for, whether the Routes page was open
// or not; nil for every other change.
func (m *Model) readLabelsFor(d hostProposalDetail) tea.Cmd {
	action, args, src := d.change.Action, d.change.Args, m.sw.rt.src
	add := action == hostchange.ActionRouteAdd && len(args) > 0
	caddy := action == hostchange.ActionProxySwitch && len(args) > 0 && args[0] == recipe.CaddyRecipeName
	if src == nil || !add && !caddy {
		return nil
	}
	m.sys.prop.viewGen++
	gen, ctx := m.sys.prop.viewGen, m.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, routesReadTimeout)
		defer cancel()
		data, err := src(ctx)
		return proposalLabelsMsg{gen: gen, d: d, data: data, err: err}
	}
}
