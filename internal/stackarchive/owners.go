package stackarchive

import (
	"archive/tar"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

// open opens a folder to read. The user of a rootless engine can swap any folder on the way for a link, so none is
// followed on any level then.
func (a *archiver) open(base, rel string) (*nofollow.Dir, error) {
	if a.ids == nil {
		return nofollow.Open(base, rel)
	}
	return nofollow.Open("/", strings.TrimPrefix(path.Join("/", base, rel), "/"))
}

// holds refuses an entry that does not belong to the rootless engine: while something is written at once, else once
// everything was looked at.
func (a *archiver) holds(o ownermap.Owners, name string) error {
	if a.ids == nil {
		return nil
	}
	err := a.ids.Holds(o)
	if err != nil && a.tw != nil {
		return fmt.Errorf("%s changed its owner while it was read: %w", name, err)
	}
	a.foreign.Add(err, strings.TrimSuffix(name, "/"))
	return nil
}

// owners checks the owner of the entry and puts the ACLs of the open f into it.
func (a *archiver) owners(f *os.File, h *tar.Header) error {
	o := ownermap.Owners{UID: h.Uid, GID: h.Gid}
	for attr, to := range map[string]*[]byte{hostadmin.XattrACLAccess: &o.ACL, hostadmin.XattrACLDefault: &o.DefaultACL} {
		n, err := unix.Fgetxattr(int(f.Fd()), attr, nil)
		if errors.Is(err, unix.ENODATA) || errors.Is(err, unix.ENOTSUP) {
			continue
		}
		b := make([]byte, n)
		if err == nil {
			n, err = unix.Fgetxattr(int(f.Fd()), attr, b)
		}
		if err != nil {
			return fmt.Errorf("read the ACL of %s: %w", h.Name, err)
		}
		*to = b[:n]
		if h.PAXRecords == nil {
			h.PAXRecords = map[string]string{}
		}
		h.PAXRecords["SCHILY.xattr."+attr] = string(b[:n])
	}
	return a.holds(o, h.Name)
}

func (a *archiver) foreignErr() error {
	if err := a.foreign.Err(); err != nil {
		return fmt.Errorf("the archive takes only what belongs to the user and the containers of the rootless engine: %w. "+
			"Give these files to the user of the engine with 'sudo chown -h', or move what is not of the stack out of its folder", err)
	}
	return nil
}
