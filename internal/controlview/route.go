package controlview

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

const ActCtlRoute kittui.ActionID = "ctlroute"

// The choices of the route form.
const (
	onlyYes = "yes"
	onlyNo  = "no"

	routeChoiceSet   = "set"
	routeChoiceClear = "clear"
)

// controlHostHints are the keys that act on the host in focus without a proposal, its group and its way, and in the list the
// one that adds a device.
func (m *View) controlHostHints() []kittui.Hint {
	hints := m.controlGroupHints()
	if _, ok := m.groupSubject(); ok {
		hints = append(hints, kittui.Hint{Action: ActCtlRoute, Label: textKeyCtlRoute, Priority: 3})
	}
	hints = append(hints, m.profileHints()...)
	if !m.open {
		hints = append(hints, DeviceHint())
	}
	return hints
}

// controlOrderAction runs a key that orders or routes the host in focus, sends a profile or adds a device; handled is false for another key.
func (m *View) controlOrderAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	switch id {
	case ActCtlGroup, actRename:
		return m.controlGroupAction(id), true
	case ActCtlRoute:
		return m.openRouteForm(), true
	case ActCtlProfile:
		return m.openProfile(), true
	case ActCtlDevice:
		if m.open {
			return nil, true
		}
		return m.openDevice(), true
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
		choiceField("only", textFieldRelayOnly, textHintRelayOnly, []kittui.Choice{choice(onlyNo, textNo), choice(onlyYes, textYes)}, onlyNo),
	}
}

// relayFlags reads the fields of the way over qrelay: the flags of the command, which carry each value as one
// argument so that none reads as another option, the way itself, and the problems of the entries. Without a person
// and a machine there is no way, and then "only" has nothing to leave the address for.
func (m *View) relayFlags(v map[kittui.FieldID]kittui.FormValue) (flags []string, relay *control.Relay, only bool, ps []kittui.FormProblem) {
	text := func(id string) string { return strings.TrimSpace(v[kittui.FieldID(id)].Text) }
	person, machine, service := text("person"), text("machine"), text("service")
	only = v["only"].Choice == onlyYes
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
func (m *View) openRouteForm() tea.Cmd {
	h, ok := m.groupSubject()
	if !ok {
		return nil
	}
	m.route = h.Name
	fields := append([]kittui.FormField{choiceField("what", textFieldCtlRouteWhat, textHintCtlRouteWhat,
		[]kittui.Choice{choice(routeChoiceSet, textCtlRouteSet), choice(routeChoiceClear, textCtlRouteClear)}, routeChoiceSet)},
		relayFields(h.Relay)...)
	fields = append(fields, textField("address", textFieldCtlRouteAddr, textHintCtlRouteAddr, directAddress(h)))
	return m.ask(formCtlRoute, textTitleCtlRoute, textLeadCtlRoute, fields)
}

// submitRouteForm checks the form of a way and opens the question with the exact command.
func (m *View) submitRouteForm(v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	i := slices.IndexFunc(m.entries, func(e control.HostEntry) bool { return e.Name == m.route })
	switch {
	case i < 0:
		m.DropForm()
	case v["what"].Choice == routeChoiceClear:
		m.submitRouteClear(m.entries[i])
	default:
		m.submitRouteSet(m.entries[i], v)
	}
	return nil
}

// submitRouteSet checks the ways of the form against what the host has and asks for the change.
func (m *View) submitRouteSet(h control.HostEntry, v map[kittui.FieldID]kittui.FormValue) {
	t, shown := m.Text(), kittui.Escape(h.Name)
	flags, relay, only, ps := m.relayFlags(v)
	address := strings.TrimSpace(v["address"].Text)
	changed := address != "" && address != directAddress(h)
	switch {
	case only && changed:
		ps = append(ps, m.bad("address", textProblemRouteBoth))
	case len(ps) > 0:
	case relay != nil && h.Relay != nil && *relay == *h.Relay && !only && !changed, relay == nil && !changed:
		m.DropForm() // nothing differs from what the host has
		return
	}
	if len(ps) > 0 {
		m.Problems(ps...)
		return
	}
	m.DropForm()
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
func (m *View) submitRouteClear(h control.HostEntry) {
	switch {
	case h.Relay == nil:
		m.Problems(m.bad("what", textProblemRouteNoRelay))
	case h.Address == "":
		m.Problems(m.bad("what", textProblemRouteLast))
	default:
		m.DropForm()
		m.askRoute(m.Text().Lookup(textAskCtlRouteClear, kittui.Escape(h.Name)), []string{"control", "route", "clear", "--host=" + h.Name})
	}
}

// askRoute asks for the change with sudo; the list is read again after it.
func (m *View) askRoute(question string, args []string) {
	args = slices.Concat(args[:3], []string{"--output", "json"}, args[3:])
	m.AskCommand(Question{Title: textTitleCtlRoute, Text: question, Consequence: m.Text().Lookup(textWhatCtlRoute)}, Command{Args: args, Done: func(out []byte, err error) tea.Cmd {
		var done struct {
			Name string `json:"name"`
		}
		if !decode(out, &done) || done.Name == "" {
			m.CommandFailed(textCtlRouteFailed, out, err)
		}
		return m.Read(false)
	}})
}

// relayReasons are the reasons of the host service that tell why the way over qrelay did not come about.
var relayReasons = []string{control.CodeRelayMissing, control.CodeRelayDenied, control.CodeRelayNotFound, control.CodeRelayUnreachable}

// wayWord is the way a query took, in the words of the list; empty before the first query that came through.
func (m *View) wayWord(route string) string {
	switch route {
	case control.RouteDirect:
		return m.Text().Lookup(textCtlWayDirect)
	case control.RouteRelay:
		return m.Text().Lookup(textCtlWayRelay)
	}
	return m.Text().Lookup(textNoValue)
}

// relayWord is the way over qrelay in one cell: person, machine and service.
func (m *View) relayWord(r *control.Relay) string {
	if r == nil {
		return m.Text().Lookup(textNoValue)
	}
	return kittui.Escape(r.Person + "/" + r.Machine + "/" + r.Service)
}
