package control

// CancelCommand ends the run of a stack that waits for its turn or works, and the later steps of an update. It
// does not wait for the end: the run finishes with the reason "cancelled", and one that already changed the
// stack rolls back.
const CancelCommand = "cancel"

// The codes of a refused CancelCommand.
const (
	// CodeNoRun answers a stack without a run in progress; other work that holds the stack cannot be cancelled.
	CodeNoRun = "no-run"
	// CodeRollbackRunning answers a run that rolls back already; a rollback always runs to its end.
	CodeRollbackRunning = "rollback-running"
)

// CancelArgs are the arguments of CancelCommand.
type CancelArgs struct {
	Stack string `json:"stack"`
}

// CancelResult answers CancelCommand. Run is the id of the run that was told to end, empty while a step of an
// update waits for its turn or between two steps.
type CancelResult struct {
	Stack string `json:"stack"`
	Run   string `json:"run,omitempty"`
}
