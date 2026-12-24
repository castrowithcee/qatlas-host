package control

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The questions about orders for stacks, for a control station of StationRolePropose only. The deploy services answer
// them on their channels for the control stations, never the host service, and each decides about an order itself. A host
// of an earlier release answers each of them with CodeNotAllowed and ran nothing.
const (
	// StationStackOrderCommand runs an order. Its arguments are StationStackOrderArgs, its answer is a StationOrderResult
	// that comes before the action has ended.
	StationStackOrderCommand = "station.stack.order"
	// StationStackOrderStatusCommand asks how an order of the station stands. Its arguments are StationStackOrderStatusArgs,
	// its answer is a StationOrderResult.
	StationStackOrderStatusCommand = "station.stack.order-status"
	// StationStackOrdersCommand lists the latest orders of the station of every deploy service. It takes no arguments and
	// answers a StationStackOrdersResult.
	StationStackOrdersCommand = "station.stack.orders"
	// StationStackAllowedCommand asks what the station may run right now without an approval, by stack. It takes no arguments
	// and answers a StationStackAllowedResult.
	StationStackAllowedCommand = "station.stack.allowed"
)

var stationStackOrderQuestions = []string{StationStackOrderCommand, StationStackOrderStatusCommand, StationStackOrdersCommand, StationStackAllowedCommand}

// StationStackOrderQuestion reports whether command is a question about orders for stacks.
func StationStackOrderQuestion(command string) bool {
	return slices.Contains(stationStackOrderQuestions, command)
}

// StationStackOrderQuestions returns the commands of StationStackOrderQuestion.
func StationStackOrderQuestions() []string { return slices.Clone(stationStackOrderQuestions) }

// StationStackOrderArgs carry the signed order, whose arguments are those of StackOrder.Args. Engine only picks the deploy
// service that gets it; what counts is the engine in the order.
type StationStackOrderArgs struct {
	Engine string `json:"engine"`
	Order  []byte `json:"order"`
}

// StationStackOrderStatusArgs name the order and the engine whose deploy service got it.
type StationStackOrderStatusArgs struct {
	Engine string `json:"engine"`
	Number string `json:"number"`
}

// StackOrder is what an order for a stack names: one of the GrantActions, the engine with the stack and, for
// GrantActionContainerRestart only, one container of the stack.
type StackOrder struct {
	Action, Engine, Stack, Container string
}

// stationContainer is the form of a container name of Docker.
var stationContainer = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

// Valid reports whether o names one action with all it needs and nothing else.
func (o StackOrder) Valid() bool {
	return slices.Contains(GrantActions, o.Action) && ValidStationEngine(o.Engine) && ValidStationStackName(o.Stack) &&
		(o.Action == GrantActionContainerRestart) == (o.Container != "") && (o.Container == "" || stationContainer.MatchString(o.Container))
}

// Args returns the arguments of the signed order of o.
func (o StackOrder) Args() []string {
	args := []string{o.Engine, o.Stack}
	if o.Container != "" {
		args = append(args, o.Container)
	}
	return args
}

// StackOrderOf reads the action and the arguments of a signed order; false for one that is no valid order for a stack.
func StackOrderOf(action string, args []string) (StackOrder, bool) {
	if len(args) < 2 || len(args) > 3 {
		return StackOrder{}, false
	}
	o := StackOrder{Action: action, Engine: args[0], Stack: args[1]}
	if len(args) == 3 {
		o.Container = args[2]
	}
	return o, o.Valid() && len(o.Args()) == len(args)
}

// StationStackOrdersResult answers StationStackOrdersCommand, the newest order first. The first argument of an order is its
// engine, see StackOrder.Args. Unanswered says that a deploy service did not answer, More that orders beyond
// StationMaxOrders were left out.
type StationStackOrdersResult struct {
	Orders     []StationOrder `json:"orders"`
	Unanswered bool           `json:"unanswered,omitempty"`
	More       bool           `json:"more,omitempty"`
}

