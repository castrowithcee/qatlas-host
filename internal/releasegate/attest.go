package main

import (
	"fmt"
)

// attest publishes the final-check status for commit, only when the local proof belongs to exactly its tree, the
// commit is on origin/main, and GitHub knows the commit with that same tree. fetch refreshes origin/main first.
func attest(dir, commit string, c *client, fetch bool) error {
	sha, err := git(dir, "rev-parse", "--verify", "--quiet", commit+"^{commit}")
	if err != nil {
		return fmt.Errorf("%s is not a commit", commit)
	}
	tree, err := git(dir, "rev-parse", sha+"^{tree}")
	if err != nil {
		return err
	}
	for _, stage := range []string{stageScenario, stageAcceptance} {
		ok, err := hasProof(dir, tree, stage)
		if err != nil {
			return err
		}
		if !ok {
			return refuse(reasonNoLocalProof, "no passed %s is recorded for the tree %s of %s; run the full final check on a clean tree", stage, tree, sha)
		}
	}
	if fetch {
		if _, err := git(dir, "fetch", "--quiet", "origin", "main"); err != nil {
			return refuse(reasonUnreadable, "cannot fetch origin/main: %w", err)
		}
	}
	if _, err := git(dir, "merge-base", "--is-ancestor", sha, "refs/remotes/origin/main"); err != nil {
		return refuse(reasonNotPushed, "%s is not on origin/main; push it first", sha)
	}
	remoteTree, known, err := c.commitTree(sha)
	if err != nil {
		return refuse(reasonUnreadable, "cannot read the commit from GitHub: %w", err)
	}
	if !known || remoteTree != tree {
		return refuse(reasonNotOnGitHub, "GitHub does not have %s with the tree %s", sha, tree)
	}
	if err := c.setStatus(sha, "tree="+tree+" scenario and acceptance passed"); err != nil {
		return refuse(reasonUnreadable, "cannot set the status: %w", err)
	}
	fmt.Printf("final check: status %s set to success on %s\n", statusContext, sha)
	return nil
}
