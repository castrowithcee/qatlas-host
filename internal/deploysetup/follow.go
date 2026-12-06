package deploysetup

import (
	"context"
	"errors"
	"io/fs"
	"os"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// planFollow lets a deploy service that is set up for the first time follow the notification channels of the
// host. Its state does not exist yet; a service that had state before keeps its setting, own channels when it
// has none.
func (h Host) planFollow(plan *Plan) {
	if _, err := h.lstat(h.path(stateDir)); !errors.Is(err, fs.ErrNotExist) {
		return
	}
	plan.Steps = append(plan.Steps, Step{
		Command: "write " + stateDir + "/" + notifier.FollowFile + " (follow the notification channels of the host)",
		do: func(context.Context) error {
			dir := h.path(stateDir)
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return err
			}
			if err := os.Chmod(dir, 0o700); err != nil {
				return err
			}
			follow, err := notifier.OpenFollow(dir)
			if err != nil {
				return err
			}
			return follow.Set(true)
		},
	})
}
