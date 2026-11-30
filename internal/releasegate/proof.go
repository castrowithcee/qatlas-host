package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// The final check is the unfiltered scenario followed by the unfiltered acceptance. A passed stage leaves an empty
// marker named after the git tree, inside the git directory: outside every versioned file, shared by all worktrees of
// the clone, and bound to the content, not to a commit that a rebase would replace.
const (
	stageScenario   = "scenario"
	stageAcceptance = "acceptance"
	proofDirName    = "qhost-final-check"
)

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

func proofPath(dir, tree, stage string) (string, error) {
	common, err := git(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}
	return filepath.Join(common, proofDirName, tree+"."+stage), nil
}

func hasProof(dir, tree, stage string) (bool, error) {
	p, err := proofPath(dir, tree, stage)
	if err != nil {
		return false, err
	}
	_, err = os.Stat(p)
	if os.IsNotExist(err) {
		return false, nil
	}
	return err == nil, err
}

// record marks a stage as passed for the tree of HEAD. It refuses on a dirty work tree, because then the run did not
// see the tree it would be credited to, and an acceptance without a scenario for the same tree.
func record(dir, stage string) error {
	if stage != stageScenario && stage != stageAcceptance {
		return fmt.Errorf("unknown stage %q", stage)
	}
	if st, err := git(dir, "status", "--porcelain"); err != nil {
		return err
	} else if st != "" {
		return refuse(reasonDirtyTree, "the work tree has uncommitted changes; the final check counts only for a clean tree")
	}
	tree, err := git(dir, "rev-parse", "HEAD^{tree}")
	if err != nil {
		return err
	}
	if stage == stageAcceptance {
		if ok, err := hasProof(dir, tree, stageScenario); err != nil {
			return err
		} else if !ok {
			return refuse(reasonNoScenario, "the acceptance counts only after the unfiltered scenario passed on this tree")
		}
	}
	p, err := proofPath(dir, tree, stage)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(p, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o600); err != nil {
		return err
	}
	fmt.Printf("final check: recorded %s for tree %s\n", stage, tree)
	return nil
}
