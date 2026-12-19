package backuptarget

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// badACL stands for an ACL of an archive that cannot be read: only an unpacking that keeps ACLs fails on it.
var badACL = []byte{0}

// archiveACLs reads the ACLs of an entry from the records restic and GNU tar write as text, or from raw attributes.
func archiveACLs(h *tar.Header) (access, def []byte) {
	read := func(text, raw string) []byte {
		if v := h.PAXRecords[text]; v != "" {
			acl, err := hostadmin.ParseACLText(v)
			if err != nil {
				return badACL
			}
			return acl
		}
		if v := h.PAXRecords[raw]; v != "" {
			return []byte(v)
		}
		return nil
	}
	return read("SCHILY.acl.access", "SCHILY.xattr."+hostadmin.XattrACLAccess),
		read("SCHILY.acl.default", "SCHILY.xattr."+hostadmin.XattrACLDefault)
}

// setACLs gives an unpacked file or folder the ACLs of the archive, when the unpacking keeps them.
func (k *Unpacker) setACLs(name string, e Entry) error {
	if !k.ACLs {
		return nil
	}
	for attr, acl := range map[string][]byte{hostadmin.XattrACLAccess: e.ACL, hostadmin.XattrACLDefault: e.DefaultACL} {
		if acl == nil || attr == hostadmin.XattrACLDefault && e.Kind != EntryDir {
			continue
		}
		if bytes.Equal(acl, badACL) {
			return fmt.Errorf("give %s its ACL: %w", e.Path, errors.New("the archive holds it in a form qhost does not understand"))
		}
		if err := unix.Lsetxattr(name, attr, acl, 0); err != nil {
			return fmt.Errorf("give %s its ACL: %w", e.Path, err)
		}
	}
	return nil
}
