package hostchange

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
	"github.com/castrowithcee/qatlas-host/internal/idmap"
)

func idsOf(t *testing.T, uid, gid string) ownermap.Namespace {
	t.Helper()
	u, err1 := idmap.ParseArg(uid)
	g, err2 := idmap.ParseArg(gid)
	if err := errors.Join(err1, err2); err != nil {
		t.Fatal(err)
	}
	return ownermap.Namespace{UID: u, GID: g}
}

const (
	newIDs   = "0:1200:1,1:300000:65536"
	newStack = "/srv/stacks/shop"
	newVols  = "/home/alice/.local/share/docker/volumes"
	oldVols  = "/home/bob/.local/share/docker/volumes"
)

// aliceParts are the parts of the stack shop in the rootless engine of alice.
func aliceParts(t *testing.T) StackParts {
	t.Helper()
	return StackParts{Way: wayDump, Folders: []string{newStack + "/data"}, Volumes: []StackVolume{{Name: "shop_db", Missing: true}},
		Dumps: []StackDump{{Service: "db", Kind: "postgresql", File: "db.sql"}}, Create: true, First: true,
		Rootless: &RootlessEngine{User: "alice", StackDir: newStack, Volumes: newVols, IDs: idsOf(t, newIDs, newIDs)}}
}

