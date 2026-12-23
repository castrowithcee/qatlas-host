package hostchange

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

// sameAsAfter refuses a file that is no longer the one the change left.
func sameAsAfter(fd int, after *fileResult, path string) error {
	changed := fmt.Errorf("%s changed after the change; it is left as it is", path)
	if !after.Exists || after.Meta == nil {
		return changed
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return err
	}
	if uint64(st.Dev) != after.Meta.Dev || st.Ino != after.Meta.Ino {
		return changed
	}
	sum, err := hashFD(fd)
	if err == nil && sum != after.SHA256 {
		return changed
	}
	return err
}

// runRestoreStep runs a stepFileRestore with its fileState.
func runRestoreStep(path string, input []byte, ops fileOps) error {
	var st fileState
	if err := decodeState(input, &st); err != nil {
		return err
	}
	if err := checkFileState(st); err != nil || st.Path != path {
		return errors.New("the recorded state of the file is not usable")
	}
	return restoreFile(st, ops)
}

func restoreFile(st fileState, ops fileOps) error {
	if !st.Existed {
		return restoreAbsentFile(st)
	}
	if st.Left {
		return nil
	}
	dir, name, err := openParentDir(st.Path)
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	fd, now, err := openFileAt(dir, name, st.Path, unix.O_RDWR)
	if errors.Is(err, errNoEntry) {
		if st.unfinished() {
			return nil
		}
		return fmt.Errorf("%s no longer exists; it is not created again", st.Path)
	}
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if others, err := st.writtenByOthers(fd); err != nil || others {
		return err
	}
	// A file that holds its previous content again, as after a restore that stopped halfway, needs only its owner and mode.
	if sum, err := hashFD(fd); err != nil {
		return err
	} else if sum == sha256Hex(st.Content) {
		return restoreMeta(fd, now, st, ops)
	}
	// Without After the restore follows the failed change right away, which left the file in an unknown state.
	if st.After != nil {
		if err := sameAsAfter(fd, st.After, st.Path); err != nil {
			return err
		}
	}
	if err := writeInPlace(fd, st.Content); err != nil {
		return fmt.Errorf("%s: %w", st.Path, err)
	}
	return restoreMeta(fd, now, st, ops)
}

// restoreMeta gives the open file its recorded owner, group and permissions back.
func restoreMeta(fd int, now fileMeta, st fileState, ops fileOps) error {
	was := st.Meta
	chowned := false
	if now.UID != was.UID || now.GID != was.GID {
		if err := ops.chown(fd, was.UID, was.GID); err != nil {
			return fmt.Errorf("restore the owner of %s: %w", st.Path, err)
		}
		chowned = true
	}
	// A change of owner clears setuid and setgid, so the mode is set again after it.
	if chowned || now.Mode != was.Mode {
		if err := unix.Fchmod(fd, was.Mode); err != nil {
			return fmt.Errorf("restore the permissions of %s: %w", st.Path, err)
		}
	}
	return nil
}

func restoreAbsentFile(st fileState) error {
	dir, name, err := openParentDir(st.Path)
	// A missing folder, such as one a failed package install never brought, leaves nothing to take back.
	if errors.As(err, new(missingFolderError)) {
		return nil
	}
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	if err := removeUnfinished(dir, st.Path); err != nil || st.Left {
		return err
	}
	return removeCreatedFile(dir, name, st)
}

func removeCreatedFile(dir int, name string, st fileState) error {
	// A missing file leaves nothing to take back, even when the change failed before it recorded a state.
	fd, _, err := openFileAt(dir, name, st.Path, unix.O_RDONLY)
	if errors.Is(err, errNoEntry) {
		return nil
	}
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if others, err := st.writtenByOthers(fd); err != nil || others {
		return err
	}
	if st.After == nil {
		return fmt.Errorf("the state of %s after the change is unknown; it is left in place", st.Path)
	}
	if !st.After.Exists {
		return fmt.Errorf("%s was not made by the change; it is left in place", st.Path)
	}
	if err := sameAsAfter(fd, st.After, st.Path); err != nil {
		return err
	}
	if err := unlinkSame(dir, name, fd, 0); err != nil {
		return fmt.Errorf("remove %s: %w", st.Path, err)
	}
	return unix.Fsync(dir)
}
