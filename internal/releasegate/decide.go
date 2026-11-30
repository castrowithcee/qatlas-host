// Command releasegate gates release tags. "verify" runs in the release workflow and refuses unless the commit has a
// green CI and a green final-check status for its own tree. "record" and "attest" run on the checking machine: they
// leave a local proof of the final check and publish it as a commit status after the push.
package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const (
	releaseRef = "refs/heads/main"
	// ciCheck is the job name of ci.yml; statusContext is the commit status that attests the final check.
	ciCheck       = "test"
	statusContext = "qhost/final-check"
)

var (
	versionPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	treePattern    = regexp.MustCompile(`\btree=([0-9a-f]{40})\b`)
)

type checkRun struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
}

type commitStatus struct {
	ID          int64  `json:"id"`
	Context     string `json:"context"`
	State       string `json:"state"`
	Description string `json:"description"`
}

// Reasons of a refusal. The workflow names a failing step after each, because step names can be read where the
// text of an annotation cannot.
const (
	reasonVersion      = "version"
	reasonRef          = "ref"
	reasonTagExists    = "tag-exists"
	reasonUnreadable   = "unreadable"
	reasonNoCI         = "no-ci"
	reasonCIRunning    = "ci-running"
	reasonCIFailed     = "ci-failed"
	reasonNoProof      = "no-proof"
	reasonProofRunning = "proof-running"
	reasonProofFailed  = "proof-failed"
	reasonProofTree    = "proof-tree"
	reasonNoLocalProof = "no-local-proof"
	reasonNotPushed    = "not-pushed"
	reasonNotOnGitHub  = "not-on-github"
	reasonDirtyTree    = "dirty-tree"
	reasonNoScenario   = "no-scenario"
)

// refusal says why a tag or status must not be set: reason is one of the constants above.
type refusal struct {
	reason, msg string
	err         error
}

func (r *refusal) Error() string { return r.msg }
func (r *refusal) Unwrap() error { return r.err }

func refuse(reason, format string, args ...any) *refusal {
	err := fmt.Errorf(format, args...)
	return &refusal{reason: reason, msg: err.Error(), err: errors.Unwrap(err)}
}

// lookups are the reads of verify; a test replaces them with canned answers.
type lookups struct {
	tagExists func() (bool, error)
	checks    func() ([]checkRun, error)
	statuses  func() ([]commitStatus, error)
	tree      func() (string, error)
}

// verify returns nil when version may be tagged on ref, else a *refusal. The lookups run only after the cheap
// checks pass. Only the newest run or status per name counts, so a rerun can replace a red result.
func verify(version, ref string, l lookups) error {
	if !versionPattern.MatchString(version) {
		return refuse(reasonVersion, "version %q is not a valid vX.Y.Z number", version)
	}
	if ref != releaseRef {
		return refuse(reasonRef, "the workflow started on %q, tags are set only on %s", ref, releaseRef)
	}
	exists, err := l.tagExists()
	if err != nil {
		return refuse(reasonUnreadable, "cannot determine whether tag %s exists: %w", version, err)
	}
	if exists {
		return refuse(reasonTagExists, "tag %s already exists", version)
	}
	runs, err := l.checks()
	if err != nil {
		return refuse(reasonUnreadable, "cannot read the checks of the commit: %w", err)
	}
	if err := judgeCI(runs); err != nil {
		return err
	}
	statuses, err := l.statuses()
	if err != nil {
		return refuse(reasonUnreadable, "cannot read the statuses of the commit: %w", err)
	}
	tree, err := l.tree()
	if err != nil {
		return refuse(reasonUnreadable, "cannot read the tree of the commit: %w", err)
	}
	return judgeProof(statuses, tree)
}

func judgeCI(runs []checkRun) error {
	var newest *checkRun
	for i, r := range runs {
		if r.Name == ciCheck && (newest == nil || r.ID > newest.ID) {
			newest = &runs[i]
		}
	}
	switch {
	case newest == nil:
		return refuse(reasonNoCI, "the commit has no CI run %q", ciCheck)
	case newest.Status != "completed":
		return refuse(reasonCIRunning, "the CI run %q is still %s", ciCheck, newest.Status)
	case newest.Conclusion != "success":
		return refuse(reasonCIFailed, "the CI run %q ended with %s", ciCheck, newest.Conclusion)
	}
	return nil
}

func judgeProof(statuses []commitStatus, tree string) error {
	var newest *commitStatus
	for i, s := range statuses {
		if s.Context == statusContext && (newest == nil || s.ID > newest.ID) {
			newest = &statuses[i]
		}
	}
	switch {
	case newest == nil:
		return refuse(reasonNoProof, "the commit has no %q status: run the final check and set it with the attest recipe", statusContext)
	case newest.State == "pending":
		return refuse(reasonProofRunning, "the %q status is still pending", statusContext)
	case newest.State != "success":
		return refuse(reasonProofFailed, "the %q status is %s", statusContext, newest.State)
	}
	m := treePattern.FindStringSubmatch(newest.Description)
	if m == nil || !strings.EqualFold(m[1], tree) {
		return refuse(reasonProofTree, "the %q status does not attest the tree %s of this commit", statusContext, tree)
	}
	return nil
}
