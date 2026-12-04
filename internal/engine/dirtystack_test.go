package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

func dirtyWeb(r *rig) {
	r.copy.set(func(f *fakeCopy) {
		f.changes = []gitrepo.Change{{Code: " M", Path: "web/compose.yaml"}, {Code: " D", Path: "web/.env"}, {Code: "??", Path: "web/extra.txt"}}
	})
}

func TestLocalChangesSkipOnlyTheirStackAndTheFastForwardGoesOn(t *testing.T) {
	r := newRig(t, "web", "db")
	r.deployAll()
	dirtyWeb(r)
	r.copy.set(func(f *fakeCopy) {
		f.remote = commit(2)
		f.folders[[2]string{commit(1), commit(2)}] = []string{"web", "db"}
	})

	res := r.poll()
	if r.copy.called("ff") != 1 || !res.FastForwarded {
		t.Fatalf("ff calls %d, result %+v", r.copy.called("ff"), res)
	}
	web := r.stack("web")
	if !hasFinding(web, FindingLocalChanges) || web.Deployed != commit(1) {
		t.Fatalf("web = %+v", web)
	}
	if db := r.stack("db"); db.Deployed != commit(2) || len(r.dep.got()) != 1 {
		t.Fatalf("db = %+v calls %v", db, r.dep.got())
	}
	if snap, _ := r.eng.Snapshot(); snap.State.Note != "" || snap.State.PollError != "" {
		t.Fatalf("note %q, poll error %q", snap.State.Note, snap.State.PollError)
	}
	if _, err := r.eng.Trigger(context.Background(), "web"); !errors.Is(err, ErrLocalChanges) {
		t.Fatalf("trigger err = %v", err)
	}
}

func TestRefusedFastForwardIsReportedWithItsPathAndLeavesTheCopy(t *testing.T) {
	r := newRig(t, "web", "db")
	r.deployAll()
	dirtyWeb(r)
	r.copy.set(func(f *fakeCopy) {
		f.remote = commit(2)
		f.folders[[2]string{commit(1), commit(2)}] = []string{"web"}
		f.ffErr = errors.New("fast-forward failed: local changes to web/compose.yaml would be overwritten")
	})
	if _, err := r.eng.Poll(context.Background()); err == nil {
		t.Fatal("poll hid the refused fast-forward")
	}
	snap, _ := r.eng.Snapshot()
	if !strings.Contains(snap.State.PollError, "web/compose.yaml") || snap.State.Head != commit(1) {
		t.Fatalf("poll error %q, head %q", snap.State.PollError, snap.State.Head)
	}
}

func TestSettingsAndUpdateOfAnotherStackIgnoreLocalChanges(t *testing.T) {
	r := newRig(t, "web", "db")
	if err := os.WriteFile(filepath.Join(r.wc, "db", ".env"), []byte(demoEnv), 0o644); err != nil {
		t.Fatal(err)
	}
	r.deployAll()
	dirtyWeb(r)
	ctx := context.Background()

	if c, err := r.eng.SetSettings(ctx, "db", rulesOf(t, automaticSettings)); err != nil || c == "" {
		t.Fatalf("set settings of db = %q, %v", c, err)
	}
	if _, err := r.eng.SetSettings(ctx, "web", rulesOf(t, automaticSettings)); !errors.Is(err, ErrLocalChanges) {
		t.Fatalf("set settings of web: %v", err)
	}
	if _, err := r.eng.RemoveSettings(ctx, "web"); !errors.Is(err, ErrLocalChanges) {
		t.Fatalf("remove settings of web: %v", err)
	}
	if _, err := r.eng.Update(ctx, "db", []VersionStep{step("1.0.0", "1.1.0")}); err != nil {
		t.Fatalf("update of db: %v", err)
	}
	if _, err := r.eng.Update(ctx, "web", []VersionStep{step("1.0.0", "1.1.0")}); !errors.Is(err, ErrLocalChanges) {
		t.Fatalf("update of web: %v", err)
	}
}

// Files outside every stack are listed and committed without a stack, and they hold no stack's settings or
// update back; the commit changes no stack folder and so starts no run.
func TestFilesOutsideTheStacksAreCommittedAndHoldNothing(t *testing.T) {
	r := newRig(t, "web")
	if err := os.WriteFile(filepath.Join(r.wc, "web", ".env"), []byte(demoEnv), 0o644); err != nil {
		t.Fatal(err)
	}
	r.deployAll()
	r.copy.set(func(f *fakeCopy) {
		f.changes = []gitrepo.Change{{Code: "??", Path: "README.md"}, {Code: "??", Path: ".qatlas-brain/x.md"}}
	})
	ctx := context.Background()
	got, err := r.eng.Changes(ctx)
	if err != nil || len(got) != 2 || got[0].Stack != "" || got[1].Stack != "" {
		t.Fatalf("changes = %+v, %v", got, err)
	}
	if _, err := r.eng.SetSettings(ctx, "web", rulesOf(t, automaticSettings)); err != nil {
		t.Fatalf("set settings: %v", err)
	}
	if _, err := r.eng.Update(ctx, "web", []VersionStep{step("1.0.0", "1.1.0")}); err != nil {
		t.Fatalf("update: %v", err)
	}
	r.copy.set(func(f *fakeCopy) {
		f.changes = []gitrepo.Change{{Code: "??", Path: "README.md"}, {Code: "??", Path: ".qatlas-brain/x.md"}}
	})
	before := len(r.dep.got())
	if err := r.eng.Discard(ctx, []string{"README.md"}); err != nil {
		t.Fatalf("discard: %v", err)
	}
	r.copy.set(func(f *fakeCopy) { f.changes = []gitrepo.Change{{Code: "??", Path: ".qatlas-brain/x.md"}} })
	if _, err := r.eng.CommitChanges(ctx, r.copy.head, []string{".qatlas-brain/x.md"}, "alice", false); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if len(r.dep.got()) != before {
		t.Fatalf("a run started: %v", r.dep.got())
	}
}
