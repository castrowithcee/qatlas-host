package stackarchive

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

const marker = "demo-marker-of-the-secret"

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

func passphrase(t *testing.T) string {
	t.Helper()
	p, err := backuptarget.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// demo builds a source with the stack shop, a volume and a dump.
func demo(t *testing.T) Content {
	t.Helper()
	dir := t.TempDir()
	src, vol, dumps := filepath.Join(dir, "src"), filepath.Join(dir, "vol"), filepath.Join(dir, "dumps")
	stack := filepath.Join(src, "shop")
	write(t, filepath.Join(stack, "compose.yaml"), "services: {}\n", 0o644)
	write(t, filepath.Join(stack, "secrets.env"), "KEY="+marker+"\n", 0o600)
	write(t, filepath.Join(stack, "data", "tool"), "x", 0o750|fs.ModeSetuid)
	write(t, filepath.Join(stack, "data", "Grüße.txt"), strings.Repeat("ä", 70000), 0o640)
	write(t, filepath.Join(stack, "data", "repo", ".git", "config"), "data of an app", 0o644)
	write(t, filepath.Join(stack, ".git", "config"), "git", 0o644)
	write(t, filepath.Join(stack, ".qatlas", "qhost", "shop.yaml"), "version: 2\n", 0o644)
	write(t, filepath.Join(src, ".qatlas", "qhost", "shop.yaml"), "version: 2\n", 0o644)
	write(t, filepath.Join(dir, "outside"), "never in the archive", 0o644)
	write(t, filepath.Join(vol, "db", "rows"), "rows", 0o600)
	write(t, filepath.Join(dumps, "db.sql"), "select 1;", 0o600)
	for _, err := range []error{
		os.Symlink(filepath.Join(dir, "outside"), filepath.Join(stack, "data", "link")), os.Symlink("gone", filepath.Join(stack, "data", "dangling")),
		os.Link(filepath.Join(stack, "data", "tool"), filepath.Join(stack, "data", "tool2")), syscall.Mkfifo(filepath.Join(stack, "data", "pipe"), 0o600),
		os.Chmod(filepath.Join(stack, "data"), 0o770|fs.ModeSetgid),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	return Content{Source: src, StackDir: "shop", Settings: ".qatlas/qhost/shop.yaml", Volumes: map[string]string{"pgdata": vol}, Dumps: dumps,
		Manifest: Manifest{Version: "1.2.3", Created: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), Stack: "shop", Project: "shop", Engine: "system", Architecture: "linux/amd64", Stopped: true,
			Volumes: []Volume{{Key: "pgdata", Name: "shop_pgdata"}, {Key: "later", Name: "shop_later", Missing: true}},
			Dumps:   []Dump{{Service: "db", Kind: "postgresql", File: "db.sql"}, {Service: "cache", Kind: "redis", Skipped: "does not run"}}}}
}

func pack(t *testing.T, c Content, pass string) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := Write(context.Background(), &b, pass, c); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func entriesOf(t *testing.T, plain []byte) map[string]*tar.Header {
	t.Helper()
	out, tr := map[string]*tar.Header{}, tar.NewReader(bytes.NewReader(plain))
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		out[h.Name] = h
	}
}

func TestArchiveHoldsTheWholeStackAndTheImportTakesIt(t *testing.T) {
	c, pass := demo(t), passphrase(t)
	data := pack(t, c, pass)
	var plain bytes.Buffer
	m, err := Decrypt(&plain, bytes.NewReader(data), pass)
	if err != nil {
		t.Fatal(err)
	}
	if m.Format != manifestFormat || m.Stack != "shop" || len(m.Volumes) != 2 || m.Dumps[1].Skipped == "" || !slices.Equal(m.Omitted, []string{"stack/data/pipe"}) {
		t.Fatalf("manifest = %+v", m)
	}
	got := entriesOf(t, plain.Bytes())
	for _, name := range []string{"manifest.json", "stack/", "stack/compose.yaml", "stack/secrets.env", "stack/data/repo/.git/config", "settings.yaml", "volumes/pgdata/", "volumes/pgdata/db/rows", "dumps/db.sql"} {
		if got[name] == nil {
			t.Errorf("%s is missing", name)
		}
	}
	for name := range got {
		if strings.HasPrefix(name, "stack/.git") || strings.HasPrefix(name, "stack/.qatlas/qhost") || strings.Contains(name, "later") {
			t.Errorf("%s does not belong into the archive", name)
		}
	}
	checkEntries(t, got)
	if bytes.Contains(plain.Bytes(), []byte("never in the archive")) {
		t.Error("a link was followed")
	}
	unpackLikeAnImport(t, c, plain.Bytes())
}

