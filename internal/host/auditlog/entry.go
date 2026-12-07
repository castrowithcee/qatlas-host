package auditlog

import (
	"errors"
	"regexp"
	"time"
)

// EntryFormat is the format number every new entry carries as "format". Lines an earlier version wrote have no
// number and read as format 1; the chain forbids numbering them afterwards.
const EntryFormat = 1

// The two results an entry records.
const (
	ResultSuccess = "success"
	ResultFailure = "failure"
)

// Host names a change of the host: the registered action by its id, the journal entry that holds the
// details, and the journal entry an undo reverts. It never holds an argument or a command.
type Host struct {
	ActionID  string `json:"action_id"`
	JournalID string `json:"journal_id"`
	UndoOf    string `json:"undo_of,omitempty"`
	// ProposalID names the proposal of free commands whose run the entry records; it never holds a command.
	ProposalID string `json:"proposal_id,omitempty"`
}

var (
	hostActionPattern   = regexp.MustCompile(`^[a-z][a-z0-9-]*\.[a-z][a-z0-9-]*$`)
	hostJournalPattern  = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}\.[0-9]{6}Z-[0-9a-f]{6}$`)
	localPattern        = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)?$`)
	hostProposalPattern = regexp.MustCompile(`^h-[0-9a-f]{16}$`)
	stationPattern      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
)

// ValidStation reports whether id has the form of the id of a control station: 1 to 32 lowercase letters, digits
// and dashes, not starting with a dash.
func ValidStation(id string) bool { return stationPattern.MatchString(id) }

// maxHostActionLength bounds an action id.
const maxHostActionLength = 64

// Validate reports whether h has the form of an action id and journal ids. The error names the field, never
// its value.
func (h Host) Validate() error {
	switch {
	case len(h.ActionID) > maxHostActionLength || !hostActionPattern.MatchString(h.ActionID):
		return errors.New("host action id has an invalid form")
	case !hostJournalPattern.MatchString(h.JournalID):
		return errors.New("host journal id has an invalid form")
	case h.UndoOf != "" && !hostJournalPattern.MatchString(h.UndoOf):
		return errors.New("host undo id has an invalid form")
	case h.ProposalID != "" && !hostProposalPattern.MatchString(h.ProposalID):
		return errors.New("host proposal id has an invalid form")
	}
	return nil
}

// Caller is what the client said about the process behind the action, display only and never a decision. Its
// fields are those of the same name in the protocol; this package cannot import it.
type Caller struct {
	SudoUID  uint32 `json:"sudo_uid,omitempty"`
	Terminal *bool  `json:"terminal,omitempty"`
	Agent    bool   `json:"agent,omitempty"`
}

// Entry is the part of a log line that qhost owns, in the order it is written. No field ever holds an
// argument, a result payload, or a secret.
type Entry struct {
	// Format is the format number of the line; see EntryFormat.
	Format int `json:"format"`
	// ClientUID is the Unix user ID of the client that triggered the action; a pointer because 0 is root.
	ClientUID  *uint32 `json:"client_uid,omitempty"`
	Action     string  `json:"action,omitempty"`
	Result     string  `json:"result,omitempty"`
	ErrorCode  string  `json:"error_code,omitempty"`
	DurationMS int64   `json:"duration_ms,omitempty"`
	// Host is set on the entries of OperationHostChange that name a change.
	Host *Host `json:"host,omitempty"`
	// LocalAction names the local function of the class root that an entry of OperationHostLocal records.
	LocalAction string `json:"local_action,omitempty"`
	// Station is the id of the control station behind a request of the control station account. The account
	// decides what the request may do; the id is its claim and serves display and attribution only.
	Station string `json:"station,omitempty"`
	Caller
}

// Fields is what a caller supplies for one completed action; the log adds the sequence number, the time and
// the chain.
type Fields struct {
	ClientUID uint32
	// Action is one of the Operation constants.
	Action string
	// Result is ResultSuccess or ResultFailure.
	Result string
	// ErrorCode names the failure and is set exactly when Result is ResultFailure.
	ErrorCode string
	Duration  time.Duration
	// Host is required for a successful OperationHostChange and allowed for no other action.
	Host *Host
	// LocalAction is required for OperationHostLocal and allowed for no other action.
	LocalAction string
	// Station is the id of the control station behind the request; see Entry.Station.
	Station string
	Caller  Caller
}

func (f Fields) entry() Entry {
	uid := f.ClientUID
	return Entry{
		Format: EntryFormat, ClientUID: &uid, Action: f.Action, Result: f.Result, ErrorCode: f.ErrorCode,
		DurationMS: f.Duration.Milliseconds(), Host: f.Host, LocalAction: f.LocalAction, Station: f.Station, Caller: f.Caller,
	}
}

// MaxDuration is the longest duration Validate accepts for one action.
const MaxDuration = 30 * 24 * time.Hour

// errorCodePattern is the form of Entry.ErrorCode: a lowercase word with dashes.
var errorCodePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

// Validate reports whether f is something qhost could log; see Entry.Validate.
func (f Fields) Validate() error {
	if f.Duration < 0 || f.Duration > MaxDuration {
		return errors.New("duration is out of range")
	}
	return f.entry().Validate()
}

// Validate reports whether e is something qhost could log: a known action, a result with a matching error
// code, a non-negative bounded duration and a host action that fits the action. The error names the field,
// never its value.
func (e Entry) Validate() error {
	if e.Format != EntryFormat {
		return errors.New("format number is not supported")
	}
	if !knownOperations[e.Action] {
		return errors.New("action is not a known operation")
	}
	switch {
	case e.Result == ResultSuccess && e.ErrorCode != "":
		return errors.New("a successful result has no error code")
	case e.Result == ResultFailure && !errorCodePattern.MatchString(e.ErrorCode):
		return errors.New("a failed result needs an error code of lowercase words with dashes")
	case e.Result != ResultSuccess && e.Result != ResultFailure:
		return errors.New("result must be success or failure")
	}
	switch {
	case e.Host != nil && e.Action != OperationHostChange:
		return errors.New("only a host change names a host action")
	case e.Host == nil && e.Action == OperationHostChange && e.Result == ResultSuccess:
		return errors.New("a successful host change names its action")
	case e.Host != nil:
		if err := e.Host.Validate(); err != nil {
			return err
		}
	}
	return e.validateTail()
}

// validateTail checks the duration, the local action and the control station.
func (e Entry) validateTail() error {
	switch {
	case e.DurationMS < 0 || e.DurationMS > MaxDuration.Milliseconds():
		return errors.New("duration is out of range")
	case e.LocalAction != "" && e.Action != OperationHostLocal:
		return errors.New("only a local change names a local action")
	case e.LocalAction == "" && e.Action == OperationHostLocal && e.Result == ResultSuccess:
		return errors.New("a successful local change names its action")
	case e.LocalAction != "" && !localPattern.MatchString(e.LocalAction):
		return errors.New("local action has an invalid form")
	case e.Station != "" && !ValidStation(e.Station):
		return errors.New("control station id has an invalid form")
	}
	return nil
}
