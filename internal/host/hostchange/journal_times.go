package hostchange

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// userFileActions are the changes, whole or by the start of their name, that write crontabs of accounts or into homes.
var userFileActions = []string{ActionBackupAdopt, "backup.restore-", ActionBackupImportFiles, "file.", "user.", ActionProposalRun}

// ChangeTimes reads when the changes of the journal in dir ran, without writing anything: running says that one runs right
// now, and at names the finished change that ran at a moment, or "". With user it names only one that writes files of
// users: an account can write its own at any time, so also beside a long update. An entry that did not finish, that is
// from an earlier release or that cannot be read has no time. Without a journal nothing ran.
func ChangeTimes(dir string, ownerUID int) (running bool, at func(when time.Time, user bool) string, err error) {
	none := func(time.Time, bool) string { return "" }
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return false, none, nil
	}
	j, err := OpenJournal(dir, ownerUID)
	if err != nil {
		return false, none, err
	}
	if running, err = j.running(); running || err != nil {
		return running, none, err
	}
	ids, err := j.ids()
	if err != nil {
		return false, none, err
	}
	type span struct {
		id       string
		from, to time.Time
		users    bool
	}
	var spans []span
	for _, id := range ids {
		if e, err := j.Get(id); err == nil && !e.EndedAt.IsZero() {
			spans = append(spans, span{id, e.Time, e.EndedAt, slices.ContainsFunc(userFileActions, func(a string) bool {
				return strings.HasPrefix(e.Action, a)
			})})
		}
	}
	return false, func(when time.Time, user bool) string {
		for _, s := range spans {
			if !when.Before(s.from) && !when.After(s.to) && (s.users || !user) {
				return s.id
			}
		}
		return ""
	}, nil
}

// running reports whether a change holds the lock of the journal.
func (j *Journal) running() (bool, error) {
	f, err := os.Open(filepath.Join(j.dir, ".lock"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	err = unix.Flock(int(f.Fd()), unix.LOCK_SH|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return true, nil
	}
	return false, err
}
