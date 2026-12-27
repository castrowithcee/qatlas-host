package hostchange

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

// ActionControlRemove removes the lines of one control station from the key file of its account, which it finds by
// the id. Its only argument is the id of the station. The lines are those of the form stationkeys writes; this
// package may not import it, so the form is repeated here and a test of the command line holds both to each other.
const ActionControlRemove = "control.remove"

// stepStationRemove rewrites the key file of the role Argv[2], which is left out for read, without the lines of the
// station Argv[1]: it writes a new file next to it with the owner and permissions of the old one and renames it over
// the old one, so that sshd and the host service read either the old or the new file, never a half one. No link is
// followed.
const stepStationRemove = "station-remove"

// The roles of a control station. Each one has an account of its own, and a station has the role of the account whose
// key file holds its line.
const (
	StationRoleRead    = "read"
	StationRolePropose = "propose"
)

var stationRoles = []string{StationRoleRead, StationRolePropose}

// stationKeysFiles are the key files of the control station accounts by role. A variable so that tests can point
// them at temporary files.
var stationKeysFiles = map[string]string{
	StationRoleRead:    "/var/lib/qhost-control/.ssh/authorized_keys",
	StationRolePropose: "/var/lib/qhost-control-propose/.ssh/authorized_keys",
}

// StationKeysPath is the key file the actions change for role, empty for an unknown one.
func StationKeysPath(role string) string { return stationKeysFiles[role] }

// stationArgv is the command of a step with the role at the end, left out for the role read, so that its steps are
// those of a release that knew no other role.
func stationArgv(role string, argv ...string) []string {
	if role == StationRoleRead {
		return argv
	}
	return append(argv, role)
}

// otherStationKeys returns the content of the key files of every role but role, so that no id and no key is in two
// of them. An account that is not set up has none; a file that cannot be read is an error.
func otherStationKeys(role string) ([]byte, error) {
	var out []byte
	for _, r := range stationRoles {
		if r == role {
			continue
		}
		st, err := captureFileOrMissingFolder(stationKeysFiles[r])
		if err != nil {
			return nil, err
		}
		out = append(append(out, st.Content...), '\n')
	}
	return out, nil
}

// holdsKey reports whether a line of content holds the key blob, in whatever form.
func holdsKey(content []byte, blob string) bool {
	return slices.Contains(strings.Fields(string(content)), blob)
}

// stationRolesOf returns the roles whose key file holds a line of the station id. If none does and one cannot be read,
// it is that one, so that the change fails with the reason instead of saying that there is no such station.
func stationRolesOf(id string) []string {
	var out, unread []string
	for _, role := range stationRoles {
		st, err := captureFileOrMissingFolder(stationKeysFiles[role])
		if err != nil {
			unread = append(unread, role)
		} else if _, n := removeStationLines(st.Content, id); n > 0 {
			out = append(out, role)
		}
	}
	if len(out) == 0 && len(unread) > 0 {
		return unread[:1]
	}
	return out
}

var stationIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// StationLinePrefix is what every line of the station id starts with: its options and forced command, the closing
// quote and the space before the key type. The id has no character a pattern or a shell would act on.
func StationLinePrefix(id string) string {
	return `restrict,command="/usr/local/bin/qhost control serve ` + id + `" `
}

// removeStationLines drops the lines of the station id and keeps every other byte as it is.
func removeStationLines(content []byte, id string) (kept []byte, removed int) {
	prefix := StationLinePrefix(id)
	for _, line := range strings.SplitAfter(string(content), "\n") {
		if strings.HasPrefix(line, prefix) {
			removed++
			continue
		}
		kept = append(kept, line...)
	}
	return kept, removed
}

