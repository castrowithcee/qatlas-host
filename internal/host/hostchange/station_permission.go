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

	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

const (
	// ActionPermissionAdd lets a control station of the role propose run the actions of one group without an approval.
	// Its arguments are the id of the station, the group, the SHA256 fingerprint of its key as the station itself shows it,
	// and optionally the last day (YYYY-MM-DD, UTC).
	ActionPermissionAdd = "control.permission-add"
	// ActionPermissionRemove takes that back. Its arguments are the id of the station and the group.
	ActionPermissionRemove = "control.permission-remove"
)

// The steps rewrite the file of the permissions in one piece through a new file, for the station Argv[1].
const (
	// stepPermissionAdd gives the group Argv[2] for the key with the fingerprint Argv[3], until the day Argv[4] if any.
	stepPermissionAdd = "station-permission-add"
	// stepPermissionRemove takes the group Argv[2].
	stepPermissionRemove = "station-permission-remove"
	// stepPermissionsClear takes every group.
	stepPermissionsClear = "station-permissions-clear"
)

var permissionSteps = map[string]func(args []string) error{
	stepPermissionAdd: runPermissionAdd, stepPermissionRemove: runPermissionRemove, stepPermissionsClear: runPermissionsClear,
	stepPermissionsInvite: runPermissionsInvite, stepPermissionsPrune: runPermissionsPrune,
}

// permissionsFile is the file the actions change; a variable so that tests can point it at a temporary file.
var permissionsFile = stationperms.FilePath

// PermissionKeySource says where the fingerprint for a permission comes from. The key this host holds can be swapped
// through the host service, so its own list proves nothing about the station.
const PermissionKeySource = "Take the fingerprint from the control station itself: it is station_key in the output of " +
	"'qhost control allowed' there. Do not take it from 'qhost control list' on this host, which shows only the key this host holds now."

func registerPermissionActions(r *Registry) error {
	if err := r.Register(Definition{ID: ActionPermissionAdd, Plan: planPermissionAdd, Inverse: inverseFileWrite, CutOff: cutOff(cutOffFile)}); err != nil {
		return err
	}
	return r.Register(Definition{ID: ActionPermissionRemove, Plan: planPermissionRemove, Inverse: inverseFileWrite, CutOff: cutOff(cutOffFile)})
}

// readPermissions returns the permissions of the file, or refuses the change when the file cannot be used.
func readPermissions() ([]stationperms.Permission, error) {
	list, err := stationperms.Read(permissionsFile, uint32(stationKeysOwner))
	if err != nil {
		return nil, Refusef("%v; as root, look at %s and move it aside or repair it, then repeat the change", err, permissionsFile)
	}
	return list, nil
}

// editPermissions changes the file and drops what is left of invitations that ended unused along with it, unless the key
// file cannot be read: that must keep nobody from taking a permission away.
func editPermissions(edit permissionEdit) error {
	return stationperms.Change(permissionsFile, uint32(stationKeysOwner), edit.andDropEnded())
}

type permissionEdit func([]stationperms.Permission) []stationperms.Permission

func (edit permissionEdit) andDropEnded() permissionEdit {
	keys, err := captureFileOrMissingFolder(stationKeysFiles[StationRolePropose])
	return func(list []stationperms.Permission) []stationperms.Permission {
		if list = edit(list); err == nil {
			list = dropEnded(list, keys.Content)
		}
		return list
	}
}

// withPermission adds p in the place of one for the same group, withoutPermission takes that one away.
func withPermission(p stationperms.Permission) permissionEdit {
	return func(list []stationperms.Permission) []stationperms.Permission {
		return append(slices.DeleteFunc(list, p.Same), p)
	}
}

func withoutPermission(p stationperms.Permission) permissionEdit {
	return func(list []stationperms.Permission) []stationperms.Permission { return slices.DeleteFunc(list, p.Same) }
}

// editUsablePermissions is editPermissions for a step that must not fail over a file that cannot be used: such a file
// allows nothing and stays as it is.
func editUsablePermissions(edit permissionEdit) error {
	list, err := stationperms.Read(permissionsFile, uint32(stationKeysOwner))
	if err != nil || len(list) == 0 {
		return nil
	}
	if err := editPermissions(edit); !errors.Is(err, stationperms.ErrUnusable) {
		return err
	}
	return nil
}

