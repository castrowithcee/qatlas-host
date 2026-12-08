package hostchange

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

func aclWith(group, mask uint16, users ...hostadmin.ACLID) []byte {
	return raw(hostadmin.RawACL{User: 7, Group: group, Other: 0, Mask: &mask, Users: users})
}

func TestSetPermissionsKeepsTheNamedEntriesAndUndoRestoresTheACLs(t *testing.T) {
	store := memXattrs{}
	f, _ := newACLFixture(t, store.ops())
	buildTree(t, f.root)
	deep := filepath.Join(f.root, "data", "deep")
	before := aclWith(7, 7, hostadmin.ACLID{ID: 1000, Perm: 6})
	def := aclWith(5, 5, hostadmin.ACLID{ID: 1000, Perm: 4})
	store.ops().set(deep, hostadmin.XattrACLAccess, before)
	store.ops().set(deep, hostadmin.XattrACLDefault, def)
	// The chmod of the change is not run here, so the group bits are the level it would have left.
	if err := os.Chmod(deep, 0o750); err != nil {
		t.Fatal(err)
	}

	res, err := f.runner.Apply(t.Context(), ActionFolderSetPermissions, f.args(f.root, "recursive"), nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	var st folderState
	if err := decodeState(res.Entry.Previous, &st); err != nil || len(st.ACLs) != 1 || st.ACLs[0].Path != deep ||
		!bytes.Equal(st.ACLs[0].Access, before) || !bytes.Equal(st.ACLs[0].Default, def) {
		t.Fatalf("recorded ACLs %+v %v", st.ACLs, err)
	}
	checkKeptACLs(t, store, f.root, def)

	undo, err := f.runner.Undo(t.Context(), res.Entry.ID)
	if err != nil || undo.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, undo.Entry)
	}
	if !bytes.Equal(store[deep+"\x00"+hostadmin.XattrACLAccess], before) || !bytes.Equal(store[deep+"\x00"+hostadmin.XattrACLDefault], def) {
		t.Error("undo did not put the ACLs back exactly")
	}
}

// checkKeptACLs: the owning group has the level of the change and the named user keeps read and write.
func checkKeptACLs(t *testing.T, store memXattrs, root string, def []byte) {
	t.Helper()
	deep := filepath.Join(root, "data", "deep")
	a := decoded(t, store[deep+"\x00"+hostadmin.XattrACLAccess])
	if a.Group != 5 || *a.Mask != 7 || len(a.Users) != 1 || a.Users[0].Perm != 6 {
		t.Errorf("access ACL %+v mask %d", a, *a.Mask)
	}
	if !bytes.Equal(store[deep+"\x00"+hostadmin.XattrACLDefault], def) {
		t.Error("the default ACL changed")
	}
	if _, ok := store[filepath.Join(root, "data")+"\x00"+hostadmin.XattrACLAccess]; ok {
		t.Error("a folder without an ACL got one")
	}
}

func TestKeepGroupACLWithoutNamedEntriesChangesNothing(t *testing.T) {
	store := memXattrs{}
	dir := t.TempDir()
	minimal := raw(hostadmin.RawACL{User: 7, Group: 5, Other: 0})
	store.ops().set(dir, hostadmin.XattrACLAccess, minimal)
	if err := keepGroupACL(store.ops(), folderEntry{Path: dir, Kind: "dir", Mode: 0o750}); err != nil || !bytes.Equal(store[dir+"\x00"+hostadmin.XattrACLAccess], minimal) {
		t.Fatalf("%v", err)
	}
	if err := keepGroupACL(store.ops(), folderEntry{Path: dir + "/none", Kind: "file", Mode: 0o640}); err != nil || len(store) != 1 {
		t.Fatalf("%v", err)
	}
}

// A journal entry of folder.set-permissions as earlier versions wrote it has no ACL field.
func TestSetPermissionsUndoOfAnEntryWithoutACLFields(t *testing.T) {
	f := newFolderFixture(t)
	prev := fmt.Sprintf(`{"path":%q,"recursive":false,"entries":[{"path":%q,"kind":"dir","uid":4242,"gid":4343,"mode":493}]}`, f.root, f.root)
	def, _ := f.runner.Registry.Lookup(ActionFolderSetPermissions)
	plan, err := def.Inverse(json.RawMessage(prev))
	if err != nil {
		t.Fatal(err)
	}
	want := "chown -h -- 4242:4343 " + f.root + "\nchmod -- 0755 " + f.root
	if got := strings.Join(displays(plan.Commands), "\n"); got != want {
		t.Fatalf("got %q", got)
	}
}

// fdFake keeps the ACL attributes of the test files in memory, by inode, and records what a restore sets.
type fdFake struct {
	attrs map[string][]byte
	sets  map[string][]byte
}

func installFdFake(t *testing.T) *fdFake {
	t.Helper()
	fake := &fdFake{attrs: map[string][]byte{}, sets: map[string][]byte{}}
	old := fdXattrs
	t.Cleanup(func() { fdXattrs = old })
	fdXattrs = systemFdXattrs{
		get: func(fd int, name string) ([]byte, error) {
			var st unix.Stat_t
			if err := unix.Fstat(fd, &st); err != nil {
				return nil, err
			}
			return fake.attrs[fmt.Sprintf("%d\x00%s", st.Ino, name)], nil
		},
		set: func(fd int, name string, v []byte) error {
			p, err := os.Readlink(fmt.Sprintf("/proc/self/fd/%d", fd))
			fake.sets[p+"\x00"+name] = v
			return err
		},
	}
	return fake
}

