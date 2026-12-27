package controlview

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// How a change that ran without an approval ended: in the dialog after its command and in the list of the orders the host
// keeps.

var orderWords = map[string]struct {
	word kittui.TextID
	tone kittui.TextStyle
}{
	control.StationOrderRunning: {textCtlOrderRunning, kittui.StyleWarn},
	control.StationOrderDone:    {textCtlOrderDone, kittui.StyleOK},
	control.StationOrderFailed:  {textCtlOrderFailed, kittui.StyleFail},
	control.StationOrderUnclear: {textCtlOrderUnclear, kittui.StyleWarn},
}

var orderReasons = map[string]kittui.TextID{
	control.OrderReasonChanged: textCtlReasonChanged,
	control.OrderReasonRefused: textCtlReasonRefused,
	control.OrderReasonNothing: textCtlReasonNothing,
}

// orderNotes are the sentences about an order beyond its state: the reason and, of one that is done, what is left to do on
// the host.
func (m *View) orderNotes(r control.StationOrderResult) []string {
	t, out := m.Text(), []string(nil)
	if id, ok := orderReasons[r.Reason]; ok {
		out = append(out, t.Lookup(id))
	}
	if r.Profile != nil {
		out = append(out, m.profileRunLines(*r.Profile)...)
	}
	if r.State != control.StationOrderDone {
		return out
	}
	if len(r.Ports) > 0 {
		out = append(out, t.Lookup(textCtlLeftPorts, kittui.Escape(strings.Join(r.Ports, ", "))))
	}
	if r.RestartNeeded {
		out = append(out, t.Lookup(textCtlLeftRestart))
	}
	return out
}

// ctlOrderRows are the direct actions the host keeps, on the host and on its stacks, the newest first; empty where there
// are none.
func (m *View) ctlOrderRows(w int) []string {
	t, d := m.Text(), &m.props.direct
	note := func(style kittui.TextStyle, text string) []string { return m.wrapped(detailIndent, style, text, w) }
	var rows []control.StationOrder
	var out []string
	if d.ordersErr == nil {
		rows = append(rows, d.orders...)
	} else if unsupported(d.ordersErr) && !unsupported(d.permsErr) {
		out = append([]string{""}, note(kittui.StyleHint, t.Lookup(textCtlOrdersUnsupported))...)
	}
	if d.stackErr == nil {
		rows = append(rows, d.stackOrders.Orders...)
	}
	slices.SortStableFunc(rows, func(a, b control.StationOrder) int { return b.Started.Compare(a.Started) })
	if len(rows) > 0 {
		out = append(append(out, ""), note(kittui.StyleHint, t.Lookup(textCtlOrders))...)
	}
	for _, o := range rows {
		state := orderWords[o.State]
		kind, notes := m.orderKind(o), m.orderNotes(control.StationOrderResult{State: o.State, Reason: o.Reason, Ports: o.Ports,
			RestartNeeded: o.RestartNeeded, Profile: o.Profile}.Bounded())
		out = append(out, m.panelFields([]field{{m.proposalTime(o.Started), t.Lookup(state.word) + ": " + kind, state.tone}}, w)...)
		if _, stack := control.StackOrderOf(o.Action, o.Args); stack && o.State == control.StationOrderFailed && o.Reason == control.OrderReasonRefused {
			notes = []string{t.Lookup(textCtlStRefused)}
		}
		for _, n := range notes {
			out = append(out, m.wrapped(detailIndent+2, kittui.StyleText, n, w)...)
		}
	}
	if d.stackErr == nil {
		if d.stackOrders.Unanswered {
			out = append(out, note(kittui.StyleHint, t.Lookup(textCtlStOrdersPartly))...)
		}
		if d.stackOrders.More {
			out = append(out, note(kittui.StyleHint, t.Lookup(textCtlStOrdersMore))...)
		}
	}
	return out
}

// orderKind is what an order ran, in words.
func (m *View) orderKind(o control.StationOrder) string {
	t := m.Text()
	s, ok := control.StackOrderOf(o.Action, o.Args)
	// The second argument of an order for a profile is the checksum of its text.
	if o.Action == control.ActionStationProfile && len(o.Args) > 0 {
		return t.Lookup(textCtlKindProfile, m.layerWord(o.Args[0]))
	}
	if !ok {
		return m.ctlKind(control.CoupledProposal{Action: o.Action, Args: o.Args})
	}
	stack := stackLabel(s.Stack, s.Engine)
	switch s.Action {
	case control.GrantActionContainerRestart:
		return t.Lookup(textCtlKindContainer, kittui.Escape(s.Container), stack)
	case control.GrantActionUpdateCheck:
		return t.Lookup(textCtlKindCheck, stack)
	case control.GrantActionUpdateRun:
		return t.Lookup(textCtlKindUpdate, stack)
	}
	return t.Lookup(textCtlKindRestart, stack)
}

// askDirect asks about a change that runs without an approval; only yes runs the command, which sends the order once.
func (m *View) askDirect(title kittui.TextID, c ctlChange, d directChange) tea.Cmd {
	host := c.args.Host
	m.DropForm()
	args := slices.Concat([]string{"control", "propose"}, d.args, []string{"--host=" + host, "--confirm", "--output", "json"})
	if c.args.Reason != "" {
		args = append(args, "--reason="+c.args.Reason)
	}
	m.AskCommand(Question{Title: title, Text: d.question, Consequence: m.Text().Lookup(textWhatCtlDirect, kittui.Escape(host)),
		Lead: dialogLines(c.lead), Answer: textAnswerCtlDirect},
		Command{Args: args, Live: true, Done: m.directDone(host)})
	return nil
}

// directDone shows how the command of a direct change ended and reads the proposals and orders again.
func (m *View) directDone(host string) func([]byte, error) tea.Cmd {
	return func(out []byte, err error) tea.Cmd {
		var v struct {
			Run string `json:"run"`
			control.StationOrderResult
		}
		t, shown := m.Text(), kittui.Escape(host)
		switch {
		case !decode(out, &v) || v.Run == "":
			m.CommandFailed(textCtlDirectFailed, out, err)
		case v.Run == "proposal":
			m.Notice(t.Lookup(textCtlSentTitle, shown), dialogLines([]string{t.Lookup(textCtlFellBack), t.Lookup(textCtlSentNote)}))
		default:
			title, lines := m.directOutcome(v.Bounded())
			m.Notice(t.Lookup(title, shown), dialogLines(lines))
		}
		return tea.Batch(m.readProposals(), m.readDirect())
	}
}

// directOutcome is the title and the sentences of the message about an order that was sent.
func (m *View) directOutcome(r control.StationOrderResult) (title kittui.TextID, lines []string) {
	t, notes := m.Text(), m.orderNotes(r)
	switch r.State {
	case control.StationOrderDone:
		return textCtlRanDone, append(notes, t.Lookup(textCtlRanNote))
	case control.StationOrderRunning:
		return textCtlRanRunning, []string{t.Lookup(textCtlRanNote)}
	case control.StationOrderFailed:
		if len(notes) == 0 {
			notes = []string{t.Lookup(textCtlRanFailedNote)}
		}
		return textCtlRanFailed, notes
	}
	return textCtlRanUnclear, []string{t.Lookup(textCtlRanUnclearNote)}
}
