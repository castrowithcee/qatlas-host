package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// ActionControlInvite appends the invitation line of a single-use key to the key file of a control station account.
// Its arguments are the future id of the station, the expiry as sshd writes it (UTC, YYYYMMDDHHMMSSZ), the base64
// blob of an ed25519 public key, the role, which may be left out and is read then, and behind a role InviteKeepKeys,
// without which the station keeps no backup keys, and InviteOwnServer, without which it needs an approval for every
// change. The caller makes the key pair
// and keeps the private part; it never reaches this action, the journal or the log. The line has the form
// stationkeys.Invitation writes; this package may not import it, so a test of the command line holds both to each
// other.
const ActionControlInvite = "control.invite"

// stepStationInvite appends the invitation line Argv[1:] to the key file, the way stepStationRemove rewrites it.
const stepStationInvite = "station-invite"

// MaxInviteLifetime is the longest an invitation may stay valid.
const MaxInviteLifetime = 24 * time.Hour

const inviteExpiryLayout = "20060102150405Z"

var inviteExpiryPattern = regexp.MustCompile(`^[0-9]{14}Z$`)

// inviteNow is the clock of the checks; tests replace it.
var inviteNow = time.Now

// InviteLine returns the invitation line of the arguments of the action, without a newline.
func InviteLine(id, expiry, blob, role string, keepKeys bool) string {
	return `restrict,expiry-time="` + expiry + `",command="/usr/local/bin/qhost control pair ` + id + `" ssh-ed25519 ` + blob + " " + StationComment(role, escrowOf(keepKeys))
}

// hasStationID reports whether a line of content already belongs to the id: a station or an invitation.
func hasStationID(content []byte, id string) bool {
	pair := `",command="/usr/local/bin/qhost control pair ` + id + `" `
	for _, line := range strings.Split(string(content), "\n") {
		if strings.HasPrefix(line, StationLinePrefix(id)) ||
			(strings.HasPrefix(line, `restrict,expiry-time="`) && strings.Contains(line, pair)) {
			return true
		}
	}
	return false
}

// inviteArgs are the arguments of the action; groups is empty for a station that needs an approval for every change.
type inviteArgs struct {
	id, stamp, blob, role string
	expires               time.Time
	keepKeys              bool
	host                  string
	groups                []string
}

func parseInviteArgs(args []string) (inviteArgs, error) {
	if len(args) < 3 || !stationIDPattern.MatchString(args[0]) {
		return inviteArgs{}, Argf("%s needs the id of the station (1 to 32 lowercase letters, digits and dashes), the expiry and an ed25519 public key, and may name the role", ActionControlInvite)
	}
	a := inviteArgs{id: args[0], stamp: args[1], blob: args[2], role: StationRoleRead}
	rest := args[3:]
	if len(rest) > 0 {
		a.role, rest = rest[0], rest[1:]
	}
	if !slices.Contains(stationRoles, a.role) {
		return inviteArgs{}, Argf("the role of a control station is %s", strings.Join(stationRoles, " or "))
	}
	if len(rest) > 0 && rest[0] == InviteKeepKeys {
		a.keepKeys, rest = true, rest[1:]
	}
	var err error
	if len(rest) > 0 {
		if rest[0] != InviteOwnServer {
			return inviteArgs{}, Argf("behind the role can only stand %s and then %s", InviteKeepKeys, InviteOwnServer)
		}
		if a.host, a.groups, err = parseOwnServer(a.role, rest[1:]); err != nil {
			return inviteArgs{}, err
		}
	}
	if !inviteExpiryPattern.MatchString(a.stamp) {
		return inviteArgs{}, Argf("the expiry is UTC in the form YYYYMMDDHHMMSSZ")
	}
	if a.expires, err = time.Parse(inviteExpiryLayout, a.stamp); err != nil {
		return inviteArgs{}, Argf("the expiry is not a valid time")
	}
	if !validEd25519(a.blob) {
		return inviteArgs{}, Argf("the key is no ssh-ed25519 public key in base64")
	}
	return a, nil
}

func (a inviteArgs) line() string { return InviteLine(a.id, a.stamp, a.blob, a.role, a.keepKeys) }

