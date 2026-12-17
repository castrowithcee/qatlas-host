package control

// The commands of the proxy network of a stack. A stack can join one of its services to the external network
// qhost-proxy-<stack>, which it shares with the reverse proxy and with nothing else. The join is a compose
// file the service keeps in its own state, outside the stacks repository, or lines the compose files of the
// stack hold themselves; the compose files are never changed.
//
// StackNetworkJoinCommand sets the join of one service, replacing another one. StackNetworkLeaveCommand ends
// it: the service removes its file and then the network, which stays when a container is still connected.
// StackNetworkAdoptCommand keeps a join the compose files hold as the file as well, so it stays when the user
// removes the lines. StackNetworkShowCommand reads the state and changes nothing. A change takes effect when
// the stack is next rolled out; no command here starts a run. A service that cannot join (network_mode host,
// service: or container:, or no such service) answers CodeInvalid with the reason.
const (
	StackNetworkJoinCommand  = "stack.network.join"
	StackNetworkShowCommand  = "stack.network.show"
	StackNetworkLeaveCommand = "stack.network.leave"
	StackNetworkAdoptCommand = "stack.network.adopt"
)

// The values of StackNetworkResult.State.
const (
	NetworkStateNone    = "none"
	NetworkStateFile    = "file"
	NetworkStateCompose = "compose"
)

// StackNetworkArgs are the arguments of the four commands. Service is required by join; adopt needs it only
// when several services of the compose files join the network; leave ends only the join of that service when
// it is set and every join of the stack when it is empty; show ignores it.
type StackNetworkArgs struct {
	Stack   string `json:"stack"`
	Service string `json:"service,omitempty"`
}

// NetworkCandidate is one service of the compose files of a stack as a choice for join. Reason is empty for a
// service that can join and says why a service cannot.
type NetworkCandidate struct {
	Service string `json:"service"`
	Reason  string `json:"reason,omitempty"`
}

// NetworkRoute is a route of the reverse proxy that leads to a service of the stack.
type NetworkRoute struct {
	Service string `json:"service"`
	Domain  string `json:"domain"`
}

// StackNetworkResult answers the four commands with the state after the command. State says where the join
// is held: not at all, in the file of the service, or in the compose files of the stack. File is the path of
// the file, set for NetworkStateFile. Lines is the YAML that puts the join into the compose files, set for
// NetworkStateFile and also by leave for the join it ended. Problem says why a file cannot be passed to
// Compose, and the join does nothing then. Note says what is left behind, such as a network a container
// still uses. Notice says in words when the change takes effect. Candidates, set by show only, lists the
// services of the compose files with the reason for those that cannot join; the command line does not print it.
type StackNetworkResult struct {
	Stack    string   `json:"stack"`
	State    string   `json:"state"`
	Network  string   `json:"network"`
	Services []string `json:"services,omitempty"`
	File     string   `json:"file,omitempty"`
	Lines    string   `json:"lines,omitempty"`
	Problem  string   `json:"problem,omitempty"`
	Changed  bool     `json:"changed"`
	Note     string   `json:"note,omitempty"`
	Notice   string   `json:"notice,omitempty"`

	Candidates []NetworkCandidate `json:"candidates,omitempty"`
	// Routes are the routes that lead to the joined services, set by show and by leave for the services it
	// ends, so that a question can name what stops answering.
	Routes []NetworkRoute `json:"routes,omitempty"`
}
