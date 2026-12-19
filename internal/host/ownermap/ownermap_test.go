package ownermap

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/idmap"
)

func ns(t *testing.T, uid, gid string) Namespace {
	t.Helper()
	u, err1 := idmap.ParseArg(uid)
	g, err2 := idmap.ParseArg(gid)
	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	n, err := Check(Namespace{UID: u, GID: g})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestShiftTurnsHostNumbersIntoThoseOfTheContainers(t *testing.T) {
	s := Shift{From: ns(t, "0:1000:1,1:100000:65536", "0:1000:1,1:200000:65536"), To: ns(t, "0:1200:1,1:300000:1000", "0:1200:1,1:300000:65536")}
	for _, c := range []struct {
		kind string
		id   uint32
		want uint32
		bad  string
	}{
		{kindUser, 1000, 0, ""}, {kindUser, 100998, 999, ""}, {kindGroup, 200998, 999, ""}, {kindGroup, 265535, 65536, ""},
		{kindUser, 0, 0, "user ID 0 is outside"}, {kindUser, 1001, 0, "outside the range"}, {kindGroup, 100998, 0, "group ID 100998 is outside"},
		{kindUser, 101001, 0, "101001, 1002 in the containers, does not fit"}, {kindUser, 4294967295, 0, "outside"},
	} {
		got, err := s.inside(c.kind, c.id)
		if c.bad == "" && (err != nil || got != c.want) || c.bad != "" && (err == nil || !strings.Contains(err.Error(), c.bad)) {
			t.Errorf("%s %d: %d, %v", c.kind, c.id, got, err)
		}
	}
}

func TestANamespaceWithRootOfTheHostIsRefused(t *testing.T) {
	for name, m := range map[string]idmap.Map{"default": idmap.Default(), "root": {{Inside: 5, Outside: 0, Count: 1}}, "empty": {},
		"beyond": {{Inside: 0, Outside: 4294967000, Count: 1000}}, "twice": {{Inside: 0, Outside: 1000, Count: 5}, {Inside: 9, Outside: 1002, Count: 5}}} {
		good := idmap.Map{{Inside: 0, Outside: 1000, Count: 1}}
		if _, err := Check(Namespace{UID: m, GID: good}); err == nil {
			t.Errorf("%s: accepted as user IDs", name)
		}
		if _, err := Check(Namespace{UID: good, GID: m}); err == nil {
			t.Errorf("%s: accepted as group IDs", name)
		}
	}
}

// acl builds an ACL as the kernel keeps it from tag, permission and ID of each entry.
func acl(entries ...[3]uint32) []byte {
	b := binary.LittleEndian.AppendUint32(nil, aclVersion)
	for _, e := range entries {
		b = binary.LittleEndian.AppendUint16(b, uint16(e[0]))
		b = binary.LittleEndian.AppendUint16(b, uint16(e[1]))
		b = binary.LittleEndian.AppendUint32(b, e[2])
	}
	return b
}

const none = 0xffffffff

func namedACL(user, group uint32) []byte {
	return acl([3]uint32{1, 7, none}, [3]uint32{2, 5, user}, [3]uint32{4, 5, none}, [3]uint32{8, 4, group}, [3]uint32{16, 7, none}, [3]uint32{32, 0, none})
}

func TestTheNamedEntriesOfAnACLMove(t *testing.T) {
	s := Shift{From: ns(t, "0:1000:1,1:100000:65536", "0:1000:1,1:200000:65536"), To: ns(t, "0:1200:1,1:300000:65536", "0:1200:1,1:300000:65536")}
	got, err := s.acl(namedACL(100032, 200098))
	if err != nil || !bytes.Equal(got, namedACL(33, 99)) {
		t.Errorf("%x, %v", got, err)
	}
	if _, err := s.acl(namedACL(0, 5)); err == nil || !strings.Contains(err.Error(), "user ID 0") || !strings.Contains(err.Error(), "group ID 5") {
		t.Errorf("foreign entries: %v", err)
	}
	for _, bad := range [][]byte{nil, {2, 0, 0, 0, 1}, {9, 0, 0, 0}} {
		if _, err := s.acl(bad); err == nil {
			t.Errorf("%x was taken", bad)
		}
	}
}

// own is a namespace whose ID inside is the ID of the person who runs the test, the only owner the test can give.
func own(t *testing.T, inside int) Namespace {
	t.Helper()
	return ns(t, fmt.Sprintf("%d:%d:1", inside, uid(t)), fmt.Sprintf("%d:%d:1", inside, uid(t)+gidShift(t)))
}

func uid(t *testing.T) int {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("root owns its files as 0, which no rootless engine holds")
	}
	return os.Getuid()
}