var (
	stationOrderNumber = regexp.MustCompile(`^[0-9a-f]{32}$`)
	stationOrderStates = []string{StationOrderRunning, StationOrderDone, StationOrderFailed, StationOrderUnclear}
)

// ValidStationOrderNumber reports whether number has the form of the number of an order.
func ValidStationOrderNumber(number string) bool { return stationOrderNumber.MatchString(number) }

// Checked returns r as the answer to an order for a stack with nothing but values of the form they must have; false when it
// is none about the order number. The answer of a rootless instance comes from its user, who is not trusted.
func (r StationOrderResult) Checked(number string) (StationOrderResult, bool) {
	out := StationOrderResult{Number: r.Number, State: r.State, Reason: r.Reason}.Bounded()
	return out, ValidStationOrderNumber(number) && r.Number == number && slices.Contains(stationOrderStates, r.State)
}

// Checked returns r as the answer of the deploy service of engine with the valid orders for its stacks only. It runs on the
// same clock, so a start in the future is none and comes last.
func (r StationStackOrdersResult) Checked(engine string) StationStackOrdersResult {
	r.Orders = slices.Clone(r.Orders)
	for i, o := range r.Orders {
		if o.Started.After(time.Now()) {
			r.Orders[i].Started = time.Time{}
		}
	}
	return r.checked(func(e string) bool { return e == engine })
}

// CheckedHost is Checked for the answer of a host, whose orders are for any engine.
func (r StationStackOrdersResult) CheckedHost() StationStackOrdersResult {
	return r.checked(func(string) bool { return true })
}

func (r StationStackOrdersResult) checked(own func(engine string) bool) StationStackOrdersResult {
	out := StationStackOrdersResult{Orders: []StationOrder{}, Unanswered: r.Unanswered, More: r.More}
	for _, o := range r.Orders {
		target, ok := StackOrderOf(o.Action, o.Args)
		res, valid := StationOrderResult{Number: o.Number, State: o.State, Reason: o.Reason}.Checked(o.Number)
		if !ok || !valid || !own(target.Engine) {
			continue
		}
		started := time.Time{}
		if t := plausibleStationTime(&o.Started); t != nil {
			started = *t
		}
		out.Orders = append(out.Orders, StationOrder{Number: res.Number, Action: o.Action, Args: target.Args(), State: res.State, Started: started, Reason: res.Reason})
	}
	return out.bounded()
}

// Join adds the orders of other to r.
func (r StationStackOrdersResult) Join(other StationStackOrdersResult) StationStackOrdersResult {
	return StationStackOrdersResult{Orders: append(slices.Clip(r.Orders), other.Orders...), Unanswered: r.Unanswered || other.Unanswered,
		More: r.More || other.More}.bounded()
}

// bounded orders the orders, the newest first, and leaves those beyond StationMaxOrders out, see shared.
func (r StationStackOrdersResult) bounded() StationStackOrdersResult {
	slices.SortStableFunc(r.Orders, func(a, b StationOrder) int {
		return cmp.Or(b.Started.Compare(a.Started), strings.Compare(a.Number, b.Number))
	})
	kept, cut := shared(r.Orders, StationMaxOrders, func(o StationOrder) string { return o.Args[0] })
	r.Orders, r.More = kept, r.More || cut
	return r
}

// shared keeps max entries of list and their order and tells whether it left any out. Every engine keeps its first ones in
// turn, so a rootless instance with many, whose user is not trusted, hides none of another engine.
func shared[T any](list []T, limit int, engineOf func(T) string) (kept []T, cut bool) {
	if len(list) <= limit {
		return list, false
	}
	type place struct{ turn, at int }
	places, seen := make([]place, len(list)), map[string]int{}
	for i, x := range list {
		engine := engineOf(x)
		places[i] = place{seen[engine], i}
		seen[engine]++
	}
	slices.SortStableFunc(places, func(a, b place) int { return cmp.Compare(a.turn, b.turn) })
	places = places[:limit]
	slices.SortFunc(places, func(a, b place) int { return cmp.Compare(a.at, b.at) })
	for _, p := range places {
		kept = append(kept, list[p.at])
	}
	return kept, true
}

