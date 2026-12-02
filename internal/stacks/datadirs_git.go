package stacks

import (
	"context"
	"os/exec"
	"slices"
	"strings"
	"time"
)

const trackedTimeout = 20 * time.Second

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
	var tracked []string
	for _, p := range strings.Split(string(out), "\x00") {
		for _, m := range mounts {
			if (p == m || strings.HasPrefix(p, m+"/")) && !slices.Contains(tracked, m) {
				tracked = append(tracked, m)
			}
		}
	}
	return tracked
}
