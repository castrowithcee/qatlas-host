package controlcli

import (
	"fmt"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// lastBackupCell is the last backup of a host in one cell.
func lastBackupCell(b control.StationBackupResult) string {
	switch {
	case !b.Enabled:
		return "off"
	case b.Last == nil:
		return "none yet"
	}
	cell := b.Last.Finished.UTC().Format(time.RFC3339) + " " + b.Last.Result
	if b.Notice == control.BackupNoticeStale {
		cell += " too old"
	}
	return cell
}

// openUpdatesCell is the open updates of a host in one cell.
func openUpdatesCell(u control.HostUpdatesResult) string {
	if !u.Supported {
		return "unsupported"
	}
	cell := fmt.Sprintf("%d open, %d security", u.Open, u.Security)
	if u.RebootRequired {
		cell += ", restart needed"
	}
	return cell
}

// backupKeysCell is what is kept of the backup keys of a host in one cell.
func backupKeysCell(k control.HostBackupKeys) string {
	switch {
	case !k.Kept:
		return "off"
	case len(k.Targets) == 0:
		return "no target"
	}
	var open []string
	for _, t := range k.Targets {
		if t.KeptAt == nil {
			open = append(open, t.Target)
		}
	}
	cell := fmt.Sprintf("%d kept", len(k.Targets)-len(open))
	if len(open) > 0 {
		cell += fmt.Sprintf(", %d open (%s)", len(open), strings.Join(open, ", "))
	}
	return cell
}

// stacksCell is the stacks of a host in one cell: their number, a plus when more were left out, and how many are failing.
func stacksCell(s control.HostStacks) string {
	cell := fmt.Sprintf("%d", len(s.Stacks))
	if s.More {
		cell += "+"
	}
	if s.Unanswered {
		cell += " (incomplete)"
	}
	return cell + fmt.Sprintf(", %d failing", s.Failing)
}

// fillReadings sets the cells of the readings the host gave.
func fillReadings(row output.Row, h control.HostEntry) {
	if h.Version.Available {
		row["version"] = h.Version.Value
	}
	if h.Alerts.Available {
		row["alerts"] = alertsCell(h.Alerts.Value)
	}
	if h.LastBackup.Available {
		row["last_backup"] = lastBackupCell(h.LastBackup.Value)
	}
	if h.OpenUpdates.Available {
		row["open_updates"] = openUpdatesCell(h.OpenUpdates.Value)
	}
	if h.BackupKeys.Available {
		row["backup_keys"] = backupKeysCell(h.BackupKeys.Value)
	}
	if h.Stacks.Available {
		row["stacks"] = stacksCell(h.Stacks.Value)
	}
	if h.Usage.Available {
		u := h.Usage.Value
		if u.CPUPercent != nil {
			row["cpu"] = fmt.Sprintf("%.0f%%", *u.CPUPercent)
		}
		if m := u.Memory; m != nil && m.TotalBytes > 0 {
			row["memory"] = fmt.Sprintf("%d%%", 100*m.UsedBytes/m.TotalBytes)
		}
		for _, f := range u.Filesystems {
			if f.Mount == "/" && f.TotalBytes > 0 {
				row["disk"] = fmt.Sprintf("%d%%", 100*f.UsedBytes/f.TotalBytes)
			}
		}
	}
}