func (fk *fdFake) put(t *testing.T, path, name string, v []byte) {
	t.Helper()
	fk.attrs[fmt.Sprintf("%d\x00%s", statOf(t, path).Ino, name)] = v
}

// restored finds the value set for the entry whose restore path ends with suffix, or with an empty suffix for
// the top of the tree, which is built as a direct child of parent under a temporary name.
func (fk *fdFake) restored(name, suffix, parent string) []byte {
	for k, v := range fk.sets {
		p, n, _ := strings.Cut(k, "\x00")
		if n == name && ((suffix != "" && strings.HasSuffix(p, suffix)) || (suffix == "" && filepath.Dir(p) == parent)) {
			return v
		}
	}
	return nil
}

func TestFileRemoveUndoRestoresTheACLs(t *testing.T) {
	f := newFileFixture(t)
	fake := installFdFake(t)
	data := filepath.Join(f.root, "data")
	mkdir(t, data, 0o750)
	mkdir(t, filepath.Join(data, "sub"), 0o700)
	mkfile(t, filepath.Join(data, "a.txt"), "demo\n", 0o640)
	mkfile(t, filepath.Join(data, "plain.txt"), "demo\n", 0o640)
	if err := os.Symlink("a.txt", filepath.Join(data, "ln")); err != nil {
		t.Fatal(err)
	}
	topAccess, topDefault := aclWith(5, 7, hostadmin.ACLID{ID: 1000, Perm: 6}), aclWith(5, 5, hostadmin.ACLID{ID: 1000, Perm: 4})
	fileAccess, subDefault := aclWith(4, 6, hostadmin.ACLID{ID: 2000, Perm: 6}), aclWith(7, 7, hostadmin.ACLID{ID: 2000, Perm: 7})
	fake.put(t, data, hostadmin.XattrACLAccess, topAccess)
	fake.put(t, data, hostadmin.XattrACLDefault, topDefault)
	fake.put(t, filepath.Join(data, "a.txt"), hostadmin.XattrACLAccess, fileAccess)
	fake.put(t, filepath.Join(data, "sub"), hostadmin.XattrACLDefault, subDefault)

	res := f.change(t, ActionFileRemove, data)
	var st removeState
	if err := decodeState(res.Entry.Previous, &st); err != nil || len(st.Entries) != 5 {
		t.Fatalf("%v, %d entries", err, len(st.Entries))
	}
	if n := countTreeACLs(st); n != 3 {
		t.Errorf("%d entries with ACLs, want 3", n)
	}
	if undo := f.undo(t, res.Entry.ID); undo.Entry.Result != ResultApplied {
		t.Fatalf("undo %+v", undo.Entry)
	}
	if len(fake.sets) != 4 {
		t.Errorf("%d attributes restored, want 4: %v", len(fake.sets), fake.sets)
	}
	for _, want := range []struct {
		name, suffix string
		value        []byte
	}{
		{hostadmin.XattrACLAccess, "/a.txt", fileAccess},
		{hostadmin.XattrACLDefault, "/sub", subDefault},
	} {
		if got := fake.restored(want.name, want.suffix, f.root); !bytes.Equal(got, want.value) {
			t.Errorf("%s of %s not restored", want.name, want.suffix)
		}
	}
	if got := fake.restored(hostadmin.XattrACLAccess, "", f.root); !bytes.Equal(got, topAccess) {
		t.Error("the access ACL of the top folder is not restored")
	}
	if got := fake.restored(hostadmin.XattrACLDefault, "", f.root); !bytes.Equal(got, topDefault) {
		t.Error("the default ACL of the top folder is not restored")
	}
	if modeOf(t, data) != 0o750 || modeOf(t, filepath.Join(data, "a.txt")) != 0o640 {
		t.Error("the mode must come back after the ACLs")
	}
}

func countTreeACLs(st removeState) int {
	n := 0
	for _, e := range st.Entries {
		if e.ACL != nil || e.DefaultACL != nil {
			n++
		}
	}
	return n
}

// A journal entry of file.remove as earlier versions wrote it has no ACL fields.
func TestFileRemoveUndoOfAnEntryWithoutACLFields(t *testing.T) {
	f := newFileFixture(t)
	p := filepath.Join(f.root, "old.conf")
	prev := fmt.Sprintf(`{"path":%q,"entries":[{"rel":"","kind":"file","uid":%d,"gid":%d,"mode":416,"mtime":1800000000000000000,"content":"YT0xCg=="}]}`,
		p, os.Getuid(), os.Getgid())
	plan, err := inverseRemove(json.RawMessage(prev))
	if err != nil {
		t.Fatal(err)
	}
	if err := runFileStep(plan.Commands[0], f.ops()); err != nil {
		t.Fatal(err)
	}
	if content(t, p) != "a=1\n" || modeOf(t, p) != 0o640 {
		t.Errorf("restored %q mode %04o", content(t, p), modeOf(t, p))
	}
}
