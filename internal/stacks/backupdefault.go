package stacks

import "path/filepath"

// Where the backup of a stack comes from.
const (
	BackupConfigured = "configured" // the backup section of the stack settings
	BackupDefault    = "default"    // no section: data/ if it exists and the stack's own named volumes
	BackupOffStack   = "off-stack"  // backup.enabled is false in the stack settings
	BackupOffHost    = "off-host"   // the host switched backups off for all stacks
	BackupNone       = "none"       // no section, and neither data/ nor a named volume to save
)

// dataRoot is the data folder of a stack that the default saves.
const dataRoot = "data"

// defaultBackupKeep is how many backups the default keeps.
const defaultBackupKeep = 3

// BackupPlan is the backup that applies to a stack and where it comes from.
type BackupPlan struct {
	// Source is one of the Backup constants.
	Source string
	// Rules is what a backup saves; nil unless Source is BackupConfigured or BackupDefault.
	Rules *Backup
	// DefaultData says the default includes data/; the default's volumes are Rules.Volumes.
	DefaultData bool
}

// EffectiveBackup returns the backup that applies to st. hostOff is the host-wide switch. Without settings a
// stack is never updated by qhost and has no backup. The default saves only what exists, since a missing path
// fails a backup.
func EffectiveBackup(st Stack, hostOff bool) BackupPlan {
	switch {
	case st.Rules == nil:
		return BackupPlan{Source: BackupNone}
	case hostOff:
		return BackupPlan{Source: BackupOffHost}
	case st.Rules.BackupOff:
		return BackupPlan{Source: BackupOffStack}
	}
	return ManualBackup(st)
}

// ManualBackup returns the backup of st as EffectiveBackup does but ignores the switches: a backup the user
// asks for by name is not an automatic one.
func ManualBackup(st Stack) BackupPlan {
	switch {
	case st.Rules == nil:
		return BackupPlan{Source: BackupNone}
	case st.Rules.Backup != nil:
		return BackupPlan{Source: BackupConfigured, Rules: st.Rules.Backup}
	}
	return defaultBackup(st, dataExists(st))
}

func dataExists(st Stack) bool {
	if st.Dir == "" {
		return false
	}
	abs, err := filepath.Abs(st.Dir)
	if err != nil {
		return false
	}
	_, exists, err := ResolveDir(abs, "data")
	return err == nil && exists
}

func defaultBackup(st Stack, data bool) BackupPlan {
	// Read when needed: an external volume is not the stack's to save, and a declared volume that is not
	// external is created by the stack's own compose files.
	_, owned := readVolumes(st.Dir, st.ComposeFiles)
	if !data && len(owned) == 0 {
		return BackupPlan{Source: BackupNone}
	}
	b := &Backup{Volumes: owned, Keep: defaultBackupKeep}
	if data {
		b.Paths = []string{dataRoot}
	}
	return BackupPlan{Source: BackupDefault, Rules: b, DefaultData: data}
}

// RestoreBackup returns the rules a restore checks a backup of st against: the switches that stop new backups
// do not stop a restore, and the default lists data/ whether or not it exists now, so a backup made with it
// stays restorable. Nil when the stack has no settings or nothing to save.
func RestoreBackup(st Stack) *Backup {
	if st.Rules == nil {
		return nil
	}
	if st.Rules.Backup != nil {
		return st.Rules.Backup
	}
	return defaultBackup(st, true).Rules
}
