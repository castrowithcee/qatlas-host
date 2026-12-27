package control

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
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
	// Profile is the text of the profile an order for one is about, which is too large for the order itself. The order
	// names it by StationProfileOrderArgs. Every other order comes without it.
	Profile string `json:"profile,omitempty"`
}

// StationProfileOrderArgs are the arguments of an order that gives layer the profile text: the layer and the SHA-256 of
// the text, so that the signature of the order covers it.
func StationProfileOrderArgs(layer, text string) []string {
	sum := sha256.Sum256([]byte(text))
	return []string{layer, hex.EncodeToString(sum[:])}
}

// StationOrderStatusArgs names the order by its number.
type StationOrderStatusArgs struct {
	Number string `json:"number"`
}

// StationOrderResult is how an order stands, one of the StationOrder states. The host tells what else it says in fixed
// words only; everything more about a failure stays there.
type StationOrderResult struct {
	Number string `json:"number"`
	State  string `json:"state"`
	// Reason is one of the OrderReason words where the host has one.
	Reason string `json:"reason,omitempty"`
	// Ports are the ports of the host, such as 443/tcp, that the software of a recipe needs open. An order never opens one.
	Ports []string `json:"ports,omitempty"`
	// RestartNeeded: the host needs a restart to use the updates. An order never restarts it.
	RestartNeeded bool `json:"restart_needed,omitempty"`
	// Profile is what the order for a profile did, nil for every other order and while the profile is not assigned.
	Profile *StationProfileRun `json:"profile,omitempty"`
}

// StationProfileRun counts what became of the differences between the host and an assigned profile.
type StationProfileRun struct {
	// Aligned changes were made, Waiting ones need an approval on the host, and Open differences stay: their change
	// failed, was not reached, or qhost has none.
	Aligned int `json:"aligned"`
	Waiting int `json:"waiting"`
	Open    int `json:"open"`
	// Proposal is the id of the proposal that holds the waiting changes, empty while there is none.
	Proposal string `json:"proposal,omitempty"`
}

func (p StationProfileRun) plausible() bool {
	return min(p.Aligned, p.Waiting, p.Open) >= 0 && max(p.Aligned, p.Waiting, p.Open) <= ProfileOutcomeMax
}

// The reasons of StationOrderResult.
const (
	// OrderReasonChanged: a file the order would have written was changed by hand, so nothing was changed.
	OrderReasonChanged = "changed-by-hand"
	// OrderReasonRefused: a rule of the host or its state refuses the action, so nothing was changed.
	OrderReasonRefused = "refused"
	// OrderReasonNothing: the order is done, there was nothing to do.
	OrderReasonNothing = "nothing-to-do"
)

var (
	orderReasons = []string{OrderReasonChanged, OrderReasonRefused, OrderReasonNothing}
	orderPort    = regexp.MustCompile(`^[1-9][0-9]{0,4}/(tcp|udp)$`)
	// hostProposalID is the form of the id of a proposal of the host.
	hostProposalID = regexp.MustCompile(`^` + HostProposalIDPrefix + `[0-9a-f]{16}$`)
)

// maxOrderPorts bounds the ports of one answer.
const maxOrderPorts = 16

// Bounded returns r without a reason this version does not know and without anything that is no port or
// no number of a run, for the control station, which trusts no text of a host.
func (r StationOrderResult) Bounded() StationOrderResult {
	if !slices.Contains(orderReasons, r.Reason) {
		r.Reason = ""
	}
	var ports []string
	for _, p := range r.Ports[:min(len(r.Ports), maxOrderPorts)] {
		if orderPort.MatchString(p) {
			ports = append(ports, p)
		}
	}
	r.Ports = ports
	if r.Profile != nil {
		p := *r.Profile
		if !hostProposalID.MatchString(p.Proposal) {
			p.Proposal = ""
		}
		r.Profile = &p
		if !p.plausible() {
			r.Profile = nil
		}
	}
	return r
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
	// Reason, Ports, RestartNeeded and Profile are those of StationOrderResult.
	Reason        string             `json:"reason,omitempty"`
	Ports         []string           `json:"ports,omitempty"`
	RestartNeeded bool               `json:"restart_needed,omitempty"`
	Profile       *StationProfileRun `json:"profile,omitempty"`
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

// The names every host gives the groups of actions a control station can order.
const (
	StationGroupServices = "services"
	StationGroupUpdates  = "updates"
	StationGroupRecipes  = "recipes"
	StationGroupProfiles = "profiles"
	StationGroupStacks   = "stacks"
)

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
