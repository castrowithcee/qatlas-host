package hostchange

import (
	"bytes"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// blob returns size bytes of reproducible binary content, with NUL bytes.
func blob(size int, seed int64) []byte {
	b := make([]byte, size)
	rand.New(rand.NewSource(seed)).Read(b)
	b[0] = 0
	return b
}

func writeBlob(t *testing.T, path string, data []byte, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func (f *fileFixture) replace(t *testing.T, dst, src string, extra ...string) Result {
	t.Helper()
	res, err := f.runner.Apply(t.Context(), ActionFileReplace, append([]string{dst, src}, extra...), nil)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestFileReplaceBinaryKeepsInodeAndUndoRestores(t *testing.T) {
	f := newFileFixture(t)
	dst, src := filepath.Join(f.root, "app.bin"), filepath.Join(f.root, "new.bin")
	old, repl := blob(2<<20, 1), blob(2<<20+17, 2)
	writeBlob(t, dst, old, 0o640)
	writeBlob(t, src, repl, 0o600)
	before := statOf(t, dst)

	res := f.replace(t, dst, src)
	if res.Entry.Result != ResultApplied || !res.Entry.Reversible {
		t.Fatalf("replace: %+v", res.Entry)
	}
	after := statOf(t, dst)
	if got, _ := os.ReadFile(dst); !bytes.Equal(got, repl) {
		t.Fatal("the target does not hold the source content")
	}
	if after.Ino != before.Ino || after.Mode != before.Mode || after.Uid != before.Uid || after.Gid != before.Gid {
		t.Errorf("inode, owner or mode changed: %+v -> %+v", before, after)
	}
	if got, _ := os.ReadFile(src); !bytes.Equal(got, repl) {
		t.Error("the source changed")
	}

	undo, err := f.runner.Undo(t.Context(), res.Entry.ID)
	if err != nil || undo.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, undo.Entry)
	}
	if got, _ := os.ReadFile(dst); !bytes.Equal(got, old) || statOf(t, dst).Ino != before.Ino {
		t.Error("undo did not restore the previous content in the same file")
	}
}

func TestFileReplaceUndoRefusesAChangedFile(t *testing.T) {
	f := newFileFixture(t)
	dst, src := filepath.Join(f.root, "app.bin"), filepath.Join(f.root, "new.bin")
	writeBlob(t, dst, blob(1<<20+5, 1), 0o640)
	writeBlob(t, src, blob(3<<20, 2), 0o600)
	res := f.replace(t, dst, src)
	later := blob(3<<20, 3)
	writeBlob(t, dst, later, 0o640)

	undo, err := f.runner.Undo(t.Context(), res.Entry.ID)
	if err != nil || undo.Entry.Result != ResultFailed || !strings.Contains(undo.Entry.Error, "changed after the change") {
		t.Fatalf("undo over a later edit: %v %+v", err, undo.Entry)
	}
	if got, _ := os.ReadFile(dst); !bytes.Equal(got, later) {
		t.Error("a later edit was overwritten")
	}
}

func TestFileReplaceBeyondTheJournalLimitNeedsPermanent(t *testing.T) {
	f := newFileFixture(t)
	dst, src := filepath.Join(f.root, "big.bin"), filepath.Join(f.root, "new.bin")
	writeBlob(t, dst, blob(20<<20, 1), 0o640)
	repl := blob(1<<20, 2)
	writeBlob(t, src, repl, 0o600)
	old, _ := os.ReadFile(dst)

	_, err := f.runner.Apply(t.Context(), ActionFileReplace, []string{dst, src}, nil)
	wantRefusal(t, "20 MiB target", err, "larger than 10 MiB", optionPermanent)
	if got, _ := os.ReadFile(dst); !bytes.Equal(got, old) {
		t.Fatal("a refused replace changed the target")
	}

	res := f.replace(t, dst, src, optionPermanent)
	if res.Entry.Result != ResultApplied || res.Entry.Reversible || res.Entry.NotReversible == "" {
		t.Fatalf("permanent replace: %+v", res.Entry)
	}
	if got, _ := os.ReadFile(dst); !bytes.Equal(got, repl) {
		t.Error("the target does not hold the source content")
	}
	if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err == nil || !strings.Contains(err.Error(), "cannot be undone") {
		t.Errorf("undo of a permanent replace: %v", err)
	}
	if len(f.journalText(t)) > 1<<20 {
		t.Error("the journal keeps the previous content of a permanent replace")
	}
}

func TestFileReplaceRefusesLinksAndOtherFiles(t *testing.T) {
	f := newFileFixture(t)
	real, other := filepath.Join(f.root, "real"), filepath.Join(f.root, "other")
	mkfile(t, real, "real\n", 0o644)
	mkfile(t, other, "other\n", 0o644)
	mkdir(t, filepath.Join(f.root, "dir"), 0o755)
	for name, link := range map[string]string{"link": real, "dangling": filepath.Join(f.root, "gone")} {
		if err := os.Symlink(link, filepath.Join(f.root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(f.root, filepath.Join(f.root, "folderlink")); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		dst, src string
		words    string
	}{
		"link as source":      {other, filepath.Join(f.root, "link"), "is a link"},
		"link as target":      {filepath.Join(f.root, "link"), other, "is a link"},
		"link in the path":    {filepath.Join(f.root, "folderlink", "other"), real, "is a link"},
		"folder as source":    {other, filepath.Join(f.root, "dir"), "not a plain file"},
		"folder as target":    {filepath.Join(f.root, "dir"), other, "not a plain file"},
		"missing target":      {filepath.Join(f.root, "none"), other, "does not exist"},
		"missing source":      {other, filepath.Join(f.root, "none"), "does not exist"},
		"same file":           {other, other, "different"},
		"locked target":       {filepath.Join(f.root, ".git", "x"), other, "locked"},
		"journal as target":   {filepath.Join(journalStateDir, "journal", "x"), other, "locked"},
		"virtual file system": {"/proc/sys/kernel/x", other, "virtual file system"},
	} {
		_, err := f.runner.Apply(t.Context(), ActionFileReplace, []string{c.dst, c.src}, nil)
		if err == nil || !strings.Contains(err.Error(), c.words) {
			t.Errorf("%s: want %q, got %v", name, c.words, err)
		}
	}
	// A hard link to the target is the same file.
	hard := filepath.Join(f.root, "hard")
	if err := os.Link(other, hard); err != nil {
		t.Fatal(err)
	}
	_, err := f.runner.Apply(t.Context(), ActionFileReplace, []string{other, hard}, nil)
	wantRefusal(t, "hard link", err, "same file")
	if content(t, other) != "other\n" || content(t, real) != "real\n" {
		t.Error("a refused replace changed a file")
	}
}

func TestFileReplaceStepRefusesALinkSwappedInAfterThePlan(t *testing.T) {
	f := newFileFixture(t)
	dst, src, secret := filepath.Join(f.root, "dst"), filepath.Join(f.root, "src"), filepath.Join(f.root, "secret")
	mkfile(t, dst, "dst\n", 0o644)
	mkfile(t, src, "src\n", 0o644)
	mkfile(t, secret, "secret\n", 0o644)
	plan, err := f.runner.Registry.Describe(ActionFileReplace, []string{dst, src}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, swap := range map[string]string{dst: dst, src: src} {
		_ = name
		if err := os.Remove(swap); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(secret, swap); err != nil {
			t.Fatal(err)
		}
		if _, err := f.Run(t.Context(), plan.Commands[0]); err == nil || !strings.Contains(err.Error(), "is a link") {
			t.Errorf("link swapped in at %s: %v", swap, err)
		}
		if content(t, secret) != "secret\n" {
			t.Fatal("a link was followed")
		}
		if err := os.Remove(swap); err != nil {
			t.Fatal(err)
		}
		mkfile(t, swap, "x\n", 0o644)
	}
}

func TestFileReplaceSystemPathNeedsTheAcknowledgement(t *testing.T) {
	f := newFileFixture(t)
	for _, c := range []struct{ dst, src string }{
		{"/etc/demo-app.conf", "/srv/demo/new.conf"},
		{"/srv/demo/app.conf", "/etc/demo-new.conf"},
	} {
		_, err := f.runner.Registry.Describe(ActionFileReplace, []string{c.dst, c.src}, nil)
		wantRefusal(t, c.dst+" "+c.src, err, "system path", "acknowledgement")
		plan, err := f.runner.Registry.Describe(ActionFileReplace, []string{c.dst, c.src, optionSystemPath}, nil)
		if err != nil || !strings.Contains(plan.Sentence, systemSentence) {
			t.Errorf("acknowledged: %v %q", err, plan.Sentence)
		}
	}
	plan, err := f.runner.Registry.Describe(ActionFileReplace, []string{"/srv/demo/a", "/srv/demo/b"}, nil)
	if err != nil || strings.Contains(plan.Sentence, "system path") {
		t.Errorf("outside the system paths: %v %q", err, plan.Sentence)
	}
	if got := TreeArgs(true, "/etc/a", "/srv/b"); strings.Join(got, " ") != "/etc/a /srv/b permanent system-path" {
		t.Errorf("TreeArgs %q", got)
	}
	for name, args := range map[string][]string{
		"one path": {"/srv/demo/a"}, "relative": {"a", "/srv/b"}, "unknown option": {"/srv/a", "/srv/b", "force"},
		"repeated": {"/srv/a", "/srv/b", optionPermanent, optionPermanent},
	} {
		if _, err := f.runner.Registry.Describe(ActionFileReplace, args, nil); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestFileReplaceChangedSourceIsTakenBack(t *testing.T) {
	f := newFileFixture(t)
	dst, src := filepath.Join(f.root, "dst"), filepath.Join(f.root, "src")
	mkfile(t, dst, "old\n", 0o640)
	mkfile(t, src, "src\n", 0o644)
	// The source changes after it was read for the check and before the step copies it.
	f.beforeReplace = func() { mkfile(t, src, "changed\n", 0o644) }
	res := f.replace(t, dst, src)
	if res.Entry.Result != ResultRestored || content(t, dst) != "old\n" {
		t.Fatalf("changed source: %+v, target %q", res.Entry, content(t, dst))
	}
}
