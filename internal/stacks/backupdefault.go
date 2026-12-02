package stacks

import "path/filepath"

// Where the backup of a stack comes from.
const (
	BackupConfigured = "configured" // the backup section of the stack settings
	BackupDefault    = "default"    // no section: the data folders that exist and the stack's own named volumes
	BackupOffStack   = "off-stack"  // backup.enabled is false in the stack settings
	BackupOffHost    = "off-host"   // the host switched backups off for all stacks
	BackupNone       = "none"       // no section, and neither a data folder nor a named volume to save
)

// defaultBackupKeep is how many backups the default keeps.
const defaultBackupKeep = 3

// BackupPlan is the backup that applies to a stack and where it comes from.
type BackupPlan struct {
	// Source is one of the Backup constants.
	Source string
	// Rules is what a backup saves; nil unless Source is BackupConfigured or BackupDefault.
	Rules *Backup
	// DefaultData says the default includes data folders; the default's volumes are Rules.Volumes.
	DefaultData bool
}

// EffectiveBackup returns the backup that applies to st. hostOff is the host-wide switch. A stack without
// settings has the default. The default saves only what exists, since a missing path fails a backup.
func EffectiveBackup(st Stack, hostOff bool) BackupPlan {
	switch {
	case hostOff:
		return BackupPlan{Source: BackupOffHost}
	case st.Rules != nil && st.Rules.BackupOff:
		return BackupPlan{Source: BackupOffStack}
	}
	return ManualBackup(st)
}

// ManualBackup returns the backup of st as EffectiveBackup does but ignores the switches: a backup the user
// asks for by name is not an automatic one.
func ManualBackup(st Stack) BackupPlan {
	switch {
	case st.Rules != nil && st.Rules.Backup != nil:
		return BackupPlan{Source: BackupConfigured, Rules: st.Rules.Backup}
	}
	return defaultBackup(st, false)
}

// defaultBackup is the default: the volumes the stack owns and the data folders (see Stack.DataDirs). A backup
// takes only folders that exist, since a missing path fails it; a restore (restore true) lists them all, so a
// backup made with a folder stays restorable after the folder is gone.
func defaultBackup(st Stack, restore bool) BackupPlan {
	// Read when needed: an external volume is not the stack's to save, and a declared volume that is not
	// external is created by the stack's own compose files.
	_, owned := readVolumes(st.Dir, st.ComposeFiles)
	var paths []string
	for _, d := range st.DataDirs() {
		if restore || dirExists(st, d) {
			paths = append(paths, d)
		}
	}
	if len(paths) == 0 && len(owned) == 0 {
		return BackupPlan{Source: BackupNone}
	}
	return BackupPlan{Source: BackupDefault, Rules: &Backup{Paths: paths, Volumes: owned, Keep: defaultBackupKeep}, DefaultData: len(paths) > 0}
}

// dirExists tells whether rel is an existing folder of the stack that no link leads through.
func dirExists(st Stack, rel string) bool {
	if st.Dir == "" {
		return false
	}
	abs, err := filepath.Abs(st.Dir)
	if err != nil {
		return false
	}
	_, exists, err := ResolveDir(abs, rel)
	return err == nil && exists
}

// RestoreBackup returns the rules a restore checks a backup of st against: the switches that stop new backups
// do not stop a restore, and the default lists the data folders whether or not they exist now, so a backup made with it
// stays restorable. Nil when there is nothing to save.
func RestoreBackup(st Stack) *Backup {
	if st.Rules != nil && st.Rules.Backup != nil {
		return st.Rules.Backup
	}
	return defaultBackup(st, true).Rules
}