// checkEntries holds the owners, modes and links of the entries to those of demo.
func checkEntries(t *testing.T, got map[string]*tar.Header) {
	t.Helper()
	if h := got["stack/data/tool"]; h.Mode != 0o4750 || h.Uid != os.Getuid() || h.Uname != "" {
		t.Errorf("tool = %+v", h)
	}
	if h := got["stack/data/"]; h.Mode&0o7777 != 0o2770 {
		t.Errorf("data = %o", h.Mode)
	}
	if h := got["stack/data/tool2"]; h.Typeflag != tar.TypeLink || h.Linkname != "stack/data/tool" {
		t.Errorf("tool2 = %+v", h)
	}
	if h := got["stack/data/link"]; h.Typeflag != tar.TypeSymlink || !strings.HasSuffix(h.Linkname, "/outside") {
		t.Errorf("link = %+v", h)
	}
}

// unpackLikeAnImport holds the decrypted tar to the checks of the import of the backups.
func unpackLikeAnImport(t *testing.T, c Content, plain []byte) {
	t.Helper()
	file, dest := filepath.Join(t.TempDir(), "plain.tar"), t.TempDir()
	if err := os.WriteFile(file, plain, 0o600); err != nil {
		t.Fatal(err)
	}
	lim := backuptarget.Limits{MaxBytes: 1 << 30, MaxEntries: backuptarget.MaxEntries}
	if l, err := backuptarget.InspectArchive(file, lim); err != nil || l.Files == 0 || l.Links != 3 {
		t.Fatalf("listing = %+v, %v", l, err)
	}
	// Only root gives files away; the owners are checked on the entries.
	keep := func(string, int, int) error { return nil }
	if err := backuptarget.UnpackArchive(file, backuptarget.Unpack{Dest: dest, Limits: lim, Chown: keep}); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"data/Grüße.txt", "secrets.env", "data/tool2"} {
		want, err := os.ReadFile(filepath.Join(c.Source, "shop", rel))
		got, gerr := os.ReadFile(filepath.Join(dest, "stack", rel))
		if err != nil || gerr != nil || !bytes.Equal(want, got) {
			t.Errorf("%s came back different: %v, %v", rel, err, gerr)
		}
	}
	a, err := os.Stat(filepath.Join(c.Source, "shop", "data", "Grüße.txt"))
	b, berr := os.Stat(filepath.Join(dest, "stack", "data", "Grüße.txt"))
	if err != nil || berr != nil || a.Mode() != b.Mode() || !a.ModTime().Equal(b.ModTime()) {
		t.Errorf("mode or time came back different: %v %v", a, b)
	}
}

func TestArchiveIsUnreadableWithoutThePassphrase(t *testing.T) {
	c, pass := demo(t), passphrase(t)
	data := pack(t, c, pass)
	for _, plain := range []string{marker, "shop", "compose.yaml", "manifest", pass} {
		if bytes.Contains(data, []byte(plain)) {
			t.Errorf("the file shows %q", plain)
		}
	}
	for _, wrong := range []string{"", passphrase(t), pass + "x"} {
		var out bytes.Buffer
		if _, err := Decrypt(&out, bytes.NewReader(data), wrong); !errors.Is(err, ErrPassphrase) || out.Len() != 0 {
			t.Errorf("passphrase %q: %v, %d bytes", wrong, err, out.Len())
		}
	}
	if _, err := Decrypt(io.Discard, strings.NewReader("no archive"), pass); err == nil || errors.Is(err, ErrPassphrase) {
		t.Errorf("a foreign file: %v", err)
	}
}

