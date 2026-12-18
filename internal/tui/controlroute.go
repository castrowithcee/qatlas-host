package tui

import (
	"net"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// The ways to a coupled host are set with `sudo qhost control route set|clear`, asked like every change of the host.
// Nothing is sent to the host: the way only tells this control station how to reach it. The list is read again after.

const (
	actCtlRoute  kittui.ActionID = "ctlroute"
	formCtlRoute formKind        = 986
)

// The choices of the route form.
const (
	routeChoiceSet   = "set"
	routeChoiceClear = "clear"
)

func controlRouteKey() kittui.Action {
	return act(actCtlRoute, kittui.LevelLetter, textKeyCtlRoute, "o")
}

// controlHostHints are the keys that act on the host in focus without a proposal: its group and its way.
func (m *Model) controlHostHints() []kittui.Hint {
	hints := m.controlGroupHints()
	if _, ok := m.groupSubject(); ok {
		hints = append(hints, kittui.Hint{Action: actCtlRoute, Label: textKeyCtlRoute, Priority: 3})
	}
	return hints
}

// controlOrderAction runs a key that orders or routes the host in focus; handled is false for another key.
func (m *Model) controlOrderAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	switch id {
	case actCtlGroup, actCtlGroupRename:
		return m.controlGroupAction(id), true
	case actCtlRoute:
		return m.openRouteForm(), true
	}
	return nil, false
}

// relayFields are the fields of the way over qrelay, filled from relay when the host has one.
func relayFields(relay *control.Relay) []kittui.FormField {
	var person, machine string
	service := "ssh"
	if relay != nil {
		person, machine, service = relay.Person, relay.Machine, relay.Service
	}
	return []kittui.FormField{
		textField("person", textFieldRelayPerson, textHintRelayPerson, person),
		textField("machine", textFieldRelayMachine, textHintRelayMachine, machine),
		textField("service", textFieldRelayService, textHintRelayService, service),
		choiceField("only", textFieldRelayOnly, textHintRelayOnly, []kittui.Choice{choice(keepNo, textNo), choice(keepYes, textYes)}, keepNo),
	}
}

// relayFlags reads the fields of the way over qrelay: the flags of the command, which carry each value as one
// argument so that none reads as another option, the way itself, and the problems of the entries. Without a person
// and a machine there is no way, and then "only" has nothing to leave the address for.
func (m *Model) relayFlags(v map[kittui.FieldID]kittui.FormValue) (flags []string, relay *control.Relay, only bool, ps []kittui.FormProblem) {
	text := func(id string) string { return strings.TrimSpace(v[kittui.FieldID(id)].Text) }
	person, machine, service := text("person"), text("machine"), text("service")
	only = v["only"].Choice == keepYes
	if person == "" && machine == "" {
		if only {
			ps = append(ps, m.bad("only", textProblemRelayOnly))
		}
		return nil, nil, false, ps
	}
	r := control.Relay{Service: service, Person: person, Machine: machine}
	if err := (pairings.Relay{Service: service, Person: person, Machine: machine}).Check(); err != nil {
		return nil, nil, only, append(ps, m.bad("person", textProblemRelayNames))
	}
	flags = []string{"--relay-person=" + person, "--relay-machine=" + machine, "--relay-service=" + service}
	if only {
		flags = append(flags, "--relay-only")
	}
	return flags, &r, only, ps
}

// directAddress is the direct address of a host as the form shows and the command reads it: the port only when it is not 22.
func directAddress(h control.HostEntry) string {
	switch {
	case h.Address == "":
		return ""
	case h.Port == 22:
		return h.Address
	}
	return net.JoinHostPort(h.Address, strconv.Itoa(h.Port))
}

// openRouteForm opens the form of the way of the marked host or of the host of the open view.
func (m *Model) openRouteForm() tea.Cmd {
	h, ok := m.groupSubject()
	if !ok {
		return nil
	}
	m.ctl.route = h.Name
	fields := append([]kittui.FormField{choiceField("what", textFieldCtlRouteWhat, textHintCtlRouteWhat,
		[]kittui.Choice{choice(routeChoiceSet, textCtlRouteSet), choice(routeChoiceClear, textCtlRouteClear)}, routeChoiceSet)},
		relayFields(h.Relay)...)
	fields = append(fields, textField("address", textFieldCtlRouteAddr, textHintCtlRouteAddr, directAddress(h)))
	f := m.newSettingsForm(formCtlRoute, textTitleCtlRoute, fields)
	if f != nil {
		f.form.SetLead(textLeadCtlRoute)
	}
	return m.openForm(f)
}

