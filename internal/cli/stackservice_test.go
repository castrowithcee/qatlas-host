package cli

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	stackRootForTest = "/srv/qhost/stacks"
	// fullHead has the form of a commit id of the service.
	fullHead = "0123456789abcdef0123456789abcdef01234567"
)

func stackHandlers(changes []control.SourceChange, committed *control.SourceCommitArgs) fakeHandlers {
	return fakeHandlers{
		control.SourceListCommand: func(json.RawMessage) any {
			return control.SourceListResult{Sources: []control.SourceStatus{{Path: "/other"}, {Path: stackRootForTest, Head: fullHead}}}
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
	if got.Head != fullHead || got.Path != stackRootForTest || !slices.Equal(got.Files, []string{"box/compose.yaml"}) {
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

func TestStackServiceWaitsForTheHeadOfASourceThatWasBoundJustNow(t *testing.T) {
	old := stackRetryEvery
	stackRetryEvery = time.Millisecond
	t.Cleanup(func() { stackRetryEvery = old })
	lists := 0
	var got control.SourceCommitArgs
	h := stackHandlers([]control.SourceChange{{Path: "box/compose.yaml"}}, &got)
	h[control.SourceListCommand] = func(json.RawMessage) any {
		// The service has no head in the list until it has read the new source, as after 'source add'.
		head := ""
		if lists++; lists > 2 {
			head = fullHead
		}
		return control.SourceListResult{Sources: []control.SourceStatus{{Path: stackRootForTest, Head: head}}}
	}
	startFakeService(t, h)
	if err := (stackService{}).Commit(context.Background(), stackRootForTest, []string{"box/compose.yaml"}); err != nil || got.Head != fullHead {
		t.Fatalf("err %v, commit args %+v after %d lists", err, got, lists)
	}
}

func TestStackServiceReleasesTheSource(t *testing.T) {
	var removed control.SourceRemoveArgs
	startFakeService(t, fakeHandlers{control.SourceRemoveCommand: func(raw json.RawMessage) any {
		_ = json.Unmarshal(raw, &removed)
		return control.SourceRemoveResult{Path: stackRootForTest}
	}})
	if err := (stackService{}).Release(context.Background(), stackRootForTest); err != nil || removed.Path != stackRootForTest {
		t.Fatalf("err %v removed %+v", err, removed)
	}
}
