package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

// stationKeyFiles points the key files of the control stations at a temporary tree with the given contents and returns
// the path of that of the role read.
func stationKeyFiles(t *testing.T, read, propose string) string {
	t.Helper()
	dir := t.TempDir()
	oldFiles, oldOwner := stationKeysFiles, stationKeysOwner
	t.Cleanup(func() { stationKeysFiles, stationKeysOwner = oldFiles, oldOwner })
	stationKeysFiles = map[string]string{StationRoleRead: filepath.Join(dir, "read"), StationRolePropose: filepath.Join(dir, "propose")}
	stationKeysOwner = os.Getuid()
	for role, content := range map[string]string{StationRoleRead: read, StationRolePropose: propose} {
		if err := os.WriteFile(stationKeysFiles[role], []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(stationKeysFiles[role], 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return stationKeysFiles[StationRoleRead]
}

func escrowKey(t *testing.T) keyescrow.Key {
	t.Helper()
	k, err := keyescrow.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func keepingLine(t *testing.T, id, role string, k keyescrow.Key) string {
	t.Helper()
	return stationLine(id, "ssh-ed25519 "+newBlob(t)+" "+StationComment(role, k.Recipient()))
}

func keptKeys(t *testing.T) map[string]map[string]string {
	t.Helper()
	k, err := backuptarget.ReadKeptKeys(keptKeysPath())
	if err != nil {
		t.Fatal(err)
	}
	return k.Targets
}

func wantKept(t *testing.T, target, key string, stations ...keyescrow.Key) {
	t.Helper()
	got := keptKeys(t)[target]
	if len(got) != len(stations) {
		t.Fatalf("%d copies of the key of %s, want %d", len(got), target, len(stations))
	}
	for _, s := range stations {
		if opened, err := s.Open(got[s.Recipient()], target); err != nil || opened != key {
			t.Fatalf("a station reads another key of %s: %v", target, err)
		}
	}
}

func addLocalTarget(t *testing.T, f *backupFixture, name string) (string, Result) {
	t.Helper()
	key, in := backupInput(t, "", backuptarget.Access{})
	res, err := f.runner.Apply(context.Background(), ActionBackupAddTarget, []string{name, "local", "path=/srv/" + name}, in)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res, err)
	}
	return key, res
}

func TestANewTargetHasItsKeyEncryptedForEachStationThatKeepsTheKeys(t *testing.T) {
	f := newBackupFixture(t)
	office, desk := escrowKey(t), escrowKey(t)
	stationKeyFiles(t, readLine("plain", newBlob(t))+keepingLine(t, "office", StationRoleRead, office), keepingLine(t, "desk", StationRolePropose, desk))
	key, res := addLocalTarget(t, f, "disk")
	if !strings.Contains(res.Entry.Sentence, "(office, desk)") || res.Warning != "" {
		t.Errorf("sentence %q, warning %q", res.Entry.Sentence, res.Warning)
	}
	if last := f.w.calls[len(f.w.calls)-1]; last != "[builtin] backup-keys keep disk" {
		t.Errorf("last step %q", last)
	}
	wantKept(t, "disk", key, office, desk)
	f.noSecretAnywhere(t, key)
	if info, err := os.Stat(keptKeysPath()); err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("mode: %v, %v", info, err)
	}
	if _, err := f.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if got := keptKeys(t); len(got) != 0 {
		t.Fatalf("after the undo: %d targets", len(got))
	}
}

func TestWithoutAStationThatKeepsTheKeysNothingIsWritten(t *testing.T) {
	f := newBackupFixture(t)
	stationKeyFiles(t, readLine("plain", newBlob(t)), "")
	_, res := addLocalTarget(t, f, "disk")
	if strings.Contains(res.Entry.Sentence, "control station") || strings.Contains(strings.Join(res.Entry.Commands, "\n"), stepBackupKeys) {
		t.Errorf("%q %q", res.Entry.Sentence, res.Entry.Commands)
	}
	if _, err := os.Stat(keptKeysPath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the file exists: %v", err)
	}
	var refused *RefusedError
	if _, err := f.runner.Apply(context.Background(), ActionBackupKeepKeys, nil, nil); !errors.As(err, &refused) || !strings.Contains(err.Error(), "invite it again") {
		t.Fatalf("keep-keys: %v", err)
	}
}

func TestKeepKeysCoversEveryTargetAndDropsAStationThatIsGone(t *testing.T) {
	f := newBackupFixture(t)
	gone, office := escrowKey(t), escrowKey(t)
	path := stationKeyFiles(t, "", "")
	first, _ := addLocalTarget(t, f, "early")
	write := func(line string) {
		if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(keepingLine(t, "gone", StationRoleRead, gone))
	second, _ := addLocalTarget(t, f, "later")
	wantKept(t, "later", second, gone)

	write(keepingLine(t, "office", StationRoleRead, office))
	res, err := f.runner.Apply(context.Background(), ActionBackupKeepKeys, nil, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Reversible || res.Warning != "" {
		t.Fatalf("%+v %v", res, err)
	}
	if s := res.Entry.Sentence; !strings.Contains(s, "(early, later)") || !strings.Contains(s, "(office)") {
		t.Errorf("sentence %q", s)
	}
	wantKept(t, "early", first, office)
	wantKept(t, "later", second, office)
	f.noSecretAnywhere(t, first, second)

	f.useServices(nil)
	if res, err := f.runner.Apply(context.Background(), ActionBackupRemoveTarget, []string{"early"}, nil); err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res, err)
	}
	if got := keptKeys(t); len(got) != 1 || got["later"] == nil {
		t.Fatalf("after the removal: %v", got)
	}
	// Without a station left, the copies go.
	write("")
	if res, err := f.runner.Apply(context.Background(), ActionBackupKeepKeys, nil, nil); err != nil || res.Entry.Result != ResultApplied || len(keptKeys(t)) != 0 {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestAnAdoptedRepositoryWhoseKeyCannotBeKeptIsTakenOverWithAWarning(t *testing.T) {
	for name, bell := range map[string]string{"kept": "", "not kept": "\a"} {
		f := newAdoptFixture(t)
		f.write(t, "/etc/cron.d/restic", cronFile)
		office := escrowKey(t)
		stationKeyFiles(t, keepingLine(t, "office", StationRoleRead, office), "")
		f.w.repoKey = invented(t) + bell + "x"
		res, err := f.adopt(t, f.finding(t), f.w.repoKey)
		if err != nil || res.Entry.Result != ResultApplied {
			t.Fatalf("%s: %+v %v", name, res, err)
		}
		if strings.Contains(res.Warning, f.w.repoKey) || (bell == "") != (res.Warning == "") {
			t.Errorf("%s: warning %q", name, res.Warning)
		}
		if bell == "" {
			wantKept(t, "old", f.w.repoKey, office)
		} else if !strings.Contains(res.Warning, "target old is not kept by the control stations (office)") || len(keptKeys(t)) != 0 {
			t.Errorf("%s: warning %q", name, res.Warning)
		}
	}
}

func TestOnlyAKeyFileOfRootDecidesWhoKeepsTheKeys(t *testing.T) {
	office := escrowKey(t)
	line := keepingLine(t, "office", StationRoleRead, office)
	path := stationKeyFiles(t, line+
		keepingLine(t, "other-role", StationRolePropose, office)+
		strings.Replace(line, " escrow=", " x escrow=", 1)+
		strings.Replace(line, "restrict,", "", 1)+
		"# "+line+
		keepInvite(t, "invited", StationRoleRead), "")
	got, err := keepingStations()
	if err != nil || len(got) != 1 || got[0] != (keepingStation{"office", office.Recipient()}) {
		t.Fatalf("%v %v", got, err)
	}
	var refused *RefusedError
	if err := os.Chmod(path, 0o664); err != nil {
		t.Fatal(err)
	}
	if _, err := keepingStations(); !errors.As(err, &refused) {
		t.Errorf("a file the group may write: %v", err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	stationKeysOwner++
	if _, err := keepingStations(); !errors.As(err, &refused) {
		t.Errorf("a file of another owner: %v", err)
	}
	stationKeysOwner--
	if err := os.Rename(path, path+".real"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+".real", path); err != nil {
		t.Fatal(err)
	}
	if _, err := keepingStations(); !errors.As(err, &refused) {
		t.Errorf("a link: %v", err)
	}
}

func TestAKeptKeysFileOfANewerReleaseIsRefusedAndKept(t *testing.T) {
	f := newBackupFixture(t)
	stationKeyFiles(t, keepingLine(t, "office", StationRoleRead, escrowKey(t)), "")
	newer := `{"format":2,"targets":{}}`
	if err := os.WriteFile(keptKeysPath(), []byte(newer), 0o640); err != nil {
		t.Fatal(err)
	}
	_, in := backupInput(t, "", backuptarget.Access{})
	if _, err := f.runner.Apply(context.Background(), ActionBackupAddTarget, []string{"disk", "local", "path=/srv/disk"}, in); err == nil || len(f.w.calls) != 0 {
		t.Fatalf("set up over a newer file: %v, ran %v", err, f.w.calls)
	}
	wantFile(t, keptKeysPath(), newer)
}

func TestTheStepOfTheBackupKeysTakesItsOwnArgumentsOnly(t *testing.T) {
	newBackupFixture(t)
	for _, argv := range [][]string{{}, {"keep"}, {"keep", "../x"}, {"keep-all", "disk"}, {"delete", "disk", "x"}, {"other", "disk"}} {
		c := Command{Argv: append([]string{stepBackupKeys}, argv...), Builtin: true}
		if err := runBackupKeysStep(context.Background(), c, nil, systemFileOps); err == nil {
			t.Errorf("%v was taken", argv)
		}
	}
}
