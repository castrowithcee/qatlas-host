package control

import (
	"time"
)

// HostsCommand answers what this control station learned about the hosts it is coupled to. The host service asks
// them in fixed intervals; Refresh asks them now and answers when that round ended. It is no question of
// StationQuestions: a station never reads the hosts of another.
const HostsCommand = "control.hosts"

// HostsArgs are the arguments of HostsCommand.
type HostsArgs struct {
	Refresh bool `json:"refresh,omitempty"`
}

// The states of a coupled host.
const (
	// HostNotChecked: no query has finished since the host service started.
	HostNotChecked  = "not-checked"
	HostReachable   = "reachable"
	HostUnreachable = "unreachable"
	// HostWaiting: the host came with a list from another control station and has not accepted a login of this one yet.
	// Admission says how the proposal for it stood.
	HostWaiting = "waiting"
)

// HostsResult answers HostsCommand. AreaOn is false when the purpose area control is off: the host service then
// asks no host and Hosts is empty.
type HostsResult struct {
	AreaOn bool        `json:"area_on"`
	Hosts  []HostEntry `json:"hosts"`
}

// HostEntry is one pairing with the result of its latest query. State is one of the Host constants; Reason is the
// fixed word of the cause, set only when State is HostUnreachable. KeySwapOpen is true while the host does not hold
// the current key of this instance: the host service moves it at its next contact while the purpose area control
// is on. The readings are available only when the host
// answered them.
type HostEntry struct {
	Name string `json:"name"`
	// Address and Port are the direct way, empty for a host that is reached over qrelay only. Relay is the way over qrelay.
	Address     string    `json:"address"`
	Port        int       `json:"port"`
	Relay       *Relay    `json:"relay,omitempty"`
	KeyType     string    `json:"host_key_type"`
	Fingerprint string    `json:"host_key_fingerprint"`
	StationID   string    `json:"station_id"`
	Role        string    `json:"role"`
	PairedAt    time.Time `json:"paired_at"`
	KeySwapOpen bool      `json:"key_swap_open"`
	// Group orders the hosts of this station and grants nothing; empty means none. It never leaves this host.
	Group string `json:"group,omitempty"`

	// Route is the way the latest query that came through took: RouteDirect or RouteRelay, empty before the first one.
	Route string `json:"route,omitempty"`

	// Admission is set until the host accepted the first login of this station: the state of ValidDeviceState the other
	// control station last read there. Only a newer list changes it.
	Admission string `json:"admission,omitempty"`

	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	// ReasonDetail is what qrelay said, cleaned, when Reason is one of the CodeRelay constants.
	ReasonDetail string     `json:"reason_detail,omitempty"`
	CheckedAt    *time.Time `json:"checked_at,omitempty"`

	// DisplayName is the display name the host gave itself, empty when it has none. It is content of another host.
	DisplayName string `json:"display_name,omitempty"`

	Version HostReading[string]          `json:"version"`
	Usage   HostReading[HostUsageResult] `json:"usage"`

	Alerts HostReading[[]StationAlert] `json:"alerts"`

	LastBackup  HostReading[StationBackupResult] `json:"last_backup"`
	OpenUpdates HostReading[HostUpdatesResult]   `json:"open_updates"`

	// BackupKeys is what this station keeps, never a key.
	BackupKeys HostReading[HostBackupKeys] `json:"backup_keys"`

	// Stacks is what the deploy services of the host answered, unavailable for a host of an earlier release.
	Stacks HostReading[HostStacks] `json:"stacks"`
}

// HostStacks are the stacks of a host as its latest answer gave them, checked, by name and engine. Failing is the number
// of those in the state StationStackFailing, so that every view counts alike; Unanswered and More are those of
// StationStacksResult.
type HostStacks struct {
	Stacks     []StationStack `json:"stacks"`
	Failing    int            `json:"failing"`
	Unanswered bool           `json:"unanswered,omitempty"`
	More       bool           `json:"more,omitempty"`
}

// HostReading is one piece of information of a host; Available is false when the host does not give it.
type HostReading[T any] struct {
	Available bool `json:"available"`
	Value     T    `json:"value,omitempty"`
}

// HostsTimeout is how long a client should wait for HostsCommand with Refresh: the host service answers after
// one query limit and a short margin at the latest, with what it has.
const HostsTimeout = 45 * time.Second
