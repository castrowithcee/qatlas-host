// Package roothelper is the root helper of qhost: a fixed list of tasks that need root and run without a
// person. systemd starts one helper process per connection on its socket. The helper reads one request,
// checks it against the schema of its task, runs exactly that task, writes one answer and ends. No request
// carries a path, a command or an expression, and no answer carries a log line or key material.
//
// The request is one JSON object that the client ends by closing its side for writing; the answer is one
// JSON object up to the end of the connection. Both are bounded in size.
package roothelper

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"time"
)

// DefaultSocket is the path of the helper socket that systemd listens on.
const DefaultSocket = "/run/qhost-helper.sock"

// The tasks of the helper. A new task comes only with a release.
const (
	TaskAuthEvents = "auth-events"
	TaskSSHKeys    = "ssh-keys"
	// TaskAdmins lists the administrators who can still log in, with the ways in they have.
	TaskAdmins = "admins"
	// TaskOOMEvents lists the processes the kernel ended because the memory was full.
	TaskOOMEvents = "oom-events"
	// TaskFail2banBans lists the addresses fail2ban blocks, by jail.
	TaskFail2banBans = "fail2ban-bans"
	// TaskPersistence lists what makes a program run again by itself or with the rights of root, see persistence.Scanner.
	TaskPersistence = "persistence"
	// TaskRevert is not offered on the socket: only the order of a change starts it, see Helper.Revert.
	TaskRevert = "revert"
	// TaskStationPair swaps the valid invitation of a control station for the line of its permanent key.
	TaskStationPair = "station-pair"
	// TaskStationRekey swaps the key in the line of a control station for its new one.
	TaskStationRekey = "station-rekey"
	// TaskStationSweep removes the expired invitations of the control stations.
	TaskStationSweep = "station-sweep"
)

// Limits of one run.
const (
	MaxRequestBytes  = 4 << 10
	MaxResponseBytes = 4 << 20
	// Timeout bounds one run of the helper, the reading of the request included.
	Timeout = 2 * time.Minute
)

// Codes of a refused or failed request.
const (
	CodeUnknownTask    = "unknown-task"
	CodeInvalidRequest = "invalid-request"
	CodeFailed         = "failed"
	// CodeRefused is a caller that is neither root nor an allowed user.
	CodeRefused = "refused"
	// CodeNoInvitation and CodeKeyInUse are the refusals of station-pair; see ErrNoInvitation and ErrKeyInUse.
	CodeNoInvitation = "no-invitation"
	CodeKeyInUse     = "key-in-use"
	// CodeNoStation is the refusal of station-rekey besides CodeKeyInUse; see ErrNoStation.
	CodeNoStation = "no-station"
)

// Request is one order to the helper. Args follow the schema of the task.
type Request struct {
	Task string          `json:"task"`
	Args json.RawMessage `json:"args,omitempty"`
}

// Response is the answer: either an error code or the result of the task.
type Response struct {
	Error  string          `json:"error,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
}

// Error is a request the helper refused or could not run. Code is one of the Code constants.
type Error struct{ Code string }

func (e *Error) Error() string { return "root helper: " + e.Code }

// errInvalid marks an input outside the schema of its task.
var errInvalid = errors.New("input outside the schema")

// decodeStrict decodes exactly one JSON value into v and refuses unknown fields and trailing data.
func decodeStrict(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("trailing data after the value")
	}
	return nil
}
