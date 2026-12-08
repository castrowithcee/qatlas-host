package cli

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const stackRootForTest = "/srv/qhost/stacks"

func stackHandlers(changes []control.SourceChange, committed *control.SourceCommitArgs) fakeHandlers {
	return fakeHandlers{
		control.SourceListCommand: func(json.RawMessage) any {
			return control.SourceListResult{Sources: []control.SourceStatus{{Path: "/other"}, {Path: stackRootForTest, Head: "abc"}}}
		},
		control.SourceChangesCommand: func(json.RawMessage) any {
			return control.SourceChangesResult{Path: stackRootForTest, Changes: changes}
		},
		control.SourceCommitCommand: func(raw json.RawMessage) any {
			_ = json.Unmarshal(raw, committed)
			return control.SourceCommitResult{Path: stackRootForTest, Commit: "def"}
		},
	}
}

func TestStackServiceCommitsOnlyTheListedChangesOfItsFilesAtTheHead(t *testing.T) {
	var got control.SourceCommitArgs
	startFakeService(t, stackHandlers([]control.SourceChange{{Path: "box/compose.yaml"}, {Path: "other/compose.yaml"}}, &got))
	if err := (stackService{}).Commit(context.Background(), stackRootForTest, []string{"box/compose.yaml", "box/box.env"}); err != nil {
		t.Fatal(err)
	}
	if got.Head != "abc" || got.Path != stackRootForTest || !slices.Equal(got.Files, []string{"box/compose.yaml"}) {
		t.Fatalf("commit args %+v", got)
	}
}

func TestStackServiceCommitsNothingWhenNoFileChanged(t *testing.T) {
	var got control.SourceCommitArgs
	f := startFakeService(t, stackHandlers(nil, &got))
	if err := (stackService{}).Commit(context.Background(), stackRootForTest, []string{"box/compose.yaml"}); err != nil || f.count(control.SourceCommitCommand) != 0 {
		t.Fatalf("err %v, commit calls %d", err, f.count(control.SourceCommitCommand))
	}
}

func TestStackServiceKnowsWhetherTheRootIsBoundAndStopsAnUnknownStackQuietly(t *testing.T) {
	h := stackHandlers(nil, &control.SourceCommitArgs{})
	h[control.StackStopCommand] = func(json.RawMessage) any { return control.NewError(control.CodeNoSuchStack, "no such stack") }
	startFakeService(t, h)
	s := stackService{}
	if ok, err := s.Bound(context.Background(), stackRootForTest); err != nil || !ok {
		t.Fatalf("bound %v %v", ok, err)
	}
	if ok, err := s.Bound(context.Background(), "/srv/none"); err != nil || ok {
		t.Fatalf("bound %v %v", ok, err)
	}
	if err := s.Stop(context.Background(), "box"); err != nil {
		t.Fatal(err)
	}
}

func TestStackServiceWaitsForTheStackBeforeItWritesASecretAndStartsARun(t *testing.T) {
	old := stackRetryEvery
	stackRetryEvery = time.Millisecond
	t.Cleanup(func() { stackRetryEvery = old })
	asked, deployed := 0, 0
	var got control.SecretSetArgs
	startFakeService(t, fakeHandlers{
		control.SecretSetCommand: func(raw json.RawMessage) any {
			if asked++; asked < 3 {
				return control.NewError(control.CodeNoSuchStack, "no such stack")
			}
			_ = json.Unmarshal(raw, &got)
			return control.SecretResult{Stack: "box", Key: got.Key}
		},
		control.DeployCommand: func(json.RawMessage) any { deployed++; return control.DeployResult{Stack: "box"} },
	})
	s := stackService{}
	if err := s.SetSecret(context.Background(), "box", "TOKEN", "v"); err != nil || asked != 3 || got.Key != "TOKEN" || got.Stack != "box" {
		t.Fatalf("err %v asked %d got %+v", err, asked, got)
	}
	if err := s.Deploy(context.Background(), "box"); err != nil || deployed != 1 {
		t.Fatalf("err %v deployed %d", err, deployed)
	}
}
