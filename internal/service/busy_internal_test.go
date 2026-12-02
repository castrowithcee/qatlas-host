package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// TestBusyWorkingCopyAnswersBusy: a command that gave up waiting for the working copy gets the fixed busy
// answer from every handler path, not an internal error.
func TestBusyWorkingCopyAnswersBusy(t *testing.T) {
	busy := fmt.Errorf("wait: %w", engine.ErrBusy)
	wantBusy := func(what string, err error, want string) {
		t.Helper()
		var ce *control.Error
		if !errors.As(err, &ce) || ce.Code != control.CodeBusy || ce.Message != want {
			t.Fatalf("%s: %v", what, err)
		}
	}
	const plain = "the working copy is busy: an update, a rollback or a move; try again"
	wantBusy("runsAnswer", runsAnswer(busy), plain)
	wantBusy("updateAnswer", updateAnswer(context.Background(), busy), plain)
	h := holdHandler(func(context.Context, string, bool) (bool, error) { return false, busy }, true)
	_, err := h(context.Background(), json.RawMessage(`{"stack":"demo-stack"}`))
	wantBusy("holdHandler", err, plain)
	// The engine names what holds the working copy.
	wantBusy("run", runsAnswer(&engine.BusyError{Runs: []string{"web", "db"}}), "the working copy is busy: a run of web, db is active; try again")
	wantBusy("lock", runsAnswer(&engine.BusyError{}), "the working copy is busy: an update's commit, a rollback or a move holds it; try again")
}
