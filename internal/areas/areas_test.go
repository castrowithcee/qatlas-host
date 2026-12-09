package areas

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

func file(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "etc")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "areas.json")
}

func yes() bool { return true }
func no() bool  { return false }

func TestWithoutFileTheDefaultFollowsThePresenceOfTheService(t *testing.T) {
	path := file(t)
	for name, tc := range map[string]struct {
		present func() bool
		want    bool
	}{"with an instance": {yes, true}, "without an instance": {no, false}} {
		on, chosen, err := Enabled(path, Deploy, tc.present)
		if err != nil || on != tc.want || chosen {
			t.Errorf("%s: on=%v chosen=%v err=%v", name, on, chosen, err)
		}
	}
}

func TestChoiceBeatsTheDefaultAndKeepsOtherAreas(t *testing.T) {
	path := file(t)
	formatnumtest.Seed(t, path, `{"schema":1,"areas":{"future":true}}`)
	if err := Write(path, Deploy, false); err != nil {
		t.Fatal(err)
	}
	if on, chosen, err := Enabled(path, Deploy, yes); err != nil || on || !chosen {
		t.Fatalf("on=%v chosen=%v err=%v", on, chosen, err)
	}
	if err := Write(path, Deploy, true); err != nil {
		t.Fatal(err)
	}
	if on, _, _ := Enabled(path, Deploy, no); !on {
		t.Fatal("deploy should be on after the choice")
	}
	if got, _ := Read(path); !got["future"] {
		t.Fatalf("the area of a newer version was lost: %v", got)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o644 {
		t.Fatalf("mode = %v", info.Mode())
	}
}

func TestUnknownFormatNumberIsRefusedAndKept(t *testing.T) {
	for name, doc := range formatnumtest.Cases("schema", fileSchema, `"areas":{"deploy":true}`) {
		t.Run(name, func(t *testing.T) {
			path := file(t)
			formatnumtest.Seed(t, path, doc)
			_, _, err := Enabled(path, Deploy, yes)
			formatnumtest.Refused(t, err, path)
			formatnumtest.Refused(t, Write(path, Deploy, false), path)
			formatnumtest.Unchanged(t, path, doc)
		})
	}
}

func TestMalformedFileIsRefusedAndKept(t *testing.T) {
	path := file(t)
	const doc = `{"schema":1,"areas":"yes"}`
	formatnumtest.Seed(t, path, doc)
	if err := Write(path, Deploy, true); !errors.Is(err, ErrFile) {
		t.Fatalf("err = %v", err)
	}
	formatnumtest.Unchanged(t, path, doc)
}

func TestLinksAreNotFollowed(t *testing.T) {
	path := file(t)
	target := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(target, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, Deploy, true); err == nil {
		t.Fatal("a link as the file was written")
	}
	if b, _ := os.ReadFile(target); string(b) != "keep" {
		t.Fatalf("target changed: %q", b)
	}
	dir := filepath.Dir(path)
	moved := dir + "-real"
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, dir); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, Deploy, true); err == nil {
		t.Fatal("a link as the folder was followed")
	}
}

func TestFolderOthersCanWriteIsRefusedAndUnknownAreaToo(t *testing.T) {
	path := file(t)
	if err := os.Chmod(filepath.Dir(path), 0o770); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, Deploy, true); err == nil {
		t.Fatal("a writable folder was accepted")
	}
	if err := Write(path, "nonsense", true); err == nil {
		t.Fatal("an unknown area was accepted")
	}
}

func TestControlIsOffWithoutChoiceAndOnAfterIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "areas.json")
	if on, chosen, err := Enabled(path, Control, func() bool { return false }); err != nil || on || chosen {
		t.Fatalf("Enabled = %v %v %v, want off by default", on, chosen, err)
	}
	if !IsKnown(Control) || Known[0] != Deploy || Known[1] != Control {
		t.Fatalf("Known = %v", Known)
	}
}
