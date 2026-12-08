package hostchange

import (
	"errors"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// fdXattrs reads and writes the ACL attributes of an open file or folder, so that no link on the way can be
// followed; tests replace it.
var fdXattrs = systemFdXattrs{get: fgetxattr, set: func(fd int, name string, v []byte) error {
	return unix.Fsetxattr(fd, name, v, 0)
}}

type systemFdXattrs struct {
	// get returns nil when the attribute is not there or the file system has none.
	get func(fd int, name string) ([]byte, error)
	set func(fd int, name string, value []byte) error
}

func fgetxattr(fd int, name string) ([]byte, error) {
	for size := 128; ; size *= 2 {
		buf := make([]byte, size)
		n, err := unix.Fgetxattr(fd, name, buf)
		switch {
		case errors.Is(err, unix.ENODATA), errors.Is(err, unix.ENOTSUP):
			return nil, nil
		case errors.Is(err, unix.ERANGE):
			continue
		case err != nil:
			return nil, err
		}
		return buf[:n], nil
	}
}

// readACLs records the access ACL of the open entry and, for a folder, its default ACL.
func (s *scanner) readACLs(fd int, e *scanned) error {
	if !s.o.acls {
		return nil
	}
	var err error
	if e.acl, err = fdXattrs.get(fd, hostadmin.XattrACLAccess); err != nil {
		return err
	}
	if e.kind == kindDir {
		e.defaultACL, err = fdXattrs.get(fd, hostadmin.XattrACLDefault)
	}
	return err
}

func restoreTreeACLs(fd int, e treeEntry) error {
	for name, v := range map[string][]byte{hostadmin.XattrACLAccess: e.ACL, hostadmin.XattrACLDefault: e.DefaultACL} {
		if v == nil {
			continue
		}
		if err := fdXattrs.set(fd, name, v); err != nil {
			return err
		}
	}
	return nil
}

// usableTreeACLs checks the recorded ACLs of one entry: a link has none and only a folder has a default.
func usableTreeACLs(e treeEntry) bool {
	if (e.Kind == kindLink && e.ACL != nil) || (e.Kind != kindDir && e.DefaultACL != nil) {
		return false
	}
	for _, raw := range [][]byte{e.ACL, e.DefaultACL} {
		if _, err := hostadmin.DecodeACL(raw); raw != nil && err != nil {
			return false
		}
	}
	return true
}

// listFolder reads the ACLs of the folder that scan just added and lists what lies in it.
func (s *scanner) listFolder(fd int, path string) ([]string, error) {
	if err := s.readACLs(fd, &s.out.entries[len(s.out.entries)-1]); err != nil {
		return nil, err
	}
	return listNames(fd, path)
}
