package hostchange

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// memXattrs keeps the ACL attributes in memory, so that no test depends on the file system under the
// temporary folder.
type memXattrs map[string][]byte

func (m memXattrs) ops() aclOps {
	return aclOps{
		get: func(path, name string) ([]byte, error) { return m[path+"\x00"+name], nil },
		set: func(path, name string, v []byte) error { m[path+"\x00"+name] = v; return nil },
		remove: func(path, name string) error {
			delete(m, path+"\x00"+name)
			return nil
		},
	}
}

// aclWorld runs the ACL steps as the real executor does, with the ops and accounts of the test.
type aclWorld struct {
	folderWorld
	ops      aclOps
	accounts *hostadmin.Host
}

func (w *aclWorld) Run(_ context.Context, c Command) ([]byte, error) {
	w.calls = append(w.calls, c.Display())
	switch c.Argv[0] {
	case stepFolderACLEdit:
		return nil, runACLEdit(c, w.ops.orSystem(), w.accounts)
	case stepFolderACLRestore:
		return nil, runACLRestore(c, w.ops.orSystem())
	case stepFolderACLGroup:
		return nil, runACLGroup(c, w.ops.orSystem())
	}
	if !c.Builtin {
		return nil, nil // chown and chmod change nothing in these tests
	}
	return nil, fmt.Errorf("unexpected command %s", c.Display())
}

func newACLFixture(t *testing.T, ops aclOps) (*folderFixture, *aclWorld) {
	t.Helper()
	f := newFolderFixture(t)
	reg := NewRegistry()
	if err := RegisterFolderActions(reg, FolderHost{Accounts: f.accounts, acl: ops}); err != nil {
		t.Fatal(err)
	}
	w := &aclWorld{ops: ops, accounts: f.accounts}
	f.runner.Registry, f.runner.Exec = reg, w
	return f, w
}

func raw(a hostadmin.RawACL) []byte { return a.Encode() }

func TestACLCodecRoundTrip(t *testing.T) {
	mask := uint16(6)
	a := hostadmin.RawACL{User: 7, Group: 5, Other: 0, Mask: &mask,
		Users: []hostadmin.ACLID{{ID: 2000, Perm: 6}, {ID: 1000, Perm: 4}}, Groups: []hostadmin.ACLID{{ID: 50, Perm: 1}}}
	b := a.Encode()
	back, err := hostadmin.DecodeACL(b)
	if err != nil || !bytes.Equal(back.Encode(), b) || back.Users[0].ID != 1000 || *back.Mask != 6 {
		t.Fatalf("%+v %v", back, err)
	}
	for name, bad := range map[string][]byte{
		"empty": nil, "version": {1, 0, 0, 0}, "cut": b[:len(b)-1],
		"no mask": hostadmin.RawACL{User: 6, Group: 4, Other: 4, Users: a.Users}.Encode(),
	} {
		if _, err := hostadmin.DecodeACL(bad); err == nil {
			t.Errorf("%s decoded", name)
		}
	}
}

func idEdits(t *testing.T, args ...string) []idEdit {
	t.Helper()
	edits, err := parseACLEdits(args)
	if err != nil {
		t.Fatal(err)
	}
	var out []idEdit
	for _, e := range edits {
		id := uint32(1000)
		if e.Name == "demo-group" {
			id = 50
		}
		out = append(out, idEdit{e, id})
	}
	return out
}

