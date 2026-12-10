package dbdump

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func newStore(t *testing.T) Store {
	t.Helper()
	return Store{Dir: filepath.Join(t.TempDir(), "dumps")}
}

func write(text string) func(io.Writer) error {
	return func(w io.Writer) error { _, err := io.WriteString(w, text); return err }
}

func mode(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func TestSaveKeepsTheDumpForTheOwnerOnly(t *testing.T) {
	s := newStore(t)
	path, size, err := s.Save("demo-stack", "db", PostgreSQL, write("-- dump"))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(s.Dir, "demo-stack", "db.sql"); path != want || size != 7 {
		t.Fatalf("saved %s with %d bytes, want %s", path, size, want)
	}
	if b, _ := os.ReadFile(path); string(b) != "-- dump" {
		t.Fatalf("content %q", b)
	}
	if mode(t, path) != fileMode || mode(t, s.Dir) != dirMode || mode(t, filepath.Dir(path)) != dirMode {
		t.Fatalf("modes %v %v %v", mode(t, path), mode(t, s.Dir), mode(t, filepath.Dir(path)))
	}
	if _, _, err := s.Save("demo-stack", "db", PostgreSQL, write("-- newer")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "-- newer" {
		t.Fatalf("the dump was not replaced: %q", b)
	}
}

func TestAFailedSaveLeavesNoDumpOfTheService(t *testing.T) {
	s := newStore(t)
	if _, _, err := s.Save("demo-stack", "db", MariaDB, write("-- old")); err != nil {
		t.Fatal(err)
	}
	failed := errors.New("dump failed")
	_, _, err := s.Save("demo-stack", "db", MariaDB, func(w io.Writer) error { _, _ = io.WriteString(w, "-- half"); return failed })
	if !errors.Is(err, failed) {
		t.Fatalf("err = %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(s.Dir, "demo-stack"))
	if len(entries) != 0 {
		t.Fatalf("the folder still holds %v", entries)
	}
}

func TestSaveRefusesNamesThatAreNoPlainFileAndFollowsNoLink(t *testing.T) {
	s := newStore(t)
	for _, n := range [][2]string{{"../etc", "db"}, {"demo-stack", "../db"}, {"demo-stack", ".hidden"}, {"Demo", "db"}, {"demo-stack", ""}} {
		if _, _, err := s.Save(n[0], n[1], Redis, write("x")); err == nil {
			t.Errorf("Save(%q, %q) was accepted", n[0], n[1])
		}
	}
	elsewhere := t.TempDir()
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(s.Dir, "linked")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Save("linked", "db", Redis, write("x")); err == nil {
		t.Error("a dump was written through a link")
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
		t.Errorf("the link target holds %v", entries)
	}
}

func TestKeepLeavesTheDumpsOfTheLastRunAndTheResult(t *testing.T) {
	s := newStore(t)
	for _, d := range [][2]string{{"demo-stack", "db"}, {"demo-stack", "cache"}, {"gone-stack", "db"}} {
		if _, _, err := s.Save(d[0], d[1], PostgreSQL, write("x")); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.WriteResult([]byte(`{"format":1}`)); err != nil {
		t.Fatal(err)
	}
	if mode(t, filepath.Join(s.Dir, ResultFile)) != fileMode {
		t.Fatal("the result is readable by others")
	}
	if err := s.Keep(map[string][]string{"demo-stack": {"db.sql"}}); err != nil {
		t.Fatal(err)
	}
	var left []string
	_ = filepath.WalkDir(s.Dir, func(p string, d os.DirEntry, _ error) error {
		if !d.IsDir() {
			rel, _ := filepath.Rel(s.Dir, p)
			left = append(left, rel)
		}
		return nil
	})
	if want := []string{"demo-stack/db.sql", ResultFile}; !slices.Equal(left, want) {
		t.Fatalf("left %v, want %v", left, want)
	}
}
