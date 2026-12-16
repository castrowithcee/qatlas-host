package control

import (
	"regexp"
	"time"
)

// StationBackupKeysCommand answers a control station the keys of the backup targets of this host, each encrypted so
// that only that station reads it. Only a control station may ask it, in either role. It takes no arguments and
// answers a StationBackupKeysResult.
const StationBackupKeysCommand = "station.backup-keys"

// MaxBackupKeyTargets bounds the targets of one answer and those a control station keeps of one host.
const MaxBackupKeyTargets = 64

// StationBackupKeysResult answers StationBackupKeysCommand. Kept is false, and Targets empty, for a station that was
// paired without keeping the backup keys.
type StationBackupKeysResult struct {
	Kept    bool               `json:"kept"`
	Targets []StationBackupKey `json:"targets,omitempty"`
}

// StationBackupKey is one target. Sealed is its key encrypted to the station, empty while the host has not encrypted
// it.
type StationBackupKey struct {
	Target string `json:"target"`
	Sealed string `json:"sealed,omitempty"`
}

var backupTargetName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// ValidBackupTarget reports whether name has the form of the name of a backup target, that of backuptarget.ValidName,
// which a control station without host administration does not have.
func ValidBackupTarget(name string) bool { return backupTargetName.MatchString(name) }

// HostBackupKeys is what this control station keeps of the backup keys of a coupled host. Kept is false when the host
// was paired without it.
type HostBackupKeys struct {
	Kept    bool            `json:"kept"`
	Targets []HostBackupKey `json:"targets,omitempty"`
}

// HostBackupKey is one target the host has now. KeptAt is when this station first kept its present key, and nil while
// it does not keep it: the host has not encrypted it for this station, or what it sent cannot be read.
type HostBackupKey struct {
	Target string     `json:"target"`
	KeptAt *time.Time `json:"kept_at,omitempty"`
}

// ControlBackupKeysCommand answers root the backup keys this control station keeps of its hosts in plain text, those
// of hosts and targets that are gone included. Its arguments are ControlBackupKeysArgs.
const ControlBackupKeysCommand = "control.backup-keys"

// ControlBackupKeysArgs names one host as control.hosts does, or as it did when its keys were kept; empty means all.
type ControlBackupKeysArgs struct {
	Host string `json:"host,omitempty"`
}

// ControlBackupKeysResult answers ControlBackupKeysCommand, by host and target, the newest key of a target first. More
// says that keys were left out because the answer would be too large; naming a host gives the rest.
type ControlBackupKeysResult struct {
	Keys []ControlBackupKey `json:"keys"`
	More bool               `json:"more,omitempty"`
}

// ControlBackupKey is one kept key. Key is a secret, and empty when this station cannot read what it kept, which the
// loss of its own key for the backup keys makes.
type ControlBackupKey struct {
	Host        string    `json:"host"`
	Fingerprint string    `json:"host_key_fingerprint"`
	Coupled     bool      `json:"coupled"`
	Target      string    `json:"target"`
	KeptAt      time.Time `json:"kept_at"`
	Key         string    `json:"key,omitempty"`
}
