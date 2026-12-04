package service_test

import (
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/service/servicetest"
)

const (
	followHead   = "1111111111111111111111111111111111111111"
	followRemote = "2222222222222222222222222222222222222222"
)

func (r *remoteTest) follow(head, remote string) (control.SourceFollowRemoteResult, error) {
	var res control.SourceFollowRemoteResult
	err := r.call(control.SourceFollowRemoteCommand, control.SourceFollowRemoteArgs{Path: r.dir, Head: head, Remote: remote}, &res)
	return res, err
}

// diverge makes the working copy have a local commit the remote lacks.
func (r *remoteTest) diverge() {
	r.git.Configure(func(g *servicetest.Git) {
		g.Head, g.Remote, g.NotAncestor = followHead, followRemote, true
		g.Follow.Local = []gitrepo.Commit{{ID: followHead, Author: "Demo", Subject: "local deploy commit", Date: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}}
	})
}

func TestFollowRemotePreviewChangesNothingAndTheFollowKeepsARef(t *testing.T) {
	r := newRemoteTest(t, false)
	r.diverge()

	pre := r.wantPreview(t)
	res, err := r.follow(pre.Head, pre.Remote)
	if err != nil || !res.Followed || !strings.HasPrefix(res.Ref, gitrepo.KeptRefPrefix) || r.head() != followRemote {
		t.Fatalf("follow = %+v, %v", res, err)
	}
	var log control.SourceLogResult
	if err := r.call(control.SourceLogCommand, control.SourceLogArgs{Path: r.dir}, &log); err != nil || len(log.Kept) != 1 || log.Kept[0].Ref != res.Ref || log.Kept[0].Commit != followHead {
		t.Fatalf("source.log kept = %+v, %v", log.Kept, err)
	}

	r.wantUndone(t, res.Ref)
}

func (r *remoteTest) wantPreview(t *testing.T) control.SourceFollowRemoteResult {
	t.Helper()
	pre, err := r.follow("", "")
	if err != nil || pre.Followed || pre.Head != followHead || pre.Remote != followRemote || len(pre.Commits) != 1 ||
		pre.Commits[0].Subject != "local deploy commit" || pre.Ref != "" || pre.Redeploy == nil {
		t.Fatalf("preview = %+v, %v", pre, err)
	}
	if ops := r.git.Ops(); len(ops) != 0 {
		t.Fatalf("the preview took steps: %v", ops)
	}
	return pre
}

func (r *remoteTest) wantUndone(t *testing.T, ref string) {
	t.Helper()
	var undo control.SourceFollowUndoResult
	if err := r.call(control.SourceFollowUndoCommand, control.SourceFollowUndoArgs{Path: r.dir, Ref: ref, Head: followRemote}, &undo); err != nil || undo.Ref != ref {
		t.Fatalf("undo = %+v, %v", undo, err)
	}
	if r.head() != followHead {
		t.Fatalf("head after undo = %s", r.head())
	}
	err := r.call(control.SourceFollowUndoCommand, control.SourceFollowUndoArgs{Path: r.dir, Ref: ref, Head: followRemote}, &undo)
	wantCode(t, err, control.CodeHeadMoved)
	err = r.call(control.SourceFollowUndoCommand, control.SourceFollowUndoArgs{Path: r.dir, Ref: gitrepo.KeptRefPrefix + "nothing", Head: followHead}, &undo)
	wantCode(t, err, control.CodeNotFound)
}

func TestFollowRemoteRefusesWhatIsNotBoundAndWhatGitRefuses(t *testing.T) {
	r := newRemoteTest(t, false)
	r.diverge()
	_, err := r.follow(followRemote, followRemote)
	wantCode(t, err, control.CodeHeadMoved)
	_, err = r.follow(followHead, followHead)
	wantCode(t, err, control.CodeHeadMoved)
	_, err = r.follow(followHead, "")
	wantCode(t, err, control.CodeInvalid)
	_, err = r.follow("main", followRemote)
	wantCode(t, err, control.CodeInvalid)
	_, err = r.follow(followHead, followRemote+"x")
	wantCode(t, err, control.CodeInvalid)

	r.git.Configure(func(g *servicetest.Git) { g.Follow.Err = gitrepo.ErrOperationOpen })
	_, err = r.follow(followHead, followRemote)
	wantCode(t, err, control.CodeInvalid)
	if !strings.Contains(err.Error(), "abort") {
		t.Fatalf("the answer does not say to abort the operation: %v", err)
	}
	r.git.Configure(func(g *servicetest.Git) { g.Follow.Err = gitrepo.ErrResetRefused })
	_, err = r.follow(followHead, followRemote)
	wantCode(t, err, control.CodeLocalChanges)
	if r.head() != followHead {
		t.Fatal("a refused follow moved the head")
	}

	r.git.Configure(func(g *servicetest.Git) { g.Follow.Err, g.NotAncestor = nil, false })
	_, err = r.follow("", "")
	wantCode(t, err, control.CodeInvalid)
	_, err = r.follow(followHead, followRemote)
	wantCode(t, err, control.CodeInvalid)
	if !slices.Equal(r.git.Ops(), nil) {
		t.Fatalf("steps taken: %v", r.git.Ops())
	}
	var res control.SourceFollowRemoteResult
	wantCode(t, r.call(control.SourceFollowRemoteCommand, control.SourceFollowRemoteArgs{Path: r.dir + "-other"}, &res), control.CodeNoSuchSource)
}

func TestFollowRemoteIsRootOnlyAndNeverGrantable(t *testing.T) {
	p := &peers{}
	var seen atomic.Pointer[control.Registry]
	h, dir := changesHarness(t, withPeers(t, p, &seen))
	p.as(exampleAdmin)
	for _, cmd := range []string{control.SourceFollowRemoteCommand, control.SourceFollowUndoCommand} {
		var res control.SourceFollowRemoteResult
		wantCode(t, h.call(cmd, control.SourceFollowRemoteArgs{Path: dir}, &res), control.CodeNotRoot)
		c, ok := seen.Load().Lookup(cmd)
		if !ok || c.Class != control.ClassChange || c.Scope != control.ScopeDeploy {
			t.Fatalf("%s = %+v, %v", cmd, c, ok)
		}
	}
	p.as(0)
	var res control.SourceFollowRemoteResult
	wantCode(t, h.call(control.SourceFollowRemoteCommand, control.SourceFollowRemoteArgs{Path: dir}, &res), control.CodeInvalid)
}
