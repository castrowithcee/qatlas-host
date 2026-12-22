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

// StationUser is the system account of the control stations of the role read, which reach the host over SSH. Its
// keys allow only the forced command that asks the host service; it has no shell and is in no group of qhost but
// its own. The host service grants it the questions of StationQuestion and the swap of its own key,
// StationRekeyCommand, and nothing else.
const StationUser = "qhost-control"

// StationProposeUser is the system account of the control stations of the role propose, apart from StationUser in
// everything: user, group, home, key file and channel.
const StationProposeUser = "qhost-control-propose"

// The files the accounts share and those of StationUser. The home of an account, its .ssh folder and the key file
// belong to root and nobody can write them but root, so the account cannot add a key or change its own entry. They
// are readable by everybody, because sshd reads the key file as the account, which is in no group of qhost, and the
// host service reads it as qhost; the file holds public keys and ids of stations, no secret.
const (
	StationHome     = stationHomes + StationUser
	StationKeysFile = StationHome + stationKeys
	// StationProgram is the program the forced command of every station starts.
	StationProgram = "/usr/local/bin/qhost"
	// StationShell is the login shell of the accounts: a link to StationProgram that the program knows by its name.
	// sshd starts a forced command as '<shell> -c "<command>"', so an account needs a shell, and this one
	// accepts nothing but StationCommand and StationInvitationCommand.
	StationShell = "/usr/local/bin/" + StationShellName
	// StationShellName is the name that makes the program act as the login shell of the accounts.
	StationShellName = "qhost-control-shell"

	stationHomes = "/var/lib/"
	stationKeys  = "/.ssh/authorized_keys"
)

// The roles of a control station. A role follows from the account alone: the host service takes it from the user ID
// of the peer and a key file from its path. No id, line of a key file or field of a request ever grants one.
const (
	// StationRoleRead may ask the read questions of StationQuestion.
	StationRoleRead = "read"
	// StationRolePropose may also ask the questions of StationProposalQuestion, on an account of its own.
	StationRolePropose = "propose"
)

// StationAccount is the system account of one role of the control stations, with everything of it on the host.
type StationAccount struct {
	Role string
	// User is the name of the account and of its group. Nobody else belongs to the group, so the account reaches no
	// channel, file or drop folder that another group opens.
	User string
}

// StationAccounts returns the accounts of the control stations, that of the role read first.
func StationAccounts() []StationAccount {
	return []StationAccount{{StationRoleRead, StationUser}, {StationRolePropose, StationProposeUser}}
}

// StationAccountOf returns the account of role.
func StationAccountOf(role string) (StationAccount, bool) {
	for _, a := range StationAccounts() {
		if a.Role == role {
			return a, true
		}
	}
	return StationAccount{}, false
}

// StationLogin returns the account a control station logs in as on a host that gave it role; a pairing without a
// role is one of the role read.
func StationLogin(role string) string {
	if a, ok := StationAccountOf(role); ok {
		return a.User
	}
	return StationUser
}

// Home is the home of the account.
func (a StationAccount) Home() string { return stationHomes + a.User }

// KeysFile is the key file of the account below Home.
func (a StationAccount) KeysFile() string { return a.Home() + stationKeys }

// TmpfilesConf is the rule that makes the directory of Endpoint at every boot.
func (a StationAccount) TmpfilesConf() string { return "/etc/tmpfiles.d/" + a.User + ".conf" }

// Endpoint returns the channel of the host service for the account. The host service listens on it as long as its
// directory, owned by the user qhost and the group of the account and closed to others, existed when it started.
func (a StationAccount) Endpoint() localipc.ServiceEndpoint {
	return localipc.ServiceEndpoint{
		Dir: "/run/" + a.User, SocketBase: "control", ServiceUser: "qhost", Group: a.User, ErrorName: "qhost service",
	}
}

// StationCommand is the forced command of the station id, the one the key file holds and the shell accepts.
func StationCommand(id string) string { return StationProgram + " control serve " + id }

// StationInvitationCommand is the forced command of the invitation of the station id: it can only register the
// permanent key of the station.
func StationInvitationCommand(id string) string { return StationProgram + " control pair " + id }

// StationShellArgs returns the arguments of the program if args, the arguments sshd gives the login shell, are
// exactly '-c' and the StationCommand or StationInvitationCommand of a valid id. Anything else, interactive use,
// another command, further arguments or shell characters, is not accepted; the id has no character a shell would
// act on.
func StationShellArgs(args []string) ([]string, bool) {
	if len(args) != 2 || args[0] != "-c" {
		return nil, false
	}
	for _, verb := range []string{"serve", "pair"} {
		if id, ok := strings.CutPrefix(args[1], StationProgram+" control "+verb+" "); ok && ValidStationID(id) {
			return []string{"control", verb, id}, true
		}
	}
	return nil, false
}

// stationQuestions are the commands of the host service a control station may ask, in either role. Each one
// reads and answers about this host only.
var stationQuestions = []string{StatusCommand, HostUsageCommand, HostAlertsCommand, HostBackupCommand, HostUpdatesCommand}

// StationAlert is one entry of the answer a control station gets to HostAlertsCommand: when, which program and
// which service, nothing else.
type StationAlert struct {
	Time    time.Time `json:"time"`
	Program string    `json:"program"`
	Service string    `json:"service"`
}

