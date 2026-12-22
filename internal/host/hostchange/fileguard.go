package hostchange

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

// removeInput is the standard input of a stepFileRemove that removes one file only while it has the content that the
// change read.
type removeInput struct {
	Was string `json:"was"`
}

func changedMeanwhile(path string) error {
	return fmt.Errorf("%s changed after its state was read; it is left as it is", path)
}

// runWriteStep runs a stepFileWrite with its writeInput.
func runWriteStep(path string, input []byte, ops fileOps) error {
	var in writeInput
	if err := decodeState(input, &in); err != nil {
		return err
	}
	if in.Was != nil {
		return writeFileIf(path, in.Content, *in.Was, ops)
	}
	return writeFile(path, in.Content, ops)
}

// writeFileIf is writeFile for a file that must still have the content with the hash was, or must not be there if was is
// empty. It compares and writes through the same open file, and puts the content back if the write stops halfway.
func writeFileIf(path string, content []byte, was string, ops fileOps) error {
	if len(content) > MaxFileContent || !isText(content) {
		return errors.New("the content is not text of at most 1 MiB")
	}
	dir, name, err := openParentDir(path)
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	fd, _, err := openFileAt(dir, name, path, unix.O_RDWR)
	if errors.Is(err, errNoEntry) {
		if was != "" {
			return changedMeanwhile(path)
		}
		return createFileAt(dir, name, path, content, ops)
	}
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	old, err := readFD(fd)
	if errors.Is(err, errTooLarge) || (err == nil && sha256Hex(old) != was) {
		return changedMeanwhile(path)
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if err := writeInPlace(fd, content); err != nil {
		if back := writeInPlace(fd, old); back != nil {
			return fmt.Errorf("%s: %w; its previous content could not be put back: %v", path, err, back)
		}
		return fmt.Errorf("%s: %w; it has its previous content again", path, err)
	}
	return nil
}

// removeFileIf removes the file Argv[1] while it has the content that the removeInput names.
func removeFileIf(c Command) error {
	var in removeInput
	if err := decodeState(c.Secret, &in); err != nil {
		return err
	}
	path := c.Argv[1]
	if err := checkRemovePath(path); err != nil {
		return err
	}
	dir, name, err := openParentDir(path)
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	fd, _, err := openFileAt(dir, name, path, unix.O_RDONLY)
	if errors.Is(err, errNoEntry) {
		return changedMeanwhile(path)
	}
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	now, err := hashFD(fd)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if now != in.Was {
		return changedMeanwhile(path)
	}
	if err := unlinkSame(dir, name, fd, 0); err != nil {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	return unix.Fsync(dir)
}

// unfinished says that the change that recorded st did not leave its content in the file.
func (st fileState) unfinished() bool {
	return st.Wrote != "" && (st.After == nil || st.After.SHA256 != st.Wrote)
}

// writtenByOthers says that the change did not finish and the file holds neither what it was about to write nor what was
// there before.
func (st fileState) writtenByOthers(fd int) (bool, error) {
	if !st.unfinished() {
		return false, nil
	}
	now, err := hashFD(fd)
	return err == nil && now != st.Wrote && (!st.Existed || now != sha256Hex(st.Content)), err
}
