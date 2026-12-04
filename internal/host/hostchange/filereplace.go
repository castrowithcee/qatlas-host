package hostchange

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

// ActionFileReplace writes the content of one host file over another in place, whatever it holds. Its arguments
// are the target, the source and optionally optionPermanent and optionSystemPath; TreeArgs builds them.
const ActionFileReplace = "file.replace"

func registerReplaceAction(r *Registry) error {
	// The undo is the one of file.write: the previous content goes back in place while the file is unchanged.
	return r.Register(Definition{ID: ActionFileReplace, Plan: planReplace, Inverse: inverseFileWrite})
}

const permanentReplace = "replaced with permanent: the journal keeps nothing of the previous content"

// checkReplacePaths is the check of the paths of a replace, before the plan and again in the step. Reading from a
// locked folder is allowed, as for a copy.
func checkReplacePaths(dst, src string) error {
	if err := checkTreePath(dst, true); err != nil {
		return err
	}
	if err := checkTreePath(src, false); err != nil {
		return err
	}
	if dst == src {
		return Argf("the source and the target must be different files")
	}
	return nil
}

func planReplace(args []string, _ []byte) (Plan, error) {
	a, err := parseTreeArgs(ActionFileReplace, fmt.Sprintf("a target, a source and optionally %s and %s",
		optionPermanent, optionSystemPath), args, 2, true)
	if err != nil {
		return Plan{}, err
	}
	dst, src := a.paths[0], a.paths[1]
	if err := checkReplacePaths(dst, src); err != nil {
		return Plan{}, err
	}
	if err := needsAck(dst, a.ack, "a wrong file there can stop services or keep the host from starting"); err != nil {
		return Plan{}, err
	}
	if err := needsAck(src, a.ack, "a copy can carry keys or passwords out of the system folders to the owner of the target"); err != nil {
		return Plan{}, err
	}
	sentence := fmt.Sprintf("Replace the content of %s in place with the content of the file %s, text or binary: the target keeps "+
		"its inode, owner, group and permissions, the source stays as it is.", dst, src)
	if IsSystemPath(dst) || IsSystemPath(src) {
		sentence += systemSentence
	}
	var state fileState
	var srcSum string
	plan := Plan{
		Commands: []Command{{Argv: []string{stepFileReplace, dst, src}, Builtin: true}},
		Capture: func(context.Context) (json.RawMessage, error) {
			st, sum, err := captureReplace(dst, src, a.permanent)
			if err != nil {
				return nil, err
			}
			state, srcSum = st, sum
			return json.Marshal(st)
		},
		Check: func(context.Context) error { return checkReplaced(state, srcSum) },
	}
	if a.permanent {
		plan.NotReversible = permanentReplace
		sentence += " This is final and cannot be undone: the journal keeps nothing of the previous content."
	} else {
		sentence += fmt.Sprintf(" The journal keeps the previous content, so that undo can put it back while the file is unchanged "+
			"since; this is possible up to 10 MiB, beyond that the replace needs %s and is final.", optionPermanent)
		// A write in place can stop halfway; the inverse writes the previous content over any such state.
		plan.PartialSteps = true
		plan.Seal = func(context.Context) (json.RawMessage, error) {
			after, err := resultOf(dst)
			if err != nil {
				return nil, err
			}
			state.After = &after
			return json.Marshal(state)
		}
	}
	plan.Sentence = sentence
	return plan, nil
}

// captureReplace reads the target before the change and the source for the check after it. Without permanent the
// target is kept whole, which bounds it by MaxUndoBytes.
func captureReplace(dst, src string, permanent bool) (fileState, string, error) {
	sfd, sdir, err := openRegular(src, unix.O_RDONLY)
	if err != nil {
		return fileState{}, "", err
	}
	defer unix.Close(sdir)
	defer unix.Close(sfd)
	sum, err := hashFD(sfd)
	if err != nil {
		return fileState{}, "", fmt.Errorf("read %s: %w", src, err)
	}
	dfd, ddir, err := openRegular(dst, unix.O_RDONLY)
	if err != nil {
		return fileState{}, "", err
	}
	defer unix.Close(ddir)
	defer unix.Close(dfd)
	if err := refuseSameFile(sfd, dfd); err != nil {
		return fileState{}, "", err
	}
	var meta unix.Stat_t
	if err := unix.Fstat(dfd, &meta); err != nil {
		return fileState{}, "", err
	}
	st := fileState{Path: dst, Existed: true, Meta: new(fileMeta)}
	*st.Meta = metaOf(&meta)
	if permanent {
		return st, sum, nil
	}
	data, err := readFDMax(dfd, MaxUndoBytes)
	if errors.Is(err, errTooLarge) {
		return fileState{}, "", Refusef("%s is larger than 10 MiB, which the journal cannot keep; add %s to replace it without an undo",
			dst, optionPermanent)
	}
	if err != nil {
		return fileState{}, "", fmt.Errorf("read %s: %w", dst, err)
	}
	st.Content = data
	return st, sum, nil
}

