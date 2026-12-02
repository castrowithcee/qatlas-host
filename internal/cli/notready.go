package cli

import (
	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// ExitNotReady is the exit code of a command whose run started the stack but ended not-ready: the containers
// run and nothing was rolled back, yet the HTTP check has not passed. Run maps it on top of the kit's contract.
const ExitNotReady = 4

// startedResult tells whether a run with this result left the stack started at its commit.
func startedResult(result string) bool {
	return result == engine.ResultSucceeded || result == engine.ResultNotReady
}

// notReadyFailure ends the command with the not-ready exit code.
func notReadyFailure(state *notRunning, message, next string) error {
	state.notReady = true
	return &cli.Failure{Code: output.CodeRuntime, Message: message, NextStep: next}
}

// notReadyEnd ends a move whose deploy run started the stack but ended not-ready. The move stays: the
// containers run at the new place and nothing is taken back.
func (m *moveRun) notReadyEnd() error {
	if m.run.Result != engine.ResultNotReady {
		return nil
	}
	return notReadyFailure(m.state, "the project moved and started at "+m.target+", but its run "+m.run.ID+" ended not ready",
		"Watch it with 'qhost stack runs "+m.project+"'.")
}