func decoded(t *testing.T, b []byte) hostadmin.RawACL {
	t.Helper()
	a, err := hostadmin.DecodeACL(b)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestEditACLFirstEntryMakesMask(t *testing.T) {
	base := hostadmin.RawACL{User: 7, Group: 5, Other: 0}
	v, write, err := editACL(nil, base, idEdits(t, "access:user:demo-user=rw-"), false)
	if err != nil || !write {
		t.Fatal(err, write)
	}
	a := decoded(t, v)
	if *a.Mask != 7 || a.Group != 5 || a.Users[0].Perm != 6 {
		t.Fatalf("%+v mask %d", a, *a.Mask)
	}
}

func TestEditACLWidensButNeverNarrowsTheMask(t *testing.T) {
	mask := uint16(4)
	cur := raw(hostadmin.RawACL{User: 7, Group: 4, Mask: &mask, Users: []hostadmin.ACLID{{ID: 1000, Perm: 4}}})
	v, _, err := editACL(cur, hostadmin.RawACL{}, idEdits(t, "access:user:demo-user=rw-"), false)
	if err != nil {
		t.Fatal(err)
	}
	if a := decoded(t, v); *a.Mask != 6 || a.Users[0].Perm != 6 {
		t.Fatalf("%+v", a)
	}
	v, _, _ = editACL(v, hostadmin.RawACL{}, idEdits(t, "access:user:demo-user=r--"), false)
	if a := decoded(t, v); *a.Mask != 6 || a.Users[0].Perm != 4 {
		t.Fatalf("narrowed: %+v", a)
	}
}

func TestEditACLRemovingTheLastEntryKeepsGroupAccess(t *testing.T) {
	mask := uint16(4)
	cur := raw(hostadmin.RawACL{User: 7, Group: 7, Mask: &mask, Users: []hostadmin.ACLID{{ID: 1000, Perm: 4}}})
	v, write, err := editACL(cur, hostadmin.RawACL{}, idEdits(t, "access:user:demo-user=remove"), false)
	if err != nil || !write {
		t.Fatal(err, write)
	}
	// The owning group only ever had read through the mask; it must not gain write and execute.
	if a := decoded(t, v); a.Mask != nil || a.Group != 4 || len(a.Users) != 0 {
		t.Fatalf("%+v", a)
	}
	if _, write, _ := editACL(nil, hostadmin.RawACL{User: 6}, idEdits(t, "access:user:demo-user=remove"), false); write {
		t.Error("removing from nothing wrote")
	}
}

func TestEditACLDefault(t *testing.T) {
	base := hostadmin.RawACL{User: 7, Group: 5, Other: 5}
	v, write, err := editACL(nil, base, idEdits(t, "default:group:demo-group=r-x"), true)
	if err != nil || !write {
		t.Fatal(err, write)
	}
	if a := decoded(t, v); a.Groups[0].ID != 50 || a.Mask == nil || a.User != 7 || a.Other != 5 {
		t.Fatalf("%+v", a)
	}
	v, write, _ = editACL(v, base, idEdits(t, "default:group:demo-group=remove"), true)
	if v != nil || !write {
		t.Errorf("an empty default must be removed: %v %v", v, write)
	}
}

func TestACLPlanRefusesBadArguments(t *testing.T) {
	f, _ := newACLFixture(t, memXattrs{}.ops())
	for name, args := range map[string][]string{
		"no edit":        {f.root},
		"bad scope":      {f.root, "both:user:demo-user=r--"},
		"bad kind":       {f.root, "access:other:demo-user=r--"},
		"bad perms":      {f.root, "access:user:demo-user=rwz"},
		"bad name":       {f.root, "access:user:Demo User=r--"},
		"twice":          {f.root, "access:user:demo-user=r--", "access:user:demo-user=remove"},
		"relative":       {"srv/demo", "access:user:demo-user=r--"},
		"option twice":   {f.root, "access:user:demo-user=r--", "recursive", "recursive"},
		"unknown":        {f.root, "access:user:demo-user=r--", "force"},
		"system path":    {"/etc/demo", "access:user:demo-user=r--"},
		"virtual":        {"/proc/demo", "access:user:demo-user=r--", "system-path"},
		"system root":    {"/etc", "access:user:demo-user=r--", "system-path", "recursive"},
		"too many edits": append([]string{f.root}, strings.Split(strings.Repeat("access:user:a=r--,", MaxACLEdits+1), ",")[:MaxACLEdits+1]...),
	} {
		if _, err := f.runner.Registry.Describe(ActionFolderSetACL, args, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	plan, err := f.runner.Registry.Describe(ActionFolderSetACL, ACLArgs(ACLRequest{
		Path: f.root, Edits: []string{"access:user:demo-user=rw-", "default:group:demo-group=remove"}, Recursive: true}), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "Change the ACLs of " + f.root + " and everything below it: user demo-user gets read and write; " +
		"for new files, the entry of group demo-group is removed."
	if plan.Sentence != want {
		t.Errorf("sentence %q", plan.Sentence)
	}
	if got := plan.Commands[0].Display(); got != "[builtin] folder-acl-edit "+f.root+" recursive access:user:demo-user=rw- default:group:demo-group=remove" {
		t.Errorf("command %q", got)
	}
}

func checkRecursiveACLs(t *testing.T, store memXattrs, root string) {
	t.Helper()
	file := filepath.Join(root, "data", "a.txt")
	if a := decoded(t, store[file+"\x00"+hostadmin.XattrACLAccess]); a.Users[0].ID != 4242 || a.Users[0].Perm != 6 {
		t.Errorf("file access %+v", a)
	}
	if _, ok := store[file+"\x00"+hostadmin.XattrACLDefault]; ok {
		t.Error("a file got a default ACL")
	}
	deep := filepath.Join(root, "data", "deep")
	if a := decoded(t, store[deep+"\x00"+hostadmin.XattrACLDefault]); a.Groups[0].ID != 4343 || len(a.Users) != 1 {
		t.Errorf("deep default %+v", a)
	}
	if _, ok := store[filepath.Join(root, "data", "ln")+"\x00"+hostadmin.XattrACLAccess]; ok {
		t.Error("a link got an ACL")
	}
}

func TestSetACLRecursiveAndUndoRestoreExactly(t *testing.T) {
	store := memXattrs{}
	f, _ := newACLFixture(t, store.ops())
	buildTree(t, f.root)
	// One folder already has ACLs, the others have none.
	mask := uint16(5)
	before := raw(hostadmin.RawACL{User: 7, Group: 5, Other: 5, Mask: &mask, Users: []hostadmin.ACLID{{ID: 1, Perm: 5}}})
	deep := filepath.Join(f.root, "data", "deep")
	store.ops().set(deep, hostadmin.XattrACLAccess, before)
	store.ops().set(deep, hostadmin.XattrACLDefault, before)
	snapshot := map[string][]byte{}
	for k, v := range store {
		snapshot[k] = v
	}

	res, err := f.runner.Apply(context.Background(), ActionFolderSetACL,
		[]string{f.root, "access:user:demo-user=rw-", "default:group:demo-group=r-x", "recursive"}, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.Reversible {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	var st aclState
	if err := decodeState(res.Entry.Previous, &st); err != nil || len(st.Entries) != 8 {
		t.Fatalf("%v, %d entries", err, len(st.Entries))
	}
	checkRecursiveACLs(t, store, f.root)

	undo, err := f.runner.Undo(context.Background(), res.Entry.ID)
	if err != nil || undo.Entry.Result != ResultApplied || undo.Entry.Check != CheckPassed {
		t.Fatalf("%v %+v", err, undo.Entry)
	}
	if len(store) != len(snapshot) {
		t.Errorf("%d attributes after the undo, want %d", len(store), len(snapshot))
	}
	for k, v := range snapshot {
		if !bytes.Equal(store[k], v) {
			t.Errorf("%q not restored", k)
		}
	}
}

func TestSetACLSingleFolderLeavesTheContent(t *testing.T) {
	store := memXattrs{}
	f, _ := newACLFixture(t, store.ops())
	buildTree(t, f.root)
	if _, err := f.runner.Apply(context.Background(), ActionFolderSetACL, []string{f.root, "access:group:demo-group=r-x"}, nil); err != nil {
		t.Fatal(err)
	}
	if len(store) != 1 {
		t.Errorf("%d attributes set, want 1", len(store))
	}
}

func TestSetACLRefusals(t *testing.T) {
	f, _ := newACLFixture(t, memXattrs{}.ops())
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"unknown user":  {[]string{f.root, "access:user:demo-nobody=r--"}, "no local user demo-nobody"},
		"unknown group": {[]string{f.root, "access:group:demo-nobody=r--"}, "no local group demo-nobody"},
		"missing":       {[]string{filepath.Join(f.root, "gone"), "access:user:demo-user=r--"}, "does not exist"},
	} {
		_, err := f.runner.Apply(context.Background(), ActionFolderSetACL, tc.args, nil)
		var refused *RefusedError
		if !errors.As(err, &refused) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	link := filepath.Join(filepath.Dir(f.root), "link")
	if err := os.Symlink(f.root, link); err != nil {
		t.Fatal(err)
	}
	if _, err := f.runner.Apply(context.Background(), ActionFolderSetACL, []string{link, "access:user:demo-user=r--"}, nil); err == nil ||
		!strings.Contains(err.Error(), "link") {
		t.Errorf("link: %v", err)
	}
}

func TestSetACLRefusesMoreThanTheLimit(t *testing.T) {
	f, _ := newACLFixture(t, memXattrs{}.ops())
	for i := 0; i <= MaxFolderEntries; i++ {
		if err := os.WriteFile(filepath.Join(f.root, fmt.Sprintf("f%05d", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{f.root, "access:user:demo-user=r--"}
	if _, err := f.runner.Apply(context.Background(), ActionFolderSetACL, append(args, "recursive"), nil); err == nil ||
		!strings.Contains(err.Error(), "more than 5000 entries") {
		t.Errorf("recursive: %v", err)
	}
	if _, err := f.runner.Apply(context.Background(), ActionFolderSetACL, args, nil); err != nil {
		t.Errorf("single: %v", err)
	}
}

func TestSetACLCheckFailsWhenAnEditDidNotStick(t *testing.T) {
	store := memXattrs{}
	ops := store.ops()
	ops.set = func(string, string, []byte) error { return nil } // silently ignores the write
	f, _ := newACLFixture(t, ops)
	res, err := f.runner.Apply(context.Background(), ActionFolderSetACL, []string{f.root, "access:user:demo-user=r--"}, nil)
	if err == nil && res.Entry.Result == ResultApplied {
		t.Fatalf("a change that did not stick was accepted: %+v", res.Entry)
	}
}

func skipWithoutACLs(t *testing.T, dir string) {
	t.Helper()
	probe := filepath.Join(dir, "probe")
	if err := os.WriteFile(probe, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	mask := uint16(4)
	acl := raw(hostadmin.RawACL{User: 6, Group: 4, Other: 4, Mask: &mask, Users: []hostadmin.ACLID{{ID: 4242, Perm: 4}}})
	if err := unix.Setxattr(probe, hostadmin.XattrACLAccess, acl, 0); err != nil {
		t.Skipf("this file system takes no ACLs: %v", err)
	}
	if err := os.Remove(probe); err != nil {
		t.Fatal(err)
	}
}

// The real file system takes the attributes the kernel keeps ACLs in, including the mode bits that follow.
func TestSetACLOnTheRealFileSystem(t *testing.T) {
	f, _ := newACLFixture(t, aclOps{})
	skipWithoutACLs(t, f.root)
	buildTree(t, f.root)
	h := &hostadmin.Host{PasswdPath: f.accounts.PasswdPath, GroupPath: f.accounts.GroupPath, Now: f.accounts.Now}
	args := []string{f.root, "access:user:demo-user=rwx", "default:group:demo-group=r-x", "recursive"}
	res, err := f.runner.Apply(context.Background(), ActionFolderSetACL, args, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	checkRealACLs(t, h, filepath.Join(f.root, "data"), true)
	if undo, err := f.runner.Undo(context.Background(), res.Entry.ID); err != nil || undo.Entry.Check != CheckPassed {
		t.Fatalf("%v %+v", err, undo.Entry)
	}
	checkRealACLs(t, h, filepath.Join(f.root, "data"), false)
}

func checkRealACLs(t *testing.T, h *hostadmin.Host, path string, set bool) {
	t.Helper()
	got, err := h.Folder(path)
	if err != nil {
		t.Fatal(err)
	}
	if !set {
		if got.AccessACL != nil || got.DefaultACL != nil || got.GroupIsMask || got.Mode != "0755" {
			t.Fatalf("not back to nothing: %+v", got)
		}
		return
	}
	if got.AccessACL == nil || got.DefaultACL == nil || !got.GroupIsMask {
		t.Fatalf("%+v", got)
	}
	if got.AccessACL.Entries[0].Name != "demo-user" || got.DefaultACL.Entries[0].Name != "demo-group" {
		t.Errorf("%+v %+v", got.AccessACL, got.DefaultACL)
	}
}
