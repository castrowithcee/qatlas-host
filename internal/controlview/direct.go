package controlview

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// A change a coupled host permits this station runs directly, everything else is proposed. The host answers what it
// permits and which orders it keeps, nothing is kept here. The view only announces: the command that runs the change
// asks again, and the host decides about each order.

// Permitter asks a coupled host what it permits this station and which orders it ran for it. A Proposer may implement
// it; without it every change is a proposal.
type Permitter interface {
	ControlPermissions(ctx context.Context, host string) (control.StationPermissionsResult, error)
	ControlStationKey(ctx context.Context, host string) (control.ControlStationKeyResult, error)
	ControlOrders(ctx context.Context, host string) (control.StationOrdersResult, error)
}

const actionRestartService = "service.restart"

// directChange is a change that may run directly: the action the permissions of a host name and the command of
// 'qhost control' that runs it.
type directChange struct {
	action, target string
	args           []string
}

// directOf is the one place that says which changes may run directly; further actions join here. The target is checked
// by the form before, so it is no option of the command.
func directOf(a control.ControlProposeArgs) (directChange, bool) {
	if a.RestartService != "" {
		return directChange{actionRestartService, a.RestartService, []string{"control", "propose", "restart-service", a.RestartService}}, true
	}
	return directChange{}, false
}

// ctlDirect is what the open host view holds of the permissions and orders of the host.
type ctlDirect struct {
	read, reading bool
	perms         []control.StationPermission
	permsErr      error
	key           string
	orders        []control.StationOrder
	ordersErr     error
}

func (m *View) permitter() Permitter {
	p, _ := m.Source().(Permitter)
	return p
}

// permitted says the host permits this station action, as far as it was read.
func (m *View) permitted(action string) bool {
	return slices.ContainsFunc(m.props.direct.perms, func(g control.StationPermission) bool { return slices.Contains(g.Actions, action) })
}

// readDirect reads the permissions, the key and the orders off the event loop; a read under way is not started twice.
func (m *View) readDirect() tea.Cmd {
	p, pr := m.permitter(), &m.props
	if p == nil || pr.host == "" || pr.direct.reading {
		return nil
	}
	pr.direct.reading = true
	gen, host, ctx := pr.gen, pr.host, m.Ctx()
	return func() tea.Msg {
		got := ctlDirect{read: true}
		var res control.StationPermissionsResult
		res, got.permsErr = p.ControlPermissions(ctx, host)
		if got.permsErr == nil {
			got.perms = res.Groups
		}
		if key, err := p.ControlStationKey(ctx, host); err == nil {
			got.key = key.KeyFingerprint
		}
		var orders control.StationOrdersResult
		orders, got.ordersErr = p.ControlOrders(ctx, host)
		if got.ordersErr == nil {
			got.orders = orders.Orders
		}
		return m.Deliver(func() {
			if (ctlPropListMsg{gen: gen, host: host}).current(m) {
				m.props.direct = got
			}
		})
	}
}

// unsupported says the host or the service that was asked is of a release that does not know the question.
func unsupported(err error) bool {
	var remote *control.Error
	return errors.As(err, &remote) && (remote.Code == control.CodeCoupledUnsupported || remote.Code == control.CodeUnknownCommand)
}

// actionWords are the actions of the permissions in words; one this version does not know shows as it came.
var actionWords = map[string]kittui.TextID{actionRestartService: textCtlDoRestartService}

// controlPermissionLines is the section Permissions: what runs without an approval, and the key an administrator names.
func (m *View) controlPermissionLines(w int) []string {
	t, d := m.Text(), &m.props.direct
	note := func(style kittui.TextStyle, text string) []string { return m.wrapped(detailIndent, style, text, w) }
	var out []string
	switch {
	case !d.read:
		return note(kittui.StyleHint, t.Lookup(textCtlPermReading))
	case unsupported(d.permsErr):
		out = note(kittui.StyleText, t.Lookup(textCtlPermUnsupported))
	case d.permsErr != nil:
		why, _ := m.ctlFailure(d.permsErr)
		out = append(note(kittui.StyleFail, why), note(kittui.StyleText, t.Lookup(textCtlPermAllProposed))...)
	case len(d.perms) == 0:
		out = note(kittui.StyleText, t.Lookup(textCtlPermNone))
	default:
		fields := make([]field, 0, len(d.perms))
		for _, g := range d.perms {
			words := make([]string, len(g.Actions))
			for i, a := range g.Actions {
				if id, ok := actionWords[a]; ok {
					words[i] = t.Lookup(id)
				} else {
					words[i] = kittui.Escape(a)
				}
			}
			value := strings.Join(words, ", ")
			if g.Expires != nil {
				value = t.Lookup(textCtlPermUntil, value, g.Expires.UTC().Format(time.DateOnly))
			}
			fields = append(fields, field{kittui.Escape(g.Group), value, kittui.StyleOK})
		}
		out = append(note(kittui.StyleText, t.Lookup(textCtlPermSome)), m.panelFields(fields, w)...)
	}
	if d.key != "" {
		// The fingerprint is long and is compared by a person, so it wraps instead of being cut.
		out = append(append(out, ""), note(kittui.StyleHint, t.Lookup(textCtlPermKey))...)
		out = append(out, note(kittui.StyleText, kittui.Escape(d.key))...)
	}
	return out
}