// bobRecord is the record of a host where the engine of bob had the stack shop in another folder.
func bobRecord(t *testing.T, uid, gid string) []byte {
	t.Helper()
	data, err := json.Marshal(backuprun.Engines{Format: backuprun.EnginesFormat, Engines: []backuprun.Engine{
		{User: "carol", Namespace: idsOf(t, "0:3000:1", "0:3000:1"), Volumes: "/home/carol/v", Stacks: []backuprun.EngineStack{{Name: "other", Dir: "/srv/other"}}},
		{User: "bob", Namespace: idsOf(t, uid, gid), Volumes: oldVols, Stacks: []backuprun.EngineStack{{Name: "shop", Dir: "/opt/old/shop"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

type engineJob struct {
	ids     ownermap.Namespace
	job     string
	folders []string
	data    []string
}

// useFakeEngine records what would run inside the engine, with the names and owners of the stream it got.
func useFakeEngine(t *testing.T) *[]engineJob {
	t.Helper()
	old, jobs := inEngine, &[]engineJob{}
	t.Cleanup(func() { inEngine = old })
	inEngine = func(_ context.Context, n ownermap.Namespace, job string, folders []string, feed func(io.Writer) error) error {
		j := engineJob{ids: n, job: job, folders: folders}
		if feed != nil {
			var b bytes.Buffer
			if err := feed(&b); err != nil {
				return err
			}
			tr := tar.NewReader(&b)
			for h, err := tr.Next(); err == nil; h, err = tr.Next() {
				j.data = append(j.data, fmt.Sprintf("%s %d:%d", h.Name, h.Uid, h.Gid))
			}
		}
		*jobs = append(*jobs, j)
		return nil
	}
	return jobs
}

func useMachineID(t *testing.T, id string) {
	t.Helper()
	old := hostMachineID
	t.Cleanup(func() { hostMachineID = old })
	hostMachineID = filepath.Join(t.TempDir(), "machine-id")
	if err := os.WriteFile(hostMachineID, []byte(id+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

const thisHost, otherHost = "0123456789abcdef0123456789abcdef", "fedcba9876543210fedcba9876543210"

func shopArchive(t *testing.T, record []byte, machine string, more ...[2]string) string {
	t.Helper()
	files := [][2]string{{"etc/machine-id", machine}, {"opt/old/shop/data/a", "a"}, {strings.TrimPrefix(oldVols, "/") + "/shop_db/_data/b", "b"},
		{"var/lib/qhost-deploy-bob/dumps/shop/db.sql", "dump"}}
	if record != nil {
		files = append(files, [2]string{strings.TrimPrefix(backuprun.EnginesPath, "/"), string(record)})
	}
	return archiveFile(t, testTar(t, append(files, more...)...))
}

func planRootlessImport(t *testing.T, f *fakeRestore, file string) Plan {
	t.Helper()
	f.parts = aliceParts(t)
	parts, err := RestoreStackParts(f.parts)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := planBackupImportStack(append([]string{file, "shop"}, parts...), nil)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestAStackOfARootlessEngineComesFromWhereItsOldEngineKeptIt(t *testing.T) {
	f := useFakeRestore(t)
	useUnpackStage(t)
	useMachineID(t, thisHost)
	useFakeEngine(t)
	unpackLimits = func() (backuptarget.Limits, error) {
		return backuptarget.Limits{MaxBytes: 1 << 20, MaxEntries: 100}, nil
	}
	plan := planRootlessImport(t, f, shopArchive(t, bobRecord(t, "0:1000:1,1:100000:65536", "0:1001:1,1:100000:65536"), otherHost))
	for _, want := range []string{"rootless engine of alice", newIDs, "nothing is changed", "stays stopped"} {
		if !strings.Contains(plan.Sentence, want) {
			t.Errorf("the sentence does not say %q: %s", want, plan.Sentence)
		}
	}
	if _, err := plan.Capture(context.Background()); err != nil {
		t.Fatal(err)
	}
	cmds, err := plan.Resolve(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var steps []string
	for _, l := range displays(cmds) {
		if s, ok := strings.CutPrefix(l, builtinPrefix); ok {
			steps = append(steps, s)
		}
	}
	ids := " shop rootless:alice 0:1000:1,1:100000:65536 0:1001:1,1:100000:65536 " + newIDs + " " + newIDs
	data, volume := " /opt/old/shop/data "+newStack+"/data", " "+oldVols+"/shop_db/_data "+newVols+"/shop_db/_data"
	dumps := " /var/lib/qhost-deploy-bob/dumps/shop /var/lib/qhost-deploy-alice/restore/shop"
	want := []string{
		"stack-owners-check" + ids + data + volume + dumps, "stack-owners-stage" + ids + dumps,
		"stack-restore-stop shop rootless:alice", "stack-restore-create shop rootless:alice " + newVols + " shop_db",
		"stack-owners-data" + ids + data, "stack-owners-data" + ids + volume,
		"stack-dump-load shop rootless:alice db", "stack-restore-first-run shop rootless:alice", "stack-owners-clear" + ids + dumps}
	if len(steps) != len(want)+1 || !strings.HasPrefix(steps[0], stepBackupUnpackACLs+" ") || !slices.Equal(steps[1:], want) {
		t.Errorf("steps\n%s", strings.Join(steps, "\n"))
	}
	if n := plan.Notice(); !strings.Contains(n, "bob") {
		t.Errorf("notice %q", n)
	}
	for _, c := range cmds {
		if err := validateCommand(c); err != nil {
			t.Error(err)
		}
	}
}

func TestASourceThatDoesNotTellTheOldRangeFitsOnlyItsOwnEngine(t *testing.T) {
	f := useFakeRestore(t)
	useUnpackStage(t)
	useMachineID(t, thisHost)
	good := bobRecord(t, "0:1000:1", "0:1000:1")
	for name, c := range map[string]struct {
		record  []byte
		machine string
		want    string
	}{
		"no record, another host":   {nil, otherHost, "does not say which IDs"},
		"no record, no host":        {nil, "", "does not say which IDs"},
		"other stacks only":         {bytes.ReplaceAll(good, []byte(`"shop"`), []byte(`"shop2"`)), otherHost, `"other" (rootless:carol)`},
		"a record of a newer qhost": {bytes.ReplaceAll(good, []byte(`"format":1`), []byte(`"format":9`)), otherHost, "cannot be used"},
		"a record with root":        {bytes.ReplaceAll(good, []byte(`"outside":1000`), []byte(`"outside":0`)), otherHost, "cannot be used"},
	} {
		plan := planRootlessImport(t, f, shopArchive(t, c.record, c.machine))
		if _, err := plan.Capture(context.Background()); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// The same host without a record: the engine is the one the data comes from.
	data := [][2]string{{newStack[1:] + "/data/a", "a"}, {newVols[1:] + "/shop_db/_data/b", "b"}, {"var/lib/qhost-deploy-alice/dumps/shop/db.sql", "d"}}
	plan := planRootlessImport(t, f, shopArchive(t, nil, thisHost, data...))
	if _, err := plan.Capture(context.Background()); err != nil {
		t.Errorf("the same host: %v", err)
	}
	if n := plan.Notice(); !strings.Contains(n, "alice") || !strings.Contains(n, "same engine") {
		t.Errorf("notice %q", n)
	}
	if len(f.calls) != 0 {
		t.Errorf("the check touched the stack: %q", f.calls)
	}
}

// useSnapshot answers the reading of a snapshot with the record, nil for a snapshot without one, or fails with err.
func useSnapshot(t *testing.T) (record *[]byte, fail *error) {
	t.Helper()
	old := sourceOutput
	t.Cleanup(func() { sourceOutput = old })
	record, fail = new([]byte), new(error)
	sourceOutput = func(_ context.Context, argv []string) ([]byte, error) {
		line := strings.Join(argv, " ")
		list := "drwx 0 0 " + backuprun.StagingDir[1:] + "\n"
		switch {
		case *fail != nil:
			return nil, *fail
		case strings.Contains(line, " ls ") || strings.Contains(line, " list "):
			if *record != nil {
				list += "-rw- 0 0 123 " + backuprun.EnginesPath[1:] + "\n"
			}
			return []byte(list), nil
		case strings.Contains(line, "engines.json"):
			return *record, nil
		}
		return nil, errors.New("unexpected " + line)
	}
	return record, fail
}

func TestTheSnapshotTellsTheOldEngine(t *testing.T) {
	restoreTargets(t)
	record, fail := useSnapshot(t)
	st, err := readBackupTargets()
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"disk", "vault"} {
		*record, *fail = bobRecord(t, "0:1000:1", "0:1000:1"), nil
		files, err := snapshotFiles(context.Background(), target, st.Targets[target], "0123abcd", jobBrowse)
		if err != nil || !bytes.Equal(files.engines, *record) {
			t.Errorf("%s: %s, %v", target, files.engines, err)
		}
		*record = nil
		if files, err = snapshotFiles(context.Background(), target, st.Targets[target], "0123abcd", jobBrowse); err != nil || files.engines != nil {
			t.Errorf("%s without a record: %v", target, err)
		}
		if id, err := files.machineID(context.Background()); err != nil || id != "" {
			t.Errorf("%s without a machine-id: %q, %v", target, id, err)
		}
		*fail = errors.New("connection lost")
		if _, err = snapshotFiles(context.Background(), target, st.Targets[target], "0123abcd", jobBrowse); err == nil {
			t.Errorf("%s: a snapshot that cannot be read counts as one without a record", target)
		}
	}
}

func TestBorgKeepsTheNumbersOfTheOldHost(t *testing.T) {
	restoreTargets(t)
	parts, err := RestoreStackParts(aliceParts(t))
	if err != nil {
		t.Fatal(err)
	}
	plan, err := planBackupRestoreStack(append([]string{"vault", "0123abcd", "shop"}, parts...), nil)
	if err != nil || !strings.Contains(displays(plan.Commands)[3], " extract --numeric-ids ::0123abcd ") {
		t.Errorf("borg would give the files to accounts of this host by name: %v", err)
	}
}

// stagedStep is a step that moves the folder /srv/old of the private folder into dest, from an engine whose ID 7 is the
// person who runs the test.
func stagedStep(t *testing.T, name, stage, dest, to string) Command {
	t.Helper()
	if os.Getuid() == 0 || os.Getgid() == 0 {
		t.Skip("root owns its files as 0, which no rootless engine holds")
	}
	if err := os.MkdirAll(filepath.Join(stage, "srv", "old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "srv", "old", "a"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	from := idsOf(t, fmt.Sprintf("7:%d:1", os.Getuid()), fmt.Sprintf("8:%d:1", os.Getgid()))
	return ownersStep{step: name, stack: "shop", engine: "rootless:alice", shift: ownermap.Shift{From: from, To: idsOf(t, to, to)},
		moves: []ownerMove{{"/srv/old", dest}}}.command()
}

func TestTheOwnersStepsWriteAsTheEngine(t *testing.T) {
	useFakeRestore(t)
	stage, _ := useUnpackStage(t)
	jobs := useFakeEngine(t)
	dest := filepath.Join(t.TempDir(), "data")
	for _, step := range []string{stepOwnersCheck, stepOwnersData, stepOwnersClear} {
		if err := runBuiltin(stagedStep(t, step, stage, dest, newIDs), nil); err != nil {
			t.Fatal(err)
		}
	}
	for i, want := range []engineJob{{job: ownermap.JobCheck}, {job: ownermap.JobPlace, data: []string{". 7:8", "a 7:8"}}, {job: ownermap.JobClear}} {
		got := (*jobs)[i]
		if got.job != want.job || !slices.Equal(got.data, want.data) || !slices.Equal(got.folders, []string{dest}) || got.ids.UID.Arg() != newIDs {
			t.Errorf("job %d: %+v", i, got)
		}
	}
}

func TestARangeThatIsTooSmallIsFoundBeforeTheStop(t *testing.T) {
	f := useFakeRestore(t)
	stage, _ := useUnpackStage(t)
	jobs := useFakeEngine(t)
	dest := filepath.Join(t.TempDir(), "data")
	err := runBuiltin(stagedStep(t, stepOwnersCheck, stage, dest, "0:1200:1,1:300000:5"), nil)
	if err == nil {
		t.Fatal("the check passed")
	}
	for _, want := range []string{fmt.Sprintf("user ID %d, 7 in the containers", os.Getuid()), "/srv/old", "Nothing of the stack was changed"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("no %q in %v", want, err)
		}
	}
	if len(*jobs) != 0 || len(f.calls) != 0 {
		t.Errorf("the check went on: %+v, %q", *jobs, f.calls)
	}
	err = runBuiltin(stagedStep(t, stepOwnersData, stage, dest, "0:1200:1,1:300000:5"), nil)
	if err == nil || !strings.Contains(err.Error(), "stays stopped") || !slices.Equal(f.calls, []string{"stop shop@rootless:alice"}) {
		t.Errorf("a failed copy: %v, %q", err, f.calls)
	}
}

func TestALinkOfTheSourceLeadsNowhere(t *testing.T) {
	useFakeRestore(t)
	stage, outside := useUnpackStage(t)
	jobs := useFakeEngine(t)
	step := stagedStep(t, stepOwnersCheck, stage, filepath.Join(t.TempDir(), "data"), newIDs)
	if err := os.Rename(filepath.Join(stage, "srv", "old"), filepath.Join(outside, "old")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(stage, "srv")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(stage, "srv")); err != nil {
		t.Fatal(err)
	}
	if err := runBuiltin(step, nil); err == nil || !strings.Contains(err.Error(), "through a link") || len(*jobs) != 0 {
		t.Errorf("%v, jobs %+v", err, *jobs)
	}
}

func TestTheOwnersStepsRefuseOtherArguments(t *testing.T) {
	useFakeRestore(t)
	useFakeEngine(t)
	ok := ownersStep{step: stepOwnersCheck, stack: "shop", engine: "rootless:alice", shift: ownermap.Shift{From: idsOf(t, newIDs, newIDs), To: idsOf(t, newIDs, newIDs)},
		moves: []ownerMove{{"/srv/old", "/srv/new"}}}.command()
	for name, change := range map[string]func([]string) []string{
		"root in the range": func(a []string) []string { a[5] = "0:0:1"; return a },
		"all of the host":   func(a []string) []string { a[6] = "0:0:4294967295"; return a },
		"no mapping":        func(a []string) []string { a[3] = "x"; return a },
		"system engine":     func(a []string) []string { a[2] = "system"; return a },
		"half a pair":       func(a []string) []string { return append(a, "/srv/x") },
		"dotdot":            func(a []string) []string { a[7] = "/srv/../etc"; return a },
		"relative":          func(a []string) []string { a[8] = "srv"; return a },
	} {
		if err := runBuiltin(Command{Argv: change(slices.Clone(ok.Argv)), Builtin: true}, nil); err == nil {
			t.Errorf("%s: taken", name)
		}
	}
}

func TestAFailedRootlessRestoreLeavesNoDataOfTheOldHost(t *testing.T) {
	f := useFakeRestore(t)
	stage, _ := useUnpackStage(t)
	jobs := useFakeEngine(t)
	plan := planRootlessImport(t, f, shopArchive(t, nil, ""))
	if _, err := plan.Seal(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(stage); err == nil {
		t.Error("the private folder is still there")
	}
	if len(*jobs) != 1 || (*jobs)[0].job != ownermap.JobClear || !slices.Equal((*jobs)[0].folders, []string{"/var/lib/qhost-deploy-alice/restore/shop"}) {
		t.Errorf("jobs %+v", *jobs)
	}
}

func TestThePartsOfARootlessEngineAreChecked(t *testing.T) {
	good := []string{"way=files", "engine=rootless:alice", "stack-folder=/srv/shop", "volume-folder=/home/alice/v", "user-ids=" + newIDs, "group-ids=" + newIDs, "folder=/srv/shop/data"}
	if p, err := parseStackParts(good); err != nil || p.volumeData("x") != "/home/alice/v/x/_data" {
		t.Fatalf("%+v, %v", p, err)
	}
	for name, c := range map[string]struct{ old, new string }{
		"system engine":       {"engine=rootless:alice", "engine=system"},
		"bad user":            {"engine=rootless:alice", "engine=rootless:../x"},
		"no engine":           {"engine=rootless:alice", "volume=x"},
		"no stack folder":     {"stack-folder=/srv/shop", "volume=x"},
		"no mapping":          {"user-ids=" + newIDs, "volume=x"},
		"root of the host":    {"group-ids=" + newIDs, "group-ids=0:0:1"},
		"folder elsewhere":    {"folder=/srv/shop/data", "folder=/srv/other/data"},
		"volumes with a star": {"volume-folder=/home/alice/v", "volume-folder=/home/*/v"},
	} {
		args := slices.Clone(good)
		args[slices.Index(args, c.old)] = c.new
		if _, err := parseStackParts(args); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	elsewhere := StackParts{Way: wayFiles, Volumes: []StackVolume{{Name: "x", Mountpoint: volumeData("x")}},
		Rootless: &RootlessEngine{User: "alice", StackDir: "/srv/shop", Volumes: "/home/alice/v", IDs: idsOf(t, newIDs, newIDs)}}
	if _, err := RestoreStackParts(elsewhere); err == nil {
		t.Error("a volume of the system engine was taken for one of the rootless engine")
	}
}
