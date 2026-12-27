package hostservice

import (
	"context"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/filecheck"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func TestChangedSystemFilesAreOneMessagePerRun(t *testing.T) {
	r, dir := newSecRig(), t.TempDir()
	var rep filecheck.Report
	var w *securityWatch
	restart := func() {
		w = r.watch(t, dir)
		w.hooks.Files = func(time.Time) (filecheck.Report, bool, error) { return rep, !rep.Started.IsZero(), nil }
		w.hooks.FilesOn = func() bool { return true }
	}
	restart()
	if c, groups := w.fileCheck(); c == nil || c.Outcome != "" || groups != nil {
		t.Errorf("before the first run: %+v, %v", c, groups)
	}
	baseline := r.now
	run := func(outcome filecheck.Outcome, groups ...filecheck.Group) {
		r.now = r.now.Add(24 * time.Hour)
		rep = filecheck.Report{Started: r.now, Finished: r.now, Baseline: baseline, Outcome: outcome, Groups: groups}
		w.look(context.Background())
		w.look(context.Background())
	}
	expect := func(count int, detail string) {
		t.Helper()
		if len(r.sent) != 1 || r.sent[0].Type != notifier.EventSystemFilesChanged || r.sent[0].Count != count || r.sent[0].Detail != detail {
			t.Fatalf("sent %+v", r.sent)
		}
		r.sent = nil
	}
	run(filecheck.Complete)
	r.expect(t)
	etc := filecheck.Group{ID: 5, Folder: "/etc", Kind: filecheck.Changed, Count: 2, New: 2, LastFile: 2, Files: []filecheck.File{{ID: 1, Path: "/etc/a"}, {ID: 2, Path: "/etc/b"}}}
	usr := filecheck.Group{ID: 6, Folder: "/usr", Kind: filecheck.New, Count: 9000, New: 9000, LastFile: 9002, Files: []filecheck.File{{ID: 3, Path: "/usr/c/d"}}}
	run(filecheck.Complete, etc, usr)
	expect(9002, "/etc: 2 changed (a, b); /usr: 9000 new (c/d, ...)")
	// The same changes, also after a restart, after a run that failed and after some were accepted, are not reported again.
	etc.New, usr.New = 0, 0
	restart()
	run(filecheck.Failed, etc, usr)
	run(filecheck.Complete, etc)
	r.expect(t)
	etc.Count, etc.New, etc.LastFile = 3, 1, 9003
	etc.Files = append([]filecheck.File{{ID: 9003, Path: "/etc/c"}}, etc.Files...)
	run(filecheck.Complete, etc)
	expect(1, "/etc: 1 changed (c)")
	// A stored state made anew counts from the beginning again.
	baseline = r.now
	etc.Count, etc.LastFile, etc.Files = 1, 1, []filecheck.File{{ID: 1, Path: "/etc/a"}}
	run(filecheck.Complete, etc)
	expect(1, "/etc: 1 changed (a)")

	r.now = r.now.Add(72 * time.Hour)
	c, groups := w.fileCheck()
	if !c.Stale || c.Outcome != "complete" || len(groups) != 1 || groups[0].ID != "g5" || groups[0].Files[0].ID != "f1" {
		t.Errorf("check %+v, groups %+v", c, groups)
	}
	w.hooks.FilesOn = func() bool { return false }
	if c, _ := w.fileCheck(); c != nil {
		t.Error("without the recipe there is a check")
	}
}
