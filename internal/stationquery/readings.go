package stationquery

import (
	"bufio"
	"encoding/json"
	"io"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// maxOpenUpdates bounds the number of open updates taken from a host.
const maxOpenUpdates = 1 << 20

// askReadings asks the last backup and the open updates. An answer that is no valid JSON of its type ends the
// session; one with a value out of bounds only leaves that reading unavailable.
func askReadings(in io.Writer, br *bufio.Reader, res *Result) error {
	raw, err := roundTrip(in, br, control.HostBackupCommand)
	if err != nil {
		return err
	}
	if raw != nil {
		var b control.StationBackupResult
		if json.Unmarshal(raw, &b) != nil {
			return reasonError(ReasonInvalidAnswer)
		}
		if b, ok := plausibleBackup(b); ok {
			res.LastBackup = Reading[control.StationBackupResult]{Available: true, Value: b}
		}
	}
	raw, err = roundTrip(in, br, control.HostUpdatesCommand)
	if err != nil {
		return err
	}
	if raw != nil {
		var u control.HostUpdatesResult
		if json.Unmarshal(raw, &u) != nil {
			return reasonError(ReasonInvalidAnswer)
		}
		if u, ok := plausibleUpdates(u); ok {
			res.OpenUpdates = Reading[control.HostUpdatesResult]{Available: true, Value: u}
		}
	}
	return nil
}

// plausibleBackup reports whether b holds only known words and a time, and returns it with the time in UTC.
func plausibleBackup(b control.StationBackupResult) (control.StationBackupResult, bool) {
	switch b.Notice {
	case "", control.BackupNoticeMissing, control.BackupNoticeFailed, control.BackupNoticeStale:
	default:
		return b, false
	}
	if l := b.Last; l != nil {
		switch l.Result {
		case control.StationBackupOK, control.StationBackupFailed, control.StationBackupIncomplete:
		default:
			return b, false
		}
		if l.Finished.IsZero() {
			return b, false
		}
		b.Last = &control.StationBackupLast{Finished: l.Finished.UTC(), Result: l.Result}
	}
	return b, true
}

// plausibleUpdates reports whether the counts of u are within bounds, and returns it with the time in UTC; an
// unknown host without a package manager has no counts.
func plausibleUpdates(u control.HostUpdatesResult) (control.HostUpdatesResult, bool) {
	if u.Open < 0 || u.Open > maxOpenUpdates || u.Security < 0 || u.Security > u.Open {
		return u, false
	}
	if !u.Supported && (u.Open != 0 || u.Security != 0 || u.RebootRequired) {
		return u, false
	}
	if t := u.ListUpdated; t != nil {
		if t.IsZero() || t.After(time.Now().Add(24*time.Hour)) {
			u.ListUpdated = nil
		} else {
			utc := t.UTC()
			u.ListUpdated = &utc
		}
	}
	return u, true
}
