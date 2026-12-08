package hostchange

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/sys/unix"
)

// ActionControlRemove removes the lines of one control station from the key file of the control station account.
// Its only argument is the id of the station. The lines are those of the form stationkeys writes; this package
// may not import it, so the form is repeated here and a test of the command line holds both to each other.
const ActionControlRemove = "control.remove"

// stepStationRemove rewrites the key file without the lines of the station Argv[1]: it writes a new file next to
// it with the owner and permissions of the old one and renames it over the old one, so that sshd and the host
// service read either the old or the new file, never a half one. No link is followed.
const stepStationRemove = "station-remove"

// stationKeysFile is the key file of the control station account. A variable so that tests can point it at a
// temporary file.
var stationKeysFile = "/var/lib/qhost-control/.ssh/authorized_keys"

// StationKeysPath is the key file the action changes.
func StationKeysPath() string { return stationKeysFile }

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
	if err := r.Register(Definition{ID: ActionControlRemove, Plan: planStationRemove, Inverse: inverseFileWrite}); err != nil {
		return err
	}
	return r.Register(Definition{ID: ActionControlInvite, Plan: planStationInvite, Inverse: inverseFileWrite})
}

func planStationRemove(args []string, _ []byte) (Plan, error) {
	if len(args) != 1 || !stationIDPattern.MatchString(args[0]) {
		return Plan{}, Argf("%s needs the id of one control station: 1 to 32 lowercase letters, digits and dashes", ActionControlRemove)
	}
	id, path := args[0], stationKeysFile
	if err := checkFilePath(path); err != nil {
		return Plan{}, err
	}
	var state fileState
	var want string
	return Plan{
		Sentence: fmt.Sprintf("Remove the control station %s: its lines leave the key file %s, so its SSH key is not accepted "+
			"any more, also not in a session that is open. Other lines of the file stay as they are. The journal keeps the "+
			"previous file, so that undo can bring the station back while the file is unchanged since.", id, path),
		Commands: []Command{{Argv: []string{stepStationRemove, id}, Builtin: true}},
		Capture: func(context.Context) (json.RawMessage, error) {
			st, err := captureFile(path)
			if err != nil {
				return nil, err
			}
			kept, n := removeStationLines(st.Content, id)
			if !st.Existed || n == 0 {
				return nil, Refusef("no control station %s is in the key file; nothing is changed", id)
			}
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

func runStationRemove(id string, ops fileOps) error {
	if !stationIDPattern.MatchString(id) {
		return errors.New("the id of the control station is not valid")
	}
	return rewriteStationKeys(ops, func(old []byte) ([]byte, error) {
		kept, n := removeStationLines(old, id)
		if n == 0 {
			return nil, fmt.Errorf("no control station %s is in %s", id, stationKeysFile)
		}
		return kept, nil
	})
}

// rewriteStationKeys replaces the key file by the content transform makes of it, through a new file with the owner
// and permissions of the old one and a rename, only while the file is the one that was read.
func rewriteStationKeys(ops fileOps, transform func(old []byte) ([]byte, error)) error {
	path := stationKeysFile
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

// runStationStep runs a built-in step on the key file of the control station account.
func runStationStep(c Command) error {
	switch {
	case c.Argv[0] == stepStationRemove && len(c.Argv) == 2:
		return runStationRemove(c.Argv[1], systemFileOps)
	case c.Argv[0] == stepStationInvite && len(c.Argv) == 4:
		return runStationInvite(c.Argv[1], c.Argv[2], c.Argv[3], systemFileOps)
	}
	return fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
}
