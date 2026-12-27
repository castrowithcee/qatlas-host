package cli

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/channeltest"
	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

const holdFile = "box/hold.txt"

func quickStackRetries(t *testing.T, limit time.Duration) {
	every, max := stackRetryEvery, stackRetryFor
	stackRetryEvery, stackRetryFor = time.Millisecond, limit
	t.Cleanup(func() { stackRetryEvery, stackRetryFor = every, max })
}

func TestStackServiceTellsTheHeadAndTheChangesThatAreNotCommitted(t *testing.T) {
	h := stackHandlers([]control.SourceChange{{Path: "box/box.env"}, {Path: "other/compose.yaml"}}, &control.SourceCommitArgs{})
	startFakeService(t, h)
	commit, open, err := stackService{}.Committed(context.Background(), stackRootForTest, []string{"box/compose.yaml", "box/box.env"})
	if err != nil || commit != fullHead || !slices.Equal(open, []string{"box/box.env"}) {
		t.Fatalf("%q %v %v", commit, open, err)
	}
}

func TestStackServiceTrustsNoListOfChangesThatIsCut(t *testing.T) {
	h := stackHandlers(nil, &control.SourceCommitArgs{})
	h[control.SourceChangesCommand] = func(json.RawMessage) any { return control.SourceChangesResult{Truncated: true} }
	startFakeService(t, h)
	if _, _, err := (stackService{}).Committed(context.Background(), stackRootForTest, []string{"box/box.env"}); err == nil {
		t.Fatal("a cut list was taken as complete")
	}
}

func TestStackServiceIdleWaitsForTheRunAndTheOtherWorkOfTheStack(t *testing.T) {
	quickStackRetries(t, time.Minute)
	stackRetryFor = 0 // a run under way is waited for longer
	h := stackHandlers([]control.SourceChange{{Path: holdFile}}, &control.SourceCommitArgs{})
	asked := 0
	h[control.StatusCommand] = func(json.RawMessage) any {
		asked++
		box := control.StackStatus{Name: "box"}
		switch asked {
		case 1:
			box.ActiveRun = "run-1"
		case 2:
			box.Busy = "update"
		}
		return control.StatusResult{Engine: control.EngineStatus{Stacks: []control.StackStatus{{Name: "other", ActiveRun: "run-2"}, box}}}
	}
	startFakeService(t, h)
	if err := (stackService{}).Idle(context.Background(), stackRootForTest, "box", holdFile); err != nil || asked != 3 {
		t.Fatalf("%v after %d looks", err, asked)
	}
}

func TestStackServiceIdleNeedsTheFileThatHoldsTheStack(t *testing.T) {
	startFakeService(t, stackHandlers(nil, &control.SourceCommitArgs{}))
	if err := (stackService{}).Idle(context.Background(), stackRootForTest, "box", holdFile); err == nil || !strings.Contains(err.Error(), holdFile) {
		t.Fatalf("err %v", err)
	}
}

// The answers of a service that is away while qhost is updated.
func TestStackServiceWaitsForAServiceThatIsAway(t *testing.T) {
	away := notRunningError("the deploy service is not running")
	var remote *control.Error
	if !errors.Is(away, client.ErrNotRunning) || !errors.As(untilBack(away), &remote) || remote.Code != control.CodeBusy {
		t.Fatalf("%v", untilBack(away))
	}
	if err := control.NewError(control.CodeInvalid, "no"); untilBack(err) != error(err) || untilBack(nil) != nil {
		t.Fatal("another answer is waited for")
	}
}

func TestStackServiceIdleEndsForAServiceThatStaysAway(t *testing.T) {
	quickStackRetries(t, 20*time.Millisecond)
	useEndpoint(t, channeltest.Endpoint(t))
	began := time.Now()
	if err := (stackService{}).Idle(context.Background(), stackRootForTest, "box", holdFile); err != nil || time.Since(began) < stackRetryFor {
		t.Fatalf("%v after %s", err, time.Since(began))
	}
	if err := (stackService{}).Restore(context.Background(), stackRootForTest, fullHead, []string{"box/box.env"}); err == nil || !strings.Contains(err.Error(), "not running") {
		t.Fatalf("a restore without the service: %v", err)
	}
}

func TestStackServiceRestoreWaitsForTheServiceOfThisVersion(t *testing.T) {
	quickStackRetries(t, time.Minute)
	var got control.SourceRestoreFilesArgs
	asked := 0
	startFakeService(t, fakeHandlers{control.SourceRestoreFilesCommand: func(raw json.RawMessage) any {
		if asked++; asked == 1 {
			return control.NewError(control.CodeUnknownCommand, "unknown command")
		}
		_ = json.Unmarshal(raw, &got)
		return control.SourceRestoreFilesResult{Path: stackRootForTest}
	}})
	if err := (stackService{}).Restore(context.Background(), stackRootForTest, fullHead, []string{"box/box.env"}); err != nil || asked != 2 {
		t.Fatalf("%v after %d calls", err, asked)
	}
	if got.Commit != fullHead || got.Path != stackRootForTest || !slices.Equal(got.Files, []string{"box/box.env"}) {
		t.Fatalf("args %+v", got)
	}
}
