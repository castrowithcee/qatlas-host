package backup

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// errNoData refuses the restore of a backup without a data directory or volume.
var errNoData = errors.New("the backup holds no data directory or volume to restore")

// ForRuns returns the manager as the backups of deployment runs. A run calls it for a stack it stopped
// itself, so Create and Restore leave the stack stopped. The commit of a run can add a volume that only its start
// creates, so Create leaves a volume out that does not exist.
func (m *Manager) ForRuns() compose.Backups { return runBackups{m} }

type runBackups struct{ m *Manager }

func (b runBackups) Create(ctx context.Context, st stacks.Stack, commit string, log compose.Logger) (string, error) {
	m := *b.m
	m.skipMissing = true
	res, err := m.Create(ctx, st, commit, log)
	return res.Meta.ID, err
}

func (b runBackups) Restore(ctx context.Context, st stacks.Stack, id string, log compose.Logger) error {
	_, err := b.m.Restore(ctx, st, id, log)
	if rules := stacks.RestoreBackup(st); errors.Is(err, errNoData) && rules != nil && len(rules.Volumes) > 0 {
		log.Printf("nothing to restore: no volume of the stack existed when the backup was made")
		return nil
	}
	return err
}

func (b runBackups) Exists(st stacks.Stack, id string) (bool, error) { return b.m.Exists(st.Name, id) }
