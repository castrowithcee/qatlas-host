package control

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"time"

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

// The files of the account on the host. The home, its .ssh folder and the key file belong to root and nobody can
// write them but root, so the account cannot add a key or change its own entry. They are readable by everybody,
// because sshd reads the key file as the account, which is in no group of qhost, and the host service reads it as
// qhost; the file holds public keys and ids of stations, no secret.
const (
	StationHome     = "/var/lib/qhost-control"
	StationKeysFile = StationHome + "/.ssh/authorized_keys"
	// StationProgram is the program the forced command of every station starts.
	StationProgram = "/usr/local/bin/qhost"
	// StationShell is the login shell of the account: a link to StationProgram that the program knows by its name.
	// sshd starts a forced command as '<shell> -c "<command>"', so the account needs a shell, and this one
	// accepts nothing but StationCommand.
	StationShell = "/usr/local/bin/" + StationShellName
	// StationShellName is the name that makes the program act as the login shell of the account.
	StationShellName = "qhost-control-shell"
	// StationTmpfilesConf is the rule that makes the directory of StationEndpoint at every boot.
	StationTmpfilesConf = "/etc/tmpfiles.d/qhost-control.conf"
)

const stationServe = " control serve "

// StationCommand is the forced command of the station id, the one the key file holds and the shell accepts.
func StationCommand(id string) string { return StationProgram + stationServe + id }

// StationShellID returns the id of the station if args, the arguments sshd gives the login shell, are exactly
// '-c' and the StationCommand of a valid id. Anything else, interactive use, another command, further arguments or
// shell characters, is not accepted; the id has no character a shell would act on.
func StationShellID(args []string) (string, bool) {
	if len(args) != 2 || args[0] != "-c" {
		return "", false
	}
	id, ok := strings.CutPrefix(args[1], StationProgram+stationServe)
	return id, ok && ValidStationID(id)
}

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

// StationListCommand lists the control stations that have a line in the key file of StationUser, for an
// administrator; the control stations may not ask it.
const StationListCommand = "station.list"

// StationRoleRead is the only role of a control station: it may ask the read questions of StationQuestion.
const StationRoleRead = "read"

// StationInfo is one control station of StationListResult. Fingerprint is the SHA256 fingerprint of its key,
// empty if the key has no form the host knows; the key itself never leaves the key file. LastAccess is the time
// of the newest entry of the action log that names the station, and nil when the retention holds none.
type StationInfo struct {
	ID          string     `json:"id"`
	Role        string     `json:"role"`
	Fingerprint string     `json:"fingerprint,omitempty"`
	LastAccess  *time.Time `json:"last_access,omitempty"`
}

// StationListResult answers StationListCommand in the order of the key file.
type StationListResult struct {
	Stations []StationInfo `json:"stations"`
}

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
