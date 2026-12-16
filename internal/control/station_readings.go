package control

import "time"

// HostUpdatesCommand reads how many updates of the package manager are open. Administrators and control stations
// get the same answer: counts only, never a package name.
const HostUpdatesCommand = "updates.read"

// The codes of HostUpdatesCommand. Busy: the package manager is still being read, and the next question gets the
// result. Failed: it could not be read; the message names no path and holds no output of the package manager.
const (
	CodeUpdatesBusy   = "updates-busy"
	CodeUpdatesFailed = "updates-failed"
)

// HostUpdatesResult answers HostUpdatesCommand. Supported is false when the host has no package manager qhost
// knows, and the counts are then 0. Open counts as the security report does, Security is the part of them that are
// security updates. ListUpdated is when the package list was refreshed, nil when unknown.
type HostUpdatesResult struct {
	Supported      bool       `json:"supported"`
	Open           int        `json:"open"`
	Security       int        `json:"security"`
	RebootRequired bool       `json:"reboot_required"`
	ListUpdated    *time.Time `json:"list_updated,omitempty"`
}

// The results of the last regular backup run a control station sees.
const (
	StationBackupOK         = "ok"
	StationBackupFailed     = "failed"
	StationBackupIncomplete = "incomplete"
)

// StationBackupLast is the last run of the regular backup: when it ended and how. Incomplete is a run that
// succeeded while dumps of databases failed.
type StationBackupLast struct {
	Finished time.Time `json:"finished"`
	Result   string    `json:"result"`
}

// StationBackupResult answers HostBackupCommand for a control station. It is the reduction of HostBackupResult:
// no target, error text, stack name, snapshot or path.
type StationBackupResult struct {
	Enabled bool               `json:"enabled"`
	Notice  string             `json:"notice,omitempty"`
	Last    *StationBackupLast `json:"last,omitempty"`
}

// ForStation reduces r to what a control station may see.
func (r HostBackupResult) ForStation() StationBackupResult {
	out := StationBackupResult{Enabled: r.Enabled, Notice: r.Notice}
	if l := r.Last; l != nil {
		out.Last = &StationBackupLast{Finished: l.Finished, Result: StationBackupFailed}
		switch {
		case l.OK && len(l.DumpsFailed) > 0:
			out.Last.Result = StationBackupIncomplete
		case l.OK:
			out.Last.Result = StationBackupOK
		}
	}
	return out
}
