package uninstall

import (
	"context"
	"fmt"
	"os"
)

// planPages adds the removal of the manpages of the program named pages that are on the host, as one step.
func (h Host) planPages(plan *Plan, pages []string, exists func(string) (bool, error)) error {
	var found []string
	for _, page := range validPages(pages) {
		p := manDir + "/" + page
		ok, err := exists(p)
		if err != nil {
			return err
		}
		if ok {
			if info, err := os.Lstat(h.path(p)); err != nil || !info.Mode().IsRegular() {
				return fmt.Errorf("%s is not a regular file; nothing was changed", p)
			}
			found = append(found, p)
		}
	}
	if len(found) > 0 {
		plan.Steps = append(plan.Steps, Step{Command: fmt.Sprintf("rm the %d manpages qhost.1 and qhost-<command>.1 in %s", len(found), manDir),
			do: func(context.Context) error {
				for _, p := range found {
					if err := h.removeFile(p); err != nil {
						return err
					}
				}
				return nil
			}})
	}
	return nil
}
