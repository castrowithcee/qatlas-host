package control

import (
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/rootresult"
)

// The commands that ask the root helper for what only root can read. The host service runs them over the socket of
// the helper and answers the fields of the task, never a log line or a key.
const (
	// HostAuthEventsCommand reads the login attempts over SSH since a point in time.
	HostAuthEventsCommand = "auth.events"
	// HostSSHKeysCommand reads the fingerprints of the SSH keys in the authorized_keys files of the local users.
	HostSSHKeysCommand = "ssh.keys"
	// HostSoftwareBansCommand reads the addresses the blocking tools of the recipes, fail2ban and CrowdSec, block.
	HostSoftwareBansCommand = "software.bans"
	// HostAlertsCommand reads the processes the kernel ended because the memory was full in the last 24 hours, as
	// the host service saw them. It does not ask the root helper.
	HostAlertsCommand = "alerts.read"
	// HostBackupCommand reads the regular backup: whether it is switched on, its target, the result of its last run and
	// the snapshots that run listed. The host service reads the files the run leaves; it never opens the repository.
	HostBackupCommand = "backup.read"
)

// The codes of a request the root helper could not serve. The message names the next step.
const (
	// CodeHelperUnavailable is a helper whose socket cannot be reached, for instance one not set up yet.
	CodeHelperUnavailable = "helper-unavailable"
	// CodeHelperFailed is a helper that answered with an error or an answer the service could not use.
	CodeHelperFailed = "helper-failed"
)

// HostAuthEventsArgs are the arguments of HostAuthEventsCommand. Since is an RFC 3339 time; without it the read
// starts 24 hours back. The helper reads at most 31 days back.
type HostAuthEventsArgs struct {
	Since string `json:"since,omitempty"`
}

// HostAuthEventsResult answers HostAuthEventsCommand, oldest first.
type HostAuthEventsResult = rootresult.AuthEvents

// HostAlertsResult answers HostAlertsCommand; OOM is oldest first.
type HostAlertsResult struct {
	OOM []rootresult.OOMEvent `json:"oom"`
	// BackupNotice is one of the BackupNotice constants while the regular backup is switched on and its last result is
	// missing, failed or too old; empty otherwise.
	BackupNotice string `json:"backup_notice,omitempty"`
}

// The notices of the regular backup, as BackupNotice and HostBackupResult.Notice carry them.
const (
	BackupNoticeMissing = "missing"
	BackupNoticeFailed  = "failed"
	BackupNoticeStale   = "stale"
)

// HostBackupRun is the last run of the regular backup as its result file tells it. Bytes is what the run read and
// Added the new data it stored, both 0 when the run made no snapshot; Seconds is 0 when its start is unknown.
type HostBackupRun struct {
	Target        string    `json:"target"`
	Finished      time.Time `json:"finished"`
	Seconds       int64     `json:"seconds,omitempty"`
	OK            bool      `json:"ok"`
	FailedStep    string    `json:"failed_step,omitempty"`
	ServiceResult string    `json:"service_result,omitempty"`
	Error         string    `json:"error,omitempty"`
	Bytes         int64     `json:"bytes,omitempty"`
	Added         int64     `json:"added,omitempty"`
	// DumpsFailed names the databases or stacks, as stack/service, whose dump failed before the run; the run saved
	// their files as they are. Cut and printable.
	DumpsFailed []string `json:"dumps_failed,omitempty"`
}

// HostBackupSnapshot is one snapshot in the repository of the regular backup; Host made it, which can be another host
// than this one, and is empty in a list that does not name it. Bytes and Added are 0 when restic did not report them.
type HostBackupSnapshot struct {
	ID    string    `json:"id"`
	Time  time.Time `json:"time"`
	Host  string    `json:"host,omitempty"`
	Bytes int64     `json:"bytes,omitempty"`
	Added int64     `json:"added,omitempty"`
}

// HostBackupCheck is the last run of the weekly check of the backups as its result file tells it. Skipped is true when
// the run ended well but the repository held no snapshot to restore from, so only the data was read. DataPercent is the
// share of the data the run read, FilesChosen the files it picked and FilesRestored those that came back intact.
type HostBackupCheck struct {
	Target        string    `json:"target,omitempty"`
	Finished      time.Time `json:"finished"`
	Seconds       int64     `json:"seconds,omitempty"`
	OK            bool      `json:"ok"`
	Skipped       bool      `json:"skipped,omitempty"`
	FailedStep    string    `json:"failed_step,omitempty"`
	ServiceResult string    `json:"service_result,omitempty"`
	Error         string    `json:"error,omitempty"`
	DataPercent   int       `json:"data_percent,omitempty"`
	FilesWanted   int       `json:"files_wanted,omitempty"`
	FilesChosen   int       `json:"files_chosen,omitempty"`
	FilesRestored int       `json:"files_restored,omitempty"`
}

// HostBackupResult answers HostBackupCommand. Check is the last run of the weekly check, nil when none left a result,
// CheckError then says why if a file is there. Target is the chosen target, empty before one was. Last is nil when no
// usable result exists, ResultError then says why if a file is there. Snapshots are newest first, at most
// HostBackupMaxSnapshots of them with SnapshotsMore the rest; SnapshotsAt is when the run listed them and
// SnapshotsError why the last run could not refresh the list, or the list cannot be read.
type HostBackupResult struct {
	Enabled        bool                 `json:"enabled"`
	Target         string               `json:"target,omitempty"`
	Notice         string               `json:"notice,omitempty"`
	Last           *HostBackupRun       `json:"last,omitempty"`
	ResultError    string               `json:"result_error,omitempty"`
	Check          *HostBackupCheck     `json:"check,omitempty"`
	CheckError     string               `json:"check_error,omitempty"`
	Snapshots      []HostBackupSnapshot `json:"snapshots"`
	SnapshotsMore  int                  `json:"snapshots_more,omitempty"`
	SnapshotsAt    *time.Time           `json:"snapshots_at,omitempty"`
	SnapshotsError string               `json:"snapshots_error,omitempty"`
}

// HostBackupMaxSnapshots is how many snapshots HostBackupResult lists.
const HostBackupMaxSnapshots = 500

// HostSSHKeysResult answers HostSSHKeysCommand.
type HostSSHKeysResult = rootresult.SSHKeys
