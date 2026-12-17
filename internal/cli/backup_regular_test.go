package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostservice"
	"github.com/castrowithcee/qatlas-host/internal/hostvault"
	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
)

// useRegularBackupActions runs as root with stand-ins of the actions of the regular backup that keep the arguments
// they get, and the settings in a temporary file.
func useRegularBackupActions(t *testing.T) (got map[string][]string, settings string) {
	t.Helper()
	useHostFixture(t, 0)
	useHostWindow(t)
	got = map[string][]string{}
	reg := hostchange.NewRegistry()
	for _, id := range []string{hostchange.ActionBackupEnable, hostchange.ActionBackupDisable, hostchange.ActionBackupRun, hostchange.ActionBackupSettings,
		hostchange.ActionBackupBrowse, hostchange.ActionBackupRestoreFiles, hostchange.ActionBackupRestoreStack,
		hostchange.ActionBackupExport, hostchange.ActionBackupImportFiles, hostchange.ActionBackupImportStack} {
		if err := reg.Register(hostchange.Definition{ID: id, Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
			got[id] = args
			return hostchange.Plan{Sentence: "Demo.", NotReversible: "demo", Commands: []hostchange.Command{{Argv: []string{"demo", id}}}}, nil
		}}); err != nil {
			t.Fatal(err)
		}
	}
	old, oldSettings := changeEnv, backupSettingsFile
	settings = filepath.Join(t.TempDir(), "backup-regular.json")
	t.Cleanup(func() { changeEnv, backupSettingsFile = old, oldSettings })
	backupSettingsFile = func() string { return settings }
	changeEnv = changeEnvironment{
		registry: func() *hostchange.Registry { return reg }, exec: &backupExec{}, journalDir: filepath.Join(t.TempDir(), "host", "journal"),
		ownerUID: os.Getuid(), now: func() time.Time { return time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC) },
		sudoUID: func() int { return 1000 }, record: func(hostchange.AuditEntry) error { return nil },
	}
	return got, settings
}

func TestBackupEnableTakesTheTimeOfTheBackupPlace(t *testing.T) {
	got, _ := useRegularBackupActions(t)
	if code, _, errOut := run(t, "schedule", "set", "--anchor", "01:15", "--days", "mon,wed", "--zone", "UTC"); code != 0 {
		t.Fatalf("schedule set: %d %s", code, errOut)
	}
	if code, _, errOut := run(t, "backup", "enable", "disk", "--confirm"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	if want := []string{"disk", "mon,wed", "01:15", "UTC"}; !slices.Equal(got[hostchange.ActionBackupEnable], want) {
		t.Errorf("args %q, want %q", got[hostchange.ActionBackupEnable], want)
	}
	for _, args := range [][]string{{"backup", "run", "--confirm"}, {"backup", "disable", "--confirm"}} {
		if code, _, errOut := run(t, args...); code != 0 {
			t.Errorf("%v: code %d, stderr %q", args, code, errOut)
		}
	}
	if _, ok := got[hostchange.ActionBackupRun]; !ok {
		t.Error("run did not reach its action")
	}
}

func TestBackupSettingsReplaceOnlyWhatIsGiven(t *testing.T) {
	got, settings := useRegularBackupActions(t)
	cur := backuprun.NewSettings()
	cur.Target, cur.Include, cur.Exclude = "disk", []string{"/data"}, []string{"/srv/scratch"}
	data, _ := cur.Marshal()
	if err := os.WriteFile(settings, data, 0o640); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := run(t, "backup", "settings", "--include", "/opt/app", "--include", "/data/*", "--keep-daily", "3", "--confirm"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	want := []string{"include=/opt/app", "include=/data/*", "exclude=/srv/scratch", "keep-daily=3", "keep-weekly=4", "keep-monthly=12"}
	if !slices.Equal(got[hostchange.ActionBackupSettings], want) {
		t.Errorf("args %q, want %q", got[hostchange.ActionBackupSettings], want)
	}
	if code, _, _ := run(t, "backup", "settings", "--exclude", "", "--confirm"); code != 0 || slices.ContainsFunc(got[hostchange.ActionBackupSettings],
		func(a string) bool { return strings.HasPrefix(a, "exclude=") }) {
		t.Errorf("an empty --exclude did not empty the list: %q", got[hostchange.ActionBackupSettings])
	}
	for _, bad := range [][]string{{"--include", "/srv/a b"}, {"--exclude", "relative"}, {"--keep-daily", "0", "--keep-weekly", "0", "--keep-monthly", "0"}} {
		if code, _, errOut := run(t, append([]string{"backup", "settings", "--confirm"}, bad...)...); code != 2 {
			t.Errorf("%q: code %d, stderr %q", bad, code, errOut)
		}
	}
}

// The paths the regular backup always leaves out name files of packages that the host part cannot import.
func TestTheRegularBackupLeavesOutTheMachineKeyAndTheLiveDatabases(t *testing.T) {
	for _, p := range []string{hostvault.MachineKeyPath, filepath.Join("/var/lib/qhost", hostservice.MetricsFile),
		filepath.Join("/var/lib/qhost-deploy*", runtimedb.File)} {
		if !slices.Contains(backuprun.FixedExclude, p) {
			t.Errorf("%s is not left out of the regular backup", p)
		}
	}
}
