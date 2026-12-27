// Package breakinrun answers a suspicion of a break-in after a login without a person: it ends the session of that login and
// blocks its address for a while. systemd starts it as root for each connection of its socket, apart from the root helper,
// and it ends once its one order is done.
//
// It trusts nothing it is told. The host service only names the login of a suspicion. That there was such a login, what
// failed or was banned before it, its session, the setting and the limits are read again here, from the journal of the
// system, the blocking tools and files root alone writes. An order carries neither a time nor a command.
package breakinrun

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"time"
)

const (
	// DefaultSocket is where systemd listens for the reaction.
	DefaultSocket = "/run/qhost-break-in-reaction.sock"
	// DefaultDir holds which logins were answered. It lies beside the journal of the host changes, out of reach of every
	// service.
	DefaultDir = "/var/lib/qhost-host/break-in-reactions"

	// maxAge is how old the login may be. The watch looks every minute and one look can take a few; later the ID of the
	// session and the address may belong to somebody else.
	maxAge = 10 * time.Minute

	maxRequest  = 4 << 10
	maxResponse = 4 << 10
	// ReadTimeout bounds the reading of the order, RunTimeout the whole run. The unit ends the process a little later.
	ReadTimeout = 10 * time.Second
	RunTimeout  = 5 * time.Minute
	// lockWait is how long a run waits for another change of the host.
	lockWait = time.Minute
	// blockTimeout keeps a blocking tool that hangs from taking the time the end of the session needs.
	blockTimeout = 2 * time.Minute
)

// The reasons nothing was done.
const (
	CodeInvalid     = "invalid"
	CodeUnavailable = "unavailable"
	CodeOff         = "off"
	// CodeOwnAddress is an address of this host itself: whatever runs on the host can fail logins from there, so they
	// prove nothing.
	CodeOwnAddress = "own-address"
	CodeKnown      = "known"
	// CodeNotConfirmed is a suspicion that the logs and tools of the host do not show, CodeTooOld one of a login too long ago.
	CodeNotConfirmed = "not-confirmed"
	CodeTooOld       = "too-old"
	CodeRepeated     = "repeated"
	CodeLimit        = "limit"
	CodeBusy         = "busy"
)

// Order names the login of a suspicion by its account, address and second. Session only tells two logins of one second
// apart.
type Order struct {
	User    string `json:"user"`
	Address string `json:"address"`
	Time    int64  `json:"time"`
	Session string `json:"session,omitempty"`
}

// The states of a step.
const (
	StateDone = "done"
	// StateNothing is a step without need: the address is blocked for long enough already or the session is over.
	StateNothing = "nothing"
	StateFailed  = "failed"
	// StateNoSession is a login whose session is over or cannot be told for certain.
	StateNoSession = "no-session"
)

// Step is how one of the two changes went. JournalID is its entry in the journal of the host changes, empty without one.
type Step struct {
	State     string `json:"state"`
	JournalID string `json:"journal_id,omitempty"`
}

// Outcome is what a reaction did. Seconds is the time the address is blocked for and Until the end of a block that was made.
type Outcome struct {
	Block   Step      `json:"block"`
	Session Step      `json:"session"`
	Until   time.Time `json:"until,omitzero"`
	Seconds int64     `json:"seconds,omitempty"`
	// SessionArgs are the arguments of the change that ended the session, as a proposal of it has them.
	SessionArgs []string `json:"session_args,omitempty"`
}

type response struct {
	Outcome *Outcome `json:"outcome,omitempty"`
	Error   string   `json:"error,omitempty"`
}

// Error is a refusal by one of the codes: nothing was changed.
type Error struct{ Code string }

func (e *Error) Error() string { return "reaction to a suspicion: " + e.Code }

// decodeStrict decodes exactly one JSON value and refuses unknown fields.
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
