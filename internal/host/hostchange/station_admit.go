package hostchange

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

// ActionControlAdmit gives another device of a coupled control station access: it appends the line of a new station with a
// permanent key. Its arguments are the id of the new station, its role, the base64 blob of its ed25519 public key, the id
// of the station of the role propose that asks for it, and optionally the recipient the backup keys of this host are
// encrypted to for the new station, which only a station that keeps them itself can ask for. No permission comes along.
const ActionControlAdmit = "control.admit"

// stepStationAdmit appends the station line of the arguments of the action to the key file of its role, the way
// stepStationRemove rewrites it, after it checked everything again.
const stepStationAdmit = "station-admit"

// Admission are the arguments of ActionControlAdmit.
type Admission struct {
	ID, Role, Key, By string
	// Recipient is empty for a station that keeps no backup keys.
	Recipient string
}

// Args returns the arguments of ActionControlAdmit.
func (a Admission) Args() []string {
	args := []string{a.ID, a.Role, a.Key, a.By}
	if a.Recipient != "" {
		args = append(args, a.Recipient)
	}
	return args
}

// Fingerprint is the SHA256 fingerprint of the key as the new device shows it.
func (a Admission) Fingerprint() string {
	raw, err := base64.StdEncoding.DecodeString(a.Key)
	if err != nil {
		return ""
	}
	pub, err := ssh.ParsePublicKey(raw)
	if err != nil {
		return ""
	}
	return ssh.FingerprintSHA256(pub)
}

// ParseAdmission checks the arguments of ActionControlAdmit without a look at the host.
func ParseAdmission(args []string) (Admission, error) {
	if len(args) < 4 || len(args) > 5 || !stationIDPattern.MatchString(args[0]) || !stationIDPattern.MatchString(args[3]) || args[0] == args[3] {
		return Admission{}, Argf("%s needs the id of the new control station (1 to 32 lowercase letters, digits and dashes), its role, its "+
			"ed25519 public key and the id of the other station that asks for it, and may name a recipient of the backup keys", ActionControlAdmit)
	}
	a := Admission{ID: args[0], Role: args[1], Key: args[2], By: args[3]}
	if !slices.Contains(stationRoles, a.Role) {
		return Admission{}, Argf("the role of a control station is %s", strings.Join(stationRoles, " or "))
	}
	if !validEd25519(a.Key) {
		return Admission{}, Argf("the key is no ssh-ed25519 public key in base64")
	}
	if len(args) == 5 {
		if a.Recipient = args[4]; !keyescrow.ValidRecipient(a.Recipient) {
			return Admission{}, Argf("the recipient of the backup keys is no age X25519 recipient")
		}
	}
	return a, nil
}

func (a Admission) line() string { return stationLineOf(a.ID, a.Key, a.Role, a.Recipient) }

func (a Admission) sentence() string {
	right := "may read the state of this host"
	if a.Role == StationRolePropose {
		right = "may read the state of this host and propose changes"
	}
	keep := "It keeps no backup keys of this host. "
	if a.Recipient != "" {
		keep = keepKeysSentence(true) + "Its keys are encrypted to " + a.Recipient + ". "
	}
	return fmt.Sprintf("Give another device access to this host, which the control station %s asks for. WARNING: whoever holds the "+
		"key of the device gets in, so compare the fingerprint with the one the new device shows itself. The new control station %s "+
		"with the SSH key %s gets the role %s and %s; one line is added to the key file %s. %sIt has no permission to run actions "+
		"without an approval, whatever %s may do, and it stays when %s is removed.",
		a.By, a.ID, a.Fingerprint(), a.Role, right, stationKeysFiles[a.Role], keep, a.By, a.By)
}