func registerStationActions(r *Registry) error {
	// The undo is the one of file.write: the previous content goes back in place while the file is unchanged.
	if err := r.Register(Definition{ID: ActionControlRemove, Plan: planStationRemove, Inverse: inverseStationRemove, CutOff: cutOff(cutOffFile)}); err != nil {
		return err
	}
	if err := registerPermissionActions(r); err != nil {
		return err
	}
	if err := r.Register(Definition{ID: ActionBackupRestoreStations, Plan: planRestoreStations, Inverse: inverseRestoreStations}); err != nil {
		return err
	}
	if err := r.Register(Definition{ID: ActionControlAdmit, Plan: planStationAdmit, Inverse: inverseFileWrite, CutOff: cutOff(cutOffFile)}); err != nil {
		return err
	}
	return r.Register(Definition{ID: ActionControlInvite, Plan: planStationInvite, Inverse: inverseStationInvite, CutOff: cutOff(cutOffFile)})
}

func planStationRemove(args []string, _ []byte) (Plan, error) {
	if len(args) != 1 || !stationIDPattern.MatchString(args[0]) {
		return Plan{}, Argf("%s needs the id of one control station: 1 to 32 lowercase letters, digits and dashes", ActionControlRemove)
	}
	id, role, again := args[0], StationRoleRead, ""
	if roles := stationRolesOf(id); len(roles) > 0 {
		role = roles[0]
		// Only lines written by hand can make this; one change writes one file, so that its undo stays whole.
		if len(roles) > 1 {
			again = fmt.Sprintf(" The key file %s holds lines of this id too, which stay; remove it once more for them.", stationKeysFiles[roles[1]])
		}
	}
	path := stationKeysFiles[role]
	if err := checkFilePath(path); err != nil {
		return Plan{}, err
	}
	var state fileState
	var want string
	return Plan{
		Sentence: fmt.Sprintf("Remove the control station %s%s: its lines leave the key file %s, so its SSH key is not accepted "+
			"any more, also not in a session that is open. Other lines of the file stay as they are. Its permissions to run "+
			"actions without an approval are removed too. The journal keeps the previous file, so that undo can bring the "+
			"station back, without permissions, while the file is unchanged since.", id, roleNote(role), path) + again,
		Commands: []Command{{Argv: stationArgv(role, stepStationRemove, id), Builtin: true}, clearPermissions(id)},
		Notice:   permissionsNotice,
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			st, err := captureFile(path)
			if err != nil {
				return nil, err
			}
			kept, n := removeStationLines(st.Content, id)
			if !st.Existed || n == 0 {
				return nil, Refusef("no control station %s is in the key file; nothing is changed", id)
			}
			st.writes(ctx, kept)
			state, want = st, sha256Hex(kept)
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

// inverseStationRemove brings the lines of the station back and leaves its permissions removed.
func inverseStationRemove(prev json.RawMessage) (Plan, error) {
	plan, err := inverseFileWrite(prev)
	plan.Sentence += " The station has no permission then to run actions without an approval."
	return plan, err
}

// checkStationRewritten confirms the new file holds exactly the expected content, with the
// owner, group and permissions of the old one. The inode differs, since the file was renamed over.
func checkStationRewritten(state fileState, want string) error {
	a := state.After
	switch {
	case a == nil || !a.Exists || a.Meta == nil:
		return fmt.Errorf("%s is missing after the change", state.Path)
	case a.SHA256 != want:
		return fmt.Errorf("%s does not hold the expected content after the change", state.Path)
	case a.Meta.UID != state.Meta.UID || a.Meta.GID != state.Meta.GID || a.Meta.Mode != state.Meta.Mode:
		return fmt.Errorf("owner, group or permissions of %s changed", state.Path)
	}
	return nil
}

// roleNote names a role other than read behind the id of its station.
func roleNote(role string) string {
	if role == StationRoleRead {
		return ""
	}
	return " (role " + role + ")"
}

func runStationRemove(id, role string, ops fileOps) error {
	if !stationIDPattern.MatchString(id) {
		return errors.New("the id of the control station is not valid")
	}
	// A file that cannot be used keeps nobody from removing a station: no grant counts by it.
	if err := renewCoupling(id); err != nil && !couplingsUnusable(err) {
		return err
	}
	return rewriteStationKeys(ops, role, func(old []byte) ([]byte, error) {
		kept, n := removeStationLines(old, id)
		if n == 0 {
			return nil, fmt.Errorf("no control station %s is in %s", id, stationKeysFiles[role])
		}
		return kept, nil
	})
}

// rewriteStationKeys replaces the key file of role by the content transform makes of it, through a new file with the
// owner and permissions of the old one and a rename, only while the file is the one that was read.
func rewriteStationKeys(ops fileOps, role string, transform func(old []byte) ([]byte, error)) error {
	path, ok := stationKeysFiles[role]
	if !ok {
		return errors.New("the role of the control station is not valid")
	}
	if err := checkFilePath(path); err != nil {
		return err
	}
	dir, name, err := openParentDir(path)
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	fd, meta, err := openFileAt(dir, name, path, unix.O_RDONLY)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	old, err := readFD(fd)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	kept, err := transform(old)
	if err != nil {
		return err
	}
	var suffix [6]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return err
	}
	tmp := ".authorized_keys." + hex.EncodeToString(suffix[:])
	if err := writeNewFile(dir, tmp, kept, meta, ops); err != nil {
		_ = unix.Unlinkat(dir, tmp, 0)
		return err
	}
	// Only the file that was read is replaced.
	var now unix.Stat_t
	if err := unix.Fstatat(dir, name, &now, unix.AT_SYMLINK_NOFOLLOW); err != nil || now.Dev != meta.Dev || now.Ino != meta.Ino {
		_ = unix.Unlinkat(dir, tmp, 0)
		return errors.New("the key file changed while it was read; nothing is changed")
	}
	if err := unix.Renameat(dir, tmp, dir, name); err != nil {
		_ = unix.Unlinkat(dir, tmp, 0)
		return fmt.Errorf("replace the key file: %w", err)
	}
	return unix.Fsync(dir)
}

// writeNewFile creates the file name in dir with content and the owner, group and permissions of meta.
func writeNewFile(dir int, name string, content []byte, meta fileMeta, ops fileOps) error {
	fd, err := unix.Openat(dir, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return fmt.Errorf("create the new key file: %w", err)
	}
	defer unix.Close(fd)
	if err := writeInPlace(fd, content); err != nil {
		return fmt.Errorf("write the new key file: %w", err)
	}
	if err := ops.chown(fd, meta.UID, meta.GID); err != nil {
		return fmt.Errorf("set the owner of the new key file: %w", err)
	}
	// After the owner: a change of owner can clear mode bits.
	if err := unix.Fchmod(fd, meta.Mode); err != nil {
		return fmt.Errorf("set the permissions of the new key file: %w", err)
	}
	return nil
}

// runStationStep runs a built-in step on a key file of the control stations.
func runStationStep(c Command) error { return runStationStepWith(c, systemFileOps) }

func runStationStepWith(c Command, ops fileOps) error {
	if permissionSteps[c.Argv[0]] != nil {
		return permissionSteps[c.Argv[0]](c.Argv[1:])
	}
	if c.Argv[0] == stepStationAdmit {
		return runStationAdmit(c.Argv[1:], ops)
	}
	args, keepKeys := cutKeepKeys(c.Argv[0], c.Argv[1:])
	role := StationRoleRead
	if n := len(args); n > 0 && args[n-1] == StationRolePropose && (n == 2 || n == 4) {
		role, args = StationRolePropose, args[:n-1]
	}
	switch {
	case c.Argv[0] == stepStationRemove && len(args) == 1:
		return runStationRemove(args[0], role, ops)
	case c.Argv[0] == stepStationInvite && len(args) == 3:
		return runStationInvite(args[0], args[1], args[2], role, keepKeys, ops)
	}
	return fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
}
