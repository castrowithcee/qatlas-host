package backuptarget

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

func aclTar(t *testing.T, text string) string {
	t.Helper()
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	for _, h := range []*tar.Header{
		{Name: "srv/", Typeflag: tar.TypeDir, Mode: 0o755, PAXRecords: map[string]string{"SCHILY.acl.default": text}},
		{Name: "srv/a", Typeflag: tar.TypeReg, Mode: 0o640, Size: 1, PAXRecords: map[string]string{"SCHILY.acl.access": text}},
	} {
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write(make([]byte, h.Size))
	}
	_ = tw.Close()
	name := filepath.Join(t.TempDir(), "in.tar")
	if err := os.WriteFile(name, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestAnUnpackingKeepsACLsOnlyWhenAsked(t *testing.T) {
	id := strconv.Itoa(os.Getuid())
	text := "user::rw-\nuser:" + id + ":r--\ngroup::r--\nmask::r--\nother::---\n"
	want, err := hostadmin.ParseACLText(text)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.Setxattr(t.TempDir(), hostadmin.XattrACLDefault, want, 0); err != nil {
		t.Skipf("the file system of the test has no ACLs: %v", err)
	}
	get := func(name, attr string) []byte {
		b := make([]byte, 200)
		n, err := unix.Lgetxattr(name, attr, b)
		if err != nil {
			return nil
		}
		return b[:n]
	}
	for _, keep := range []bool{true, false} {
		dest := t.TempDir()
		u := Unpack{Dest: dest, Chown: func(string, int, int) error { return nil }, ACLs: keep, Limits: Limits{MaxBytes: 100, MaxEntries: 10}}
		if err := UnpackArchive(aclTar(t, text), u); err != nil {
			t.Fatal(err)
		}
		def, access := get(filepath.Join(dest, "srv"), hostadmin.XattrACLDefault), get(filepath.Join(dest, "srv", "a"), hostadmin.XattrACLAccess)
		if keep && (!bytes.Equal(def, want) || !bytes.Equal(access, want)) || !keep && (def != nil || access != nil) {
			t.Errorf("keep %v: default %x, access %x", keep, def, access)
		}
	}
	for _, keep := range []bool{true, false} {
		u := Unpack{Dest: t.TempDir(), Chown: func(string, int, int) error { return nil }, ACLs: keep}
		if err := UnpackArchive(aclTar(t, "user:alice:rwx"), u); (err != nil) != keep {
			t.Errorf("an ACL with a name only, keep %v: %v", keep, err)
		}
	}
}

func TestReadArchiveFilesTakesOnlySmallFilesItWasAskedFor(t *testing.T) {
	file := aclTar(t, "")
	got, err := ReadArchiveFiles(file, Limits{}, 10, "/srv/a", "/srv", "/gone")
	if err != nil || len(got) != 1 || len(got["/srv/a"]) != 1 {
		t.Errorf("%v, %v", got, err)
	}
	if _, err := ReadArchiveFiles(file, Limits{}, 0, "/srv/a"); err == nil {
		t.Error("a file beyond the limit was read")
	}
}

func TestCatAndNumericIDs(t *testing.T) {
	restic, borg := Target{Kind: KindLocal, Path: "/b"}, Target{Kind: KindLocal, Path: "/b", Tool: ToolBorg}
	if got := strings.Join(Repo{Target: restic}.Cat("0123abcd", "/etc/x"), " "); !strings.HasSuffix(got, " dump 0123abcd /etc/x") {
		t.Error(got)
	}
	if got := strings.Join(Repo{Target: borg}.Cat("qhost-a", "/etc/x"), " "); got != "borg --bypass-lock extract --stdout ::qhost-a pp:etc/x" {
		t.Error(got)
	}
	for _, numeric := range []bool{true, false} {
		if got := (Repo{Target: borg, NumericIDs: numeric}).Extract("qhost-a", "/r", "/x"); slices.Contains(got, "--numeric-ids") != numeric {
			t.Errorf("numeric %v: %q", numeric, got)
		}
	}
}
