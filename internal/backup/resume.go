package backup

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// resume starts the containers that ran before the stop, so one that was stopped on purpose stays off. Like start it
// does not depend on the caller's context.
func (m *Manager) resume(ctx context.Context, st stacks.Stack, groups []compose.StartGroup, log Logger) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), restartTimeout)
	defer cancel()
	log.Step("start")
	return m.Exec.StartContainers(ctx, st, log, groups)
}
