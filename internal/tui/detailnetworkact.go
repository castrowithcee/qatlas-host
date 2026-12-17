package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The changes of the Network section of the stack detail: join a service, end the join of one service or of all,
// and take over a join of the compose file. Each runs the command of 'qhost stack network' as root directly or else through sudo, after
// a confirmation, and none starts a run: a join takes effect at the next rollout, which the detail offers.

const (
	actNetJoin  kittui.ActionID = "netjoin"
	actNetLeave kittui.ActionID = "netleave"
	actNetAdopt kittui.ActionID = "netadopt"
)

// networkActions are the keys of the Network section.
var networkActions = []kittui.ActionID{actNetJoin, actNetLeave, actNetAdopt}

func networkKeys() []kittui.Action {
	return []kittui.Action{
		act(actNetJoin, kittui.LevelLetter, textKeyNetJoin, "+"),
		act(actNetLeave, kittui.LevelLetter, textKeyNetLeave, "E"),
		act(actNetAdopt, kittui.LevelLetter, textKeyNetAdopt, "a"),
	}
}

// networkActs says whether the change id acts on the join as it is now: a service joins where no join or the
// file of qhost is, the joins of the file end, and the join of the compose file is taken over.
func (m *Model) networkActs(id kittui.ActionID) bool {
	n := &m.detail.net
	if !n.loaded {
		return false
	}
	switch id {
	case actNetJoin:
		return n.res.State == control.NetworkStateNone || n.res.State == control.NetworkStateFile
	case actNetLeave:
		return n.res.State == control.NetworkStateFile
	case actNetAdopt:
		return n.res.State == control.NetworkStateCompose
	}
	return false
}

// networkHints are the keys of the Network section that act now.
func (m *Model) networkHints() []kittui.Hint {
	labels := map[kittui.ActionID]kittui.TextID{actNetJoin: textKeyNetJoin, actNetLeave: textKeyNetLeave, actNetAdopt: textKeyNetAdopt}
	var out []kittui.Hint
	for _, id := range networkActions {
		if m.networkActs(id) {
			out = append(out, kittui.Hint{Action: id, Label: labels[id], Priority: 4})
		}
	}
	return out
}

// networkAction starts the change of a key of the Network section; false for another key.
func (m *Model) networkAction(id kittui.ActionID) (tea.Cmd, bool) {
	switch id {
	case actNetJoin:
		return m.openNetworkJoin(), true
	case actNetLeave:
		return m.askNetworkLeave(), true
	case actNetAdopt:
		return m.openNetworkAdopt(), true
	}
	return nil, false
}

// networkTarget is the stack a change acts on, empty while another change is under way or the join is not read
// or does not allow the change.
func (m *Model) networkTarget(id kittui.ActionID) string {
	stack, ok := m.detailStack()
	if !ok || m.detailBusy() {
		return ""
	}
	if !m.detail.net.loaded {
		m.warn(m.text.Lookup(textDetailLoading))
		return ""
	}
	if !m.networkActs(id) {
		return ""
	}
	return stack
}

func (m *Model) openNetworkJoin() tea.Cmd {
	stack := m.networkTarget(actNetJoin)
	if stack == "" {
		return nil
	}
	cands := m.detail.net.res.Candidates
	if len(cands) == 0 {
		m.warn(m.text.Lookup(textNetPickNone))
		return nil
	}
	items := make([]kittui.ListItem, len(cands))
	for i, c := range cands {
		note := ""
		if c.Reason != "" {
			note = m.text.Lookup(textNetNotJoinable, c.Reason)
		}
		items[i] = kittui.ListItem{ID: kittui.ItemID(c.Service), Cells: []string{c.Service, note}}
	}
	m.pick = m.newPicker(pickNetJoin, stack, textTitleNetJoin, []kittui.Column{{Title: textColNetService}, {Title: textColNetNote, Flex: true}},
		textNetPickNone, items)
	return nil
}