// openRegular opens the existing regular file path without following a link, on the way or at the end. The
// folder is returned open too, so that it stays the one the file was found in; the caller closes both.
func openRegular(path string, flags int) (fd, dir int, err error) {
	dir, name, err := openParentDir(path)
	if err != nil {
		return -1, -1, err
	}
	fd, _, err = openFileAt(dir, name, path, flags)
	if errors.Is(err, errNoEntry) {
		err = Refusef("%s does not exist", path)
	}
	if err != nil {
		unix.Close(dir)
		return -1, -1, err
	}
	return fd, dir, nil
}

// refuseSameFile refuses a source and a target that are one file, also through a hard link.
func refuseSameFile(a, b int) error {
	var x, y unix.Stat_t
	if err := unix.Fstat(a, &x); err != nil {
		return err
	}
	if err := unix.Fstat(b, &y); err != nil {
		return err
	}
	if x.Dev == y.Dev && x.Ino == y.Ino {
		return Refusef("the source and the target are the same file")
	}
	return nil
}

// checkReplaced confirms that the target holds the source content captured before the change, in the same file
// with the same owner, group and permissions.
func checkReplaced(state fileState, srcSum string) error {
	now, err := resultOf(state.Path)
	switch {
	case err != nil:
		return err
	case !now.Exists || now.Meta == nil:
		return fmt.Errorf("%s is missing after the change", state.Path)
	case now.SHA256 != srcSum:
		return fmt.Errorf("%s does not hold the content of the source after the change; the source changed meanwhile", state.Path)
	case *now.Meta != *state.Meta:
		return fmt.Errorf("%s was replaced or its owner, group or permissions changed", state.Path)
	}
	return nil
}

func hashFD(fd int) (string, error) {
	h := sha256.New()
	buf := make([]byte, 128<<10)
	for off := int64(0); ; {
		n, err := unix.Pread(fd, buf, off)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return "", err
		}
		if n == 0 {
			return hex.EncodeToString(h.Sum(nil)), nil
		}
		h.Write(buf[:n])
		off += int64(n)
	}
}

func runReplaceStep(dst, src string) error {
	if err := checkReplacePaths(dst, src); err != nil {
		return err
	}
	sfd, sdir, err := openRegular(src, unix.O_RDONLY)
	if err != nil {
		return err
	}
	defer unix.Close(sdir)
	defer unix.Close(sfd)
	dfd, ddir, err := openRegular(dst, unix.O_RDWR)
	if err != nil {
		return err
	}
	defer unix.Close(ddir)
	defer unix.Close(dfd)
	if err := refuseSameFile(sfd, dfd); err != nil {
		return err
	}
	if err := writeFromFD(dfd, sfd); err != nil {
		return fmt.Errorf("%s: %w", dst, err)
	}
	return nil
}

// writeFromFD replaces the content of the open file out with the content of in, without replacing the file.
func writeFromFD(out, in int) error {
	var st unix.Stat_t
	if err := unix.Fstat(in, &st); err != nil {
		return err
	}
	if st.Size > 0 {
		// As in writeInPlace: reserving the space first makes a write that stops halfway unlikely.
		_ = unix.Fallocate(out, unix.FALLOC_FL_KEEP_SIZE, 0, st.Size)
	}
	buf := make([]byte, 128<<10)
	var off int64
	for {
		n, err := unix.Pread(in, buf, off)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read the source: %w", err)
		}
		if n == 0 {
			break
		}
		for w := 0; w < n; {
			m, err := unix.Pwrite(out, buf[w:n], off+int64(w))
			if errors.Is(err, unix.EINTR) {
				continue
			}
			if err != nil {
				return fmt.Errorf("write: %w", err)
			}
			w += m
		}
		off += int64(n)
	}
	if err := unix.Ftruncate(out, off); err != nil {
		return fmt.Errorf("set the length: %w", err)
	}
	return unix.Fsync(out)
}