var orderWords = map[string]struct {
	word kittui.TextID
	tone kittui.TextStyle
}{
	control.StationOrderRunning: {textCtlOrderRunning, kittui.StyleWarn},
	control.StationOrderDone:    {textCtlOrderDone, kittui.StyleOK},
	control.StationOrderFailed:  {textCtlOrderFailed, kittui.StyleFail},
	control.StationOrderUnclear: {textCtlOrderUnclear, kittui.StyleWarn},
}

// ctlOrderRows are the direct actions the host keeps, the newest first; empty where there are none.
func (m *View) ctlOrderRows(w int) []string {
	t, d := m.Text(), &m.props.direct
	if d.ordersErr != nil {
		if unsupported(d.ordersErr) && !unsupported(d.permsErr) {
			return append([]string{""}, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textCtlOrdersUnsupported), w)...)
		}
		return nil
	}
	if len(d.orders) == 0 {
		return nil
	}
	fields := make([]field, len(d.orders))
	for i, o := range d.orders {
		state := orderWords[o.State]
		kind := m.ctlKind(control.CoupledProposal{Action: o.Action, Args: o.Args})
		fields[i] = field{m.proposalTime(o.Started), t.Lookup(state.word) + ": " + kind, state.tone}
	}
	out := append([]string{""}, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textCtlOrders), w)...)
	return append(out, m.panelFields(fields, w)...)
}

// askDirect asks about a change that runs without an approval; only yes runs the command, which sends the order once.
func (m *View) askDirect(a control.ControlProposeArgs, d directChange) tea.Cmd {
	t, host := m.Text(), kittui.Escape(a.Host)
	m.DropForm()
	args := append(d.args, "--host="+a.Host, "--confirm", "--output", "json")
	if a.Reason != "" {
		args = append(args, "--reason="+a.Reason)
	}
	m.AskCommand(Question{Title: textTitleCtlDirectService, Text: t.Lookup(textAskCtlDirectService, kittui.Escape(d.target), host),
		Consequence: t.Lookup(textWhatCtlDirect, host), Answer: textAnswerCtlDirect},
		Command{Args: args, Live: true, Done: m.directDone(a.Host)})
	return nil
}

// directDone shows how the command of a direct change ended and reads the proposals and orders again.
func (m *View) directDone(host string) func([]byte, error) tea.Cmd {
	return func(out []byte, err error) tea.Cmd {
		var v struct {
			Run   string `json:"run"`
			State string `json:"state"`
		}
		t, shown := m.Text(), kittui.Escape(host)
		switch {
		case !decode(out, &v) || v.Run == "":
			m.CommandFailed(textCtlDirectFailed, out, err)
		case v.Run == "proposal":
			m.Notice(t.Lookup(textCtlSentTitle, shown), dialogLines([]string{t.Lookup(textCtlFellBack), t.Lookup(textCtlSentNote)}))
		default:
			title := textCtlRanUnclear
			switch v.State {
			case control.StationOrderDone:
				title = textCtlRanDone
			case control.StationOrderFailed:
				title = textCtlRanFailed
			case control.StationOrderRunning:
				title = textCtlRanRunning
			}
			note := textCtlRanNote
			if title == textCtlRanUnclear {
				note = textCtlRanUnclearNote
			}
			m.Notice(t.Lookup(title, shown), dialogLines([]string{t.Lookup(note)}))
		}
		return tea.Batch(m.readProposals(), m.readDirect())
	}
}