func TestDamagedOrShortenedArchiveIsRecognized(t *testing.T) {
	c, pass := demo(t), passphrase(t)
	data := pack(t, c, pass)
	for _, n := range []int{len(data) - 1, len(data) - 16, len(data) - 70000, len(data) / 2, 300} {
		if _, err := Decrypt(io.Discard, bytes.NewReader(data[:n]), pass); err == nil {
			t.Errorf("cut to %d of %d bytes: accepted", n, len(data))
		}
	}
	for _, at := range []int{len(data) - 1, len(data) / 2, 250} {
		bad := bytes.Clone(data)
		bad[at] ^= 1
		if _, err := Decrypt(io.Discard, bytes.NewReader(bad), pass); err == nil {
			t.Errorf("a changed byte at %d: accepted", at)
		}
	}
	if _, err := Decrypt(io.Discard, bytes.NewReader(append(bytes.Clone(data), 'x')), pass); err == nil {
		t.Error("appended data: accepted")
	}
}

// seal encrypts a tar of the entries as Write does.
func seal(t *testing.T, pass string, entries ...[2]string) io.Reader {
	t.Helper()
	var b bytes.Buffer
	r, err := age.NewScryptRecipient(pass)
	if err != nil {
		t.Fatal(err)
	}
	r.SetWorkFactor(10)
	enc, err := age.Encrypt(&b, r)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(enc)
	for _, e := range entries {
		if err := tw.WriteHeader(&tar.Header{Name: e[0], Typeflag: tar.TypeReg, Mode: 0o600, Size: int64(len(e[1]))}); err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(tw, e[1])
	}
	if err := errors.Join(tw.Close(), enc.Close()); err != nil {
		t.Fatal(err)
	}
	return &b
}

func TestManifestWithAnotherNumberIsRefused(t *testing.T) {
	pass := passphrase(t)
	for name, doc := range formatnumtest.Cases("format", manifestFormat, `"stack":"shop"`) {
		t.Run(name, func(t *testing.T) {
			_, err := Decrypt(io.Discard, seal(t, pass, [2]string{ManifestName, doc}), pass)
			formatnumtest.Refused(t, err, ManifestName)
		})
	}
	good, _ := json.Marshal(Manifest{Format: manifestFormat, Stack: "shop"})
	if m, err := Decrypt(io.Discard, seal(t, pass, [2]string{ManifestName, string(good)}), pass); err != nil || m.Stack != "shop" {
		t.Fatalf("%+v, %v", m, err)
	}
	if _, err := Decrypt(io.Discard, seal(t, pass, [2]string{"stack/x", "x"}), pass); err == nil {
		t.Error("an archive without a manifest: accepted")
	}
	if _, err := Decrypt(io.Discard, seal(t, pass, [2]string{ManifestName, string(good)}, [2]string{"etc/passwd", "x"}), pass); err == nil {
		t.Error("an entry of no stack archive: accepted")
	}
}

// cutWriter shortens a file once half a megabyte of the archive is written.
type cutWriter struct {
	bytes.Buffer
	file string
}

func (w *cutWriter) Write(p []byte) (int, error) {
	if w.Len() > 1<<19 {
		_ = os.Truncate(w.file, 10)
	}
	return w.Buffer.Write(p)
}

