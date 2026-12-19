package stackarchive

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
	"github.com/castrowithcee/qatlas-host/internal/idmap"
)

// rootlessDemo is demo for a rootless engine that has the numbers of whoever runs the test, below a path without links.
func rootlessDemo(t *testing.T) Content {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("root owns its files as 0, which no rootless engine holds")
	}
	c := demo(t)
	for _, p := range []*string{&c.Source, &c.Dumps} {
		real, err := filepath.EvalSymlinks(*p)
		if err != nil {
			t.Fatal(err)
		}
		*p = real
	}
	c.Volumes["pgdata"] = filepath.Join(filepath.Dir(c.Source), "vol")
	c.Rootless, c.Manifest.Engine = rangeOf(os.Getuid(), os.Getgid()), "rootless:alice"
	return c
}

func rangeOf(uid, gid int) *ownermap.Namespace {
	one := func(id int) idmap.Map { return idmap.Map{{Inside: 0, Outside: uint64(id), Count: 1}} }
	return &ownermap.Namespace{UID: one(uid), GID: one(gid)}
}

// entries writes the archive of c and returns its headers and its manifest.
func entries(t *testing.T, c Content) (map[string]*tar.Header, Manifest) {
	t.Helper()
	pass := passphrase(t)
	var file, plain bytes.Buffer
	if err := Write(context.Background(), &file, pass, c); err != nil {
		t.Fatal(err)
	}
	m, err := Decrypt(&plain, &file, pass)
	if err != nil {
		t.Fatal(err)
	}
	out, tr := map[string]*tar.Header{}, tar.NewReader(&plain)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return out, m
		}
		if err != nil {
			t.Fatal(err)
		}
		out[h.Name] = h
	}
}

func TestAnArchiveOfARootlessEngineNamesItsRangeAndKeepsTheACLs(t *testing.T) {
	c := rootlessDemo(t)
	acl := binary.LittleEndian.AppendUint32(nil, 2)
	for _, e := range [][3]uint32{{1, 6, 1<<32 - 1}, {2, 4, uint32(os.Getuid())}, {4, 4, 1<<32 - 1}, {16, 4, 1<<32 - 1}, {32, 0, 1<<32 - 1}} {
		acl = binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint16(binary.LittleEndian.AppendUint16(acl, uint16(e[0])), uint16(e[1])), e[2])
	}
	err := unix.Setxattr(filepath.Join(c.Source, "shop", "compose.yaml"), hostadmin.XattrACLAccess, acl, 0)
	if err != nil && !errors.Is(err, unix.ENOTSUP) {
		t.Fatal(err)
	}
	got, m := entries(t, c)
	if m.IDs == nil || !m.IDs.Equal(*c.Rootless) || m.Format != manifestFormat || len(m.Omitted) != 1 {
		t.Errorf("manifest = %+v", m)
	}
	if h := got["stack/compose.yaml"]; h == nil || h.Uid != os.Getuid() || err == nil && h.PAXRecords["SCHILY.xattr."+hostadmin.XattrACLAccess] != string(acl) {
		t.Errorf("the compose file: %+v", h)
	}
	c.Rootless, c.Manifest.Engine = nil, "system"
	got, m = entries(t, c)
	if h := got["stack/compose.yaml"]; m.IDs != nil || h == nil || len(h.PAXRecords) > 1 {
		t.Errorf("the system engine: ids %v, %+v", m.IDs, h)
	}
}

func TestAnArchiveOfARootlessEngineTakesNothingOfOthers(t *testing.T) {
	c := rootlessDemo(t)
	if err := Check(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	own := c.Rootless
	c.Rootless = rangeOf(os.Getuid()+1, os.Getgid())
	err := Check(context.Background(), c)
	if err == nil || strings.Count(err.Error(), "is outside the range") != 1 || !strings.Contains(err.Error(), "for example stack") {
		t.Errorf("files of another account: %v", err)
	}
	if err := Write(context.Background(), io.Discard, passphrase(t), c); err == nil {
		t.Error("they were written")
	}
	// A folder above the stack is swapped for a link to another place.
	c.Rootless = own
	link := filepath.Join(filepath.Dir(c.Source), "swapped")
	if err := os.Symlink(filepath.Dir(c.Source), link); err != nil {
		t.Fatal(err)
	}
	c.Source = filepath.Join(link, "src")
	if err := Check(context.Background(), c); err == nil || !strings.Contains(err.Error(), "link") {
		t.Errorf("a link on the way: %v", err)
	}
}
