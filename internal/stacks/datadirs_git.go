package stacks

import (
	"context"
	"os/exec"
	"slices"
	"strings"
	"time"
)

const trackedTimeout = 20 * time.Second

// WithTracked returns s with the files git tracks below its folder, relative to the folder, so that DataDirs does not run
// git for them.
func (s Stack) WithTracked(files []string) Stack {
	s.tracked = &files
	return s
}

func (s Stack) trackedMounts(mounts []string) []string {
	if s.tracked == nil || slices.ContainsFunc(mounts, func(m string) bool { return m == ".." || strings.HasPrefix(m, "../") }) {
		return trackedMounts(s.Dir, mounts)
	}
	return mountsWith(*s.tracked, mounts)
}

// trackedMounts returns those of mounts, relative to dir, below which git tracks a file. When git cannot be
// asked, every mount counts as tracked: the safe answer, since it keeps the folder out of a backup's restore.
func trackedMounts(dir string, mounts []string) []string {
	if len(mounts) == 0 {
		return nil
	}
	if dir == "" {
		return mounts
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return mounts
	}
	ctx, cancel := context.WithTimeout(context.Background(), trackedTimeout)
	defer cancel()
	args := append([]string{"-c", "safe.directory=*", "-c", "core.fsmonitor=false", "-C", dir, "--literal-pathspecs", "ls-files", "-z", "--cached", "--"}, mounts...)
	cmd := exec.CommandContext(ctx, git, args...)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0"}
	out, err := cmd.Output()
	if err != nil {
		return mounts
	}
	return mountsWith(strings.Split(string(out), "\x00"), mounts)
}

// mountsWith returns those of mounts that are one of files or hold one.
func mountsWith(files, mounts []string) []string {
	var tracked []string
	for _, p := range files {
		for _, m := range mounts {
			if (p == m || strings.HasPrefix(p, m+"/")) && !slices.Contains(tracked, m) {
				tracked = append(tracked, m)
			}
		}
	}
	return tracked
}
