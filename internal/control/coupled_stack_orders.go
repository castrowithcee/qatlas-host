package control

// The commands about what a coupled host lets this station run on its stacks without an approval. They need what those
// of coupled_orders.go need and fail with their codes; sending an order needs ClassChange, the others read.
const (
	// ControlStackAllowedCommand asks a coupled host what this station may run on its stacks. Its arguments are
	// ControlPermissionsArgs, its answer is a StationStackAllowedResult.
	ControlStackAllowedCommand = "control.stack.allowed"
	// ControlStackOrderCommand signs one order for a stack and sends it to a coupled host, at most once. Its arguments
	// are ControlStackOrderArgs, its answer is a StationOrderResult that comes before the action has ended.
	ControlStackOrderCommand = "control.stack.order"
	// ControlStackOrderStatusCommand asks how an order for a stack stands. Its arguments are ControlStackOrderStatusArgs,
	// its answer is a StationOrderResult.
	ControlStackOrderStatusCommand = "control.stack.order-status"
	// ControlStackOrdersCommand asks a coupled host for the latest orders of this station for stacks. Its arguments are
	// ControlPermissionsArgs, its answer is a StationStackOrdersResult.
	ControlStackOrdersCommand = "control.stack.orders"
)

// ControlStackOrderArgs names the coupled host, as HostEntry.Name, and one action on a stack, as StackOrder. Number is
// that of ControlOrderArgs.
type ControlStackOrderArgs struct {
	Host      string `json:"host"`
	Number    string `json:"number"`
	Action    string `json:"action"`
	Engine    string `json:"engine"`
	Stack     string `json:"stack"`
	Container string `json:"container,omitempty"`
}

// Order is what a names.
func (a ControlStackOrderArgs) Order() StackOrder {
	return StackOrder{Action: a.Action, Engine: a.Engine, Stack: a.Stack, Container: a.Container}
}

// ControlStackOrderStatusArgs names the coupled host, the order and the engine that got it.
type ControlStackOrderStatusArgs struct {
	Host   string `json:"host"`
	Engine string `json:"engine"`
	Number string `json:"number"`
}
