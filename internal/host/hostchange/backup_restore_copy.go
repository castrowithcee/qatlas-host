package hostchange

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/oldaccounts"
	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
)

// The copy that the steps of the restore of a host share: one path of a snapshot, extracted into the private folder,
// with the owners it has on this server and without what must not come back. The steps place it from there.

const xattrCapability = "security.capability"

// restoreFrom is the snapshot a step reads and the numbers of both servers.
type restoreFrom struct {
	name, snapshot string
	target         backuptarget.Target
	numbers        oldaccounts.Numbers
}

// newRestoreFrom refuses while the accounts of the snapshot are not restored, since nothing tells who owns a file.
func newRestoreFrom(action, target, snapshot string) (restoreFrom, error) {
	name, t, snapshot, err := restoreSource(action, []string{target, snapshot})
	if err != nil {
		return restoreFrom{}, err
	}
	numbers, err := RestoredNumbers(target, snapshot)
	return restoreFrom{name: name, snapshot: snapshot, target: t, numbers: numbers}, err
}

// copyRules say what a step never takes over.
type copyRules struct {
	// leaveOut says why the path of the snapshot stays out, empty when it comes back.
	leaveOut func(p string, mode fs.FileMode) string
	// noRights says that files at the path never get the setuid or setgid bit or file capabilities.
	noRights func(p string) bool
}

// ownedCopy is a path of a snapshot in the private folder. Dir is where it lies; the notes say what was left out or
// lost a right, each with an example path.
type ownedCopy struct {
	Dir     string
	unowned notedPaths
	left    notedPaths
	rights  notedPaths
}

// restoreChown gives an entry of the private folder its owner; tests replace it.
var restoreChown = os.Lchown

// endCutOff ends the extract of a run that was cut off, as when its login died: systemd runs it on, so it still holds the
// name of its unit and fills the private folder, whatever its target is. The caller holds the lock of the journal, so no
// other run needs it.
func endCutOff(ctx context.Context) error {
	_, err := sourceOutput(ctx, backuptarget.StopArgv("restore"))
	return because("end the extract of a run that was cut off", err)
}

// dropStage removes the private folder at the end of a run. When systemd-run fails its unit can still fill it, and that
// one ends even when the run was canceled.
func dropStage(ctx context.Context) error {
	if err := endCutOff(context.WithoutCancel(ctx)); err != nil {
		return err
	}
	return os.RemoveAll(unpackStage)
}

// freshStage are the commands that end such an extract and make the private folder anew.
func freshStage(dir string) []Command {
	return []Command{
		{Argv: backuptarget.StopArgv("restore")},
		{Argv: []string{"rm", "-rf", "--", dir}},
		{Argv: []string{"mkdir", "-p", "-m", "0700", "--", dir}},
	}
}

// fetch extracts the path p and gives everything in it the owners of this server. The private folder is made anew, so
// only one copy exists at a time; the caller removes it. With only, just these paths below p are extracted, which the
// snapshot must hold.
func (f restoreFrom) fetch(ctx context.Context, p string, rules copyRules, only ...string) (*ownedCopy, error) {
	if len(only) == 0 {
		only = []string{p}
	}
	if err := endCutOff(ctx); err != nil {
		return nil, err
	}
	if err := os.RemoveAll(unpackStage); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(unpackStage, 0o700); err != nil {
		return nil, err
	}
	argv := backuptarget.UnitArgv(f.name, f.target, "restore", func(r backuptarget.Repo) []string {
		// borg would otherwise translate the owners by name, before the numbers are rewritten here.
		r.NumericIDs = true
		return r.Extract(f.snapshot, unpackStage, only...)
	})
	if _, err := sourceOutput(ctx, argv); err != nil {
		return nil, because("extract it from the snapshot", err)
	}
	c := &ownedCopy{Dir: unpackStage + p}
	// Every folder above the path must be a real one, or the copy would be somewhere else.
	for dir := path.Dir(p); ; dir = path.Dir(dir) {
		if fi, err := os.Lstat(unpackStage + dir); err != nil || !fi.IsDir() {
			return nil, fmt.Errorf("the snapshot does not hold %s in real folders", p)
		}
		if dir == "/" {
			break
		}
	}
	if _, err := os.Lstat(c.Dir); err != nil {
		return nil, fmt.Errorf("the snapshot does not hold %s", p)
	}
	return c, c.own(ctx, f.numbers, rules)
}

// own walks the copy, which nobody but root can change. A file with several names is rewritten once, or its new number
// would be read as an old one.
func (c *ownedCopy) own(ctx context.Context, numbers oldaccounts.Numbers, rules copyRules) error {
	seen := map[[2]uint64]bool{}
	return filepath.WalkDir(c.Dir, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		var st unix.Stat_t
		if err := unix.Lstat(name, &st); err != nil {
			return err
		}
		p := name[len(unpackStage):]
		info, err := d.Info()
		if err != nil {
			return err
		}
		if reason := leftOut(p, info.Mode(), rules); reason != "" {
			c.left.add(reason, p)
			if err := os.RemoveAll(name); err != nil {
				return err
			}
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if id := [2]uint64{uint64(st.Dev), st.Ino}; !d.IsDir() {
			if seen[id] {
				return nil
			}
			seen[id] = true
		}
		return c.ownOne(name, p, info.Mode(), st, numbers, rules)
	})
}

