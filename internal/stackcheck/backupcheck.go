package stackcheck

import (
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// rollbackFunction is the rollback with data: a failed run always goes back to the previous commit, and
// restores the data only from the backup the run made.
func rollbackFunction(deployOK bool, bk Function) Function {
	f := Function{Name: FuncRollback}
	switch {
	case !deployOK:
		f.Reason, f.Action = "the stack cannot be deployed", fixDeployFirst
	case !bk.Works:
		f.Reason = "a failed run goes back to the previous commit, but leaves the data as the failed run changed it: " + bk.Reason
		f.Action = bk.Action
	default:
		f.Works = true
		f.Reason = "a failed run goes back to the previous commit and restores the backup it made before the change"
	}
	return f
}

// dataRoot is the only folder below which a backup saves data directories.
const dataRoot = "data"

func backupFunction(s stacks.Stack, hostOff bool) Function {
	f := Function{Name: FuncBackup}
	settings := "in the qhost TUI or with 'qhost stack settings set " + s.Name + " --file <file>'"
	switch {
	case s.Err != nil:
		f.Reason, f.Action = "the stack cannot be read", fixDeployFirst
		return f
	case !backup.ValidStack(s.Name):
		f.Reason = "the stack name " + s.Name + " cannot be used for backups: it needs lowercase letters, digits, - and _ and at most 63 characters"
		f.Action = "Name the stack so with COMPOSE_PROJECT_NAME in .env or name: in the compose file."
		return f
	}
	plan := stacks.EffectiveBackup(s, hostOff)
	f.Source = plan.Source
	switch plan.Source {
	case stacks.BackupOffHost:
		f.Reason = "backups are switched off for the host"
		f.Action = "Run 'sudo qhost stack backup host on' to switch the host's backups on again."
		return f
	case stacks.BackupOffStack:
		f.Reason = "backup.enabled is false in the stack settings"
		f.Action = "Remove backup.enabled: false from the stack settings " + settings + "."
		return f
	case stacks.BackupNone:
		f.Reason = "the stack has no backup section in its settings, and no data/ folder or named volume to save"
		f.Action = "Add backup.paths, backup.volumes or backup.command to the stack settings " + settings + " (see qhost help backups)."
		return f
	}
	b := plan.Rules
	for _, p := range b.Paths {
		if p != dataRoot && !strings.HasPrefix(p, dataRoot+"/") {
			f.Reason = fmt.Sprintf("backup path %s is not below %s/, and a backup saves only data directories", p, dataRoot)
			f.Action = "List only data directories below " + dataRoot + "/ in backup.paths of the stack settings " + settings + "."
			return f
		}
	}
	f.Works, f.Reason = true, savesText(plan)
	return f
}

// savesText says what a backup of the plan saves; for the default it also says how to change or switch it off.
func savesText(plan stacks.BackupPlan) string {
	b := plan.Rules
	var parts []string
	if len(b.Paths) > 0 {
		parts = append(parts, "the data directories "+strings.Join(b.Paths, ", "))
	}
	if len(b.Volumes) > 0 {
		parts = append(parts, "the volumes "+strings.Join(b.Volumes, ", "))
	}
	if len(b.Command) > 0 {
		parts = append(parts, "the output of the backup command")
	}
	saves := strings.Join(parts, " and ")
	if plan.Source != stacks.BackupDefault {
		return "a backup saves " + saves
	}
	return "the default backup saves " + strings.Replace(saves, "directories", "directory", 1) +
		"; set backup in the stack settings to change it, or backup.enabled: false to switch it off"
}
