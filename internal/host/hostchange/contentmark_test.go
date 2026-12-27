package hostchange

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
)

// writeStopped lets the process of a file.write end after its command and returns the runner's entry at its deadline.
func writeStopped(t *testing.T, f *fileFixture, path, content string) Entry {
	t.Helper()
	h := voluntary(f.runner, f.root, ActionFileWrite, content, path)
	if !stopAt(h.r, 1, func() { h.apply(t) }) {
		t.Fatal("not stopped")
	}
	e := newest(t, f.runner)
	clock := e.RevertAt
	f.runner.Now = func() time.Time { clock = clock.Add(time.Second); return clock }
	return e
}

func (f *fileFixture) keyPath() string { return filepath.Join(filepath.Dir(f.journal), contentKeyFile) }

// checkLeft lets the deadline of e pass and wants the file left as it is, with an error that names it.
func checkLeft(t *testing.T, f *fileFixture, e Entry, path, want string) {
	t.Helper()
	res, err := f.runner.RevertDue(t.Context(), e.ID)
	if err == nil && res.Entry.Result == ResultApplied {
		t.Fatalf("taken back: %+v", res.Entry)
	}
	if text := res.Entry.Error; err != nil && !strings.Contains(err.Error(), path) || err == nil && !strings.Contains(text, path) {
		t.Errorf("the message does not name the file: %v %q", err, text)
	}
	if got := content(t, path); got != want {
		t.Errorf("content %q", got)
	}
}

func TestStoppedFileWriteLeavesAForeignFile(t *testing.T) {
	for name, before := range map[string]string{"new": "", "existing": "old\n"} {
		t.Run(name, func(t *testing.T) {
			f := newFileFixture(t)
			p := filepath.Join(f.root, "app.conf")
			if before != "" {
				mkfile(t, p, before, 0o644)
			}
			e := writeStopped(t, f, p, "planned\n")
			mkfile(t, p, "by hand\n", 0o644)
			checkLeft(t, f, e, p, "by hand\n")
		})
	}
}

func TestStoppedFileWriteWithoutItsKeyLeavesTheFile(t *testing.T) {
	other := bytes.Repeat([]byte{7}, contentKeySize)
	for name, spoil := range map[string]func(path string) error{
		"missing":       os.Remove,
		"another":       func(p string) error { return os.WriteFile(p, other, 0o600) },
		"too short":     func(p string) error { return os.WriteFile(p, other[:5], 0o600) },
		"open to all":   func(p string) error { return os.Chmod(p, 0o644) },
		"behind a link": func(p string) error { return errors.Join(os.Rename(p, p+".real"), os.Symlink(p+".real", p)) },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFileFixture(t)
			p := filepath.Join(f.root, "app.conf")
			e := writeStopped(t, f, p, "planned\n")
			key, err := os.ReadFile(f.keyPath())
			if err != nil {
				t.Fatal(err)
			}
			if err := spoil(f.keyPath()); err != nil {
				t.Fatal(err)
			}
			checkLeft(t, f, e, p, "planned\n")
			res, err := f.runner.Undo(t.Context(), e.ID)
			raw, _ := json.Marshal(f.audited)
			text := res.Entry.Error + string(raw) + f.journalText(t)
			if err != nil {
				text += err.Error()
			}
			for _, k := range []string{string(key), hex.EncodeToString(key), base64.StdEncoding.EncodeToString(key)} {
				if strings.Contains(text, k) {
					t.Error("the key shows")
				}
			}
		})
	}
}

func TestContentKeyIsForItsOwnerOnlyAndStays(t *testing.T) {
	f := newFileFixture(t)
	f.apply(t, ActionFileWrite, filepath.Join(f.root, "a"), "one\n")
	key := content(t, f.keyPath())
	if st := statOf(t, f.keyPath()); st.Mode&0o7777 != contentKeyMode || int(st.Uid) != os.Getuid() || len(key) != contentKeySize {
		t.Errorf("mode %o, owner %d, %d bytes", st.Mode, st.Uid, len(key))
	}
	f.apply(t, ActionFileWrite, filepath.Join(f.root, "b"), "one\n")
	if content(t, f.keyPath()) != key {
		t.Error("the second change made a new key")
	}
	if filepath.Dir(f.keyPath()) == f.journal {
		t.Error("the key lies in the journal")
	}
	f.runner.Journal.owner++
	if _, err := f.runner.Journal.contentKey(true); err == nil || !strings.Contains(err.Error(), "owner") {
		t.Errorf("a key of somebody else: %v", err)
	}
}

func TestBackupScopeLeavesTheContentKeyOut(t *testing.T) {
	for _, name := range []string{contentKeyFile, "." + contentKeyFile + ".new"} {
		key := filepath.Join(filepath.Dir(DefaultJournalDir), name)
		for _, p := range backuprun.DefaultInclude {
			if p == filepath.Dir(key) || strings.HasPrefix(key, p+"/") {
				t.Errorf("the backup saves %s with %s", key, p)
			}
		}
		// A person can add the folder above it.
		if !slices.ContainsFunc(backuprun.FixedExclude, func(p string) bool { hit, _ := filepath.Match(p, key); return hit }) {
			t.Errorf("the backup does not leave %s out", key)
		}
	}
}

