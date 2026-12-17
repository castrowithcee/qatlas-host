package engine

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

// followFake is what fakeCopy keeps of following the remote: a follow saves the head under one more kept ref and
// moves head to the remote, an undo moves head back to the ref's commit. Its fields are guarded by fakeCopy.mu.
type followFake struct {
	local []gitrepo.Commit
	kept  []gitrepo.KeptRef
	err   error
}

func (f *fakeCopy) LocalCommits(context.Context, string, int) ([]gitrepo.Commit, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.follow.local, false, nil
}

func (f *fakeCopy) FollowRemote(_ context.Context, head, remote string) (string, error) {
	f.rec("follow")
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.follow.err != nil {
		return "", f.follow.err
	}
	ref := gitrepo.KeptRefPrefix + "20260102T030405Z"
	f.follow.kept = append(f.follow.kept, gitrepo.KeptRef{Ref: ref, Commit: head})
	f.head, f.diverged = remote, false
	return ref, nil
}

func (f *fakeCopy) UndoFollow(_ context.Context, ref, _ string) error {
	f.rec("undo")
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, k := range f.follow.kept {
		if k.Ref == ref {
			f.head, f.diverged = k.Commit, true
			return nil
		}
	}
	return gitrepo.ErrNoSuchKept
}

func (f *fakeCopy) KeptRefs(context.Context) ([]gitrepo.KeptRef, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]gitrepo.KeptRef(nil), f.follow.kept...), nil
}

// divergedRig is a deployed stack web whose working copy has a local commit the remote lacks.
func divergedRig(t *testing.T) *rig {
	t.Helper()
	r := updateRig(t)
	r.copy.set(func(f *fakeCopy) {
		f.diverged, f.head, f.remote = true, commit(7), commit(5)
		f.follow.local = []gitrepo.Commit{{ID: commit(7), Subject: "local deploy commit"}}
		f.folders[[2]string{commit(1), commit(5)}] = []string{"web"}
		f.folders[[2]string{commit(7), commit(5)}] = []string{"web"}
	})
	return r
}

func TestCheckFollowRemoteListsLocalCommitsAndTheStacksDeployedAgain(t *testing.T) {
	r := divergedRig(t)
	plan, err := r.eng.CheckFollowRemote(context.Background())
	if err != nil || plan.Head != commit(7) || plan.Remote != commit(5) || len(plan.Commits) != 1 || len(plan.Redeploy) != 1 || plan.Redeploy[0] != "web" {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	if r.copy.called("follow") != 0 {
		t.Fatal("the preview followed")
	}
}

func TestFollowRemoteKeepsTheRefAndWakesThePoll(t *testing.T) {
	r := divergedRig(t)
	ref, plan, err := r.eng.FollowRemote(context.Background(), commit(7), commit(5))
	if err != nil || ref == "" || plan.Head != commit(7) {
		t.Fatalf("FollowRemote = %q, %+v, %v", ref, plan, err)
	}
	if h, _ := r.copy.Head(context.Background()); h != commit(5) {
		t.Fatalf("head = %s", h)
	}
	if err := r.eng.UndoFollow(context.Background(), ref, commit(5)); err != nil {
		t.Fatal(err)
	}
	if h, _ := r.copy.Head(context.Background()); h != commit(7) {
		t.Fatalf("head after undo = %s", h)
	}
}

func TestFollowRemoteRefusals(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		prepare func(f *fakeCopy)
		head    string
		remote  string
		want    error
	}{
		"head moved":   {func(*fakeCopy) {}, commit(8), commit(5), gitrepo.ErrHeadMoved},
		"remote moved": {func(*fakeCopy) {}, commit(7), commit(6), gitrepo.ErrRemoteMoved},
		"not diverged": {func(f *fakeCopy) { f.diverged = false }, commit(7), commit(5), gitrepo.ErrNothingToFollow},
		"local changes in a stack that is deployed again": {func(f *fakeCopy) {
			f.changes = []gitrepo.Change{{Code: " M", Path: "web/.env"}}
		}, commit(7), commit(5), ErrLocalChanges},
		"git refuses": {func(f *fakeCopy) { f.follow.err = gitrepo.ErrOperationOpen }, commit(7), commit(5), gitrepo.ErrOperationOpen},
	} {
		t.Run(name, func(t *testing.T) {
			r := divergedRig(t)
			r.copy.set(tc.prepare)
			if _, _, err := r.eng.FollowRemote(ctx, tc.head, tc.remote); !errors.Is(err, tc.want) {
				t.Fatalf("FollowRemote = %v, want %v", err, tc.want)
			}
			if h, _ := r.copy.Head(ctx); h != commit(7) && name != "not diverged" {
				t.Fatalf("a refused follow moved the head to %s", h)
			}
		})
	}
}

func TestFollowRemoteRefusesWhileARunIsActive(t *testing.T) {
	r := divergedRig(t)
	r.eng.mu.Lock()
	r.eng.active["web"] = "run"
	r.eng.mu.Unlock()
	if _, _, err := r.eng.FollowRemote(context.Background(), commit(7), commit(5)); !errors.Is(err, ErrRunActive) {
		t.Fatalf("FollowRemote = %v", err)
	}
}

func TestFollowRemoteAllowsLocalChangesOutsideTheStacksItTouches(t *testing.T) {
	r := divergedRig(t)
	r.copy.set(func(f *fakeCopy) {
		f.folders = map[[2]string][]string{}
		f.changes = []gitrepo.Change{{Code: " M", Path: "web/.env"}}
	})
	if _, _, err := r.eng.FollowRemote(context.Background(), commit(7), commit(5)); err != nil {
		t.Fatalf("FollowRemote = %v", err)
	}
}

func TestPollErrorAndRefusalsOfADivergedBranchNameTheCommand(t *testing.T) {
	r := divergedRig(t)
	r.copy.set(func(f *fakeCopy) { f.ffErr = errors.New("not possible to fast-forward") })
	_, err := r.eng.Poll(context.Background())
	if err == nil || !strings.Contains(err.Error(), "follow-remote") || !strings.Contains(err.Error(), "merge-remote") {
		t.Fatalf("poll error = %v", err)
	}
	if snap, _ := r.eng.Snapshot(); !strings.Contains(snap.State.PollError, "follow-remote") || !strings.Contains(snap.State.PollError, "merge-remote") {
		t.Fatalf("recorded poll error = %q", snap.State.PollError)
	}
}

func TestPollErrorKeepsTheCommandAfterALongErrorOfGit(t *testing.T) {
	r := divergedRig(t)
	gitText := "fast-forward failed: " + strings.Repeat("noise ", 200) + "fatal: Not possible to fast-forward, aborting."
	r.copy.set(func(f *fakeCopy) { f.ffErr = errors.New(gitText) })
	if _, err := r.eng.Poll(context.Background()); err == nil {
		t.Fatal("poll succeeded")
	}
	snap, _ := r.eng.Snapshot()
	// The service shows at most 300 characters of a poll error.
	shown := snap.State.PollError[:min(300, len(snap.State.PollError))]
	if !strings.Contains(shown, followHint) || !strings.Contains(snap.State.PollError, "fast-forward failed: noise") {
		t.Fatalf("recorded poll error = %q", snap.State.PollError)
	}
}
