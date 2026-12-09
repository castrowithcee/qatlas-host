package control

import "time"

// The commands of the security watch of the host service.
const (
	// HostSecurityCommand reads the anomalies the watch found, newest first.
	HostSecurityCommand = "security.read"
	// HostSecurityKnownCommand marks a client address as a known origin of SSH logins.
	HostSecurityKnownCommand = "security.known"
)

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

// HostSecurityResult answers HostSecurityCommand.
type HostSecurityResult struct {
	Anomalies []HostAnomaly `json:"anomalies"`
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
