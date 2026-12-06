package uninstall

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
)

// hookPresent reports whether the webhook receiver has anything the removal deletes: its unit, rule or marker
// folder, and with purge its configuration.
func (h Host) hookPresent(purge bool) bool {
	paths := []string{deploysetup.HookUnitPath(), deploysetup.HookTmpfilesConf, deploysetup.HookRunDir}
	if purge {
		paths = append(paths, deploysetup.HookConfigDir)
	}
	for _, p := range paths {
		if _, err := os.Lstat(h.path(p)); err == nil {
			return true
		}
	}
	return false
}

// leftover finds the instances other than known whose state or configuration directory is still there, as after a
// removal without --purge. Only plain directories named like those of an instance count.
func (h Host) leftover(known []deploysetup.Instance) ([]deploysetup.Instance, error) {
	seen := map[string]bool{}
	for _, i := range known {
		seen[i.User()] = true
	}
	var out []deploysetup.Instance
	for _, parent := range []string{"/var/lib", "/etc"} {
		entries, err := os.ReadDir(h.path(parent))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			user, ok := strings.CutPrefix(e.Name(), deploysetup.Service+"-")
			if !ok || !e.IsDir() || seen[user] {
				continue
			}
			if i, err := deploysetup.NewInstance(user); err == nil {
				seen[user] = true
				out = append(out, i)
			}
		}
	}
	slices.SortFunc(out, func(a, b deploysetup.Instance) int { return strings.Compare(a.User(), b.User()) })
	return out, nil
}