func leftOut(p string, mode fs.FileMode, rules copyRules) string {
	if mode&fs.ModeDevice != 0 {
		return "device files are never restored"
	}
	if mode&(fs.ModeSocket|fs.ModeNamedPipe) != 0 {
		return "sockets and pipes are made anew by their programs"
	}
	return rules.leaveOut(p, mode)
}

// ownOne gives one entry its owner.
func (c *ownedCopy) ownOne(name, p string, mode fs.FileMode, st unix.Stat_t, numbers oldaccounts.Numbers, rules copyRules) error {
	uid, gid, perm, owned := c.ownerHere(p, st, numbers)
	var attrs map[string][]byte
	if mode.IsRegular() || mode.IsDir() {
		var err error
		if attrs, err = c.rightsOf(name, p, owned, numbers); err != nil {
			return fmt.Errorf("read the attributes of %s: %w", p, err)
		}
	}
	if mode.IsRegular() {
		perm = c.keptRights(p, perm, attrs, rules)
	}
	if err := restoreChown(name, uid, gid); err != nil {
		return err
	}
	if mode&fs.ModeSymlink != 0 {
		return nil
	}
	return setRights(name, p, perm, attrs)
}

// ownerHere is the owner and mode an entry gets. Without an owner here (oldaccounts.Numbers) it goes to root and nobody
// else may use it, since its old number can belong to another account of this server.
func (c *ownedCopy) ownerHere(p string, st unix.Stat_t, numbers oldaccounts.Numbers) (uid, gid int, perm uint32, owned bool) {
	uid, userOK := numbers.UID(int(st.Uid))
	gid, groupOK := numbers.GID(int(st.Gid))
	perm = st.Mode & 0o7777
	if !userOK {
		uid, perm = 0, perm&^uint32(0o077|unix.S_ISUID|unix.S_ISGID)
	}
	if !groupOK {
		gid, perm = 0, perm&^uint32(0o070|unix.S_ISGID)
	}
	if !userOK || !groupOK {
		c.unowned.add(fmt.Sprintf("old owner %d:%d", st.Uid, st.Gid), p)
	}
	return uid, gid, perm, userOK && groupOK
}

// keptRights takes the setuid and setgid bit and the capabilities of a file where the rules give none, and notes it.
func (c *ownedCopy) keptRights(p string, perm uint32, attrs map[string][]byte, rules copyRules) uint32 {
	switch {
	case perm&(unix.S_ISUID|unix.S_ISGID) == 0 && attrs[xattrCapability] == nil:
	case rules.noRights(p):
		delete(attrs, xattrCapability)
		c.rights.add("lost its setuid, setgid or capability rights", p)
		return perm &^ uint32(unix.S_ISUID|unix.S_ISGID)
	default:
		c.rights.add("keeps setuid, setgid or capability rights", p)
	}
	return perm
}

// setRights sets the ACLs, the mode and the capabilities. The ACLs come before the mode, whose group bits are their
// mask; the change of the owner cleared bits and capabilities.
func setRights(name, p string, perm uint32, attrs map[string][]byte) error {
	for _, key := range []string{hostadmin.XattrACLAccess, hostadmin.XattrACLDefault} {
		if v := attrs[key]; v != nil {
			if err := unix.Lsetxattr(name, key, v, 0); err != nil {
				return fmt.Errorf("set the ACL of %s: %w", p, err)
			}
		}
	}
	if err := unix.Chmod(name, perm); err != nil {
		return err
	}
	if v := attrs[xattrCapability]; v != nil {
		return unix.Lsetxattr(name, xattrCapability, v, 0)
	}
	return nil
}

// rightsOf reads the ACLs and capabilities of an entry, the ACLs with the numbers of this server, and removes the
// ACLs from it. An entry without its owner keeps none of them.
func (c *ownedCopy) rightsOf(name, p string, owned bool, numbers oldaccounts.Numbers) (map[string][]byte, error) {
	out := map[string][]byte{}
	for _, key := range []string{hostadmin.XattrACLAccess, hostadmin.XattrACLDefault, xattrCapability} {
		v, err := readXattr(name, key)
		if err != nil || v == nil {
			if err != nil {
				return nil, err
			}
			continue
		}
		if key != xattrCapability {
			if err := unix.Lremovexattr(name, key); err != nil {
				return nil, err
			}
		}
		if !owned {
			c.rights.add("lost its ACL or capabilities with its owner", p)
			continue
		}
		if key != xattrCapability {
			var dropped int
			v, dropped, err = ownermap.MapACL(v, func(group bool, id uint32) (uint32, bool) {
				find := numbers.UID
				if group {
					find = numbers.GID
				}
				n, ok := find(int(id))
				return uint32(n), ok
			})
			if err != nil {
				return nil, err
			}
			if dropped > 0 {
				c.rights.add("lost ACL entries of accounts that are not here", p)
			}
		}
		out[key] = v
	}
	return out, nil
}

func readXattr(name, key string) ([]byte, error) {
	buf := make([]byte, 64<<10)
	n, err := unix.Lgetxattr(name, key, buf)
	if errors.Is(err, syscall.ENODATA) || errors.Is(err, syscall.ENOTSUP) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return buf[:n], nil
}
