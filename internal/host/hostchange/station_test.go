package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

const (
	demoKeyA = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDemoDemoDemoDemoDemoDemoDemoDemoDemoDemoDemoAA"
	demoKeyB = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOtherOtherOtherOtherOtherOtherOtherOtherOtherOth"
)

func stationLine(id, key string) string { return StationLinePrefix(id) + key + "\n" }

// stationWorld runs the step of the removal and leaves every other step to the file world.
type stationWorld struct{ *fileWorld }

func (w stationWorld) Run(ctx context.Context, c Command) ([]byte, error) {
	if commandSteps[c.Argv[0]] != nil {
		return nil, runStationStepWith(c, w.ops())
	}
	return w.fileWorld.Run(ctx, c)
}

// stationFixture holds the key file of the role read in a temporary tree, that of the role propose missing, and the
// runner of the file fixture with the action added.
func stationFixture(t *testing.T, content string) (*fileFixture, string) {
	t.Helper()
	f := newFileFixture(t)
	f.runner.Exec = stationWorld{f.fileWorld}
	if err := registerStationActions(f.runner.Registry); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(f.root, ".ssh")
	mkdir(t, dir, 0o755)
	path := filepath.Join(dir, "authorized_keys")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	old, oldPermissions, oldCouplings, oldOwner := stationKeysFiles, permissionsFile, couplingsFile, stationKeysOwner
	stationKeysFiles = map[string]string{StationRoleRead: path, StationRolePropose: filepath.Join(f.root, "propose", "authorized_keys")}
	mkdir(t, filepath.Join(f.root, "etc"), 0o755)
	permissionsFile, stationKeysOwner = filepath.Join(f.root, "etc", "station-permissions.json"), os.Getuid()
	mkdir(t, filepath.Join(f.root, "deploy"), 0o755)
	couplingsFile = filepath.Join(f.root, "deploy", "station-couplings.json")
	t.Cleanup(func() {
		stationKeysFiles, permissionsFile, couplingsFile, stationKeysOwner = old, oldPermissions, oldCouplings, oldOwner
	})
	return f, path
}

func TestStationRemoveKeepsOtherLinesAndUndoBringsTheStationBack(t *testing.T) {
	foreign := "# written by hand\nssh-ed25519 AAAAforeignforeignforeign admin@example.test\n"
	before := foreign + stationLine("alpha", demoKeyA) + stationLine("beta", demoKeyB) +
		StationLinePrefix("alpha") + demoKeyB + " second" + "\n" + "no newline at the end"
	f, path := stationFixture(t, before)
	before0, _ := os.Stat(path)

	res, err := f.runner.Apply(t.Context(), ActionControlRemove, []string{"alpha"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if want := foreign + stationLine("beta", demoKeyB) + "no newline at the end"; string(got) != want {
		t.Fatalf("file after removal:\n%s\nwant:\n%s", got, want)
	}
	after, _ := os.Stat(path)
	if after.Mode().Perm() != 0o644 || after.Mode().Type() != 0 {
		t.Fatalf("mode %v", after.Mode())
	}
	if os.SameFile(before0, after) {
		t.Fatal("the file was rewritten in place, not replaced atomically")
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".authorized_keys.*"))
	if len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}
	if strings.Contains(res.Entry.Sentence, demoKeyA) {
		t.Fatal("the sentence names the key")
	}

	if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(path)
	if string(got) != before {
		t.Fatalf("file after undo:\n%s", got)
	}
}

func TestStationRemoveUnknownIDChangesNothing(t *testing.T) {
	before := stationLine("beta", demoKeyB)
	f, path := stationFixture(t, before)
	_, err := f.runner.Apply(t.Context(), ActionControlRemove, []string{"alpha"}, nil)
	var refused *RefusedError
	if !errors.As(err, &refused) {
		t.Fatalf("err = %v, want a refusal", err)
	}
	if got, _ := os.ReadFile(path); string(got) != before {
		t.Fatalf("file changed: %s", got)
	}
}

func TestStationRemoveRefusesBadArgumentsAndLinks(t *testing.T) {
	f, path := stationFixture(t, stationLine("alpha", demoKeyA))
	for _, args := range [][]string{nil, {"Alpha"}, {"a b"}, {"-x;id"}, {"alpha", "beta"}, {strings.Repeat("a", 33)}} {
		if _, err := f.runner.Apply(t.Context(), ActionControlRemove, args, nil); err == nil {
			t.Errorf("args %q accepted", args)
		}
	}
	real := path + ".real"
	if err := os.Rename(path, real); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, path); err != nil {
		t.Fatal(err)
	}
	if _, err := f.runner.Apply(t.Context(), ActionControlRemove, []string{"alpha"}, nil); err == nil {
		t.Fatal("a linked key file was changed")
	}
	if got, _ := os.ReadFile(real); string(got) != stationLine("alpha", demoKeyA) {
		t.Fatalf("target of the link changed: %s", got)
	}
}

func TestStationRemoveStepRefusesAnUnknownStation(t *testing.T) {
	_, path := stationFixture(t, stationLine("alpha", demoKeyA))
	if err := runStationRemove("beta", "read", fileOps{chown: unix.Fchown}); err == nil {
		t.Fatal("unknown station removed")
	}
	if got, _ := os.ReadFile(path); string(got) != stationLine("alpha", demoKeyA) {
		t.Fatal("file changed")
	}
}
