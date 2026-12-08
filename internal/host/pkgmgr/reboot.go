package pkgmgr

import (
	"errors"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Reboot reads the marker Debian and Ubuntu leave in /run. Without it, a kernel newer than the running one
// that is installed in /boot also needs a restart.
func (apt) Reboot(env Env) (Reboot, error) {
	if _, err := fs.Stat(env.FS, "run/reboot-required"); err == nil {
		r := Reboot{Required: true, Reason: "file"}
		if data, err := fs.ReadFile(env.FS, "run/reboot-required.pkgs"); err == nil {
			r.Packages = slices.Compact(slices.Sorted(slices.Values(strings.Fields(string(data)))))
		}
		return r, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Reboot{}, err
	}
	if kernelNewer(env, sameFlavor) {
		return Reboot{Required: true, Reason: "kernel"}, nil
	}
	return Reboot{}, nil
}

// kernelNewer reports whether /boot holds a kernel newer than the running one of the same kind, as same
// decides. Without the running release or /boot there is nothing to compare.
func kernelNewer(env Env, same func(a, b string) bool) bool {
	run, err := fs.ReadFile(env.FS, "proc/sys/kernel/osrelease")
	if err != nil {
		return false
	}
	running := strings.TrimSpace(string(run))
	entries, err := fs.ReadDir(env.FS, "boot")
	if err != nil {
		return false
	}
	for _, e := range entries {
		if rel, ok := strings.CutPrefix(e.Name(), "vmlinuz-"); ok && same(rel, running) && compareRelease(rel, running) > 0 {
			return true
		}
	}
	return false
}

// flavor is the trailing word of a release such as "5.15.0-91-generic".
func flavor(rel string) string { return rel[strings.LastIndexByte(rel, '-')+1:] }

func sameFlavor(a, b string) bool { return flavor(a) == flavor(b) }

var digits = regexp.MustCompile(`\d+`)

// compareRelease compares the numbers of two kernel releases from left to right.
func compareRelease(a, b string) int {
	x, y := digits.FindAllString(a, -1), digits.FindAllString(b, -1)
	for i := 0; i < len(x) && i < len(y); i++ {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m - n
		}
	}
	return len(x) - len(y)
}