// StationAlertsResult answers HostAlertsCommand for a control station, oldest first. It is the reduction of
// HostAlertsResult: the backup notice and every other field stay on the host.
type StationAlertsResult struct {
	OOM []StationAlert `json:"oom"`
}

// ForStation reduces r to what a control station may see.
func (r HostAlertsResult) ForStation() StationAlertsResult {
	out := StationAlertsResult{OOM: make([]StationAlert, len(r.OOM))}
	for i, e := range r.OOM {
		out.OOM[i] = StationAlert{Time: e.Time, Program: e.Program, Service: e.Service}
	}
	return out
}

// StationQuestion reports whether a control station may ask command.
func StationQuestion(command string) bool { return slices.Contains(stationQuestions, command) }

// StationQuestions returns the commands of StationQuestion.
func StationQuestions() []string { return slices.Clone(stationQuestions) }

// ValidStationID reports whether id has the form of the id of a control station, the one the action log takes.
func ValidStationID(id string) bool { return auditlog.ValidStation(id) }

// StationListCommand lists the control stations that have a line in the key file of an account, for an
// administrator; the control stations may not ask it.
const StationListCommand = "station.list"

// StationInfo is one control station of StationListResult. Fingerprint is the SHA256 fingerprint of its key,
// empty if the key has no form the host knows; the key itself never leaves the key file. LastAccess is the time
// of the newest entry of the action log that names the station, and nil when the retention holds none.
type StationInfo struct {
	ID          string     `json:"id"`
	Role        string     `json:"role"`
	Fingerprint string     `json:"fingerprint,omitempty"`
	LastAccess  *time.Time `json:"last_access,omitempty"`
	// KeepsBackupKeys says that the station keeps the keys of the backup targets of this host.
	KeepsBackupKeys bool `json:"keeps_backup_keys,omitempty"`
	// BackupKeyRecipient is the public key the host encrypts the backup keys to for this station; it tells which
	// station holds which copy and is no secret. The answer goes to administrators only.
	BackupKeyRecipient string `json:"backup_key_recipient,omitempty"`
}

// StationListResult answers StationListCommand, those of the role read first, each role in the order of its key file.
type StationListResult struct {
	Stations []StationInfo `json:"stations"`
}

// StationPairCommand registers the permanent key of the control station that the request names, in exchange for
// its invitation; only a control station account may send it, and only on behalf of the forced command of an
// invitation. Its arguments are StationPairArgs.
const StationPairCommand = "station.pair"

// StationPairArgs carries the base64 blob of the ssh-ed25519 public key of the station and the recipient it wants the
// backup keys of this host encrypted to; a station of an earlier release names none. Voucher proves that the holder of
// the token chose the key; it comes only with an invitation that allows the station actions without an approval.
type StationPairArgs struct {
	Key     string `json:"key"`
	Escrow  string `json:"escrow,omitempty"`
	Voucher string `json:"voucher,omitempty"`
}

// StationPairResult answers StationPairCommand with the id the key is registered under. Escrow says that the
// recipient was taken, which the invitation decides; it is left out otherwise, because a station of an earlier
// release refuses an answer with a field it does not know.
type StationPairResult struct {
	ID     string `json:"id"`
	Escrow bool   `json:"escrow,omitempty"`
}

// StationRekeyCommand swaps the key in the line of the control station that the request names for a new one. Only
// a control station account may send it, on behalf of the forced command of a station with a line in the key
// file, and it is the last request of its connection, since the station logs in with the new key from then on.
// Its arguments are StationRekeyArgs.
const StationRekeyCommand = "station.rekey"

// StationRekeyArgs carries the base64 blob of the new ssh-ed25519 public key of the station.
type StationRekeyArgs struct {
	Key string `json:"key"`
}

// StationRekeyResult answers StationRekeyCommand with the id of the station and the SHA256 fingerprint of the key
// its line holds now.
type StationRekeyResult struct {
	ID          string `json:"id"`
	Fingerprint string `json:"fingerprint"`
}

// The codes of a refused pairing or swap of a key.
const (
	// CodeNoInvitation: the key file holds no valid invitation of the station.
	CodeNoInvitation = "no-invitation"
	// CodeBadKey: the key is no ssh-ed25519 public key, or the key file holds it already.
	CodeBadKey = "bad-key"
	// CodeNotRekeyable: the key file holds the line of the station more than once or in a form the host does not
	// write, so the host does not swap its key by itself.
	CodeNotRekeyable = "not-rekeyable"
)

// ErrNotRekeyable is the answer of CodeNotRekeyable.
func ErrNotRekeyable() *Error {
	return NewError(CodeNotRekeyable, "this host does not swap the key of the control station by itself: its key file holds "+
		"the line of the station more than once or in another form; an administrator of the host has to change it")
}

// ErrNoInvitation is the answer of CodeNoInvitation.
func ErrNoInvitation() *Error {
	return NewError(CodeNoInvitation, "this host holds no valid invitation for the control station: it was used, "+
		"has expired or was taken back; a new token is needed")
}

// ErrBadKey is the answer of CodeBadKey.
func ErrBadKey() *Error {
	return NewError(CodeBadKey, "the key is not accepted: it must be an ssh-ed25519 public key that this host does not hold yet")
}

// CodeNotAllowed answers a control station that asks a question that its role does not have. The answer names no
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