func planStationAdmit(args []string, _ []byte) (Plan, error) {
	a, err := ParseAdmission(args)
	if err != nil {
		return Plan{}, err
	}
	path := stationKeysFiles[a.Role]
	if err := checkFilePath(path); err != nil {
		return Plan{}, err
	}
	var state fileState
	var want string
	return Plan{
		Sentence: a.sentence(),
		Commands: []Command{{Argv: append([]string{stepStationAdmit}, a.Args()...), Builtin: true}, clearPermissions(a.ID)},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			st, err := captureFileOrMissingFolder(path)
			if err != nil {
				return nil, err
			}
			if !st.Existed {
				return nil, Refusef("the key file of the control station account is missing; the account is not set up, run 'sudo qhost update migrate'")
			}
			if err := a.check(); err != nil {
				return nil, err
			}
			// What a file that cannot be read says about the id would count again once somebody repairs the file.
			if _, err := readPermissions(); err != nil {
				return nil, err
			}
			if err := checkCouplings(a.ID); err != nil {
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
			return inviteArgs{id: a.ID}.checkPermissions()
		},
	}, nil
}

// check refuses the admission unless the station that asks for it is coupled with the role propose now and neither the id
// nor the key belongs to a station or an invitation of any role.
func (a Admission) check() error {
	for _, role := range stationRoles {
		st, err := readStationKeys(role)
		if err != nil {
			return err
		}
		switch {
		case hasStationID(st.Content, a.ID):
			return Refusef("the id %s is already a control station or has an invitation; propose the device with another name", a.ID)
		case holdsKey(st.Content, a.Key):
			return Refusef("a key file of the control stations holds the key %s already", a.Fingerprint())
		}
	}
	recipient, err := proposingStation(a.By)
	if err != nil {
		return err
	}
	if a.Recipient != "" && recipient == "" {
		return Refusef("the control station %s keeps no backup keys of this host, so it cannot ask for a device that does", a.By)
	}
	return nil
}

// readStationKeys reads the key file of the role and refuses one that others than root can change.
func readStationKeys(role string) (fileState, error) {
	path := stationKeysFiles[role]
	st, err := captureFileOrMissingFolder(path)
	if err == nil && st.Existed && (st.Meta.UID != stationKeysOwner || st.Meta.Mode&0o022 != 0) {
		err = Refusef("the key file %s of the control stations can be changed by others than root, so nothing is done because "+
			"of a station in it; give it to root and take the write permission from everybody else", path)
	}
	return st, err
}

// proposingStation refuses unless the control station id is coupled with the role propose now, and returns the recipient
// of the backup keys it keeps, empty when it keeps none.
func proposingStation(id string) (recipient string, err error) {
	st, err := readStationKeys(StationRolePropose)
	if err != nil {
		return "", err
	}
	var asking []string
	for _, line := range strings.Split(string(st.Content), "\n") {
		if strings.HasPrefix(line, StationLinePrefix(id)) {
			asking = append(asking, line)
		}
	}
	if len(asking) != 1 {
		return "", Refusef("the control station %s that proposes this is not coupled with the role %s any more; nothing is changed", id, StationRolePropose)
	}
	_, _, recipient, problem := parseStationLine(asking[0], StationRolePropose)
	if problem != "" {
		return "", Refusef("the line of the control station %s in the key file is not usable: %s", id, problem)
	}
	return recipient, nil
}

// RequireProposingStation refuses unless the control station id is coupled with the role propose now. It needs root.
func RequireProposingStation(id string) error {
	_, err := proposingStation(id)
	return err
}

func runStationAdmit(args []string, ops fileOps) error {
	a, err := ParseAdmission(args)
	if err != nil {
		return err
	}
	if err := a.check(); err != nil {
		return err
	}
	if err := renewCoupling(a.ID); err != nil {
		return err
	}
	return rewriteStationKeys(ops, a.Role, func(old []byte) ([]byte, error) {
		// Again on the very content that is replaced; the file may have changed since the check.
		if hasStationID(old, a.ID) {
			return nil, errors.New("the id is already a control station or has an invitation")
		}
		if holdsKey(old, a.Key) {
			return nil, ErrKeyInUse
		}
		return appendLine(old, a.line()), nil
	})
}
