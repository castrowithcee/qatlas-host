package pairings

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

func exampleMove(n int) Move {
	return Move{ID: fmt.Sprintf("mv-%016x", n), Source: MoveHost{Name: "a", HostKeyFingerprint: "SHA256:a"}, Target: MoveHost{Name: "b", HostKeyFingerprint: "SHA256:b"},
		Stacks: []MoveStack{{ControlMoveProgress: control.ControlMoveProgress{ControlMoveStack: control.ControlMoveStack{Stack: "shop"}}}}}
}

func free([]Move) error { return nil }

func TestTheOldestMoveThatIsOverMakesRoomAndNoOther(t *testing.T) {
	dir := t.TempDir()
	files := Folder(dir)
	for i := range maxMoves {
		ok(t, AddMove(files, exampleMove(i), free))
	}
	if err := AddMove(files, exampleMove(99), free); !errors.Is(err, ErrMovesFull) {
		t.Fatalf("error %v", err)
	}
	_, err := ChangeMove(files, exampleMove(3).ID, func(m *Move) error { m.Stacks[0].Result = control.MoveResultMoved; return nil })
	ok(t, err)
	ok(t, AddMove(files, exampleMove(99), free))
	list, err := Moves(files)
	if err != nil || len(list) != maxMoves || list[3].ID == exampleMove(3).ID || list[maxMoves-1].ID != exampleMove(99).ID {
		t.Fatalf("%d moves, %v", len(list), err)
	}
	if _, err := ChangeMove(files, exampleMove(3).ID, func(*Move) error { return nil }); !errors.Is(err, ErrNoMove) {
		t.Fatalf("error %v", err)
	}
	if info, err := os.Stat(filepath.Join(dir, MovesFile)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file: %v, %v", info, err)
	}
	// Every step of a move is a change, so there are no earlier versions.
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatalf("%v, %v", entries, err)
	}
}

func TestADamagedOrNewerFileOfTheMovesIsRefusedAndKept(t *testing.T) {
	for name, c := range map[string]struct {
		content string
		format  bool
	}{
		"newer":     {`{"schema":2,"moves":[]}`, true},
		"no number": {`{"moves":[]}`, true},
		"damaged":   {`{"schema":1,"moves":[{"id":"mv-1"}]}`, false},
		"more":      {`{"schema":1,"moves":[],"x":1}`, false},
	} {
		dir := t.TempDir()
		ok(t, os.WriteFile(filepath.Join(dir, MovesFile), []byte(c.content), 0o600))
		if err := AddMove(Folder(dir), exampleMove(1), free); err == nil || errors.Is(err, formatnum.ErrFormat) != c.format {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := Moves(Folder(dir)); err == nil {
			t.Errorf("%s: it was read", name)
		}
		if errs := CheckFormat(dir); (len(errs) == 1) != c.format {
			t.Errorf("%s: CheckFormat = %v", name, errs)
		}
		if got := readFile(t, dir, MovesFile); strings.TrimSpace(got) != c.content {
			t.Errorf("%s: the file changed: %s", name, got)
		}
	}
}