func gidShift(*testing.T) int { return os.Getgid() - os.Getuid() }

func write(t *testing.T, name, content string, mode fs.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(name, mode); err != nil {
		t.Fatal(err)
	}
}

func realTemp(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCheckTreesNamesEveryNumberOnceWithAnExample(t *testing.T) {
	dir := realTemp(t)
	write(t, filepath.Join(dir, "a"), "a", 0o600)
	write(t, filepath.Join(dir, "b"), "b", 0o600)
	trees := []Tree{{Dir: dir, Name: "/srv/shop/data"}}
	s := Shift{From: own(t, 70), To: ns(t, "0:1200:1,1:300000:65536", "0:1200:1,1:300000:65536")}
	if err := s.CheckTrees(context.Background(), trees); err != nil {
		t.Errorf("owners that fit: %v", err)
	}
	s.To = ns(t, "0:1200:1,1:300000:10", "0:1200:1,1:300000:65536")
	err := s.CheckTrees(context.Background(), trees)
	if err == nil || strings.Count(err.Error(), "does not fit") != 1 || !strings.Contains(err.Error(), "for example /srv/shop/data") {
		t.Errorf("a small range: %v", err)
	}
	s.From = ns(t, "0:5:1", "0:5:1")
	err = s.CheckTrees(context.Background(), trees)
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("user ID %d is outside", uid(t))) || !strings.Contains(err.Error(), "group ID") {
		t.Errorf("foreign numbers: %v", err)
	}
}

type given struct {
	name     string
	uid, gid int
}

func TestAMovedTreeArrivesWithItsOwnersModesLinksAndACLs(t *testing.T) {
	base := realTemp(t)
	src, dest := filepath.Join(base, "src"), filepath.Join(base, "new", "dest")
	aclOK := makeTree(t, src)
	// The IDs inside are those of the person running the test, so that the kernel takes the ACL here.
	s := Shift{From: own(t, uid(t)), To: ns(t, "0:1200:1,1:300000:65536", "0:1200:1,1:300000:65536")}
	var stream bytes.Buffer
	if err := s.Write(context.Background(), &stream, src); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dest, "old", "file"), "before", 0o600)
	var owners []given
	if err := place(dest, &stream, func(name string, uid, gid int) error { owners = append(owners, given{name, uid, gid}); return nil }); err != nil {
		t.Fatal(err)
	}
	checkMoved(t, dest)
	checkOwners(t, owners)
	if !aclOK {
		t.Log("the file system of the test has no ACLs")
		return
	}
	named := namedACL(uint32(uid(t)), uint32(uid(t)))
	for name, want := range map[string]map[string][]byte{"db": {xattrACLDefault: named}, "db/table": {xattrACLAccess: named}, "db/" + odd: {}} {
		if got, err := readXattrs(filepath.Join(dest, name)); err != nil || !maps.EqualFunc(got, want, bytes.Equal) {
			t.Errorf("%q has the ACLs %x, %v", name, got, err)
		}
	}
}

// odd is a name that is no text.
const odd = "odd \xff name\n"

