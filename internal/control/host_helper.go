package control

import "github.com/castrowithcee/qatlas-host/internal/host/roothelper"

// The commands that ask the root helper for what only root can read. The host service runs them over the socket of
// the helper and answers the fields of the task, never a log line or a key.
const (
	// HostAuthEventsCommand reads the login attempts over SSH since a point in time.
	HostAuthEventsCommand = "auth.events"
	// HostSSHKeysCommand reads the fingerprints of the SSH keys in the authorized_keys files of the local users.
	HostSSHKeysCommand = "ssh.keys"
	// HostOOMEventsCommand reads the processes the kernel ended because the memory was full since a point in time.
	HostOOMEventsCommand = "oom.events"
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
type HostAuthEventsResult = roothelper.AuthEvents

// HostOOMEventsArgs are the arguments of HostOOMEventsCommand, with the meaning of HostAuthEventsArgs.
type HostOOMEventsArgs = HostAuthEventsArgs

// HostOOMEventsResult answers HostOOMEventsCommand, oldest first.
type HostOOMEventsResult = roothelper.OOMEvents

// HostSSHKeysResult answers HostSSHKeysCommand.
type HostSSHKeysResult = roothelper.SSHKeys
