package hostchange

import (
	"fmt"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/backupforeign"
)

// stepBackupCron switches the line of a backup in a cron file off or on again: Argv is the step, cronOff or cronOn,
// the file as backupforeign names it and the id of the finding. off comments out the one line whose command is the
// finding, with a mark that names the id; on removes that mark again. Nothing else in the file changes: it is replaced
// in one rename with its owner and mode, a link is never followed, and a file that no longer holds the line is left as
// it is.
const stepBackupCron = "backup-cron"

const (
	cronOff = "off"
	cronOn  = "on"
)

func cronMark(id string) string { return "# qhost took over this backup (" + id + "): " }

// runBackupCronStep runs the step on the file below root, "" on a host.
func runBackupCronStep(c Command, root string) error {
	if len(c.Argv) != 4 || (c.Argv[1] != cronOff && c.Argv[1] != cronOn) || !backupforeign.IsCronFile(c.Argv[2]) ||
		!findingID.MatchString(c.Argv[3]) {
		return fmt.Errorf("built-in step %s has the wrong arguments", stepBackupCron)
	}
	source, id, p := c.Argv[2], c.Argv[3], root+c.Argv[2]
	dir, name, err := openParentDir(p)
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	fd, meta, err := openFileAt(dir, name, p, unix.O_RDONLY)
	if err != nil {
		return err
	}
	data, err := readFD(fd)
	unix.Close(fd)
	if err != nil {
		return fmt.Errorf("read %s: %w", p, err)
	}
	lines := strings.Split(string(data), "\n")
	if c.Argv[1] == cronOff {
		i := backupforeign.CronLine(source, lines, id)
		if i < 0 {
			return Refusef("%s no longer holds the line of the backup %s as it was found; nothing was changed", source, id)
		}
		lines[i] = cronMark(id) + lines[i]
	} else {
		i := markedLine(lines, id)
		if i < 0 {
			return Refusef("%s no longer holds the line that qhost switched off for the backup %s; nothing was changed", source, id)
		}
		lines[i] = strings.TrimPrefix(lines[i], cronMark(id))
	}
	return replaceAt(dir, name, []byte(strings.Join(lines, "\n")), meta.UID, meta.GID, meta.Mode)
}

func markedLine(lines []string, id string) int {
	return slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, cronMark(id)) })
}

// cronMarked reports whether the cron file holds the line that backup.adopt switched off.
func (h BackupHost) cronMarked(source, id string) bool {
	cur, err := captureFile(h.path(source))
	return err == nil && markedLine(strings.Split(string(cur.Content), "\n"), id) >= 0
}
