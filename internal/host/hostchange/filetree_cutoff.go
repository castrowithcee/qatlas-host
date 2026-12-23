package hostchange

import (
	"context"
	"errors"

	"golang.org/x/sys/unix"
)

// A rename and a copy take effect in one step at their target, so what stands of one that did not finish follows from the
// entries there. The undo of a removal compares the tree at its path itself (restoreTree), and that of file.create-folder
// passes over a folder that is gone.

// entryAt reads the entry at path; a missing one, also one without its folder, is errNoEntry.
func entryAt(path string) (node, error) {
	dir, name, err := openParentDir(path)
	if errors.As(err, new(missingFolderError)) {
		return node{}, errNoEntry
	}
	if err != nil {
		return node{}, err
	}
	defer unix.Close(dir)
	return statxAt(dir, name)
}

// cutOffRename: the entry is still, or again, at its source.
func cutOffRename(_ context.Context, st *fileRenameState) error {
	if n, err := entryAt(st.Source); err == nil && n.dev == st.Dev && n.ino == st.Ino {
		return errNothingStands
	}
	return nil
}

// cutOffCopy records the copy as it would have been after the change, but only one that still equals its source.
func cutOffCopy(_ context.Context, st *copyState) error {
	if _, err := entryAt(st.Target); errors.Is(err, errNoEntry) {
		return errNothingStands
	}
	if st.Copy != nil {
		return nil
	}
	if checkCopyPaths(st.Source, st.Target) != nil {
		return errors.New("the recorded state of the copy is not usable")
	}
	src, err := scanTree(st.Source, scanOpts{limit: MaxFolderEntries, hash: true})
	if err == nil {
		var dst treeScan
		dst, err = scanTree(st.Target, scanOpts{limit: MaxFolderEntries, lockBases: []string{st.Target}, hash: true})
		if err == nil && equalEntries(entriesOf(dst, false), entriesOf(src, false), true) && checkCopied(st.Target, src.entries[0].node) == nil {
			m := manifestOf(st.Target, dst)
			st.Copy = &m
			return nil
		}
	}
	return Refusef("%s is left as it is: the change did not finish, and %s is no longer the same, so nothing tells whether it is the copy", st.Target, st.Source)
}
