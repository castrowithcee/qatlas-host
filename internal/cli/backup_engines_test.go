package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/idmap"
)

// useEngineAccounts gives the host the users alice (1200) and bob (1300), each with a rootless engine and a range of sub IDs. Call
// it after startFakeService, which makes a host of its own.
func useEngineAccounts(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	users := "root:x:0:0::/root:/bin/sh\nalice:x:1200:1200::/home/alice:/bin/sh\nbob:x:1300:1300::/home/bob:/bin/sh\n"
	for name, content := range map[string]string{
		"etc/passwd": users,
		"etc/group":  "root:x:0:\nalice:x:1200:\nbob:x:1300:\n",
		"etc/subuid": "alice:300000:65536\nbob:400000:65536\n", "etc/subgid": "alice:300000:65536\nbob:400000:65536\n",
		strings.TrimPrefix(deploysetup.UnitPath(), "/"): "[Service]\n", "home/bob/.config/systemd/user/docker.service": "[Service]\n",
	} {
		file := filepath.Join(root, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, []byte(content), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	useDeploySetupRoot(t, root)
}

func engineMap(t *testing.T, arg string) idmap.Map {
	t.Helper()
	m, err := idmap.ParseArg(arg)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func rootlessAnswer(t *testing.T, uids, home string, stacks ...control.StackFolder) func(json.RawMessage) any {
	return func(json.RawMessage) any {
		return control.BackupEngine{UIDMap: engineMap(t, uids), GIDMap: engineMap(t, uids), Volumes: home + "/.local/share/docker/volumes", Stacks: stacks}
	}
}

const aliceIDs = "0:1200:1,1:300000:65536"

func TestTheHostPartFindsTheStateOfAnInstanceWhereItsDeployServiceKeepsIt(t *testing.T) {
	inst, err := deploysetup.NewInstance("alice")
	if err != nil {
		t.Fatal(err)
	}
	if got := hostchange.RootlessDumpDir("alice", "shop"); got != inst.StateDir()+"/dumps/shop" {
		t.Errorf("dumps in %s", got)
	}
	if got := hostchange.RootlessStageDir("alice", "shop"); got != inst.StateDir()+"/restore/shop" {
		t.Errorf("restore in %s", got)
	}
	for _, user := range []string{"alice", "_a-1", "Alice", "1a", "a b", ""} {
		if backuprun.ValidEngineUser(user) != deploysetup.UserPattern.MatchString(user) {
			t.Errorf("the user %q is valid for one side only", user)
		}
	}
}

func TestBackupRestoreStackFindsTheRootlessEngineOfTheStack(t *testing.T) {
	got, _ := useRegularBackupActions(t)
	d := useFolderHost(t)
	eps := engineHost(t, d, "alice")
	startFakeService(t, fakeHandlers{control.StatusCommand: statusWith(nil, "other")})
	useEngineAccounts(t)
	parts := control.RestoreParts{Stack: "shop", Way: control.DumpWayFiles, Folders: []string{"/srv/shop/data"},
		Volumes: []control.RestoreVolume{{Name: "shop_db", Mountpoint: "/home/alice/.local/share/docker/volumes/shop_db/_data"}}}
	ids := aliceIDs
	serveFake(t, eps["alice"], fakeHandlers{control.StatusCommand: statusWith(nil, "shop"), control.BackupRestorePartsCommand: func(json.RawMessage) any { return parts },
		control.BackupEngineCommand: func(r json.RawMessage) any {
			return rootlessAnswer(t, ids, "/home/alice", control.StackFolder{Name: "shop", Dir: "/srv/shop"})(r)
		}})
	want := []string{"way=files", "engine=rootless:alice", "stack-folder=/srv/shop", "volume-folder=/home/alice/.local/share/docker/volumes",
		"user-ids=" + aliceIDs, "group-ids=" + aliceIDs, "folder=/srv/shop/data", "volume=shop_db"}
	for action, args := range map[string][]string{hostchange.ActionBackupRestoreStack: {"restore-stack", "disk", "0123abcd", "shop"},
		hostchange.ActionBackupImportStack: {"import-stack", "/srv/in.tar", "shop", "--engine", "rootless:alice"}} {
		if code, _, errOut := run(t, append(append([]string{"backup"}, args...), "--confirm")...); code != 0 {
			t.Fatalf("%s: code %d, stderr %q", action, code, errOut)
		}
		if !slices.Equal(got[action][len(got[action])-len(want):], want) {
			t.Errorf("%s: args %q", action, got[action])
		}
	}
	// What the instance says of its IDs counts only when the system gave them to its user.
	got[hostchange.ActionBackupRestoreStack] = nil
	for _, ids = range []string{"0:1200:1,1:400000:65536", "0:1300:1", "0:0:4294967295"} {
		code, _, errOut := run(t, "backup", "restore-stack", "disk", "0123abcd", "shop", "--confirm")
		if code == 0 || !strings.Contains(errOut, "cannot be used") || got[hostchange.ActionBackupRestoreStack] != nil {
			t.Errorf("IDs %s: code %d, stderr %q", ids, code, errOut)
		}
	}
}

func TestBackupRestoreStackNamesTheEnginesWhenItHasToChooseOrFindsNone(t *testing.T) {
	useRegularBackupActions(t)
	d := useFolderHost(t)
	eps := engineHost(t, d, "alice")
	startFakeService(t, fakeHandlers{control.StatusCommand: statusWith(nil, "shop")})
	useEngineAccounts(t)
	serveFake(t, eps["alice"], fakeHandlers{control.StatusCommand: statusWith(nil, "shop")})
	code, _, errOut := run(t, "backup", "restore-stack", "disk", "0123abcd", "shop", "--confirm")
	if code == 0 || !strings.Contains(errOut, "system, rootless:alice") || !strings.Contains(errOut, "--engine") {
		t.Errorf("two engines: code %d, stderr %q", code, errOut)
	}
	code, _, errOut = run(t, "backup", "restore-stack", "disk", "0123abcd", "gone", "--confirm")
	for _, want := range []string{"source add <folder> --stopped", "rootless:alice", "rootless engine of bob has no deploy service", "deploy-service setup --rootless"} {
		if code == 0 || !strings.Contains(errOut, want) {
			t.Errorf("no engine: code %d, no %q in %q", code, want, errOut)
		}
	}
	code, _, errOut = run(t, "backup", "restore-stack", "disk", "0123abcd", "shop", "--engine", "rootless:bob", "--confirm")
	if code == 0 || !strings.Contains(errOut, "deploy-service setup --rootless") {
		t.Errorf("an engine without an instance: code %d, stderr %q", code, errOut)
	}
}

func TestTheStepsOfARestoreReachOnlyTheEngineOfTheStack(t *testing.T) {
	d := useFolderHost(t)
	eps := engineHost(t, d, "alice")
	var system, alice []string
	handlers := func(calls *[]string) fakeHandlers {
		note := func(answer any) func(json.RawMessage) any {
			return func(r json.RawMessage) any { *calls = append(*calls, string(r)); return answer }
		}
		return fakeHandlers{control.StackStopCommand: note(control.StackActionResult{}), control.StackStartCommand: note(control.StackActionResult{}),
			control.BackupRestoreCreateCommand: note(control.RestoreCreated{}), control.BackupDumpLoadCommand: note(control.DumpLoadArgs{})}
	}
	startFakeService(t, handlers(&system))
	useEngineAccounts(t)
	serveFake(t, eps["alice"], handlers(&alice))
	for engine, calls := range map[string]*[]string{"rootless:alice": &alice, "": &system} {
		system, alice = nil, nil
		s, ctx := stackRestore{}, t.Context()
		_, err := s.Create(ctx, engine, "shop")
		if err := errors.Join(err, s.Stop(ctx, engine, "shop"), s.LoadDump(ctx, engine, "shop", "db"), s.Start(ctx, engine, "shop")); err != nil {
			t.Fatal(err)
		}
		if len(*calls) != 4 || len(system)+len(alice) != 4 {
			t.Errorf("engine %q: system %q, alice %q", engine, system, alice)
		}
	}
	if err := (stackRestore{}).Stop(t.Context(), "rootless:bob", "shop"); err == nil {
		t.Error("an engine without an instance was replaced by another")
	}
}

// useEnginesRecord points the record of the engines into an own folder and returns how to read it: the engines by user, the
// same in the running backup and in the record of the last run.
func useEnginesRecord(t *testing.T) func() map[string]backuprun.Engine {
	t.Helper()
	old := enginesRecordPaths
	t.Cleanup(func() { enginesRecordPaths = old })
	dir := t.TempDir()
	enginesRecordPaths.backup, enginesRecordPaths.last = filepath.Join(dir, "backup.json"), filepath.Join(dir, "last.json")
	return func() map[string]backuprun.Engine {
		out := map[string]backuprun.Engine{}
		for _, p := range []string{enginesRecordPaths.backup, enginesRecordPaths.last} {
			r, err := backuprun.ReadEngines(p)
			if err != nil || len(r.Engines) != 2 {
				t.Fatalf("%s: %+v, %v", p, r, err)
			}
			for _, e := range r.Engines {
				out[e.User] = e
			}
		}
		return out
	}
}

func TestBackupDumpsRecordsTheRootlessEngines(t *testing.T) {
	useHostFixture(t, 0)
	d := useFolderHost(t)
	record := useEnginesRecord(t)
	eps := engineHost(t, d, "alice", "bob")
	startFakeService(t, dumpsAnswer())
	useEngineAccounts(t)
	shop := control.StackFolder{Name: "shop", Dir: "/srv/shop"}
	bob := "0:1300:1,1:400000:65536"
	serveFake(t, eps["alice"], fakeHandlers{control.BackupDumpsCommand: dumpsAnswer()[control.BackupDumpsCommand], control.BackupEngineCommand: rootlessAnswer(t, aliceIDs, "/home/alice", shop)})
	ids := bob
	serveFake(t, eps["bob"], fakeHandlers{control.BackupDumpsCommand: dumpsAnswer()[control.BackupDumpsCommand],
		control.BackupEngineCommand: func(r json.RawMessage) any { return rootlessAnswer(t, ids, "/home/bob")(r) }})
	if code, _, errOut := run(t, "backup", "dumps"); code != 0 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	if r := record(); r["alice"].UID.Arg() != aliceIDs || r["alice"].Stacks[0] != backuprun.EngineStack(shop) || r["bob"].UID.Arg() != bob {
		t.Errorf("record %+v", r)
	}
	// An instance that names IDs it does not have keeps its last record and stops neither the dumps nor the backup.
	ids = "0:0:4294967295"
	if code, _, errOut := run(t, "backup", "dumps"); code != 0 || !strings.Contains(errOut, "rootless:bob") || !strings.Contains(errOut, "keeps the record of the last one") {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
	if r := record(); r["bob"].UID.Arg() != bob {
		t.Errorf("record %+v", r)
	}
}

func TestBackupDumpsKeepsARecordOfTheEnginesOfAnotherRelease(t *testing.T) {
	useHostFixture(t, 0)
	useFolderHost(t)
	useEnginesRecord(t)
	startFakeService(t, dumpsAnswer())
	newer := `{"format":99,"engines":[]}`
	if err := os.WriteFile(enginesRecordPaths.last, []byte(newer), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := run(t, "backup", "dumps"); code != 0 || !strings.Contains(errOut, "format") {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
	if b, _ := os.ReadFile(enginesRecordPaths.last); string(b) != newer {
		t.Errorf("it was overwritten: %s", b)
	}
	if _, err := backuprun.ReadEngines(enginesRecordPaths.backup); err != nil {
		t.Errorf("the record of the backup: %v", err)
	}
}

func TestTheStepInsideAnEngineRefusesToRunOnTheHost(t *testing.T) {
	useHostFixture(t, 0)
	dest := t.TempDir()
	if err := os.WriteFile(filepath.Join(dest, "x"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if uids, err := os.ReadFile("/proc/self/uid_map"); err != nil || !strings.Contains(string(uids), "4294967295") {
		t.Skip("the test runs in a user namespace itself")
	}
	if code, _, errOut := run(t, "backup", "in-engine", "clear", "--", dest); code == 0 || !strings.Contains(errOut, "user namespace") {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
	if _, err := os.Lstat(filepath.Join(dest, "x")); err != nil {
		t.Error("it deleted on the host")
	}
}
