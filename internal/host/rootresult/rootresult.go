// Package rootresult holds the answers of the root helper that the wire protocol passes on. It is plain data, so the
// protocol and the control station build without the root helper and the host administration behind it.
package rootresult

import "time"

// AuthEvent is one finished login attempt over SSH. It holds these fields only, never the log line.
type AuthEvent struct {
	Time time.Time `json:"time"`
	User string    `json:"user"`
	// From is the address of the client as sshd names it.
	From string `json:"from"`
	// Fingerprint is the SHA256 or MD5 fingerprint of the key of a key login; empty for other methods.
	Fingerprint string `json:"fingerprint,omitempty"`
	Success     bool   `json:"success"`
	// Root says the login was for root or another account with UID 0.
	Root bool `json:"root"`
	// Session is the ID of the session of systemd-logind that a successful login opened and SessionStart its beginning.
	// Both are empty when the session is over or cannot be told for certain.
	Session      string    `json:"session,omitempty"`
	SessionStart time.Time `json:"session_start,omitzero"`
}

// AuthEvents is the result of auth-events, oldest first.
type AuthEvents struct {
	Events []AuthEvent `json:"events"`
	// Truncated says that more events followed; a request from the time of the last event reads on.
	Truncated bool `json:"truncated"`
}

// SSHKey is one key a user may log in with. It never carries the key itself.
type SSHKey struct {
	User        string `json:"user"`
	Fingerprint string `json:"fingerprint"`
}

// SSHKeys is the result of ssh-keys, in the order of passwd and of each file.
type SSHKeys struct {
	Keys []SSHKey `json:"keys"`
	// Unreadable names the users whose authorized_keys could not be read safely, such as one behind a link.
	Unreadable []string `json:"unreadable"`
	// Truncated says that the list ends early and is not complete.
	Truncated bool `json:"truncated"`
}

// Admin is one administrator with access to qhost whose account has not ended, and the ways in it has.
type Admin struct {
	Name string `json:"name"`
	// Password says that the account has a password that is not locked, whether SSH takes passwords or not.
	Password bool `json:"password,omitempty"`
	// Keys are the fingerprints of its SSH keys; keys that could not be read safely are left out.
	Keys []string `json:"keys,omitempty"`
}

// Admins is the result of admins, in the order of passwd.
type Admins struct {
	Admins []Admin `json:"admins"`
}

// OOMEvent is one process the kernel ended because the memory was full. It holds these fields only, never the
// log line.
type OOMEvent struct {
	Time time.Time `json:"time"`
	// Program is the name of the ended process.
	Program string `json:"program"`
	// Service is the systemd unit the process ran in, such as "demo-app.service"; empty when the kernel did not
	// name a control group or it is no unit.
	Service string `json:"service"`
}
