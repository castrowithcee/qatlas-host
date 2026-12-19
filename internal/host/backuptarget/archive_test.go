package backuptarget

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// item is one synthetic entry of a test archive.
type item struct {
	name, link string
	typ        byte
	mode       int64
	data       string
}

func tarBytes(t *testing.T, items ...item) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, it := range items {
		h := &tar.Header{Name: it.name, Typeflag: it.typ, Mode: it.mode, Linkname: it.link, Uid: 1234, Gid: 5678, ModTime: time.Unix(1700000000, 0)}
		if h.Typeflag == 0 {
			h.Typeflag = tar.TypeReg
		}
		if h.Typeflag == tar.TypeReg {
			h.Size = int64(len(it.data))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := io.WriteString(tw, it.data); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func writeFile(t *testing.T, data []byte) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "in.tar")
	if err := os.WriteFile(name, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

var bigLimits = Limits{MaxBytes: 1 << 20, MaxEntries: 100}

type chowned struct{ name string }

// unpackInto unpacks into a folder that has a sibling "outside", which no entry may touch.
func unpackInto(t *testing.T, data []byte, lim Limits, sel ...string) (dest, outside string, err error) {
	t.Helper()
	root := t.TempDir()
	dest, outside = filepath.Join(root, "stage"), filepath.Join(root, "outside")
	for _, d := range []string{dest, outside} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	err = UnpackArchive(writeFile(t, data), Unpack{Dest: dest, Selected: sel, Limits: lim, Chown: func(string, int, int) error { return nil }})
	if left, _ := os.ReadDir(outside); len(left) != 0 {
		t.Errorf("an entry landed outside the folder: %v", left)
	}
	return dest, outside, err
}

func TestUnpackKeepsContentModeAndTimeAndDropsSetuid(t *testing.T) {
	dest, _, err := unpackInto(t, tarBytes(t,
		item{name: "./", typ: tar.TypeDir, mode: 0o755},
		item{name: "srv/", typ: tar.TypeDir, mode: 0o750},
		item{name: "srv/run", mode: 0o4755, data: "binary"},
		item{name: "srv/link", typ: tar.TypeSymlink, link: "/etc/hosts"},
		item{name: "srv/again", typ: tar.TypeLink, link: "./srv/run"}), bigLimits)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(filepath.Join(dest, "srv/run"))
	if err != nil || info.Mode() != 0o755 || info.ModTime().Unix() != 1700000000 {
		t.Errorf("file: %v %v", info, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "srv/again")); string(b) != "binary" {
		t.Errorf("hard link holds %q", b)
	}
	if got, _ := os.Readlink(filepath.Join(dest, "srv/link")); got != "/etc/hosts" {
		t.Errorf("link target %q", got)
	}
	if info, _ := os.Stat(filepath.Join(dest, "srv")); info.Mode().Perm() != 0o750 {
		t.Errorf("folder mode %v", info.Mode())
	}
}

func TestUnpackGivesTheOwnerOfTheArchive(t *testing.T) {
	var got []chowned
	root := t.TempDir()
	err := UnpackArchive(writeFile(t, tarBytes(t, item{name: "a", mode: 0o600, data: "x"})), Unpack{Dest: root, Limits: bigLimits,
		Chown: func(name string, uid, gid int) error {
			if uid != 1234 || gid != 5678 {
				t.Errorf("owner %d:%d", uid, gid)
			}
			got = append(got, chowned{name})
			return nil
		}})
	if err != nil || len(got) != 1 {
		t.Errorf("%v %v", err, got)
	}
}

func TestUnpackTreatsAnAbsoluteNameAsBelowTheFolder(t *testing.T) {
	dest, _, err := unpackInto(t, tarBytes(t, item{name: "/etc/hosts", mode: 0o644, data: "x"}, item{name: "//etc/./a", mode: 0o644, data: "y"}), bigLimits)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"etc/hosts", "etc/a"} {
		if _, err := os.Stat(filepath.Join(dest, f)); err != nil {
			t.Error(err)
		}
	}
}

func TestUnpackRefusesWhatWouldLeaveTheFolder(t *testing.T) {
	long := strings.Repeat("a", 256)
	for name, items := range map[string][]item{
		"dotdot":               {{name: "../outside/evil", mode: 0o644, data: "x"}},
		"dotdot inside":        {{name: "a/../../outside/evil", mode: 0o644, data: "x"}},
		"through a link":       {{name: "l", typ: tar.TypeSymlink, link: "../outside"}, {name: "l/evil", mode: 0o644, data: "x"}},
		"through an absolute":  {{name: "l", typ: tar.TypeSymlink, link: "/tmp"}, {name: "l/evil", mode: 0o644, data: "x"}},
		"folder over a link":   {{name: "l", typ: tar.TypeSymlink, link: "../outside"}, {name: "l", typ: tar.TypeDir, mode: 0o755}},
		"hard link out":        {{name: "h", typ: tar.TypeLink, link: "../outside/x"}},
		"hard link absolute":   {{name: "h", typ: tar.TypeLink, link: "/etc/passwd"}},
		"hard link via a link": {{name: "l", typ: tar.TypeSymlink, link: "/etc"}, {name: "h", typ: tar.TypeLink, link: "l/passwd"}},
		"hard link to a link":  {{name: "l", typ: tar.TypeSymlink, link: "/etc/passwd"}, {name: "h", typ: tar.TypeLink, link: "l"}},
		"device":               {{name: "d", typ: tar.TypeChar, mode: 0o600}},
		"block device":         {{name: "d", typ: tar.TypeBlock, mode: 0o600}},
		"fifo":                 {{name: "d", typ: tar.TypeFifo, mode: 0o600}},
		"long part":            {{name: long, mode: 0o644, data: "x"}},
		"long name":            {{name: strings.Repeat("a/", 2100) + "f", mode: 0o644, data: "x"}},
		"control character":    {{name: "a\nb", mode: 0o644, data: "x"}},
		"twice":                {{name: "a", mode: 0o644, data: "x"}, {name: "a", mode: 0o644, data: "y"}},
	} {
		if _, _, err := unpackInto(t, tarBytes(t, items...), bigLimits); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestUnpackRefusesAnArchiveBeyondTheLimits(t *testing.T) {
	data := tarBytes(t, item{name: "a", mode: 0o644, data: strings.Repeat("x", 100)}, item{name: "b", mode: 0o644, data: strings.Repeat("x", 100)})
	if _, _, err := unpackInto(t, data, Limits{MaxBytes: 150, MaxEntries: 10}); err == nil {
		t.Error("too much data accepted")
	}
	if _, _, err := unpackInto(t, data, Limits{MaxBytes: 1000, MaxEntries: 1}); err == nil {
		t.Error("too many entries accepted")
	}
	if _, _, err := unpackInto(t, data, Limits{MaxBytes: 1000, MaxEntries: 2}); err != nil {
		t.Error(err)
	}
}

func TestUnpackTakesOnlyTheSelectionAndNeedsEachPath(t *testing.T) {
	data := tarBytes(t, item{name: "etc/hosts", mode: 0o644, data: "h"}, item{name: "etc/hostsx", mode: 0o644, data: "no"}, item{name: "srv/a", mode: 0o644, data: "a"})
	dest, _, err := unpackInto(t, data, bigLimits, "/etc/hosts", "/srv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "etc/hostsx")); err == nil {
		t.Error("a path with the same start was taken")
	}
	if _, err := os.Stat(filepath.Join(dest, "srv/a")); err != nil {
		t.Error(err)
	}
	if _, _, err := unpackInto(t, data, bigLimits, "/missing"); err == nil {
		t.Error("a missing path was accepted")
	}
}

func TestUnpackRefusesGarbageCompressedAndEmptyArchives(t *testing.T) {
	for name, data := range map[string][]byte{"garbage": []byte(strings.Repeat("not an archive ", 100)), "gzip": {0x1f, 0x8b, 8, 0}, "empty": nil, "no entries": tarBytes(t)} {
		if _, _, err := unpackInto(t, data, bigLimits); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	root := t.TempDir()
	if err := os.Symlink(writeFile(t, tarBytes(t, item{name: "a", mode: 0o644})), filepath.Join(root, "l.tar")); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectArchive(filepath.Join(root, "l.tar"), bigLimits); err == nil {
		t.Error("a link as the archive file was followed")
	}
}

func zipBytes(t *testing.T, build func(w *zip.Writer)) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	build(zw)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zipFile(t *testing.T, w *zip.Writer, name string, mode fs.FileMode, data string) {
	t.Helper()
	h := &zip.FileHeader{Name: name, Method: zip.Deflate}
	h.SetMode(mode)
	f, err := w.CreateHeader(h)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(f, data); err != nil {
		t.Fatal(err)
	}
}

func TestUnpackReadsZipAndAppliesTheSameRules(t *testing.T) {
	ok := zipBytes(t, func(w *zip.Writer) {
		zipFile(t, w, "srv/", fs.ModeDir|0o755, "")
		zipFile(t, w, "srv/a", 0o640, "zip data")
		zipFile(t, w, "srv/l", fs.ModeSymlink|0o777, "a")
	})
	dest, _, err := unpackInto(t, ok, bigLimits)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "srv/l")); string(b) != "zip data" {
		t.Errorf("content %q", b)
	}
	for name, build := range map[string]func(*zip.Writer){
		"dotdot": func(w *zip.Writer) { zipFile(t, w, "../outside/x", 0o644, "x") },
		"link": func(w *zip.Writer) {
			zipFile(t, w, "l", fs.ModeSymlink|0o777, "../outside")
			zipFile(t, w, "l/x", 0o644, "x")
		},
		"device":  func(w *zip.Writer) { zipFile(t, w, "d", fs.ModeDevice|0o600, "") },
		"too big": func(w *zip.Writer) { zipFile(t, w, "a", 0o644, strings.Repeat("x", 5000)) },
	} {
		if _, _, err := unpackInto(t, zipBytes(t, build), Limits{MaxBytes: 1000, MaxEntries: 10}); err == nil {
			t.Errorf("zip %s: accepted", name)
		}
	}
}

func TestInspectListsEntriesAndUnmatchedPaths(t *testing.T) {
	name := writeFile(t, tarBytes(t, item{name: "etc/", typ: tar.TypeDir, mode: 0o755}, item{name: "etc/hosts", mode: 0o644, data: "abc"},
		item{name: "etc/l", typ: tar.TypeSymlink, link: "hosts"}))
	l, err := InspectArchive(name, bigLimits, "/etc/hosts", "/nope")
	if err != nil {
		t.Fatal(err)
	}
	if l.Format != FormatTar || l.Files != 1 || l.Dirs != 1 || l.Links != 1 || l.Bytes != 3 || !slices.Equal(l.Unmatched, []string{"/nope"}) {
		t.Errorf("%+v", l)
	}
	if l.Entries[1].Path != "etc/hosts" || l.Entries[1].UID != 1234 {
		t.Errorf("%+v", l.Entries)
	}
}

func TestWriteExportCreatesAPrivateFileOnceAndNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "out.tar")
	if err := WriteExport(dest, os.Getuid(), func(w io.Writer) error { _, err := io.WriteString(w, "data"); return err }, noCheck); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dest)
	if err != nil || info.Mode() != 0o600 {
		t.Errorf("%v %v", info, err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("a temporary file stays: %v", left)
	}
	if err := WriteExport(dest, -1, func(io.Writer) error { return nil }, noCheck); err == nil {
		t.Error("overwrote the file")
	}
	if b, _ := os.ReadFile(dest); string(b) != "data" {
		t.Errorf("content %q", b)
	}
}

