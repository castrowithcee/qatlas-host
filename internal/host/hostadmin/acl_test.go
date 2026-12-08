package hostadmin

import (
	"fmt"
	"os"
	"testing"
)

func TestFolderReadsAccessAndDefaultACL(t *testing.T) {
	h, dir := folderHost(t)
	uid, gid := os.Getuid(), os.Getgid()
	mask := uint16(4)
	access := RawACL{User: 7, Group: 7, Other: 0, Mask: &mask,
		Users: []ACLID{{uint32(uid), 6}, {31999, 1}}, Groups: []ACLID{{uint32(gid), 5}}}.Encode()
	def := RawACL{User: 7, Group: 5, Other: 0, Mask: &mask, Groups: []ACLID{{uint32(gid), 5}}}.Encode()
	h.Xattrs = func(string) ([]string, error) { return []string{XattrACLAccess, XattrACLDefault}, nil }
	h.Getxattr = func(_, name string) ([]byte, error) {
		return map[string][]byte{XattrACLAccess: access, XattrACLDefault: def}[name], nil
	}
	f, err := h.Folder(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f.AccessACL == nil || f.DefaultACL == nil || !f.GroupIsMask {
		t.Fatalf("%+v", f)
	}
	got := f.AccessACL.Entries
	names := fmt.Sprintf("%s %s %s %s", got[0].Name, got[1].Name, got[2].Kind, got[2].Name)
	if len(got) != 3 || names != "demo-owner 31999 group demo-owner-grp" {
		t.Fatalf("entries %+v", got)
	}
	// The mask limits what the entries grant: rw- becomes r--, and --x is cut to nothing.
	if got[0].Perms.String() != "rw-" || got[0].Effective.String() != "r--" || got[1].Effective.String() != "---" {
		t.Errorf("effective %+v", got)
	}
	if f.AccessACL.Mask.String() != "r--" || f.AccessACL.Group.String() != "rwx" || f.DefaultACL.Owner.String() != "rwx" {
		t.Errorf("%+v %+v", f.AccessACL, f.DefaultACL)
	}
}

func TestFolderWithoutACLHasNoACLModel(t *testing.T) {
	h, dir := folderHost(t)
	h.Xattrs = func(string) ([]string, error) { return []string{"user.note"}, nil }
	h.Getxattr = func(_, name string) ([]byte, error) { return nil, fmt.Errorf("must not be read: %s", name) }
	f, err := h.Folder(dir)
	if err != nil || f.AccessACL != nil || f.DefaultACL != nil || f.GroupIsMask {
		t.Fatalf("%v %+v", err, f)
	}
}

func TestFolderWithOnlyADefaultACLKeepsTheGroupLevel(t *testing.T) {
	h, dir := folderHost(t)
	h.Xattrs = func(string) ([]string, error) { return []string{XattrACLDefault}, nil }
	h.Getxattr = func(_, name string) ([]byte, error) {
		if name == XattrACLDefault {
			return RawACL{User: 7, Group: 5, Other: 5}.Encode(), nil
		}
		return nil, nil
	}
	f, err := h.Folder(dir)
	if err != nil || f.AccessACL != nil || f.DefaultACL == nil || f.GroupIsMask {
		t.Fatalf("%v %+v", err, f)
	}
}
