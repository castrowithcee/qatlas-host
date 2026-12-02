package stacksize

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, path string, n int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Repeat("x", n)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTreeAddsUpRegularFiles(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a"), 100)
	write(t, filepath.Join(root, "sub", "deep", "b"), 23)
	got, err := Tree(context.Background(), root, Limits{})
	if err != nil || got.Bytes != 123 || got.AtLeast {
		t.Fatalf("got %+v, %v; want 123 bytes, complete", got, err)
	}
}

func TestTreeFollowsNoLink(t *testing.T) {
	outside := t.TempDir()
	write(t, filepath.Join(outside, "big"), 5000)
	root := t.TempDir()
	write(t, filepath.Join(root, "own"), 10)
	if err := os.Symlink(outside, filepath.Join(root, "dirlink")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "big"), filepath.Join(root, "filelink")); err != nil {
		t.Fatal(err)
	}
	got, err := Tree(context.Background(), root, Limits{})
	if err != nil || got.Bytes != 10 || got.AtLeast {
		t.Fatalf("got %+v, %v; want only the own file, complete", got, err)
	}
	// A root that is a link is not entered either.
	got, err = Tree(context.Background(), filepath.Join(root, "dirlink"), Limits{})
	if err != nil || got.Bytes != 0 {
		t.Fatalf("link as root: %+v, %v", got, err)
	}
}

func TestTreeStopsAtTheEntryLimit(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 20; i++ {
		write(t, filepath.Join(root, string(rune('a'+i))), 10)
	}
	got, err := Tree(context.Background(), root, Limits{Entries: 5})
	if err != nil || !got.AtLeast || got.Bytes <= 0 || got.Bytes >= 200 {
		t.Fatalf("got %+v, %v; want a partial sum marked at least", got, err)
	}
}

func TestTreeStopsAtTheTimeLimit(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a"), 10)
	got, err := Tree(context.Background(), root, Limits{Time: time.Nanosecond})
	if err != nil || !got.AtLeast {
		t.Fatalf("got %+v, %v; want at least", got, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err = Tree(ctx, root, Limits{})
	if err != nil || !got.AtLeast {
		t.Fatalf("canceled: %+v, %v; want at least", got, err)
	}
}

func TestTreeMarksAnUnreadableFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every folder")
	}
	root := t.TempDir()
	write(t, filepath.Join(root, "a"), 10)
	write(t, filepath.Join(root, "locked", "b"), 90)
	if err := os.Chmod(filepath.Join(root, "locked"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, "locked"), 0o755) })
	got, err := Tree(context.Background(), root, Limits{})
	if err != nil || got.Bytes != 10 || !got.AtLeast {
		t.Fatalf("got %+v, %v; want 10 bytes, at least", got, err)
	}
}

func TestTreeMissingRoot(t *testing.T) {
	_, err := Tree(context.Background(), filepath.Join(t.TempDir(), "none"), Limits{})
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v, want not exist", err)
	}
}
