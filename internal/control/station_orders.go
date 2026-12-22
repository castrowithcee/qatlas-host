package control

import (
	"slices"
	"time"
)

// The questions about orders, for a control station of StationRolePropose only. An order is one action the station wants
// this host to run without an approval, signed with its key. The host service hands it on as it is and never decides
// about it. A host of an earlier release answers each of these questions with CodeNotAllowed, and one whose host service
// is still that of an earlier release with CodeBadRequest; neither ran anything.
const (
	// StationOrderCommand runs an order. Its arguments are StationOrderArgs, its answer is a StationOrderResult that comes
	// before the action has ended.
	StationOrderCommand = "station.order"
	// StationOrderStatusCommand asks how an order of the station stands. Its arguments are StationOrderStatusArgs, its
	// answer is a StationOrderResult.
	StationOrderStatusCommand = "station.order-status"
	// StationPermissionsCommand asks what this host lets the station run without an approval right now. It takes no
	// arguments and answers a StationPermissionsResult.
	StationPermissionsCommand = "station.permissions"
	// StationOrdersCommand lists the latest orders of the station this host still keeps. It takes no arguments and answers
	// a StationOrdersResult.
	StationOrdersCommand = "station.orders"
)

var stationOrderQuestions = []string{StationOrderCommand, StationOrderStatusCommand, StationPermissionsCommand, StationOrdersCommand}

// StationOrderQuestion reports whether command is a question about orders.
func StationOrderQuestion(command string) bool {
	return slices.Contains(stationOrderQuestions, command)
}

// StationOrderQuestions returns the commands of StationOrderQuestion.
func StationOrderQuestions() []string { return slices.Clone(stationOrderQuestions) }

// StationOrderArgs carries the signed order as internal/stationorder makes it.
type StationOrderArgs struct {
	Order []byte `json:"order"`
}

// StationOrderStatusArgs names the order by its number.
type StationOrderStatusArgs struct {
	Number string `json:"number"`
}

// StationOrderResult is how an order stands, one of the StationOrder states. Why one failed stays on the host.
type StationOrderResult struct {
	Number string `json:"number"`
	State  string `json:"state"`
}

// StationOrdersResult answers StationOrdersCommand, the newest order first. It holds nothing of this host beyond what the
// station sent and how it went.
type StationOrdersResult struct {
	Orders []StationOrder `json:"orders"`
}

// StationOrder is one order of the station: the action and its arguments as signed, its state and when it started.
type StationOrder struct {
	Number  string    `json:"number"`
	Action  string    `json:"action"`
	Args    []string  `json:"args"`
	State   string    `json:"state"`
	Started time.Time `json:"started"`
}

// StationMaxOrders bounds the orders of one list.
const StationMaxOrders = 20

// The states of an order. An order runs once at most, whatever its state.
const (
	StationOrderRunning = "running"
	StationOrderDone    = "done"
	StationOrderFailed  = "failed"
	// StationOrderUnclear: the run broke off, so the action may have happened or not.
	StationOrderUnclear = "unclear"
)

// StationPermissionsResult answers StationPermissionsCommand, empty when every action needs an approval.
type StationPermissionsResult struct {
	Groups []StationPermission `json:"groups"`
}

// StationPermission is one group of actions the station may run. Expires is the moment it ends, nil for none.
type StationPermission struct {
	Group   string     `json:"group"`
	Actions []string   `json:"actions"`
	Expires *time.Time `json:"expires,omitempty"`
}

// The codes of a refused question about orders. With all but CodeOrderUnclear nothing was run.
const (
	// CodeOrderInvalid: the order is damaged, not signed with the key of this station, for another host or holds
	// arguments its action does not take.
	CodeOrderInvalid = "order-invalid"
	// CodeOrderExpired: the order has ended or ends too far ahead by the clock of this host.
	CodeOrderExpired = "order-expired"
	// CodeOrderUsed: the number was used before; StationOrderStatusCommand tells how that order stands.
	CodeOrderUsed = "order-used"
	// CodeOrderNotPermitted: no permission of the station covers the action. It needs a proposal.
	CodeOrderNotPermitted = "order-not-permitted"
	// CodeOrderNeedsApproval: the permission covers the action, but not for this target as it is now. It needs a proposal.
	CodeOrderNeedsApproval = "order-needs-approval"
	// CodeOrderRefused: a protection rule of the host refuses the action, which a proposal does not change.
	CodeOrderRefused = "order-refused"
	// CodeOrderBusy: another change of the host is running, too many orders of the station are open, or an order did the same
	// a short while ago. The number is still unused.
	CodeOrderBusy = "order-busy"
	// CodeOrderUnavailable: this host cannot run orders now. It needs a proposal.
	CodeOrderUnavailable = "order-unavailable"
	// CodeOrderUnclear: the order was handed over and no answer came back; StationOrderStatusCommand tells more.
	CodeOrderUnclear = "order-unclear"
	// CodeOrderUnknown: the host knows no such order of this station. An order that was sent may still arrive until it ends.
	CodeOrderUnknown = "order-unknown"
)

// StationGroupServices is the name every host gives the group that restarts services.
const StationGroupServices = "services"

var orderTexts = map[string]string{
	CodeOrderInvalid:       "the order is not valid on this host",
	CodeOrderExpired:       "the order has expired, or the clocks of the control station and this host differ",
	CodeOrderUsed:          "the order was used before and does not run again",
	CodeOrderNotPermitted:  "this host does not permit the control station this action without an approval",
	CodeOrderNeedsApproval: "this action needs an approval for this target as it is now",
	CodeOrderRefused:       "a protection rule of this host refuses the action",
	CodeOrderBusy:          "this host is busy with another change, or an order did the same a short while ago; nothing was run",
	CodeOrderUnavailable:   "this host cannot run orders of control stations now; nothing was run",
	CodeOrderUnclear:       "the order was handed over, but it is unclear whether it runs",
	CodeOrderUnknown:       "this host knows no such order of the control station",
}

// ErrOrder is the answer of one of the codes of a refused question about orders; ok is false for any other code.
func ErrOrder(code string) (e *Error, ok bool) {
	text, ok := orderTexts[code]
	return NewError(code, text), ok
}
