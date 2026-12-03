package engine

// ContainerFinding is what qhost itself read from Docker about one container that was not ready before a
// rollback: only values of the engine and the service name, never a line the container printed.
type ContainerFinding struct {
	Service  string
	State    string // such as "restarting" or "exited"
	Health   string // empty without a healthcheck
	ExitCode int
	// OOMKilled says Docker ended the container for lack of memory.
	OOMKilled bool
	Restarts  int
}

// Findings are the containers that were not ready before a rollback. More counts those left out because the
// list is bounded.
type Findings struct {
	Containers []ContainerFinding
	More       int
}