// openNetworkAdopt asks to take over the join; where several services of the compose files join, it asks which.
func (m *Model) openNetworkAdopt() tea.Cmd {
	stack := m.networkTarget(actNetAdopt)
	if stack == "" {
		return nil
	}
	services := m.detail.net.res.Services
	if len(services) != 1 {
		items := make([]kittui.ListItem, len(services))
		for i, s := range services {
			items[i] = kittui.ListItem{ID: kittui.ItemID(s), Cells: []string{s}}
		}
		m.pick = m.newPicker(pickNetAdopt, stack, textTitleNetAdopt, []kittui.Column{{Title: textColNetService}}, textNetPickNone, items)
		return nil
	}
	m.askNetworkAdopt(stack, services[0])
	return nil
}

// pickedNetworkJoin takes the service a person chose to join; a service that cannot join is refused with its reason.
func (m *Model) pickedNetworkJoin(stack, service string) {
	for _, c := range m.detail.net.res.Candidates {
		if c.Service == service && c.Reason != "" {
			m.warn(m.text.Lookup(textNetNotSelect, service, c.Reason))
			return
		}
	}
	engine := m.stackEngineOf(stack)
	ctx := m.engineCtx(engine)
	m.askSetting(settingChange{title: textTitleNetJoin, question: m.text.Lookup(textAskNetJoin, service, stack),
		consequence: m.text.Lookup(textWhatNetJoin), op: opNetwork, name: stack,
		direct: func(b Backend) (any, error) {
			res, err := b.(NetworkBackend).StackNetworkJoin(ctx, stack, service)
			return networkDone{netJoin, service, res}, err
		},
		args:   m.engineArgs(engine, []string{"stack", "network", "join", "--output", "json", "--", stack, service}),
		decode: decodeNetwork(netJoin, service)})
}

// leaveAll is the ID of the entry of the list that ends the joins of every service; no service is called so.
const leaveAll = "*"

// askNetworkLeave asks to end the join; where several services join, a list asks which one, or all.
func (m *Model) askNetworkLeave() tea.Cmd {
	stack := m.networkTarget(actNetLeave)
	if stack == "" {
		return nil
	}
	services := m.detail.net.res.Services
	if len(services) > 1 {
		items := []kittui.ListItem{{ID: leaveAll, Cells: []string{m.text.Lookup(textNetAllServices)}}}
		for _, s := range services {
			items = append(items, kittui.ListItem{ID: kittui.ItemID(s), Cells: []string{s}})
		}
		m.pick = m.newPicker(pickNetLeave, stack, textTitleNetLeave, []kittui.Column{{Title: textColNetService}}, textNetPickNone, items)
		return nil
	}
	m.askNetworkLeaveOf(stack, "")
	return nil
}

// askNetworkLeaveOf asks to end the join of service, or of every service when it is empty, and names the routes
// that stop answering with it.
func (m *Model) askNetworkLeaveOf(stack, service string) {
	engine := m.stackEngineOf(stack)
	ctx := m.engineCtx(engine)
	question, what := m.text.Lookup(textAskNetLeave, stack), m.text.Lookup(textWhatNetLeave)
	args := []string{"stack", "network", "leave", "--output", "json", "--", stack}
	if service != "" {
		question, what = m.text.Lookup(textAskNetLeaveOne, service, stack), m.text.Lookup(textWhatNetLeaveOne)
		args = append(args, service)
	}
	var domains []string
	for _, r := range m.detail.net.res.Routes {
		if service == "" || r.Service == service {
			domains = append(domains, r.Domain)
		}
	}
	if len(domains) > 0 {
		what += " " + m.text.Lookup(textNetLeaveRoutes, strings.Join(domains, ", "))
	}
	m.askSetting(settingChange{title: textTitleNetLeave, question: question, consequence: what, danger: true, op: opNetwork, name: stack,
		direct: func(b Backend) (any, error) {
			res, err := b.(NetworkBackend).StackNetworkLeave(ctx, stack, service)
			return networkDone{netLeave, service, res}, err
		},
		args:   m.engineArgs(engine, args),
		decode: decodeNetwork(netLeave, service)})
}