func TestFileThatShrinksLeavesAWholeArchiveOnlyForARunningStack(t *testing.T) {
	pass := passphrase(t)
	for _, live := range []bool{true, false} {
		c := demo(t)
		big := filepath.Join(c.Source, "shop", "data", "big")
		write(t, big, strings.Repeat("b", 4<<20), 0o600)
		c.Live = live
		w := &cutWriter{file: big}
		err := Write(context.Background(), w, pass, c)
		if !live {
			if err == nil || !strings.Contains(err.Error(), "stack/data/big changed") {
				t.Errorf("a stopped stack: %v", err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		var plain bytes.Buffer
		if _, err := Decrypt(&plain, w, pass); err != nil {
			t.Fatal(err)
		}
		if h := entriesOf(t, plain.Bytes())["stack/data/big"]; h == nil || h.Size != 4<<20 {
			t.Errorf("big = %+v", h)
		}
	}
}

func TestWriteRefusesWhatNoImportTakesAndLinksInThePath(t *testing.T) {
	pass := passphrase(t)
	for name, change := range map[string]func(t *testing.T, c *Content){
		"control character": func(t *testing.T, c *Content) { write(t, filepath.Join(c.Source, "shop", "a\nb"), "x", 0o600) },
		"stack is a link": func(t *testing.T, c *Content) {
			if err := os.Symlink("shop", filepath.Join(c.Source, "other")); err != nil {
				t.Fatal(err)
			}
			c.StackDir = "other"
		},
		"settings are a link": func(t *testing.T, c *Content) {
			if err := os.Symlink("/etc/hostname", filepath.Join(c.Source, "link.yaml")); err != nil {
				t.Fatal(err)
			}
			c.Settings = "link.yaml"
		},
		"dump is missing": func(_ *testing.T, c *Content) { c.Manifest.Dumps[0].File = "gone.sql" },
	} {
		c := demo(t)
		change(t, &c)
		var b bytes.Buffer
		if err := Write(context.Background(), &b, pass, c); err == nil || b.Len() != 0 {
			t.Errorf("%s: %v, %d bytes written", name, err, b.Len())
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Write(ctx, io.Discard, pass, demo(t)); !errors.Is(err, context.Canceled) {
		t.Errorf("an ended context: %v", err)
	}
}

// packFor writes the archive of c for a new key, which it returns, and for nobody else.
func packFor(t *testing.T, c Content) (archive []byte, key *age.X25519Identity) {
	t.Helper()
	key, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := WriteFor(context.Background(), &b, key.Recipient().String(), c); err != nil {
		t.Fatal(err)
	}
	return b.Bytes(), key
}

func TestAnArchiveForAHostOpensWithItsKeyAlone(t *testing.T) {
	c := demo(t)
	c.Manifest.Receipt = "demo-receipt"
	data, key := packFor(t, c)
	_, other := packFor(t, c)
	var plain bytes.Buffer
	m, err := DecryptWith(&plain, bytes.NewReader(data), key.String())
	if err != nil || m.Receipt != "demo-receipt" || m.Stack != "shop" || entriesOf(t, plain.Bytes())["stack/secrets.env"] == nil {
		t.Fatalf("%+v, %v", m, err)
	}
	if bytes.Contains(data, []byte("demo-receipt")) {
		t.Error("the receipt is readable in the archive")
	}
	for _, identity := range []string{other.String(), "nothing", passphrase(t)} {
		if _, err := DecryptWith(io.Discard, bytes.NewReader(data), identity); !errors.Is(err, ErrKey) {
			t.Errorf("another key: %v", err)
		}
	}
	if _, err := DecryptWith(io.Discard, bytes.NewReader(data[:len(data)-1]), key.String()); err == nil {
		t.Error("an archive that is cut off was taken")
	}
	if _, err := Decrypt(io.Discard, bytes.NewReader(data), passphrase(t)); !errors.Is(err, ErrPassphrase) {
		t.Errorf("a passphrase: %v", err)
	}
}

func TestOnlyAnArchiveForAHostHasAReceiptAndNeedsOne(t *testing.T) {
	c, pass := demo(t), passphrase(t)
	_, key := packFor(t, func() Content { c := c; c.Manifest.Receipt = "demo-receipt"; return c }())
	if err := WriteFor(context.Background(), io.Discard, key.Recipient().String(), c); err == nil {
		t.Error("an archive without a receipt was written")
	}
	c.Manifest.Receipt = "demo-receipt"
	if err := WriteFor(context.Background(), io.Discard, "age1nobody", c); err == nil || ValidRecipient("age1nobody") || !ValidRecipient(key.Recipient().String()) {
		t.Error("a recipient that is no key was taken")
	}
	if m, err := Decrypt(io.Discard, bytes.NewReader(pack(t, c, pass)), pass); err != nil || m.Receipt != "" {
		t.Errorf("an archive with a passphrase: %q, %v", m.Receipt, err)
	}
}
