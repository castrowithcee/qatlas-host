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
	// Lines are the last lines the container printed, at most MaxFindingLines. The engine redacts them and
	// reduces them to printable characters before the event carries them; they are text of the container,
	// never a format or a command.
	Lines []string
}

// MaxFindingLines bounds the log lines kept for one container.
const MaxFindingLines = 10

// Findings are the containers that were not ready before a rollback. More counts those left out because the
// list is bounded.
type Findings struct {
	Containers []ContainerFinding
	More       int
}
