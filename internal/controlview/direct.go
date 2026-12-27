package controlview

import (
	"context"
	"errors"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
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
	ControlStackAllowed(ctx context.Context, host string) (control.StationStackAllowedResult, error)
	ControlStackOrders(ctx context.Context, host string) (control.StationStackOrdersResult, error)
}

// The actions of a host that may run without an approval, as its permissions name them.
const (
	actionRestartService = "service.restart"
	actionUpgrade        = "packages.upgrade"
	actionSecurity       = "packages.upgrade-security"
	actionRefresh        = "packages.refresh"
	actionInstall        = "recipe.install"
	actionConfigure      = "recipe.configure"
)

// ctlChange is a change of a coupled host a form names.
type ctlChange struct {
	args control.ControlProposeArgs
	// security stands for the security updates alone, which args has no field for: they have no proposal.
	security bool
	// question asks whether to propose the change, empty for one without a proposal.
	question string
	// lead are the lines both questions show with it.
	lead     []string
	problems []kittui.FormProblem
}

// directChange is how a change runs directly: the action the permissions of a host name, the question before it and the
// arguments of 'qhost control propose' that run it.
type directChange struct {
	action, question string
	args             []string
}

// directOf is the one place that says which changes may run directly; further actions join here. The form checks each
// value before, so none is taken for an option of the command.
func (m *View) directOf(c ctlChange) (directChange, bool) {
	t, a := m.Text(), c.args
	host := kittui.Escape(a.Host)
	switch {
	case a.RestartService != "":
		return directChange{actionRestartService, t.Lookup(textAskCtlDirectService, kittui.Escape(a.RestartService), host), []string{"restart-service", a.RestartService}}, true
	case c.security:
		return directChange{actionSecurity, t.Lookup(textAskCtlDirectSecurity, host), []string{"updates", "--security"}}, true
	case a.Updates:
		return directChange{actionUpgrade, t.Lookup(textAskCtlDirectUpdates, host), []string{"updates"}}, true
	case a.Refresh:
		return directChange{actionRefresh, t.Lookup(textAskCtlDirectRefresh, host), []string{"updates", "--refresh"}}, true
	case a.Recipe == "" || recipes.CheckDirect(append([]string{a.Recipe}, a.Settings...), a.Configure) != nil:
		return directChange{}, false
	case a.Configure:
		return directChange{actionConfigure, t.Lookup(textAskCtlDirectSet, a.Recipe, host), recipeArgs(a)}, true
	}
	return directChange{actionInstall, t.Lookup(textAskCtlDirectRecipe, a.Recipe, host), recipeArgs(a)}, true
}

// mayRun says action runs directly: the host permitted it when f was opened, which said so, and still does. A form that
// announced a proposal never runs anything directly.
func (m *View) mayRun(f *Form, action string) bool {
	return slices.Contains(f.direct, action) && m.permitted(action)
}

// permittedActions are the actions the host permits this station, as far as they were read.
func (m *View) permittedActions() []string {
	var out []string
	for _, g := range m.props.direct.perms {
		out = append(out, g.Actions...)
	}
	return out
}

// ctlDirect is what the open host view holds of the permissions and orders of the host.
type ctlDirect struct {
	read, reading bool
	perms         []control.StationPermission
	permsErr      error
	key           string
	orders        []control.StationOrder
	ordersErr     error
	allowed       control.StationStackAllowedResult
	allowedErr    error
	stackOrders   control.StationStackOrdersResult
	stackErr      error
}

func (m *View) permitter() Permitter {
	p, _ := m.Source().(Permitter)
	return p
}

// permitted says the host permits this station action, as far as it was read.
func (m *View) permitted(action string) bool {
	return slices.Contains(m.permittedActions(), action)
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
		var allowed control.StationStackAllowedResult
		if allowed, got.allowedErr = p.ControlStackAllowed(ctx, host); got.allowedErr == nil {
			got.allowed = allowed
		}
		got.stackOrders, got.stackErr = p.ControlStackOrders(ctx, host)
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
var actionWords = map[string]kittui.TextID{actionRestartService: textCtlDoRestartService, actionUpgrade: textCtlDoUpgrade,
	actionSecurity: textCtlDoSecurity, actionRefresh: textCtlDoRefresh, actionInstall: textCtlDoInstall, actionConfigure: textCtlDoConfigure,
	control.ActionStationProfile: textCtlDoProfile}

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
	case len(d.perms) == 0 && len(d.allowed.Stacks) > 0:
		out = note(kittui.StyleText, t.Lookup(textCtlPermStacksOnly))
	case len(d.perms) == 0:
		out = note(kittui.StyleText, t.Lookup(textCtlPermNone))
	default:
		out = note(kittui.StyleText, t.Lookup(textCtlPermSome))
		out = append(out, m.panelFields(m.permissionFields(d.perms), w)...)
	}
	if d.key != "" {
		// The fingerprint is long and is compared by a person, so it wraps instead of being cut.
		out = append(append(out, ""), note(kittui.StyleHint, t.Lookup(textCtlPermKey))...)
		out = append(out, note(kittui.StyleText, kittui.Escape(d.key))...)
	}
	return out
}

// permissionFields are the groups with one row for each action and one for the last day.
func (m *View) permissionFields(perms []control.StationPermission) []field {
	t, fields := m.Text(), []field(nil)
	for _, g := range perms {
		label := kittui.Escape(g.Group)
		for _, a := range g.Actions {
			word := kittui.Escape(a)
			if id, ok := actionWords[a]; ok {
				word = t.Lookup(id)
			}
			fields = append(fields, field{label, word, kittui.StyleOK})
			label = ""
		}
		if g.Expires != nil {
			fields = append(fields, field{label, t.Lookup(textCtlPermUntil, g.Expires.UTC().Format(time.DateOnly)), kittui.StyleText})
		}
	}
	return fields
}
