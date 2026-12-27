package control

import "time"

// The commands of the security watch of the host service.
const (
	// HostSecurityCommand reads the anomalies the watch found, newest first.
	HostSecurityCommand = "security.read"
	// HostSecurityKnownCommand marks a client address as a known origin of SSH logins.
	HostSecurityKnownCommand = "security.known"
	// HostSecurityClearCommand clears a suspicion of a break-in with the reason of an administrator.
	HostSecurityClearCommand = "security.clear"
)

// HostSecurityMaxReasonChars is the longest reason HostSecurityClearCommand takes.
const HostSecurityMaxReasonChars = 500

// The most anomalies HostSecurityCommand answers, and how many it answers without a limit.
const (
	HostSecurityMaxLimit     = 1000
	HostSecurityDefaultLimit = 200
)

// HostSecurityArgs are the arguments of HostSecurityCommand.
type HostSecurityArgs struct {
	Limit int `json:"limit,omitempty"`
}

// HostAnomaly is one anomaly. Kind is a notification event of the security watch, such as login-new-origin. Detail
// is the key fingerprint of ssh-key-added and the protocol and port of port-opened, Count the attempts of
// login-failures. Known says that the address of a login-new-origin is known now.
type HostAnomaly struct {
	ID      int64     `json:"id"`
	Time    time.Time `json:"time"`
	Kind    string    `json:"kind"`
	User    string    `json:"user,omitempty"`
	Address string    `json:"address,omitempty"`
	Detail  string    `json:"detail,omitempty"`
	Count   int       `json:"count,omitempty"`
	Known   bool      `json:"known,omitempty"`
}

// HostSuspicion is one open suspicion of a break-in: a successful login that followed many failed ones or a ban of
// its address. Reason says which.
type HostSuspicion struct {
	ID       int64     `json:"id"`
	Time     time.Time `json:"time"`
	User     string    `json:"user"`
	Address  string    `json:"address"`
	Failures int       `json:"failures,omitempty"`
	BannedBy string    `json:"banned_by,omitempty"`
	Reason   string    `json:"reason"`
}

// HostSecurityResult answers HostSecurityCommand. Suspicions lists all open ones, newest first, whatever the limit.
type HostSecurityResult struct {
	Suspicions []HostSuspicion `json:"suspicions,omitempty"`
	Anomalies  []HostAnomaly   `json:"anomalies"`
}

// HostSecurityClearArgs are the arguments of HostSecurityClearCommand: the ID of an open suspicion and why it is
// resolved, one line of printable text that must not be empty.
type HostSecurityClearArgs struct {
	ID     int64  `json:"id"`
	Reason string `json:"reason"`
}

// HostSecurityClearResult answers HostSecurityClearCommand.
type HostSecurityClearResult struct {
	ID int64 `json:"id"`
}

// HostSecurityKnownArgs are the arguments of HostSecurityKnownCommand: a client address as sshd names it.
type HostSecurityKnownArgs struct {
	Address string `json:"address"`
}

// HostSecurityKnownResult answers HostSecurityKnownCommand; Changed is false for an address that was known already.
type HostSecurityKnownResult struct {
	Address string `json:"address"`
	Changed bool   `json:"changed"`
}
