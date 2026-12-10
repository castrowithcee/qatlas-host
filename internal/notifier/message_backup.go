package notifier

import (
	"strconv"
	"strings"
	"time"
)

// BackupInfo is what the notice of a run of the regular backup tells: the target, the step that failed (empty when
// none did) and, when restic made a snapshot, how much it read and how much of that was new. Seconds is how long
// the run took, 0 when its start is unknown.
type BackupInfo struct {
	Target     string `json:"target,omitempty"`
	FailedStep string `json:"failed_step,omitempty"`
	Seconds    int64  `json:"seconds,omitempty"`
	Bytes      int64  `json:"bytes,omitempty"`
	Added      int64  `json:"added,omitempty"`
	// DumpsFailed names the databases or stacks whose dump failed before the run, as stack/service; the run saved
	// their files as they are. A run that saved the scope but has these ends as a failed one at the step dumps.
	DumpsFailed []string `json:"dumps_failed,omitempty"`
}

// FailedStepDumps is the FailedStep of a run that saved the scope but did not dump every database before.
const FailedStepDumps = "dumps"

// backupMessage writes the notification of a backup-failed, backup-done or backup-check-failed event. The error text of a failure is
// the Error of the event, which message adds to the text.
func backupMessage(ev Event) (string, []string) {
	b := ev.Backup
	if b == nil {
		b = &BackupInfo{}
	}
	where := "the target " + b.Target
	if ev.Type == EventBackupCheckFailed {
		text := []string{"The weekly check of the backups of the host at " + where + " failed: the data read was not sound, or the files restored from the last snapshot did not match the repository."}
		if b.FailedStep != "" {
			text = append(text, "Failed step: "+b.FailedStep)
		}
		return "Host: backup check failed", append(text, "Ended: "+utc(ev.Time))
	}
	if ev.Type == EventBackupFailed {
		text := []string{"The regular backup of the host to " + where + " did not end well."}
		if b.FailedStep == FailedStepDumps {
			text[0] = "The regular backup of the host to " + where + " ran, but not every database was dumped before it."
		} else if b.FailedStep != "" {
			text = append(text, "Failed step: "+b.FailedStep)
		}
		if len(b.DumpsFailed) > 0 {
			text = append(text, "No dump of: "+strings.Join(b.DumpsFailed, ", "), "The backup saved the files of these databases as they are, which may not restore cleanly.")
		}
		return "Host: backup failed", append(text, "Ended: "+utc(ev.Time))
	}
	text := []string{"The regular backup of the host to " + where + " is done.", "Ended: " + utc(ev.Time)}
	if b.Seconds > 0 {
		text = append(text, "Took: "+(time.Duration(b.Seconds)*time.Second).String())
	}
	if b.Bytes > 0 {
		text = append(text, "Read: "+strconv.FormatInt(b.Bytes, 10)+" bytes, new data: "+strconv.FormatInt(b.Added, 10)+" bytes")
	}
	return "Host: backup done", text
}
