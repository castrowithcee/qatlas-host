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
		control.RepoFetchCommand: func(json.RawMessage) any {
			return control.RepoFetchResult{Dir: stackRootForTest, Head: fullHead}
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
	if err := (stackService{}).Commit(context.Background(), stackRootForTest, []string{"box/compose.yaml", "box/box.env"}, false); err != nil {
		t.Fatal(err)
	}
	if got.Head != fullHead || got.Path != stackRootForTest || !slices.Equal(got.Files, []string{"box/compose.yaml"}) || got.ConfirmStacks {
		t.Fatalf("commit args %+v", got)
	}
}

// An older service refuses the confirmation as an argument it does not know; the commit goes on without it.
func TestStackServiceConfirmsTheStacksOfItsFilesWhereTheServiceKnowsThat(t *testing.T) {
	for _, older := range []bool{false, true} {
		var seen []bool
		h := stackHandlers([]control.SourceChange{{Path: "box/compose.yaml"}}, nil)
		h[control.SourceCommitCommand] = func(raw json.RawMessage) any {
			var a control.SourceCommitArgs
			_ = json.Unmarshal(raw, &a)
			seen = append(seen, a.ConfirmStacks)
			if older && a.ConfirmStacks {
				return control.NewError(control.CodeBadRequest, "the arguments are not valid")
			}
			return control.SourceCommitResult{Path: stackRootForTest, Commit: "def"}
		}
		startFakeService(t, h)
		err := (stackService{}).Commit(context.Background(), stackRootForTest, []string{"box/compose.yaml"}, true)
		if want := []bool{true, false}[:len(seen)]; err != nil || (len(seen) == 2) != older || !slices.Equal(seen, want) {
			t.Fatalf("older service %v: %v, confirmed %v", older, err, seen)
		}
	}
}

func TestStackServiceCommitsNothingWhenNoFileChanged(t *testing.T) {
	var got control.SourceCommitArgs
	f := startFakeService(t, stackHandlers(nil, &got))
	if err := (stackService{}).Commit(context.Background(), stackRootForTest, []string{"box/compose.yaml"}, true); err != nil || f.count(control.SourceCommitCommand) != 0 {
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

func TestStackServiceStopWaitsForTheRunThatIsActive(t *testing.T) {
	old := stackRetryEvery
	stackRetryEvery = time.Millisecond
	t.Cleanup(func() { stackRetryEvery = old })
	asked := 0
	startFakeService(t, fakeHandlers{
		control.StackStopCommand: func(json.RawMessage) any {
			if asked++; asked < 3 {
				return control.NewError(control.CodeRunActive, "a run of the stack is active")
			}
			return control.StackActionResult{Stack: "traefik", Action: "stop", Stopped: true}
		},
	})
	if err := (stackService{}).Stop(context.Background(), "traefik"); err != nil || asked != 3 {
		t.Fatalf("err %v asked %d", err, asked)
	}
}

func TestStackServiceStartTakesTheRunThatIsActive(t *testing.T) {
	old := stackRetryEvery
	stackRetryEvery = time.Millisecond
	t.Cleanup(func() { stackRetryEvery = old })
	asked := 0
	startFakeService(t, fakeHandlers{
		control.DeployCommand: func(json.RawMessage) any {
			if asked++; asked < 3 {
				return control.NewError(control.CodeNoSuchStack, "no such stack")
			}
			return control.NewError(control.CodeRunActive, "a run of the stack is active")
		},
	})
	if err := (stackService{}).Start(context.Background(), "box"); err != nil || asked != 3 {
		t.Fatalf("err %v asked %d", err, asked)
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

func TestStackServiceCommitsAtTheHeadOfTheWorkingCopyAndReadsItAgainWhenItMoved(t *testing.T) {
	old := stackRetryEvery
	stackRetryEvery = time.Millisecond
	t.Cleanup(func() { stackRetryEvery = old })
	// The list keeps the head of the last poll, as after a commit made with git outside the service.
	stale := "fedcba9876543210fedcba9876543210fedcba98"
	moved := "89abcdef0123456789abcdef0123456789abcdef"
	fetches, commits := 0, 0
	var got control.SourceCommitArgs
	h := stackHandlers([]control.SourceChange{{Path: "box/compose.yaml"}}, &got)
	h[control.SourceListCommand] = func(json.RawMessage) any {
		return control.SourceListResult{Sources: []control.SourceStatus{{Path: stackRootForTest, Head: stale}}}
	}
	h[control.RepoFetchCommand] = func(raw json.RawMessage) any {
		var a control.RepoFetchArgs
		_ = json.Unmarshal(raw, &a)
		head := fullHead
		if fetches++; fetches > 1 {
			head = moved
		}
		return control.RepoFetchResult{Dir: a.Dir, Head: head, Sources: []control.RepoFetchSource{{Dir: a.Dir, Head: head}}}
	}
	h[control.SourceCommitCommand] = func(raw json.RawMessage) any {
		_ = json.Unmarshal(raw, &got)
		if commits++; got.Head != moved {
			return control.NewError(control.CodeHeadMoved, "the branch moved since the changes were read")
		}
		return control.SourceCommitResult{Path: stackRootForTest, Commit: "def"}
	}
	startFakeService(t, h)
	if err := (stackService{}).Commit(context.Background(), stackRootForTest, []string{"box/compose.yaml"}, false); err != nil || got.Head != moved || commits != 2 {
		t.Fatalf("err %v, commit args %+v after %d commits and %d fetches", err, got, commits, fetches)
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
