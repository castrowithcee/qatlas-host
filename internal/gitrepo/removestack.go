package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// removalSpecs are the pathspecs of a stack that is removed: its folder, or for RootStack everything but the
// settings folder, and its settings file. Only the fixed specs of the root stack use pathspec magic; magic
// tells the caller to leave out --literal-pathspecs.
func removalSpecs(folder, settings string) (specs []string, magic bool, err error) {
	if folder != "" && folder != RootStack && (checkRepoPath(folder) != nil || strings.HasPrefix(folder, ".") || strings.Contains(folder, "/")) {
		return nil, false, errors.New("the stack must be a single folder name")
	}
	name, ok := strings.CutPrefix(settings, rootSettings+"/")
	if checkRepoPath(settings) != nil || !ok || strings.ContainsAny(name, ":*?[\\") {
		return nil, false, errors.New("the settings must be a file of the settings folder")
	}
	switch folder {
	case "":
		return []string{settings}, false, nil
	case RootStack:
		return []string{RootStack, ":(exclude)" + rootSettings}, true, nil
	}
	return []string{folder, settings}, false, nil
}

// RemoveStackCommit creates, without touching the working copy or its index, a commit on top of the base ref (see
// RemoteHead) that deletes the stack folder folder and the settings file settings and changes nothing else. folder
// is a single top-level folder name, RootStack for everything but the settings folder, or "" for the settings
// file alone. It returns the new commit id and moves no ref; ErrUnchanged when the base ref has neither.
func (r *Repo) RemoveStackCommit(ctx context.Context, folder, settings, message string) (string, error) {
	specs, magic, err := removalSpecs(folder, settings)
	if err != nil {
		return "", err
	}
	if message = sanitizeLine(message, maxMessageRunes); message == "" {
		return "", errors.New("the commit message is empty")
	}
	base, err := r.RemoteHead(ctx)
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp("", "qhost-index-*")
	if err != nil {
		return "", fmt.Errorf("create temporary directory: %w", err)
	}
	defer os.RemoveAll(dir)
	env := append([]string{"GIT_INDEX_FILE=" + filepath.Join(dir, "index")}, identityEnv()...)
	git := func(args ...string) (string, error) {
		out, err := r.runEnv(ctx, true, maxStdout, env, args...)
		if err != nil {
			return "", fmt.Errorf("%s failed: %w", strings.Join(args[:min(2, len(args))], " "), err)
		}
		return strings.TrimSpace(out), nil
	}
	if _, err := git("read-tree", base); err != nil {
		return "", err
	}
	// -f, because the temporary index is the branch and need not match HEAD or the files on disk.
	rm := []string{"rm", "-r", "-f", "-q", "--cached", "--ignore-unmatch", "--"}
	if _, err := git(literal(!magic, append(rm, specs...))...); err != nil {
		return "", err
	}
	if magic {
		if _, err := git(literal(true, append(rm, settings))...); err != nil {
			return "", err
		}
	}
	tree, err := git("write-tree")
	if err != nil {
		return "", err
	}
	if old, err := r.revParse(ctx, base+"^{tree}"); err != nil {
		return "", err
	} else if old == tree {
		return "", ErrUnchanged
	}
	commit, err := git("commit-tree", tree, "-p", base, "-m", message)
	if err != nil {
		return "", err
	}
	if !hexRe.MatchString(commit) {
		return "", errors.New("commit-tree returned no commit id")
	}
	return commit, nil
}

func literal(on bool, args []string) []string {
	if on {
		return append([]string{"--literal-pathspecs"}, args...)
	}
	return args
}

// HoldsStack tells whether commit has anything in the stack folder folder, as RemoveStackCommit takes it, and
// whether it has the settings file settings.
func (r *Repo) HoldsStack(ctx context.Context, commit, folder, settings string) (inFolder, hasSettings bool, err error) {
	if _, _, err := removalSpecs(folder, settings); err != nil {
		return false, false, err
	}
	if !hexRe.MatchString(commit) {
		return false, false, errors.New("the commit must be a full lowercase commit id")
	}
	if folder != "" {
		entry, err := r.stackEntry(ctx, commit, folder)
		if err != nil {
			return false, false, err
		}
		inFolder = entry != ""
	}
	entry, err := r.stackEntry(ctx, commit, settings)
	return inFolder, entry != "", err
}

// UnstageStack puts the index entries of the paths of RemoveStackCommit back to HEAD, so that a change staged by
// hand does not keep the working copy from following their deletion. Files and other entries stay as they are.
func (r *Repo) UnstageStack(ctx context.Context, folder, settings string) error {
	specs, magic, err := removalSpecs(folder, settings)
	if err != nil {
		return err
	}
	reset := []string{"reset", "-q", "--"}
	if _, err := r.run(ctx, true, maxStdout, literal(!magic, append(reset, specs...))...); err != nil {
		return fmt.Errorf("reset of the index failed: %w", err)
	}
	if magic {
		if _, err := r.run(ctx, true, maxStdout, literal(true, append(reset, settings))...); err != nil {
			return fmt.Errorf("reset of the index failed: %w", err)
		}
	}
	return nil
}