func (a inviteArgs) sentence() string {
	return fmt.Sprintf("Invite the control station %s: one line with a single-use SSH key is added to the key file %s. "+
		"The key works until %s UTC at the latest, can only register the permanent key of the station (%s role, "+
		"no shell, no other command) and is not a control station for the host service, so it answers no question. %s"+
		"Other lines of the file stay as they are. %sThe private part of the key is in the token you are shown once; "+
		"the journal keeps the previous file, so that undo takes the invitation back while the file is unchanged since.",
		a.id, stationKeysFiles[a.role], a.expires.Format("2006-01-02 15:04:05"), a.role, keepKeysSentence(a.keepKeys), a.permissionsSentence())
}

func planStationInvite(args []string, _ []byte) (Plan, error) {
	a, err := parseInviteArgs(args)
	if err != nil {
		return Plan{}, err
	}
	path := stationKeysFiles[a.role]
	if err := checkFilePath(path); err != nil {
		return Plan{}, err
	}
	var state fileState
	var want string
	return Plan{
		Sentence: a.sentence(),
		Commands: []Command{{Argv: inviteArgv(a.role, a.keepKeys, a.id, a.stamp, a.blob), Builtin: true}, a.permissionsStep()},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			st, err := captureFile(path)
			if err != nil {
				return nil, err
			}
			other, err := otherStationKeys(a.role)
			if err != nil {
				return nil, err
			}
			if err := checkInvitable(st, other, a.id, a.blob, a.expires); err != nil {
				return nil, err
			}
			// What a file that cannot be read says about the id would count again once somebody repairs the file.
			if _, err := readPermissions(); err != nil {
				return nil, err
			}
			if err := checkCouplings(a.id); err != nil {
				return nil, err
			}
			content := appendLine(st.Content, a.line())
			st.writes(ctx, content)
			state, want = st, sha256Hex(content)
			return json.Marshal(st)
		},
		Seal: func(context.Context) (json.RawMessage, error) {
			after, err := resultOf(path)
			if err != nil {
				return nil, err
			}
			state.After = &after
			return json.Marshal(state)
		},
		Check: func(context.Context) error {
			if err := checkStationRewritten(state, want); err != nil {
				return err
			}
			return a.checkPermissions()
		},
	}, nil
}

// inverseStationInvite takes the invitation back with the permissions that came with it.
func inverseStationInvite(prev json.RawMessage) (Plan, error) {
	plan, err := inverseFileWrite(prev)
	plan.Commands = append(plan.Commands, Command{Argv: []string{stepPermissionsPrune}, Builtin: true})
	return plan, err
}

// checkInvitable refuses an invitation that could not work or whose id or key the key file st or other, those of the
// other roles, holds already.
func checkInvitable(st fileState, other []byte, id, blob string, expiry time.Time) error {
	now := inviteNow()
	switch {
	case !st.Existed:
		return Refusef("the key file of the control station account is missing; the account is not set up, run 'sudo qhost update migrate'")
	case !expiry.After(now) || expiry.After(now.Add(MaxInviteLifetime+time.Minute)):
		return Refusef("the invitation must end within the next 24 hours")
	case hasStationID(st.Content, id) || hasStationID(other, id):
		return Refusef("the id %s is already a control station or has an invitation; choose another id", id)
	case holdsKey(st.Content, blob) || holdsKey(other, blob):
		return Refusef("a key file of the control stations holds the key already; invite with a new key")
	}
	return nil
}

// appendLine adds line and a newline to content, after a newline if the last line has none.
func appendLine(content []byte, line string) []byte {
	out := append([]byte(nil), content...)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	return append(out, line+"\n"...)
}

func runStationInvite(id, expiry, blob, role string, keepKeys bool, ops fileOps) error {
	if _, err := parseInviteArgs([]string{id, expiry, blob, role}); err != nil {
		return err
	}
	other, err := otherStationKeys(role)
	if err != nil {
		return err
	}
	if err := renewCoupling(id); err != nil {
		return err
	}
	return rewriteStationKeys(ops, role, func(old []byte) ([]byte, error) {
		if hasStationID(old, id) || hasStationID(other, id) {
			return nil, errors.New("the id is already a control station or has an invitation")
		}
		if holdsKey(old, blob) || holdsKey(other, blob) {
			return nil, ErrKeyInUse
		}
		return appendLine(old, InviteLine(id, expiry, blob, role, keepKeys)), nil
	})
}
