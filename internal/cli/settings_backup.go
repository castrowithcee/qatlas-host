package cli

import (
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// settingsHead is the start of the settings answer: the stack, whether it has settings and where its backup
// comes from. A service that does not tell leaves the backup out.
func settingsHead(format output.Format, res control.StackSettingsResult) []output.Field {
	fields := []output.Field{{Name: "stack", Value: res.Stack}, {Name: "configured", Value: res.Settings != nil}}
	b := res.Backup
	switch {
	case b == nil:
		return fields
	case structuredFormat(format):
		return append(fields, output.Field{Name: "backup", Value: structured(format, b)})
	}
	fields = append(fields, output.Field{Name: "backup_source", Value: b.Source})
	if saves := backupSaves(b); saves != "" {
		fields = append(fields, output.Field{Name: "backup_saves", Value: saves})
	}
	return fields
}

// backupSaves is what the backup saves and keeps, empty when no backup applies. The default says when it has
// no data/ folder to save.
func backupSaves(b *control.BackupOrigin) string {
	if !backupApplies(control.StackSettingsResult{Backup: b}) {
		return ""
	}
	var parts []string
	switch {
	case len(b.Paths) > 0:
		parts = append(parts, "paths: "+strings.Join(b.Paths, ","))
	case b.Source == control.BackupSourceDefault:
		parts = append(parts, "paths: none (no data/ folder)")
	}
	if len(b.Volumes) > 0 {
		parts = append(parts, "volumes: "+strings.Join(b.Volumes, ","))
	}
	if b.Keep > 0 {
		parts = append(parts, "keep: "+strconv.Itoa(b.Keep))
	}
	return strings.Join(parts, "; ")
}

// backupApplies says whether a backup applies to the stack: the default counts, a switch does not. A service
// that does not tell the origin is read by the section of the settings.
func backupApplies(res control.StackSettingsResult) bool {
	if b := res.Backup; b != nil {
		return b.Source == control.BackupSourceConfigured || b.Source == control.BackupSourceDefault
	}
	return res.Settings != nil && res.Settings.Backup != nil
}
