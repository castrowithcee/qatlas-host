package backup

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// prepare returns the rules a create (restore false) or a restore works from; see stacks.ManualBackup and
// stacks.RestoreBackup for why neither follows the switches.
func (m *Manager) prepare(st stacks.Stack, restore bool) (*stacks.Backup, string, error) {
	if m.Exec == nil {
		return nil, "", errors.New("backup manager has no executor")
	}
	if st.Err != nil {
		return nil, "", fmt.Errorf("stack %s cannot be backed up: %w", st.Name, st.Err)
	}
	if !ValidStack(st.Name) {
		return nil, "", fmt.Errorf("stack name %q cannot be used for backups", st.Name)
	}
	rules := stacks.ManualBackup(st).Rules
	if restore {
		rules = stacks.RestoreBackup(st)
	}
	if rules == nil {
		return nil, "", ErrNoRules
	}
	abs, err := filepath.Abs(st.Dir)
	if err != nil || st.Dir == "" {
		return nil, "", errors.New("stack has no usable directory")
	}
	return rules, abs, nil
}
