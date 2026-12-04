package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

func (f *fakeCopy) MergeRemote(_ context.Context, head, remote string) (string, error) {
	f.rec("merge")
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.follow.err != nil {
		return "", f.follow.err
	}
	f.head, f.remote, f.diverged = commit(9), commit(9), false
	return commit(9), nil
}

func TestCheckMergeRemoteIsThePreviewOfFollowAndMergeRemotePublishes(t *testing.T) {
	ctx := context.Background()
	r := divergedRig(t)
	plan, err := r.eng.CheckMergeRemote(ctx)
	if err != nil || plan.Head != commit(7) || plan.Remote != commit(5) || len(plan.Commits) != 1 || len(plan.Redeploy) != 1 {
		t.Fatalf("CheckMergeRemote = %+v, %v", plan, err)
	}
	if h, _ := r.copy.Head(ctx); h != commit(7) {
		t.Fatal("the preview moved the head")
	}
	got, _, err := r.eng.MergeRemote(ctx, commit(7), commit(5))
	if err != nil || got != commit(9) {
		t.Fatalf("MergeRemote = %q, %v", got, err)
	}
	if h, _ := r.copy.Head(ctx); h != commit(9) {
		t.Fatalf("head = %s", h)
	}
}

func TestMergeRemoteRefusals(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		prepare func(r *rig)
		head    string
		remote  string
		want    error
	}{
		"head moved":   {func(*rig) {}, commit(8), commit(5), gitrepo.ErrHeadMoved},
		"remote moved": {func(*rig) {}, commit(7), commit(6), gitrepo.ErrRemoteMoved},
		"not diverged": {func(r *rig) { r.copy.set(func(f *fakeCopy) { f.diverged = false }) }, commit(7), commit(5), gitrepo.ErrNothingToFollow},
		"local changes in a stack that is deployed again": {func(r *rig) {
			r.copy.set(func(f *fakeCopy) { f.changes = []gitrepo.Change{{Code: " M", Path: "web/.env"}} })
		}, commit(7), commit(5), ErrLocalChanges},
		"touched stack does not load": {func(r *rig) {
			if err := os.WriteFile(filepath.Join(r.wc, "web", "compose.yaml"), []byte("services: [\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}, commit(7), commit(5), ErrUnreadable},
		"a run is active": {func(r *rig) {
			r.eng.mu.Lock()
			r.eng.active["web"] = "run"
			r.eng.mu.Unlock()
		}, commit(7), commit(5), ErrRunActive},
		"git refuses": {func(r *rig) { r.copy.set(func(f *fakeCopy) { f.follow.err = gitrepo.ErrGitTooOld }) }, commit(7), commit(5), gitrepo.ErrGitTooOld},
	} {
		t.Run(name, func(t *testing.T) {
			r := divergedRig(t)
			tc.prepare(r)
			if _, _, err := r.eng.MergeRemote(ctx, tc.head, tc.remote); !errors.Is(err, tc.want) {
				t.Fatalf("MergeRemote = %v, want %v", err, tc.want)
			}
			if h, _ := r.copy.Head(ctx); h == commit(9) {
				t.Fatal("a refused merge moved the head")
			}
		})
	}
}
