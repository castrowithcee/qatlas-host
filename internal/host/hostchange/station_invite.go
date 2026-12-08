package hostchange

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// ActionControlInvite appends the invitation line of a single-use key to the key file of the control station
// account. Its arguments are the future id of the station, the expiry as sshd writes it (UTC, YYYYMMDDHHMMSSZ)
// and the base64 blob of an ed25519 public key. The caller makes the key pair and keeps the private part; it
// never reaches this action, the journal or the log. The line has the form stationkeys.Invitation writes; this
// package may not import it, so a test of the command line holds both to each other.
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
func InviteLine(id, expiry, blob string) string {
	return `restrict,expiry-time="` + expiry + `",command="/usr/local/bin/qhost control pair ` + id + `" ssh-ed25519 ` + blob + " role=read"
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

func parseInviteArgs(args []string) (expiry time.Time, err error) {
	if len(args) != 3 || !stationIDPattern.MatchString(args[0]) {
		return time.Time{}, Argf("%s needs the id of the station (1 to 32 lowercase letters, digits and dashes), the expiry and an ed25519 public key", ActionControlInvite)
	}
	if !inviteExpiryPattern.MatchString(args[1]) {
		return time.Time{}, Argf("the expiry is UTC in the form YYYYMMDDHHMMSSZ")
	}
	if expiry, err = time.Parse(inviteExpiryLayout, args[1]); err != nil {
		return time.Time{}, Argf("the expiry is not a valid time")
	}
	blob, err := base64.StdEncoding.DecodeString(args[2])
	if err != nil {
		return time.Time{}, Argf("the key is not base64")
	}
	if pub, err := ssh.ParsePublicKey(blob); err != nil || pub.Type() != ssh.KeyAlgoED25519 {
		return time.Time{}, Argf("the key is no ssh-ed25519 public key")
	}
	return expiry, nil
}

func planStationInvite(args []string, _ []byte) (Plan, error) {
	expiry, err := parseInviteArgs(args)
	if err != nil {
		return Plan{}, err
	}
	id, path := args[0], stationKeysFile
	if err := checkFilePath(path); err != nil {
		return Plan{}, err
	}
	var state fileState
	var want string
	return Plan{
		Sentence: fmt.Sprintf("Invite the control station %s: one line with a single-use SSH key is added to the key file %s. "+
			"The key works until %s UTC at the latest, can only register the permanent key of the station (read role, "+
			"no shell, no other command) and is not a control station for the host service, so it answers no question. "+
			"Other lines of the file stay as they are. The private part of the key is in the token you are shown once; "+
			"the journal keeps the previous file, so that undo takes the invitation back while the file is unchanged since.",
			id, path, expiry.Format("2006-01-02 15:04:05")),
		Commands: []Command{{Argv: []string{stepStationInvite, args[0], args[1], args[2]}, Builtin: true}},
		Capture: func(context.Context) (json.RawMessage, error) {
			st, err := captureFile(path)
			if err != nil {
				return nil, err
			}
			if err := checkInvitable(st, id, expiry); err != nil {
				return nil, err
			}
			state, want = st, sha256Hex(appendLine(st.Content, InviteLine(id, args[1], args[2])))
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
		Check: func(context.Context) error { return checkStationRewritten(state, want) },
	}, nil
}

func checkInvitable(st fileState, id string, expiry time.Time) error {
	now := inviteNow()
	switch {
	case !st.Existed:
		return Refusef("the key file of the control station account is missing; the account is not set up, run 'sudo qhost update migrate'")
	case !expiry.After(now) || expiry.After(now.Add(MaxInviteLifetime+time.Minute)):
		return Refusef("the invitation must end within the next 24 hours")
	case hasStationID(st.Content, id):
		return Refusef("the id %s is already a control station or has an invitation; choose another id", id)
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

func runStationInvite(id, expiry, blob string, ops fileOps) error {
	if _, err := parseInviteArgs([]string{id, expiry, blob}); err != nil {
		return err
	}
	return rewriteStationKeys(ops, func(old []byte) ([]byte, error) {
		if hasStationID(old, id) {
			return nil, errors.New("the id is already a control station or has an invitation")
		}
		return appendLine(old, InviteLine(id, expiry, blob)), nil
	})
}