// MaxStationStackContainers bounds the containers of one stack in a StationStackAllowed.
const MaxStationStackContainers = 32

// StationStackAllowedResult answers StationStackAllowedCommand with the stacks the station may run something on, by name and
// engine. It is for display and for the choice between an order and a proposal: the host decides again about each order.
// Unanswered says that stacks or actions may be missing, More that there are more stacks than one answer takes.
type StationStackAllowedResult struct {
	Stacks     []StationStackAllowed `json:"stacks"`
	Unanswered bool                  `json:"unanswered,omitempty"`
	More       bool                  `json:"more,omitempty"`
}

// StationStackAllowed is one stack with the GrantActions the station may run on it. Containers are the names it can choose
// from for GrantActionContainerRestart, and only then the host tells them.
type StationStackAllowed struct {
	Engine     string   `json:"engine"`
	Stack      string   `json:"stack"`
	Actions    []string `json:"actions"`
	Containers []string `json:"containers,omitempty"`
}

// Checked returns r as the answer of the deploy service of engine with nothing but values of the form they must have.
func (r StationStackAllowedResult) Checked(engine string) StationStackAllowedResult {
	return r.checked(func(string) (string, bool) { return engine, true })
}

// CheckedHost is Checked for the answer of a host, which names the engine of each stack itself.
func (r StationStackAllowedResult) CheckedHost() StationStackAllowedResult {
	return r.checked(func(engine string) (string, bool) { return engine, ValidStationEngine(engine) })
}

func (r StationStackAllowedResult) checked(engineOf func(string) (string, bool)) StationStackAllowedResult {
	out := StationStackAllowedResult{Stacks: []StationStackAllowed{}, Unanswered: r.Unanswered, More: r.More}
	seen := map[[2]string]bool{}
	for _, s := range r.Stacks {
		engine, ok := engineOf(s.Engine)
		if !ok || !ValidStationStackName(s.Stack) || seen[[2]string{engine, s.Stack}] {
			continue
		}
		seen[[2]string{engine, s.Stack}] = true
		st := StationStackAllowed{Engine: engine, Stack: s.Stack}
		for _, a := range GrantActions {
			if slices.Contains(s.Actions, a) {
				st.Actions = append(st.Actions, a)
			}
		}
		if slices.Contains(st.Actions, GrantActionContainerRestart) {
			for _, c := range s.Containers[:min(len(s.Containers), MaxStationStackContainers)] {
				if stationContainer.MatchString(c) && !slices.Contains(st.Containers, c) {
					st.Containers = append(st.Containers, c)
				}
			}
		}
		if len(st.Actions) > 0 {
			out.Stacks = append(out.Stacks, st)
		}
	}
	return out.bounded()
}

// Join adds the stacks of other to r.
func (r StationStackAllowedResult) Join(other StationStackAllowedResult) StationStackAllowedResult {
	return StationStackAllowedResult{Stacks: append(slices.Clip(r.Stacks), other.Stacks...), Unanswered: r.Unanswered || other.Unanswered,
		More: r.More || other.More}.bounded()
}

func (r StationStackAllowedResult) bounded() StationStackAllowedResult {
	slices.SortStableFunc(r.Stacks, func(a, b StationStackAllowed) int {
		return cmp.Or(strings.Compare(a.Stack, b.Stack), strings.Compare(a.Engine, b.Engine))
	})
	kept := withinAnswer(func(n int) []StationStackAllowed {
		part, _ := shared(r.Stacks, n, func(s StationStackAllowed) string { return s.Engine })
		return part
	})
	r.Stacks, r.More = kept, r.More || len(kept) < len(r.Stacks)
	return r
}