// submitRouteForm checks the form of a way and opens the question with the exact command.
func (m *Model) submitRouteForm(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	i := slices.IndexFunc(m.ctl.entries, func(e control.HostEntry) bool { return e.Name == m.ctl.route })
	switch {
	case i < 0:
		m.dropForm()
	case v["what"].Choice == routeChoiceClear:
		m.submitRouteClear(f, m.ctl.entries[i])
	default:
		m.submitRouteSet(f, m.ctl.entries[i], v)
	}
	return nil
}

// submitRouteSet checks the ways of the form against what the host has and asks for the change.
func (m *Model) submitRouteSet(f *settingsForm, h control.HostEntry, v map[kittui.FieldID]kittui.FormValue) {
	t, shown := m.text, kittui.Escape(h.Name)
	flags, relay, only, ps := m.relayFlags(v)
	address := strings.TrimSpace(v["address"].Text)
	changed := address != "" && address != directAddress(h)
	switch {
	case only && changed:
		ps = append(ps, m.bad("address", textProblemRouteBoth))
	case len(ps) > 0:
	case relay != nil && h.Relay != nil && *relay == *h.Relay && !only && !changed, relay == nil && !changed:
		m.dropForm() // nothing differs from what the host has
		return
	}
	if len(ps) > 0 {
		f.problems(ps...)
		return
	}
	m.dropForm()
	args := slices.Concat([]string{"control", "route", "set", "--host=" + h.Name}, flags)
	var parts []string
	if relay != nil {
		parts = append(parts, t.Lookup(textCtlRouteRelayAs, kittui.Escape(relay.Person+"/"+relay.Machine+"/"+relay.Service)))
	}
	if only {
		parts = append(parts, t.Lookup(textCtlRouteOnly))
	}
	if changed {
		args = append(args, "--address="+address)
		parts = append(parts, t.Lookup(textCtlRouteAt, kittui.Escape(address)))
	}
	m.askRoute(t.Lookup(textAskCtlRouteSet, shown, strings.Join(parts, ", ")), args)
}

// submitRouteClear asks to take the way over qrelay away, which a host without one or without a direct address refuses.
func (m *Model) submitRouteClear(f *settingsForm, h control.HostEntry) {
	switch {
	case h.Relay == nil:
		f.problems(m.bad("what", textProblemRouteNoRelay))
	case h.Address == "":
		f.problems(m.bad("what", textProblemRouteLast))
	default:
		m.dropForm()
		m.askRoute(m.text.Lookup(textAskCtlRouteClear, kittui.Escape(h.Name)), []string{"control", "route", "clear", "--host=" + h.Name})
	}
}

// askRoute asks for the change with sudo; the list is read again after it.
func (m *Model) askRoute(question string, args []string) {
	args = slices.Concat(args[:3], []string{"--output", "json"}, args[3:])
	m.askSudo(sudoAsk{title: textTitleCtlRoute, question: question, consequence: m.text.Lookup(textWhatCtlRoute), args: args,
		run: func() tea.Cmd {
			return m.runHost(HostRequest{Args: args}, func(out []byte, err error) tea.Cmd {
				var done struct {
					Name string `json:"name"`
				}
				if !(sudoRun{out: out}).decode(&done) || done.Name == "" {
					m.stationFailed(textCtlRouteFailed, out, err)
				}
				return m.readHosts(false)
			})
		}})
}

// relayReasons are the reasons of the host service that tell why the way over qrelay did not come about.
var relayReasons = []string{control.CodeRelayMissing, control.CodeRelayDenied, control.CodeRelayNotFound, control.CodeRelayUnreachable}

// wayWord is the way a query took, in the words of the list; empty before the first query that came through.
func (m *Model) wayWord(route string) string {
	switch route {
	case control.RouteDirect:
		return m.text.Lookup(textCtlWayDirect)
	case control.RouteRelay:
		return m.text.Lookup(textCtlWayRelay)
	}
	return m.text.Lookup(textNoValue)
}

// relayWord is the way over qrelay in one cell: person, machine and service.
func (m *Model) relayWord(r *control.Relay) string {
	if r == nil {
		return m.text.Lookup(textNoValue)
	}
	return kittui.Escape(r.Person + "/" + r.Machine + "/" + r.Service)
}
