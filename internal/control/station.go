package control

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
)

// StationUser is the system account of the control stations, which reach the host over SSH. Its keys allow only
// the forced command that asks the host service; it has no shell and is in no group of qhost but its own,
// StationGroup. The host service tells a request of this account by its user ID alone and grants it the
// questions of StationQuestion and nothing else.
const StationUser = "qhost-control"

// StationGroup is the own group of StationUser and the group of StationEndpoint. Nobody else belongs to it, so
// the account reaches no channel, file or drop folder that the group qhost opens.
const StationGroup = "qhost-control"

// StationEndpoint returns the channel of the host service for StationUser. The host service listens on it as
// long as its directory, owned by the user qhost and StationGroup and closed to others, existed when it started.
func StationEndpoint() localipc.ServiceEndpoint {
	return localipc.ServiceEndpoint{
		Dir: "/run/qhost-control", SocketBase: "control", ServiceUser: "qhost", Group: StationGroup, ErrorName: "qhost service",
	}
}

// stationQuestions are the commands of the host service a control station of the role read may ask. Each one
// reads and answers about this host only.
var stationQuestions = []string{StatusCommand, HostUsageCommand}

// StationQuestion reports whether a control station may ask command.
func StationQuestion(command string) bool { return slices.Contains(stationQuestions, command) }

// StationQuestions returns the commands of StationQuestion.
func StationQuestions() []string { return slices.Clone(stationQuestions) }

// ValidStationID reports whether id has the form of the id of a control station, the one the action log takes.
func ValidStationID(id string) bool { return auditlog.ValidStation(id) }

// CodeNotAllowed answers a control station that asks a question outside StationQuestion. The answer names no
// other question, station or host.
const CodeNotAllowed = "not-allowed"

// ErrNotAllowed is the answer of CodeNotAllowed.
func ErrNotAllowed() *Error {
	return NewError(CodeNotAllowed, "a control station may not ask this question")
}

// DecodeStrict decodes the request raw of a control station into v and fails on an unknown field or anything
// after the value.
func DecodeStrict(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("data after the request")
	}
	return nil
}