// The journal must not help to find a short content by trying, nor show that two contents are equal.
func TestJournalTellsNothingAboutAWrittenContent(t *testing.T) {
	f := newFileFixture(t)
	written := rand.Text()
	var marks []contentMark
	for _, name := range []string{"a", "a", "b"} {
		p := filepath.Join(f.root, name)
		e := writeStopped(t, f, p, written)
		text := f.journalText(t)
		sum := sha256.Sum256([]byte(written))
		for _, s := range []string{written, base64.StdEncoding.EncodeToString([]byte(written)), hex.EncodeToString(sum[:]), base64.StdEncoding.EncodeToString(sum[:]),
			base64.StdEncoding.EncodeToString([]byte(content(t, f.keyPath())))} {
			if strings.Contains(text, s) {
				t.Errorf("the journal has %q", s)
			}
		}
		var st fileState
		if err := json.Unmarshal(e.Previous, &st); err != nil || st.Mark == nil {
			t.Fatalf("%s %v", e.Previous, err)
		}
		marks = append(marks, *st.Mark)
		takeBackNow(t, f.runner, e.ID)
		if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("the new file stays: %v", err)
		}
	}
	for i, m := range marks {
		if o := marks[(i+1)%len(marks)]; bytes.Equal(m.Sums[0], o.Sums[0]) || bytes.Equal(m.Key, o.Key) {
			t.Error("two marks of one content are equal")
		}
	}
	// A mark holds for its path only.
	key := []byte(content(t, f.keyPath()))
	if ok, err := marks[0].tells(key, filepath.Join(f.root, "b"), strings.NewReader(written), int64(len(written)), nil); ok || err != nil {
		t.Errorf("a mark told the file of another path: %v %v", ok, err)
	}
}

// A sealed change keeps no checksum either, and its undo works.
func TestJournalOfAFinishedWriteHasNoPlainChecksum(t *testing.T) {
	f := newFileFixture(t)
	p := filepath.Join(f.root, "a")
	res := f.apply(t, ActionFileWrite, p, "hunter-demo-2\n")
	sum := sha256.Sum256([]byte("hunter-demo-2\n"))
	if strings.Contains(f.journalText(t), hex.EncodeToString(sum[:])) {
		t.Error("the journal has the checksum of the content")
	}
	if u, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, u.Entry)
	}
}

// A write in place that stops between two pages leaves the start of the new content over the rest of the old one.
func TestHalfWrittenFileIsTakenBack(t *testing.T) {
	old, planned := strings.Repeat("old line\n", 3000), strings.Repeat("a new line\n", 1500)
	for name, half := range map[string]string{
		"nothing written": old,
		"one page":        planned[:markPart] + old[markPart:],
		"all but length":  planned + old[len(planned):],
	} {
		t.Run(name, func(t *testing.T) {
			f := newFileFixture(t)
			p := filepath.Join(f.root, "app.conf")
			mkfile(t, p, old, 0o644)
			e := writeStopped(t, f, p, planned)
			mkfile(t, p, half, 0o644)
			takeBackNow(t, f.runner, e.ID)
			if content(t, p) != old {
				t.Error("the previous content is not back")
			}
		})
	}
}

// Where a file cannot be made without a name, a process that ends leaves it under a name of qhost, readable by root only.
func TestStoppedFileWriteLeavesNoPartOfANewFile(t *testing.T) {
	was := createNameless
	createNameless = func(int, string, func(int) error) (bool, error) { return false, nil }
	t.Cleanup(func() { createNameless = was })
	f := newFileFixture(t)
	p := filepath.Join(f.root, "app.conf")
	f.apply(t, ActionFileWrite, filepath.Join(f.root, "other"), "x\n")
	h := voluntary(f.runner, f.root, ActionFileWrite, "planned\n", p)
	if !stopAt(h.r, 0, func() { h.apply(t) }) {
		t.Fatal("not stopped")
	}
	mkfile(t, unfinishedPath(p), "plan", 0o600)
	foreign := filepath.Join(f.root, unfinishedName(filepath.Join(f.root, "another")))
	mkfile(t, foreign, "not of this file", 0o600)
	e := newest(t, f.runner)
	f.runner.Now = func() time.Time { return e.RevertAt.Add(time.Second) }
	takeBackNow(t, f.runner, e.ID)
	for _, gone := range []string{p, unfinishedPath(p)} {
		if _, err := os.Lstat(gone); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s stays: %v", gone, err)
		}
	}
	if content(t, foreign) != "not of this file" {
		t.Error("another file is gone")
	}
}

func TestNewFileNeverReplacesOneThatAppeared(t *testing.T) {
	was := createNameless
	t.Cleanup(func() { createNameless = was })
	for name, nameless := range map[string]bool{"without a name": true, "under a name": false} {
		createNameless = was
		if !nameless {
			createNameless = func(int, string, func(int) error) (bool, error) { return false, nil }
		}
		dir := t.TempDir()
		p := filepath.Join(dir, "app.conf")
		d, base, err := openParentDir(p)
		if err != nil {
			t.Fatal(err)
		}
		err = createWhole(d, base, p, func(int) error { mkfile(t, p, "by hand\n", 0o600); return nil })
		if err == nil || !strings.Contains(err.Error(), "exists already") || content(t, p) != "by hand\n" || leftUnfinished(p) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// An entry of an earlier release has no mark: its undo compares the plain checksum, and what stopped halfway is left.
func TestFileWriteEntryWithoutAMark(t *testing.T) {
	f := newFileFixture(t)
	d, _ := f.runner.Registry.Lookup(ActionFileWrite)
	for name, finished := range map[string]bool{"unfinished": false, "finished": true} {
		p := filepath.Join(f.root, name)
		mkfile(t, p, "one\n", 0o644)
		st := fileState{Path: p}
		if finished {
			after, err := resultOf(p)
			if err != nil {
				t.Fatal(err)
			}
			st.After = &after
		}
		prev, _ := json.Marshal(st)
		plan, err := inverseOf(t.Context(), d, prev, !finished)
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.Run(t.Context(), plan.Commands[0])
		if _, gone := os.Lstat(p); errors.Is(gone, os.ErrNotExist) != finished || (err == nil) != finished {
			t.Errorf("%s: %v %v", name, err, gone)
		}
	}
}