// proposingStationKey returns the SHA256 fingerprint of the key in the one line of the station id in the key file of
// the role propose. Only such a station can hold a permission.
func proposingStationKey(id string) (string, error) {
	path := stationKeysFiles[StationRolePropose]
	st, err := captureFileOrMissingFolder(path)
	if err != nil {
		return "", err
	}
	if st.Existed && (st.Meta.UID != stationKeysOwner || st.Meta.Mode&0o022 != 0) {
		return "", Refusef("the key file %s of the control stations can be changed by others than root, so no station in it gets a "+
			"permission; give it to root and take the write permission from everybody else", path)
	}
	var blobs []string
	for _, line := range strings.Split(string(st.Content), "\n") {
		if rest, ok := strings.CutPrefix(line, StationLinePrefix(id)); ok {
			key, _ := strings.CutPrefix(rest, "ssh-ed25519 ")
			blob, _, _ := strings.Cut(key, " ")
			blobs = append(blobs, blob)
		}
	}
	switch {
	case len(blobs) == 0 && slices.Contains(stationRolesOf(id), StationRoleRead):
		return "", Refusef("the control station %s has the role read; only a station of the role propose can hold a permission, so "+
			"remove it and invite it again with that role", id)
	case len(blobs) == 0:
		return "", Refusef("no control station %s of the role propose is coupled to this host", id)
	case len(blobs) > 1 || !validEd25519(blobs[0]):
		return "", Refusef("the key file %s holds no single line of the control station %s with an ssh-ed25519 key; remove the station and invite it again", path, id)
	}
	raw, err := base64.StdEncoding.DecodeString(blobs[0])
	if err != nil {
		return "", err
	}
	pub, err := ssh.ParsePublicKey(raw)
	if err != nil {
		return "", err
	}
	return ssh.FingerprintSHA256(pub), nil
}

func parsePermissionArgs(action string, args []string, more int) (stationperms.Permission, error) {
	if len(args) < 2 || len(args) > 2+more || !stationIDPattern.MatchString(args[0]) || !stationIDPattern.MatchString(args[1]) {
		return stationperms.Permission{}, Argf("%s needs the id of one control station and a group of actions: %s", action, strings.Join(stationperms.Groups(), ", "))
	}
	return stationperms.Permission{Station: args[0], Group: args[1]}, nil
}

func otherPermissionKey(want stationperms.Permission) error {
	return Refusef("this host holds another key of the control station %s than %s, so nothing is changed: the fingerprint is mistyped, "+
		"or the key was swapped on this host. %s If it is right, remove the station and invite it again", want.Station, want.Key, PermissionKeySource)
}

// checkPermissionKey refuses a permission for a key that is not the one the station has on this host right now.
func checkPermissionKey(want stationperms.Permission) error {
	key, err := proposingStationKey(want.Station)
	if err == nil && key != want.Key {
		err = otherPermissionKey(want)
	}
	return err
}

// rootlessStacksNote is what the group stacks leaves out, said wherever it is given.
const rootlessStacksNote = "Stacks of rootless instances are no part of it: an admin with sudo allows them on that instance."

func planPermissionAdd(args []string, _ []byte) (Plan, error) {
	want, err := parsePermissionArgs(ActionPermissionAdd, args, 2)
	if err != nil {
		return Plan{}, err
	}
	actions := stationperms.Actions(want.Group)
	if len(actions) == 0 {
		return Plan{}, Argf("there is no group %s; the groups are %s", want.Group, strings.Join(stationperms.Groups(), ", "))
	}
	if len(args) < 3 || !stationperms.ValidKey(args[2]) {
		return Plan{}, Argf("%s needs the fingerprint of the key of the station (SHA256:...) behind the group. %s", ActionPermissionAdd, PermissionKeySource)
	}
	want.Key = args[2]
	end := "It holds until it is removed."
	if len(args) == 4 {
		want.Expires = args[3]
		if _, err := stationperms.ParseDate(want.Expires); err != nil {
			return Plan{}, Argf("the last day of a permission has the form YYYY-MM-DD")
		}
		end = "It ends with the day " + want.Expires + " (UTC)."
	}
	// Another key is refused in the preview already; a station that cannot be read is refused before the change.
	if key, err := proposingStationKey(want.Station); err == nil && key != want.Key {
		return Plan{}, otherPermissionKey(want)
	}
	argv := []string{stepPermissionAdd, want.Station, want.Group, want.Key}
	if want.Expires != "" {
		argv = append(argv, want.Expires)
	}
	if want.Group == stationperms.GroupStacks {
		end += " " + rootlessStacksNote
	}
	return permissionPlan(want.Station, Command{Argv: argv, Builtin: true},
		fmt.Sprintf("Allow the control station %s to run the actions of the group %s on this host without an approval: %s. %s It "+
			"holds for the key %s only: a station that swaps its key, or that is removed and invited again, starts without it.",
			want.Station, want.Group, strings.Join(actions, ", "), end, want.Key),
		func(list []stationperms.Permission) error {
			if err := checkPermissionKey(want); err != nil {
				return err
			}
			switch {
			case want.Expired(inviteNow()):
				return Refusef("the day %s is over; name a later one", want.Expires)
			case slices.Contains(list, want):
				return Refusef("nothing to change: the control station %s has this permission already", want.Station)
			}
			return nil
		},
		withPermission(want), func(list []stationperms.Permission) bool { return slices.Contains(list, want) }), nil
}

