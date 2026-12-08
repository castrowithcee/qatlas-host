package hostchange

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// treeEntry is one removed entry as the journal keeps it.
type treeEntry struct {
	Rel  string `json:"rel"`
	Kind string `json:"kind"`
	UID  int    `json:"uid"`
	GID  int    `json:"gid"`
	// Mode holds the permission and the special bits; it is not restored for a link.
	Mode uint32 `json:"mode"`
	// MTime is the modification time in nanoseconds since 1970.
	MTime   int64  `json:"mtime"`
	Content []byte `json:"content,omitempty"`
	Link    string `json:"link,omitempty"`
	// ACL and DefaultACL are the raw ACL attributes, absent when the entry had none or in a journal of an
	// earlier version.
	ACL        []byte `json:"acl,omitempty"`
	DefaultACL []byte `json:"acl_default,omitempty"`
}

func checkRemoveState(st removeState) error {
	bad := errors.New("the recorded state of the removed tree is not usable")
	if checkFilePath(st.Path) != nil || st.Permanent || len(st.Entries) == 0 || len(st.Entries) > MaxFolderEntries {
		return bad
	}
	rels := make([]string, len(st.Entries))
	kinds := make([]string, len(st.Entries))
	var total int64
	for i, e := range st.Entries {
		rels[i], kinds[i] = e.Rel, e.Kind
		total += int64(len(e.Content))
		if !usableTreeEntry(e) {
			return bad
		}
	}
	if total > MaxUndoBytes || checkTreeRels(st.Path, rels, kinds) != nil {
		return bad
	}
	return nil
}

func usableTreeEntry(e treeEntry) bool {
	return e.UID >= 0 && e.GID >= 0 && e.Mode <= 0o7777 && (e.Kind == kindFile || len(e.Content) == 0) &&
		(e.Kind == kindLink) == (e.Link != "") && !strings.ContainsRune(e.Link, 0) && usableTreeACLs(e)
}

// recordedManifest is the content of a recorded tree, to compare it with a tree found at its path.
func recordedManifest(st removeState) []manifestEntry {
	out := make([]manifestEntry, len(st.Entries))
	for i, e := range st.Entries {
		out[i] = manifestEntry{Rel: e.Rel, Kind: e.Kind, Link: e.Link}
		if e.Kind == kindFile {
			out[i].Size, out[i].SHA256 = int64(len(e.Content)), sha256Hex(e.Content)
		}
	}
	return out
}

// restoreTree creates the removed tree again, complete or not at all, and only while its path is free. A tree
// at the path that already holds the recorded content is left as it is: that is a removal that did not start.
func restoreTree(st removeState, ops fileOps) error {
	dir, name, err := openParentDir(st.Path)
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	_, same, err := matchTree(dir, name, st.Path, recordedManifest(st), false, scanOpts{specials: true})
	switch {
	case err == nil && same:
		return nil
	case err == nil:
		return fmt.Errorf("%s exists; it is not overwritten", st.Path)
	case !errors.Is(err, errNoEntry):
		return err
	}
	tmp, err := tempName()
	if err != nil {
		return err
	}
	b := builder{ops: ops, path: st.Path, entries: st.Entries, children: map[string][]int{}}
	for i, e := range st.Entries[1:] {
		parent := ""
		if j := strings.LastIndexByte(e.Rel, '/'); j >= 0 {
			parent = e.Rel[:j]
		}
		b.children[parent] = append(b.children[parent], i+1)
	}
	err = b.build(dir, tmp, 0)
	if err == nil {
		if err = unix.Renameat2(dir, tmp, dir, name, unix.RENAME_NOREPLACE); errors.Is(err, unix.EEXIST) {
			err = fmt.Errorf("%s exists; it is not overwritten", st.Path)
		}
	}
	if err != nil {
		hidden := joinPath(filepath.Dir(st.Path), tmp)
		if cerr := removeOwn(dir, tmp, hidden); cerr != nil {
			err = fmt.Errorf("%w; the partial tree %s is left: %v", err, hidden, cerr)
		}
		return fmt.Errorf("restore %s: %w", st.Path, err)
	}
	return unix.Fsync(dir)
}

// builder creates a recorded tree below a folder that only root can enter until it is complete.
type builder struct {
	ops      fileOps
	path     string
	entries  []treeEntry
	children map[string][]int
}

func (b builder) build(dir int, name string, i int) error {
	e := b.entries[i]
	path := joinPath(b.path, e.Rel)
	mtime := unix.NsecToTimespec(e.MTime)
	times := []unix.Timeval{unix.NsecToTimeval(e.MTime), unix.NsecToTimeval(e.MTime)}
	switch e.Kind {
	case kindFile:
		fd, err := unix.Openat(dir, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
		if err != nil {
			return fmt.Errorf("create %s: %w", path, err)
		}
		defer unix.Close(fd)
		if err := writeAll(fd, e.Content); err != nil {
			return err
		}
		return b.finish(fd, path, e, times)
	case kindLink:
		if err := unix.Symlinkat(e.Link, dir, name); err != nil {
			return fmt.Errorf("create the link %s: %w", path, err)
		}
		if err := b.ops.chownLink(dir, name, e.UID, e.GID); err != nil {
			return fmt.Errorf("restore the owner of %s: %w", path, err)
		}
		return unix.UtimesNanoAt(dir, name, []unix.Timespec{mtime, mtime}, unix.AT_SYMLINK_NOFOLLOW)
	case kindDir:
		if err := unix.Mkdirat(dir, name, 0o700); err != nil {
			return fmt.Errorf("create %s: %w", path, err)
		}
		fd, err := openDirAt(dir, name, path)
		if err != nil {
			return err
		}
		defer unix.Close(fd)
		for _, c := range b.children[e.Rel] {
			if err := b.build(fd, filepath.Base(b.entries[c].Rel), c); err != nil {
				return err
			}
		}
		return b.finish(fd, path, e, times)
	}
	return fmt.Errorf("unknown kind of entry %q", e.Kind)
}

// finish sets owner, then ACLs, then mode, then time (setting an ACL rewrites the group bits of the mode): a change of owner clears setuid and setgid, and the entries made
// below a folder change its time.
func (b builder) finish(fd int, path string, e treeEntry, times []unix.Timeval) error {
	if err := b.ops.chown(fd, e.UID, e.GID); err != nil {
		return fmt.Errorf("restore the owner of %s: %w", path, err)
	}
	if err := restoreTreeACLs(fd, e); err != nil {
		return fmt.Errorf("restore the ACLs of %s: %w", path, err)
	}
	if err := unix.Fchmod(fd, e.Mode); err != nil {
		return fmt.Errorf("restore the permissions of %s: %w", path, err)
	}
	return unix.Futimes(fd, times)
}
