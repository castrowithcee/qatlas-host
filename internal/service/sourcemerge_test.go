package service_test

import (
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/service/servicetest"
)

func (r *remoteTest) merge(head, remote string) (control.SourceMergeRemoteResult, error) {
	var res control.SourceMergeRemoteResult
	err := r.call(control.SourceMergeRemoteCommand, control.SourceMergeRemoteArgs{Path: r.dir, Head: head, Remote: remote}, &res)
	return res, err
}

func TestMergeRemotePreviewChangesNothingAndTheMergeIsPushed(t *testing.T) {
	r := newRemoteTest(t, false)
	r.diverge()
	pre, err := r.merge("", "")
	if err != nil || pre.Merged || pre.Head != followHead || pre.Remote != followRemote || len(pre.Commits) != 1 || pre.Redeploy == nil {
		t.Fatalf("preview = %+v, %v", pre, err)
	}
	if ops := r.git.Ops(); len(ops) != 0 {
		t.Fatalf("the preview took steps: %v", ops)
	}
	res, err := r.merge(pre.Head, pre.Remote)
	if err != nil || !res.Merged || res.Commit != servicetest.MergedCommit || r.head() != servicetest.MergedCommit {
		t.Fatalf("merge = %+v, %v", res, err)
	}
	if ops := r.git.Ops(); !slices.Equal(ops, []string{"merge"}) {
		t.Fatalf("steps: %v", ops)
	}
}

func TestMergeRemoteAnswersWithFixedTexts(t *testing.T) {
	r := newRemoteTest(t, false)
	r.diverge()
	_, err := r.merge(followRemote, followRemote)
	wantCode(t, err, control.CodeHeadMoved)
	_, err = r.merge(followHead, "")
	wantCode(t, err, control.CodeInvalid)

	value := "DEMO_VALUE_NOT_FOR_ANSWERS"
	for name, tc := range map[string]struct {
		err  error
		code string
		text string
	}{
		"conflict": {&gitrepo.MergeConflictError{Files: []string{"web/compose.yaml", "db/\x1b[31m.env"}, More: true}, control.CodeInvalid, "web/compose.yaml"},
		"secret": {&gitrepo.SecretsError{Scan: gitrepo.Scan{Total: 1, Findings: []gitrepo.Finding{{Commit: followHead, Path: "web/.env", Kind: gitrepo.KindEnvSecret}}}},
			control.CodeSecrets, "web/.env"},
		"old git":    {gitrepo.ErrGitTooOld, control.CodeInvalid, "source follow-remote"},
		"no merge":   {gitrepo.ErrNothingToMerge, control.CodeInvalid, "nothing to merge"},
		"not moved":  {gitrepo.ErrMergedNotFollowed, control.CodeLocalChanges, "pushed"},
		"rejected":   {gitrepo.ErrPushRejected, control.CodePushRejected, "moved"},
		"open merge": {gitrepo.ErrOperationOpen, control.CodeInvalid, "abort"},
	} {
		t.Run(name, func(t *testing.T) {
			r.git.Configure(func(g *servicetest.Git) { g.Follow.Err = tc.err })
			_, err := r.merge(followHead, followRemote)
			wantCode(t, err, tc.code)
			if !strings.Contains(err.Error(), tc.text) || strings.Contains(err.Error(), value) || strings.Contains(err.Error(), "\x1b") {
				t.Fatalf("answer = %v", err)
			}
		})
	}
	r.git.Configure(func(g *servicetest.Git) { g.Follow.Err = &gitrepo.MergeConflictError{Files: []string{"a"}} })
	_, err = r.merge(followHead, followRemote)
	if !strings.Contains(err.Error(), "resolve each file") {
		t.Fatalf("the conflict answer does not say how to go on: %v", err)
	}
}

func TestMergeRemoteIsRootOnlyAndNeverGrantable(t *testing.T) {
	p := &peers{}
	var seen atomic.Pointer[control.Registry]
	h, dir := changesHarness(t, withPeers(t, p, &seen))
	p.as(exampleAdmin)
	var res control.SourceMergeRemoteResult
	wantCode(t, h.call(control.SourceMergeRemoteCommand, control.SourceMergeRemoteArgs{Path: dir}, &res), control.CodeNotRoot)
	c, ok := seen.Load().Lookup(control.SourceMergeRemoteCommand)
	if !ok || c.Class != control.ClassChange || c.Scope != control.ScopeDeploy {
		t.Fatalf("%+v, %v", c, ok)
	}
}