// makeTree fills src with one of everything and reports whether its file system has ACLs.
func makeTree(t *testing.T, src string) (acls bool) {
	t.Helper()
	write(t, filepath.Join(src, "db", "table"), strings.Repeat("row", 5000), 0o640)
	write(t, filepath.Join(src, "db", odd), "", 0o400)
	write(t, filepath.Join(src, "run"), "#!", 0o755|fs.ModeSetuid|fs.ModeSetgid)
	for _, err := range []error{
		os.Link(filepath.Join(src, "db", "table"), filepath.Join(src, "z-hard")),
		os.Symlink("/etc/passwd", filepath.Join(src, "link")),
		syscall.Mkfifo(filepath.Join(src, "pipe"), 0o600),
		os.Chmod(filepath.Join(src, "db"), 0o750|fs.ModeSetgid),
		os.Chtimes(filepath.Join(src, "db"), time.Unix(5, 0), time.Unix(5, 0)),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	return unix.Setxattr(filepath.Join(src, "db", "table"), xattrACLAccess, namedACL(uint32(uid(t)), uint32(os.Getgid())), 0) == nil &&
		unix.Setxattr(filepath.Join(src, "db"), xattrACLDefault, namedACL(uint32(uid(t)), uint32(os.Getgid())), 0) == nil
}

func checkOwners(t *testing.T, owners []given) {
	t.Helper()
	var names []string
	for _, o := range owners {
		names = append(names, strings.TrimSuffix(o.name, "/"))
		if o.uid != uid(t) || o.gid != uid(t) {
			t.Errorf("%q gets %d:%d", o.name, o.uid, o.gid)
		}
	}
	slices.Sort(names)
	if want := []string{".", "db", "db/" + odd, "db/table", "link", "run"}; !slices.Equal(names, want) {
		t.Errorf("owners for %q, want %q", names, want)
	}
}

func checkMoved(t *testing.T, dest string) {
	t.Helper()
	info := func(name string) fs.FileInfo {
		i, err := os.Lstat(filepath.Join(dest, name))
		if err != nil {
			t.Fatal(err)
		}
		return i
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "db", "table")); len(b) != 15000 {
		t.Errorf("table has %d bytes", len(b))
	}
	if m := info("run").Mode(); m != 0o755 {
		t.Errorf("run has %v: the setuid and setgid bits of a file never move", m)
	}
	if i := info("db"); i.Mode() != fs.ModeDir|fs.ModeSetgid|0o750 || i.ModTime().Unix() != 5 {
		t.Errorf("db has %v, %v", i.Mode(), i.ModTime())
	}
	if !os.SameFile(info("db/table"), info("z-hard")) {
		t.Error("the hard link is a copy")
	}
	if target, _ := os.Readlink(filepath.Join(dest, "link")); target != "/etc/passwd" {
		t.Errorf("link leads to %q", target)
	}
	info("db/" + odd)
	for _, gone := range []string{"old", "pipe"} {
		if _, err := os.Lstat(filepath.Join(dest, gone)); err == nil {
			t.Errorf("%s is there", gone)
		}
	}
}

func noOwner(string, int, int) error { return nil }

func tarOf(t *testing.T, hs ...*tar.Header) io.Reader {
	t.Helper()
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	for _, h := range hs {
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write(make([]byte, h.Size))
	}
	_ = tw.Close()
	return &b
}