func planPermissionRemove(args []string, _ []byte) (Plan, error) {
	gone, err := parsePermissionArgs(ActionPermissionRemove, args, 0)
	if err != nil {
		return Plan{}, err
	}
	return permissionPlan(gone.Station, Command{Argv: []string{stepPermissionRemove, gone.Station, gone.Group}, Builtin: true},
		fmt.Sprintf("Take the permission for the group %s from the control station %s: its next order needs an approval again. An "+
			"action that runs already ends as usual.", gone.Group, gone.Station),
		func(list []stationperms.Permission) error {
			if !slices.ContainsFunc(list, gone.Same) {
				return Refusef("nothing to change: the control station %s has no permission for the group %s", gone.Station, gone.Group)
			}
			return nil
		},
		withoutPermission(gone), func(list []stationperms.Permission) bool { return !slices.ContainsFunc(list, gone.Same) }), nil
}

// permissionPlan is the plan of one step on the file of the permissions: refuse sees the permissions before it, edit
// is what the step does to them and stands tells whether those after it are the wanted ones. The undo is the one of file.write, as for the key files.
func permissionPlan(id string, step Command, sentence string, refuse func([]stationperms.Permission) error, edit permissionEdit, stands func([]stationperms.Permission) bool) Plan {
	var state fileState
	return Plan{
		Sentence: sentence + " Undo takes the change back while the file " + permissionsFile + " is unchanged since.",
		Commands: []Command{step},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			list, err := readPermissions()
			if err != nil {
				return nil, err
			}
			if err := refuse(list); err != nil {
				return nil, err
			}
			if state, err = captureFile(permissionsFile); err != nil {
				return nil, err
			}
			content, err := stationperms.Content(permissionsFile, edit.andDropEnded()(slices.Clone(list)))
			if err != nil {
				return nil, err
			}
			state.writes(ctx, content)
			return json.Marshal(state)
		},
		Seal: func(context.Context) (json.RawMessage, error) {
			after, err := resultOf(permissionsFile)
			if err != nil {
				return nil, err
			}
			state.After = &after
			return json.Marshal(state)
		},
		Check: func(context.Context) error {
			list, err := readPermissions()
			if err == nil && !stands(list) {
				err = fmt.Errorf("the permissions of the control station %s are not as wanted after the change", id)
			}
			return err
		},
	}
}

// clearPermissions is the step that takes every permission from the station id, part of its removal and of an
// invitation under its id.
func clearPermissions(id string) Command {
	return Command{Argv: []string{stepPermissionsClear, id}, Builtin: true}
}

// permissionsNotice tells after a removal that a file which cannot be used was left as it is.
func permissionsNotice() string {
	if _, err := stationperms.Read(permissionsFile, uint32(stationKeysOwner)); err != nil {
		return "the permissions were not changed, because their file cannot be used and allows no station anything: " + err.Error() +
			"; before you repair it, delete in it what it says about the removed station"
	}
	return ""
}

func runPermissionAdd(args []string) error {
	if len(args) != 3 && len(args) != 4 {
		return fmt.Errorf("built-in step %s has the wrong arguments", stepPermissionAdd)
	}
	p := stationperms.Permission{Station: args[0], Group: args[1], Key: args[2]}
	if len(args) == 4 {
		p.Expires = args[3]
	}
	if err := checkPermissionKey(p); err != nil {
		return err
	}
	return editPermissions(withPermission(p))
}

func runPermissionRemove(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("built-in step %s has the wrong arguments", stepPermissionRemove)
	}
	return editPermissions(withoutPermission(stationperms.Permission{Station: args[0], Group: args[1]}))
}

// runPermissionsClear must not keep a station from being removed.
func runPermissionsClear(args []string) error {
	if len(args) != 1 || !stationIDPattern.MatchString(args[0]) {
		return fmt.Errorf("built-in step %s has the wrong arguments", stepPermissionsClear)
	}
	return editUsablePermissions(func(list []stationperms.Permission) []stationperms.Permission {
		return slices.DeleteFunc(list, func(p stationperms.Permission) bool { return p.Station == args[0] })
	})
}
