package hostchange

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// restoreTargets lists a restic and a borg target in a temporary list.
func restoreTargets(t *testing.T) {
	t.Helper()
	old := backupTargetsPath
	backupTargetsPath = filepath.Join(t.TempDir(), "backup.json")
	t.Cleanup(func() { backupTargetsPath = old })
	r, err := backuptarget.ParseArgs("local", []string{"path=/mnt/backups/a"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := backuptarget.ParseArgs("local", []string{"path=/mnt/backups/b", "tool=borg"})
	if err != nil {
		t.Fatal(err)
	}
	data, err := backuptarget.NewState().With("disk", &r).With("vault", &b).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backupTargetsPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreItemsPlaceEachPathBelowThePlace(t *testing.T) {
	got, err := restoreItems("/", []string{"/etc/hosts", "/srv/app"})
	if err != nil || got[0].Dest != "/etc/hosts" || got[1].Dest != "/srv/app" {
		t.Errorf("old place: %v %v", got, err)
	}
	got, err = restoreItems("/srv/back", []string{"/etc/hosts"})
	if err != nil || got[0].Dest != "/srv/back/etc/hosts" {
		t.Errorf("folder: %v %v", got, err)
	}
}

func TestRestoreItemsRefuseWhatIsNotAPlainAbsolutePath(t *testing.T) {
	for name, c := range map[string]struct {
		to    string
		paths []string
	}{
		"relative":         {"/", []string{"etc/hosts"}},
		"dotdot":           {"/", []string{"/srv/../etc/hosts"}},
		"trailing slash":   {"/", []string{"/srv/"}},
		"the root":         {"/", []string{"/"}},
		"wildcard":         {"/", []string{"/srv/*"}},
		"backslash":        {"/", []string{`/srv/a\b`}},
		"newline":          {"/", []string{"/srv/a\nb"}},
		"twice":            {"/", []string{"/srv/a", "/srv/a"}},
		"none":             {"/", nil},
		"relative place":   {"srv/back", []string{"/etc/hosts"}},
		"dotdot place":     {"/srv/../back", []string{"/etc/hosts"}},
		"the private area": {"/", []string{RestoreStage + "/etc"}},
		"place in it":      {RestoreStage, []string{"/etc"}},
		"the journal":      {"/", []string{"/var/lib/qhost-host/journal/x"}},
		"too many":         {"/", slices.Repeat([]string{"/srv/a"}, maxRestorePaths+1)},
	} {
		if _, err := restoreItems(c.to, c.paths); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestRestorePlanExtractsAndChecksBeforeItCopies(t *testing.T) {
	restoreTargets(t)
	plan, err := planBackupRestoreFiles([]string{"disk", "0123abcd", "/", "/etc/hosts", "/srv/app"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, c := range plan.Commands {
		lines = append(lines, c.Display())
	}
	idx := func(prefix string) int {
		for i, l := range lines {
			if strings.HasPrefix(l, prefix) {
				return i
			}
		}
		t.Fatalf("no command starts with %q in\n%s", prefix, strings.Join(lines, "\n"))
		return -1
	}
	extract, check, copy := idx("systemd-run"), idx("find "+RestoreStage+"/etc/hosts"), idx("cp ")
	if !(extract < check && check < copy) {
		t.Errorf("order wrong: extract %d, check %d, copy %d", extract, check, copy)
	}
	if !strings.Contains(lines[extract], "restore --verify --target "+RestoreStage) || !strings.Contains(lines[extract], "--include /srv/app") {
		t.Errorf("extract: %s", lines[extract])
	}
	if want := "cp -a --remove-destination -T -- " + RestoreStage + "/etc/hosts /etc/hosts"; lines[copy] != want {
		t.Errorf("copy %q, want %q", lines[copy], want)
	}
	if last := lines[len(lines)-1]; last != "rm -rf -- "+RestoreStage {
		t.Errorf("last command %q", last)
	}
	if !strings.Contains(plan.Sentence, "/etc/hosts, /srv/app") || plan.NotReversible == "" {
		t.Errorf("sentence %q", plan.Sentence)
	}
}

func TestRestorePlanWithBorgAndWithAFolder(t *testing.T) {
	restoreTargets(t)
	plan, err := planBackupRestoreFiles([]string{"vault", "qhost-2030-01-02T03:04:05", "/srv/back", "/etc/hosts"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var all string
	for _, c := range plan.Commands {
		all += c.Display() + "\n"
	}
	for _, want := range []string{"env --chdir=" + RestoreStage + " borg", "extract ::qhost-2030-01-02T03:04:05 pp:etc/hosts",
		"mkdir -p -- /srv/back/etc", "-T -- " + RestoreStage + "/etc/hosts /srv/back/etc/hosts"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in\n%s", want, all)
		}
	}
}

func TestRestoreRefusesBadArgumentsAndUnknownTargets(t *testing.T) {
	restoreTargets(t)
	for _, args := range [][]string{
		{"disk", "latest", "/", "/etc/hosts"},
		{"disk", "-o", "/", "/etc/hosts"},
		{"nope", "0123abcd", "/", "/etc/hosts"},
		{"disk", "0123abcd", "/"},
	} {
		if _, err := planBackupRestoreFiles(args, nil); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	if _, err := planBackupRestoreFiles([]string{"vault", "qhost-ok", "/", "/etc/hosts"}, nil); err != nil {
		t.Errorf("borg name refused: %v", err)
	}
}

func TestRestoreRefusesAPlaceThroughALink(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := checkRestoreParents([]restoreItem{{Dest: filepath.Join(dir, "link", "new", "f")}}); err == nil {
		t.Error("a link in the way was followed")
	}
	if err := checkRestoreParents([]restoreItem{{Dest: filepath.Join(dir, "real", "new", "f")}}); err != nil {
		t.Errorf("a plain place was refused: %v", err)
	}
}

func TestBrowseListsWithTheToolOfTheTarget(t *testing.T) {
	restoreTargets(t)
	for target, want := range map[string]string{"disk": "ls --long 0123abcd /etc", "vault": "list --format"} {
		ref := "0123abcd"
		if target == "vault" {
			ref = "qhost-a"
		}
		plan, err := planBackupBrowse([]string{target, ref, "/etc"}, nil)
		if err != nil || !strings.Contains(plan.Commands[1].Display(), want) {
			t.Errorf("%s: %v %v", target, plan.Commands, err)
		}
	}
	if _, err := planBackupBrowse([]string{"disk", "0123abcd", "etc"}, nil); err == nil {
		t.Error("relative path accepted")
	}
}

// withKeyFile points the machine key at a temporary path, which exists only when present is true.
func withKeyFile(t *testing.T, present bool) {
	t.Helper()
	old := vaultKeyPath
	vaultKeyPath = filepath.Join(t.TempDir(), "machine-key")
	t.Cleanup(func() { vaultKeyPath = old })
	if present {
		if err := os.WriteFile(vaultKeyPath, []byte("stand-in"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func restoreLines(t *testing.T, args ...string) (Plan, []string) {
	t.Helper()
	plan, err := planBackupRestoreFiles(append([]string{"disk", "0123abcd"}, args...), nil)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, c := range plan.Commands {
		lines = append(lines, c.Display())
	}
	return plan, lines
}

func TestRestoreOfADropInPlaceGuardsTheMachineKeyDropIn(t *testing.T) {
	restoreTargets(t)
	for _, p := range []string{"/etc", "/etc/systemd", "/etc/systemd/system", "/etc/systemd/system/qhost.service.d"} {
		for _, present := range []bool{false, true} {
			withKeyFile(t, present)
			plan, lines := restoreLines(t, "/", p)
			guard := ""
			for _, l := range lines {
				if strings.HasPrefix(l, "sh -c ") && strings.Contains(l, RestoreStage+VaultDropIn) {
					guard = l
				}
			}
			if guard == "" || !strings.Contains(guard, vaultKeyPath) {
				t.Errorf("%s (key %v): no guard in\n%s", p, present, strings.Join(lines, "\n"))
			}
			if want := "is left out"; !present != strings.Contains(plan.Sentence, want) {
				t.Errorf("%s (key %v): sentence %q", p, present, plan.Sentence)
			}
		}
	}
}

func TestRestoreWithoutADropInOrBelowAFolderAddsNoGuard(t *testing.T) {
	restoreTargets(t)
	withKeyFile(t, false)
	for name, args := range map[string][]string{
		"other path":    {"/", "/etc/hosts", "/etc/systemd/system/other.service"},
		"sibling name":  {"/", VaultDropIn + ".bak"},
		"another place": {"/srv/back", "/etc"},
	} {
		plan, lines := restoreLines(t, args...)
		if strings.Contains(strings.Join(lines, "\n"), "sh -c ") || strings.Contains(plan.Sentence, "machine key") {
			t.Errorf("%s: guarded\n%s", name, strings.Join(lines, "\n"))
		}
	}
}

func TestRestoreRefusesTheDropInItselfWithoutTheKey(t *testing.T) {
	restoreTargets(t)
	withKeyFile(t, false)
	if _, err := planBackupRestoreFiles([]string{"disk", "0123abcd", "/", VaultDropIn}, nil); err == nil {
		t.Error("the drop-in alone was accepted without the key file")
	}
	withKeyFile(t, true)
	if _, err := planBackupRestoreFiles([]string{"disk", "0123abcd", "/", VaultDropIn}, nil); err != nil {
		t.Errorf("with the key file: %v", err)
	}
}

func TestRestoreGuardRunsOnlyWhenTheKeyIsGone(t *testing.T) {
	restoreTargets(t)
	for _, present := range []bool{false, true} {
		withKeyFile(t, present)
		stage := filepath.Join(t.TempDir(), "x.conf")
		if err := os.WriteFile(stage, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		// The same argv as the plan, with the staged copy in a temporary place.
		plan, _ := restoreLines(t, "/", "/etc")
		for _, c := range plan.Commands {
			if c.Argv[0] == "sh" {
				argv := append(append([]string{}, c.Argv[:len(c.Argv)-1]...), stage)
				if out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, out)
				}
			}
		}
		if _, err := os.Stat(stage); (err == nil) != present {
			t.Errorf("key present %v: staged drop-in kept %v", present, err == nil)
		}
	}
}

func TestRestoreLeavesAJournalEntryWithTargetSnapshotPathsAndResult(t *testing.T) {
	f := newBackupFixture(t)
	withKeyFile(t, true)
	oldStage := unpackStage
	unpackStage = filepath.Join(t.TempDir(), "stage") // the seal removes it
	t.Cleanup(func() { unpackStage = oldStage })
	r, err := backuptarget.ParseArgs("local", []string{"path=/mnt/backups/a"})
	if err != nil {
		t.Fatal(err)
	}
	data, err := backuptarget.NewState().With("disk", &r).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backupTargetsPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"disk", "0123abcd", "/", "/srv/app", "/srv/web"}
	res, err := f.runner.Apply(context.Background(), ActionBackupRestoreFiles, args, nil)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res, err)
	}
	got, err := f.runner.Journal.Get(res.Entry.ID)
	if err != nil || got.Action != ActionBackupRestoreFiles || !slices.Equal(got.Args, args) ||
		!strings.Contains(got.Sentence, "/srv/app, /srv/web") || got.SudoUID != 1000 {
		t.Errorf("entry %+v %v", got, err)
	}
}
