package backuprun

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

func TestBorgServiceRunsTheSameStepsWithBorgAndItsOwnFolders(t *testing.T) {
	s := NewSettings()
	s.Target = "disk"
	unit := service(t, s, target(t, "local", "path=/srv/backup", "tool=borg"))
	got := lines(unit)
	for _, want := range append([]string{
		"Environment=BORG_REPO=/srv/backup", "Environment='BORG_PASSCOMMAND=cat /run/credentials/qhost-backup.service/qhost-backup-disk.key'",
		"Environment=BORG_BASE_DIR=/var/cache/qhost-backup/borg", "ReadWritePaths=-/srv/backup",
		"LoadCredentialEncrypted=qhost-backup-disk.key:/etc/credstore.encrypted/qhost-backup-disk.key",
	}, sandbox...) {
		if !got[want] {
			t.Errorf("the unit lacks %q:\n%s", want, unit)
		}
	}
	for _, want := range []string{
		`echo "R $$p"`, " borg create --json --exclude-caches --patterns-from /var/cache/qhost-backup/run/include ",
		" /usr/local /var/spool/cron /var/lib/qhost-control/.ssh/authorized_keys /var/lib/qhost-control-propose/.ssh/authorized_keys ",
		" --exclude=sh:/usr/local/bin/qhost ", " '--exclude=sh:/usr/local/lib/systemd/system/qhost-*' ", " '--exclude=sh:/home/*/.cache' ", " '::qhost-{hostname}-{now}' ",
		" borg-prune 7 4 12 borg ",
		" forget /var/cache/qhost-backup/run/compact.out borg compact ",
		" snapshots '" + strings.ReplaceAll(borgSnapshotFields, "$", "$$") + "' borg list --json --format '{hostname}' --glob-archives 'qhost-*'\n",
		"# Written by qhost. The regular backup of the host: borg saves",
	} {
		if !strings.Contains(unit, want) {
			t.Errorf("the unit lacks %q:\n%s", want, unit)
		}
	}
	if strings.Contains(unit, "restic") {
		t.Errorf("the unit runs restic:\n%s", unit)
	}

	check, err := CheckService(s, target(t, "local", "path=/srv/backup", "tool=borg"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Environment=BORG_BASE_DIR=/var/cache/qhost-backup-check/borg\n", " borg --bypass-lock check ",
		" result disk 100 5\n", " list --format "} {
		if !strings.Contains(check, want) {
			t.Errorf("the check lacks %q:\n%s", want, check)
		}
	}
	if strings.Contains(check, "ReadWritePaths") || strings.Contains(check, "restic") {
		t.Errorf("the check writes the target or runs restic:\n%s", check)
	}
}

// borgCreate is what borg create --json prints, over many lines.
const borgCreate = `{
    "archive": {
        "duration": 2.5,
        "id": "89abcdef0123456789abcdef0123456789abcdef0123456789abcdef01234567",
        "name": "qhost-2030-01-02T03:04:05",
        "stats": {"compressed_size": 900, "deduplicated_size": 512, "nfiles": 4, "original_size": 4096}
    },
    "repository": {"location": "/srv/backup"}
}`

func TestABorgRunLeavesItsResultWithSizeAndNewData(t *testing.T) {
	l := testLayout(t)
	dir := filepath.Dir(l.cache)
	if err := os.MkdirAll(filepath.Join(dir, "data", "with space"), 0o700); err != nil {
		t.Fatal(err)
	}
	mustSh(t, l.initScript())
	mustSh(t, l.captureScript(), stepInclude, l.run()+"/include", "/bin/sh", "-c", includeScript(true), stepInclude, dir+"/data/*", dir+"/missing")
	if include, _ := os.ReadFile(l.run() + "/include"); string(include) != "R "+dir+"/data/with space\n" {
		t.Errorf("include %q", include)
	}
	mustSh(t, l.captureScript(), stepBackup, l.run()+"/backup.out", "printf", "%s\n", borgCreate)
	mustSh(t, l.resultScript(true), "result", "disk")
	r := readResult(t, l)
	if !r.OK() || r.Summary == nil || r.Summary.TotalBytesProcessed != 4096 || r.Summary.DataAdded != 512 ||
		r.Summary.TotalDuration != 2.5 || !strings.HasPrefix(r.Summary.SnapshotID, "89abcdef") {
		t.Errorf("result %+v %+v", r, r.Summary)
	}
}

func TestBorgCreateEndsWellWithWarningsAndFailsOnErrors(t *testing.T) {
	r := backuptarget.Repo{Name: "disk", Target: target(t, "local", "path=/srv/backup", "tool=borg")}
	wrap := r.Backup("/run/include", nil)[:4]
	for code, ok := range map[string]bool{"0": true, "1": true, "2": false} {
		l := testLayout(t)
		mustSh(t, l.initScript())
		_, err := sh(t, l.captureScript(), slices.Concat([]string{stepBackup, l.run() + "/backup.out"}, wrap, []string{"/bin/sh", "-c", "exit " + code})...)
		if (err == nil) != ok {
			t.Errorf("borg ending with %s: %v, want ending well %v", code, err, ok)
		}
	}
}

// borgList is what borg list --json prints for two archives, oldest first, in the local time of the host.
const borgList = `{
    "archives": [
        {"archive": "qhost-2026-12-01T03:00:00", "hostname": "web", "id": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", "time": "2026-12-01T03:00:00.000000"},
        {"archive": "qhost-2026-12-02T03:00:00", "id": "89abcdef0123456789abcdef0123456789abcdef0123456789abcdef01234567", "time": "2026-12-02T03:00:00.000000"}
    ],
    "encryption": {"mode": "repokey"}
}`

func TestTheListOfBorgIsSavedOnOneLineAndReadNewestFirst(t *testing.T) {
	l := testLayout(t)
	mustSh(t, l.initScript())
	mustSh(t, l.snapshotsScript(), stepSnapshots, borgSnapshotFields, "printf", "%s\n", borgList)
	raw, _ := os.ReadFile(l.snapshots())
	if strings.Count(string(raw), "\n") != 3 {
		t.Errorf("the list is not one line:\n%s", raw)
	}
	s, ok, err := ReadSnapshots(l.snapshots())
	if err != nil || !ok || len(s.List) != 2 {
		t.Fatalf("list %+v %v %v", s, ok, err)
	}
	if s.List[1].Host != "web" || s.List[0].ID != "qhost-2026-12-02T03:00:00" || s.List[1].ID != "qhost-2026-12-01T03:00:00" || s.List[0].Summary != nil ||
		!s.List[1].Time.Equal(time.Date(2026, 12, 1, 3, 0, 0, 0, time.Local)) {
		t.Errorf("snapshots %+v", s.List)
	}
	if _, err := ParseSnapshots([]byte("format=1\ngenerated=1700000000\nsnapshots={\"encryption\":{}}\n")); err == nil {
		t.Error("a list of borg without archives was read")
	}
}

// borgCheckLayout is the layout of the check with a borg that answers from files and extracts into the current folder.
func borgCheckLayout(t *testing.T) (l layout, borg string, fake string) {
	t.Helper()
	l = testLayout(t)
	fake = t.TempDir()
	borg = filepath.Join(fake, "borg")
	script := `#!/bin/sh
case "$1" in
list) if [ "$2" = --glob-archives ]; then cat "$FAKE/archives"; else [ "$4" = "::qhost-last" ] || exit 2; cat "$FAKE/ls"; fi ;;
extract) [ "$2" = "::qhost-last" ] || exit 2; [ ! -e "$FAKE/extract-fails" ] || { echo "Data integrity error" >&2; exit 2; }
  shift 2; for p in "$@"; do p=${p#pp:}; mkdir -p "$(dirname "$p")"; echo data > "$p"; done ;;
esac
`
	if err := os.WriteFile(borg, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE", fake)
	return l, borg, fake
}

// shortHost is the name of this host as borg records it.
func shortHost(t *testing.T) string {
	t.Helper()
	own, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	own, _, _ = strings.Cut(own, ".")
	return own
}

func runBorgCheckSteps(t *testing.T, l layout, borg, files string) error {
	t.Helper()
	mustSh(t, l.checkInitScript())
	if out, err := sh(t, l.captureScript(), stepSelect, "/dev/null", "/bin/sh", "-c", l.borgSelectScript(), stepSelect, files, borgSelectProgram, borg); err != nil {
		t.Fatalf("select: %v: %s", err, out)
	}
	_, err := sh(t, l.captureScript(), stepRestore, l.run()+"/restore.out", "/bin/sh", "-c", l.borgRestoreScript(), stepRestore, borg)
	return err
}

const borgListing = "d etc\n- etc/a.conf\n- etc/star*\nl etc/link\n- home/u/with space.txt\n"

func TestTheCheckOfBorgRestoresPlainFilesOfTheLastArchive(t *testing.T) {
	l, borg, fake := borgCheckLayout(t)
	writeFake(t, fake, "archives", shortHost(t)+" qhost-first\n"+shortHost(t)+" qhost-last\nother-host qhost-newer\n")
	writeFake(t, fake, "ls", borgListing)
	if err := runBorgCheckSteps(t, l, borg, "10"); err != nil {
		t.Fatal(err)
	}
	chosen, _ := os.ReadFile(l.run() + "/selected")
	got := strings.Split(strings.TrimSpace(string(chosen)), "\n")
	slices.Sort(got)
	if want := []string{"etc/a.conf", "etc/star*", "home/u/with space.txt"}; !slices.Equal(got, want) {
		t.Errorf("chosen %q, want %q", got, want)
	}
	if _, err := os.Stat(l.restore() + "/home/u/with space.txt"); err != nil {
		t.Errorf("a chosen file is not restored: %v", err)
	}
	mustSh(t, l.checkResultScript(), "result", "disk", "100", "10")
	if r := readCheckResult(t, l); !r.OK() || r.FilesChosen != 3 || r.FilesRestored != 3 || r.DataPercent != 100 {
		t.Errorf("result %+v", r)
	}
}

func TestTheCheckOfBorgWithoutAnArchiveOrWithAFailedExtract(t *testing.T) {
	l, borg, fake := borgCheckLayout(t)
	writeFake(t, fake, "archives", "other-host qhost-last\n")
	if err := runBorgCheckSteps(t, l, borg, "5"); err != nil {
		t.Fatal(err)
	}
	mustSh(t, l.checkResultScript(), "result", "disk", "100", "5")
	if r := readCheckResult(t, l); !r.RestoreSkipped() {
		t.Errorf("result %+v", r)
	}
	l, borg, fake = borgCheckLayout(t)
	writeFake(t, fake, "archives", shortHost(t)+" qhost-last\n")
	writeFake(t, fake, "ls", borgListing)
	writeFake(t, fake, "extract-fails", "")
	if err := runBorgCheckSteps(t, l, borg, "3"); err == nil {
		t.Fatal("a failed extract ended well")
	}
	mustSh(t, l.checkResultScript(), "result", "disk", "100", "3")
	if r := readCheckResult(t, l); r.OK() || r.FailedStep != stepRestore || !strings.Contains(r.Error, "Data integrity error") {
		t.Errorf("result %+v", r)
	}
}