func TestNoStepFollowsALinkInThePathOfAFolder(t *testing.T) {
	base := realTemp(t)
	outside := filepath.Join(base, "outside")
	write(t, filepath.Join(outside, "keep"), "keep", 0o600)
	link := filepath.Join(base, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	for _, dest := range []string{link, filepath.Join(link, "below")} {
		if err := place(dest, tarOf(t), noOwner); err == nil {
			t.Errorf("%s was taken", dest)
		}
		if err := Clear(dest); err == nil && dest == link {
			t.Errorf("%s was cleared", dest)
		}
		if err := Writable(dest); err == nil {
			t.Errorf("%s counts as writable", dest)
		}
	}
	if left, _ := os.ReadDir(outside); len(left) != 1 || left[0].Name() != "keep" {
		t.Errorf("something happened outside: %v", left)
	}
}

func TestPlaceNeverLeavesTheFolder(t *testing.T) {
	base := realTemp(t)
	outside, dest := filepath.Join(base, "outside"), filepath.Join(base, "dest")
	write(t, filepath.Join(outside, "keep"), "keep", 0o600)
	write(t, filepath.Join(dest, "x"), "x", 0o600)
	if err := os.Symlink(outside, filepath.Join(dest, "in")); err != nil {
		t.Fatal(err)
	}
	for name, hs := range map[string][]*tar.Header{
		"through a link": {{Typeflag: tar.TypeSymlink, Name: "in", Linkname: outside}, {Typeflag: tar.TypeReg, Name: "in/file", Size: 1}},
		"dotdot":         {{Typeflag: tar.TypeReg, Name: "../outside/file", Size: 1}},
		"absolute":       {{Typeflag: tar.TypeReg, Name: outside + "/file", Size: 1}},
		"hard link out":  {{Typeflag: tar.TypeLink, Name: "hard", Linkname: "../outside/keep"}},
		"device":         {{Typeflag: tar.TypeChar, Name: "null", Devmajor: 1, Devminor: 3}},
		"pipe":           {{Typeflag: tar.TypeFifo, Name: "pipe"}},
	} {
		if err := place(dest, tarOf(t, hs...), noOwner); err == nil {
			t.Errorf("%s was placed", name)
		}
	}
	if left, _ := os.ReadDir(outside); len(left) != 1 || left[0].Name() != "keep" {
		t.Errorf("something happened outside: %v", left)
	}
	if err := Clear(dest); err != nil {
		t.Errorf("clear: %v", err)
	}
	if _, err := os.Lstat(dest); err == nil {
		t.Error("the folder is still there")
	}
	if err := Clear(dest); err != nil {
		t.Errorf("clear a missing folder: %v", err)
	}
}

func TestWritableFindsAFolderTheEngineCannotChange(t *testing.T) {
	uid(t)
	dest := filepath.Join(realTemp(t), "dest")
	if err := Writable(filepath.Join(dest, "not", "yet")); err != nil {
		t.Errorf("a folder that can be made: %v", err)
	}
	write(t, filepath.Join(dest, "sub", "x"), "x", 0o600)
	if err := Writable(dest); err != nil {
		t.Errorf("an own folder: %v", err)
	}
	if err := os.Chmod(filepath.Join(dest, "sub"), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(dest, "sub"), 0o700) })
	if err := Writable(dest); err == nil || !strings.Contains(err.Error(), "dest/sub") {
		t.Errorf("a closed folder: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "sub", "x")); string(b) != "x" {
		t.Error("the check changed something")
	}
}

func TestServeRunsOnlyInANamespaceOfItsOwn(t *testing.T) {
	old := ownMap
	t.Cleanup(func() { ownMap = old })
	ownMap = filepath.Join(t.TempDir(), "uid_map")
	dest := filepath.Join(realTemp(t), "dest")
	write(t, filepath.Join(dest, "x"), "x", 0o600)
	serve := func(m string) error {
		write(t, ownMap, m, 0o600)
		return Serve(JobClear, []string{dest}, nil)
	}
	if err := serve("0 0 4294967295\n"); err == nil {
		t.Error("it ran with the rights of the host")
	}
	if _, err := os.Lstat(filepath.Join(dest, "x")); err != nil {
		t.Fatal("it deleted on the host")
	}
	if err := serve("0 1000 1\n1 100000 65536\n"); err != nil {
		t.Error(err)
	}
	for _, bad := range []func() error{func() error { return Serve(JobPlace, []string{dest, dest}, nil) }, func() error { return Serve("other", []string{dest}, nil) },
		func() error { return Serve(JobClear, nil, nil) }} {
		if bad() == nil {
			t.Error("wrong arguments were taken")
		}
	}
}
