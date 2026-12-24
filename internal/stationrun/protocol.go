// Package stationrun runs the signed orders of control stations. systemd starts it as root for each connection of its
// socket, apart from the root helper, and it ends once its one request is done. It trusts nothing it is told: the host
// service hands an order over, and only the signature in it, checked against files root alone writes, can make it run.
// A run stays inside the fixed actions of the groups of internal/stationperms and never runs a command of a caller. The
// number of an order is on disk before its action starts, so an order runs once at most.
package stationrun

import (
	"encoding/json"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationrecords"
)

// DefaultDir holds the records of the orders. It lies beside the journal of the host changes, out of reach of every
// service.
const DefaultDir = "/var/lib/qhost-host/station-orders"

const (
	// DefaultSocket is where systemd listens for the runner without network, which also answers every question.
	DefaultSocket = "/run/qhost-station-runner.sock"
	// DefaultNetSocket is that of the runner with network, which only runs the orders that need one.
	DefaultNetSocket = "/run/qhost-station-runner-net.sock"
)

// The tasks of a request.
const (
	// TaskRun checks and runs Order, which must be of Station. It answers a State once the number is on disk, before the
	// action starts, and the run goes on without the connection.
	TaskRun = "run"
	// TaskState answers the State of the order Number of Station.
	TaskState = "state"
	// TaskList answers the latest orders of Station that are still kept.
	TaskList = "list"
	// TaskOpen answers the Outcomes the host service has not told yet, with the orders that still run.
	TaskOpen = "open"
	// TaskLogged and TaskReported mark the outcomes of Numbers as written to the action log and as told to the channels.
	TaskLogged   = "logged"
	TaskReported = "reported"
)

// The states of an order.
const (
	stateDone    = control.StationOrderDone
	stateFailed  = control.StationOrderFailed
	stateUnclear = control.StationOrderUnclear
)

const (
	// maxRequest bounds a request: a signed order in base64 or the numbers of maxOpen outcomes, with the frame around it.
	maxRequest = 2 * stationorder.MaxSize
	// maxProfileRequest bounds the one request with a profile in base64 beside its order.
	maxProfileRequest = maxRequest + (profile.MaxBytes+2)/3*4
	// maxResponse bounds an answer.
	maxResponse = 1 << 20
	// maxOpen bounds the outcomes of one answer; the oldest go first, so the rest follows once they are told.
	maxOpen = 50

	// AnswerTimeout bounds a request until its answer. It is above the wait for another change of the host.
	AnswerTimeout = 25 * time.Second
	// lockWait is how long a run waits for another change of the host before it gives up without running anything.
	lockWait = 10 * time.Second
	// RunTimeout bounds a whole run; the unit ends the process a little later.
	RunTimeout = 10 * time.Minute
	// NetRunTimeout is RunTimeout for the runner with network. It ends only a run that hangs, because a package run that
	// is broken off leaves the host half updated.
	NetRunTimeout = 6 * time.Hour
)

type request struct {
	Task  string `json:"task"`
	Order []byte `json:"order,omitempty"`
	// Profile is the text an order for a profile names by its checksum. No other order and no other task has one.
	Profile []byte   `json:"profile,omitempty"`
	Station string   `json:"station,omitempty"`
	Number  string   `json:"number,omitempty"`
	Numbers []string `json:"numbers,omitempty"`
}

// limit bounds the encoded request.
func (r request) limit() int {
	if len(r.Profile) > 0 {
		return maxProfileRequest
	}
	return maxRequest
}

type response struct {
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// State is how an order stands, in the fixed words of a control station.
type State = control.StationOrderResult

// ProfileRun and ProfileStep are what an order for a profile did, for the host service.
type (
	ProfileRun  = stationrecords.ProfileRun
	ProfileStep = stationrecords.ProfileStep
)

// Outcome is an order the host service has not told yet. Its texts come from the order, which an allowed station signed.
type Outcome struct {
	Number  string    `json:"number"`
	Station string    `json:"station"`
	Action  string    `json:"action"`
	Args    []string  `json:"args"`
	State   string    `json:"state"`
	Started time.Time `json:"started"`
	Ended   time.Time `json:"ended,omitzero"`
	// JournalID and Result are those of the journal of the host changes, empty when the run left none.
	JournalID string `json:"journal_id,omitempty"`
	Result    string `json:"result,omitempty"`
	// Reason is one of the control.OrderReason words, empty where there is none.
	Reason string `json:"reason,omitempty"`
	// Profile is the run of an order for a profile, nil while the profile is not assigned.
	Profile *ProfileRun `json:"profile,omitempty"`
	Logged  bool        `json:"logged,omitempty"`
}

type outcomes struct {
	Outcomes []Outcome `json:"outcomes"`
}

// Error is a refusal of the runner by one of the control.CodeOrder codes: nothing was run.
type Error struct{ Code string }

func (e *Error) Error() string { return "station runner: " + e.Code }
