package control

import "time"

// ChangesWaitCommand waits until the state that the stack and container views show has changed since the
// version the caller last saw, or until ChangesWaitMax has passed. It answers no data, only the version.
const ChangesWaitCommand = "changes.wait"

// ChangesWaitMax is the longest a ChangesWaitCommand request waits. It stays well below the call timeout of the
// client, so an answer without a change is still an answer.
const ChangesWaitMax = 15 * time.Second

// ChangesWaitArgs are the arguments of ChangesWaitCommand. Since is the Version of the last answer, zero for a
// caller that has none.
type ChangesWaitArgs struct {
	Since uint64 `json:"since"`
}

// ChangesWaitResult answers ChangesWaitCommand. Version is to be passed as Since in the next call, so no change
// between two calls is lost. Changed is set when Version differs from Since.
type ChangesWaitResult struct {
	Version uint64 `json:"version"`
	Changed bool   `json:"changed"`
}