func TestWriteExportFollowsNoLinkAtTheName(t *testing.T) {
	dir := t.TempDir()
	victim := filepath.Join(dir, "victim")
	dest := filepath.Join(dir, "out.tar")
	if err := os.Symlink(victim, dest); err != nil {
		t.Fatal(err)
	}
	if err := WriteExport(dest, -1, func(w io.Writer) error { _, err := io.WriteString(w, "x"); return err }, noCheck); err == nil {
		t.Error("wrote through a link")
	}
	if _, err := os.Lstat(victim); err == nil {
		t.Error("the target of the link was created")
	}
}

func TestWriteExportLeavesNothingAfterAFailure(t *testing.T) {
	dir := t.TempDir()
	err := WriteExport(filepath.Join(dir, "out.zip"), -1, func(w io.Writer) error {
		_, _ = io.WriteString(w, "half")
		return errors.New("tool failed")
	}, noCheck)
	if err == nil {
		t.Fatal("no error")
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

func TestTarToZipKeepsFilesFoldersAndLinks(t *testing.T) {
	src := tarBytes(t, item{name: "srv/", typ: tar.TypeDir, mode: 0o755}, item{name: "srv/a", mode: 0o640, data: "hello"},
		item{name: "srv/s", typ: tar.TypeSymlink, link: "/etc/hosts"}, item{name: "srv/sub/h", typ: tar.TypeLink, link: "srv/a"})
	var out bytes.Buffer
	if err := TarToZip(&out, bytes.NewReader(src)); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(t.TempDir(), "x.zip")
	if err := os.WriteFile(name, out.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	if err := UnpackArchive(name, Unpack{Dest: dest, Limits: bigLimits}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "srv/a")); string(b) != "hello" {
		t.Errorf("content %q", b)
	}
	if got, _ := os.Readlink(filepath.Join(dest, "srv/sub/h")); got != "../a" {
		t.Errorf("the hard link became %q", got)
	}
}

func TestAStreamOfBorgLosesOnlyDevicesPipesAndTheirLinks(t *testing.T) {
	src := tarBytes(t, item{name: "srv/", typ: tar.TypeDir, mode: 0o750}, item{name: "srv/mark", typ: tar.TypeChar}, item{name: "srv/pipe", typ: tar.TypeFifo},
		item{name: "srv/mark2", typ: tar.TypeLink, link: "srv/mark"}, item{name: "srv/a", mode: 0o640, data: "hello"}, item{name: "srv/b", typ: tar.TypeLink, link: "srv/a"})
	for suffix, convert := range map[string]func(io.Writer, io.Reader) error{".tar": CopyTar, ".zip": TarToZip} {
		var out bytes.Buffer
		if err := convert(&out, bytes.NewReader(src)); err != nil {
			t.Fatal(err)
		}
		name := filepath.Join(t.TempDir(), "x"+suffix)
		if err := os.WriteFile(name, out.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		l, err := InspectArchive(name, bigLimits)
		if err != nil {
			t.Fatalf("%s: %v", suffix, err)
		}
		var got []string
		for _, e := range l.Entries {
			got = append(got, e.Path)
			if suffix == ".tar" && (e.UID != 1234 || e.GID != 5678 || e.Time.Unix() != 1700000000) {
				t.Errorf("%s lost its owner or time: %+v", e.Path, e)
			}
		}
		if want := []string{"srv", "srv/a", "srv/b"}; !slices.Equal(got, want) {
			t.Errorf("%s holds %q, want %q", suffix, got, want)
		}
	}
	if err := CopyTar(io.Discard, strings.NewReader("no tar stream")); err == nil {
		t.Error("a broken stream was taken")
	}
}

func TestNativeArchive(t *testing.T) {
	if !(Target{}).NativeArchive() || (Target{Tool: ToolBorg}).NativeArchive() {
		t.Error("native archives")
	}
}

func TestInspectRefusesAnEntryBelowALink(t *testing.T) {
	name := writeFile(t, tarBytes(t, item{name: "l", typ: tar.TypeSymlink, link: "/etc"}, item{name: "l/passwd", mode: 0o644, data: "x"}))
	if _, err := InspectArchive(name, bigLimits); err == nil {
		t.Error("accepted")
	}
}

func noCheck(string) error { return nil }

func TestWriteExportRefusesAFileThatIsNoArchiveOfTheFormat(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "out.tar")
	raw := func(w io.Writer) error {
		_, err := io.WriteString(w, strings.Repeat("the content of a single file, not an archive ", 40))
		return err
	}
	if err := WriteExport(dest, -1, raw, func(n string) error { return CheckFormat(n, FormatTar) }); err == nil {
		t.Error("the content of a file was taken for a tar archive")
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left %v", left)
	}
	good := tarBytes(t, item{name: "a", mode: 0o644, data: "x"})
	if err := WriteExport(dest, -1, func(w io.Writer) error { _, err := w.Write(good); return err }, func(n string) error { return CheckFormat(n, FormatTar) }); err != nil {
		t.Error(err)
	}
	if err := CheckFormat(dest, FormatZip); err == nil {
		t.Error("a tar archive passed as zip")
	}
}