func (m *Model) askNetworkAdopt(stack, service string) {
	engine := m.stackEngineOf(stack)
	ctx := m.engineCtx(engine)
	m.askSetting(settingChange{title: textTitleNetAdopt, question: m.text.Lookup(textAskNetAdopt, service, stack),
		consequence: m.text.Lookup(textWhatNetAdopt), op: opNetwork, name: stack,
		direct: func(b Backend) (any, error) {
			res, err := b.(NetworkBackend).StackNetworkAdopt(ctx, stack, service)
			return networkDone{netAdopt, service, res}, err
		},
		args:   m.engineArgs(engine, []string{"stack", "network", "adopt", "--output", "json", "--", stack, service}),
		decode: decodeNetwork(netAdopt, service)})
}

type networkKind int

const (
	netJoin networkKind = iota
	netLeave
	netAdopt
)

// networkDone is the answer of a change of the join, from the service or read from the command.
type networkDone struct {
	kind    networkKind
	service string
	res     control.StackNetworkResult
}

func decodeNetwork(kind networkKind, service string) func(sudoRun) (any, bool) {
	read := decodeSudo[control.StackNetworkResult](func(r control.StackNetworkResult) bool { return r.Stack != "" })
	return func(r sudoRun) (any, bool) {
		v, ok := read(r)
		if !ok {
			return nil, false
		}
		return networkDone{kind, service, v.(control.StackNetworkResult)}, true
	}
}

// finish tells what the change did and reads the join again. A join offers the rollout it waits for; the end of
// a join shows the lines that keep it in the compose file and what is left behind.
func (n networkDone) finish(m *Model, done func(string, ...string)) tea.Cmd {
	t, res := m.text, n.res
	switch n.kind {
	case netJoin:
		if res.State == control.NetworkStateCompose {
			done(t.Lookup(textNetNoServiceSet))
			break
		}
		done(t.Lookup(textDoneNetJoin, n.service, res.Stack))
		m.offerNetworkDeploy(res.Stack)
	case netLeave:
		var details []string
		if res.Lines != "" {
			details = append(details, t.Lookup(textNetLines))
			details = append(details, strings.Split(strings.TrimRight(res.Lines, "\n"), "\n")...)
		}
		if res.Note != "" {
			details = append(details, t.Lookup(textNetLeftBehind, res.Note))
		}
		if n.service != "" {
			done(t.Lookup(textDoneNetLeaveOne, n.service, res.Stack), details...)
			m.offerNetworkDeploy(res.Stack)
			break
		}
		done(t.Lookup(textDoneNetLeave, res.Stack), details...)
	case netAdopt:
		service := n.service
		if service == "" && len(res.Services) > 0 {
			service = res.Services[0]
		}
		done(t.Lookup(textDoneNetAdopt, service, res.Stack))
	}
	return m.readNetwork()
}

// offerNetworkDeploy says, once the result of the join is closed, that the join takes effect at the next rollout
// and offers to roll the stack out now.
func (m *Model) offerNetworkDeploy(stack string) {
	t := m.text
	m.afterResult(func() {
		engine := m.stackEngineOf(stack)
		m.askQuestion(kittui.DialogSpec{Title: textTitleNetJoined, Question: t.Lookup(textAskNetDeploy, stack),
			Consequence: t.Lookup(textWhatNetDeploy), Answers: []kittui.Answer{{Action: actYes, Label: textAnswerDeployNow},
				{Action: actNo, Label: textAnswerLater}}}, func() tea.Cmd { return m.deployNow(stack, engine) }, func() {})
	})
}
