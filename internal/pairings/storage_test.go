package pairings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheFolderKeepsEarlierListsAndNoEarlierKey(t *testing.T) {
	s, dir := openWith(t, "a")
	// A list that somebody wrote by hand is kept apart from the rotation.
	ok(t, os.WriteFile(filepath.Join(dir, File), []byte(strings.Join(strings.Fields(readFile(t, dir, File)), "")), 0o600))
	ok(t, s.SetGroup("One", []string{"a"}, nameOf))
	ok(t, s.SetGroup("Two", []string{"a"}, nameOf))
	_, err := Rotate(Folder(dir))
	ok(t, err)
	_, err = Rotate(Folder(dir))
	ok(t, err)
	entries, err := os.ReadDir(filepath.Join(dir, "backups"))
	ok(t, err)
	byHand, regular := 0, 0
	for _, e := range entries {
		switch name := e.Name(); {
		case strings.HasPrefix(name, File+"-first-hand-"):
			byHand++
		case strings.HasPrefix(name, File+"-"):
			regular++
		default:
			t.Errorf("an earlier version of another file: %s", name)
		}
	}
	if byHand != 1 || regular != 1 {
		t.Fatalf("%d versions by hand, %d regular", byHand, regular)
	}
}
