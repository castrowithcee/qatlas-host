package backuprun

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// resticList is what restic snapshots --json prints for two snapshots, oldest first, with the fields the reader drops.
const resticList = `[{"time":"2026-12-01T03:00:00.123456789+01:00","tree":"aa","paths":["/etc","/home"],"hostname":"demo","excludes":["/srv/scratch"],` +
	`"tags":["qhost"],"program_version":"restic 0.17.3","summary":{"files_new":3,"data_added":2048,"total_bytes_processed":10240},` +
	`"id":"0123456789abcdef0123456789abcdef","short_id":"01234567"},` +
	`{"time":"2026-12-02T03:00:00Z","paths":["/etc"],"hostname":"demo","tags":["qhost"],"id":"89abcdef0123456789abcdef01234567","short_id":"89abcdef"}]`

// savedList runs the snapshot step with resticList as the output of restic.
func savedList(t *testing.T) layout {
	t.Helper()
	l := testLayout(t)
	mustSh(t, l.initScript())
	mustSh(t, l.snapshotsScript(), stepSnapshots, snapshotFields, "printf", "%s\n", resticList)
	return l
}

func TestTheSnapshotStepSavesTheListWithoutPathsForTheGroup(t *testing.T) {
	l := savedList(t)
	raw, _ := os.ReadFile(l.snapshots())
	if strings.Contains(string(raw), "/etc") || strings.Contains(string(raw), "excludes") || !strings.HasPrefix(string(raw), "format=1\n") {
		t.Errorf("the list holds paths or lacks its format number:\n%s", raw)
	}
	if info, err := os.Stat(l.snapshots()); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("the list has the mode %v, %v", info.Mode().Perm(), err)
	}
	mustSh(t, l.resultScript(false), "result", "disk")
	if r := readResult(t, l); r.SnapshotsError != "" || !r.OK() {
		t.Errorf("result %+v", r)
	}
}

func TestTheSavedListHoldsTheSnapshotsNewestFirstWithWhatResticReported(t *testing.T) {
	s, ok, err := ReadSnapshots(savedList(t).snapshots())
	if err != nil || !ok || len(s.List) != 2 || s.Generated.IsZero() {
		t.Fatalf("list %+v %v %v", s, ok, err)
	}
	newest, oldest := s.List[0], s.List[1]
	if newest.ID != "89abcdef" || newest.Summary != nil || oldest.ID != "01234567" || oldest.Time != time.Date(2026, 12, 1, 2, 0, 0, 123456789, time.UTC) {
		t.Errorf("snapshots %+v %+v", newest, oldest)
	}
	if oldest.Summary == nil || oldest.Summary.DataAdded != 2048 || oldest.Summary.TotalBytesProcessed != 10240 {
		t.Errorf("summary %+v", oldest.Summary)
	}
}

func TestAFailedSnapshotStepKeepsTheOldListAndTheResultOfTheBackup(t *testing.T) {
	l := testLayout(t)
	mustSh(t, l.initScript())
	mustSh(t, l.snapshotsScript(), stepSnapshots, snapshotFields, "printf", "%s\n", resticList)
	mustSh(t, l.snapshotsScript(), stepSnapshots, snapshotFields, "/bin/sh", "-c", `echo "Fatal: repository is locked" >&2; exit 1`)
	mustSh(t, l.resultScript(false), "result", "disk")
	r := readResult(t, l)
	if !r.OK() || r.FailedStep != "" || !strings.Contains(r.SnapshotsError, "repository is locked") {
		t.Errorf("result %+v", r)
	}
	if s, ok, err := ReadSnapshots(l.snapshots()); err != nil || !ok || len(s.List) != 2 {
		t.Errorf("the old list is gone: %+v %v %v", s, ok, err)
	}
}

func TestTheListOfSnapshotsOfAnotherFormatOrWithUnknownLinesIsRefused(t *testing.T) {
	good := "format=1\ngenerated=1700000000\nsnapshots=[]\n"
	if s, err := ParseSnapshots([]byte(good)); err != nil || len(s.List) != 0 {
		t.Fatalf("%+v %v", s, err)
	}
	for name, data := range map[string]string{
		"format": "format=2\ngenerated=1700000000\nsnapshots=[]\n", "none": "generated=1700000000\nsnapshots=[]\n",
		"key": good + "paths=/etc\n", "twice": good + "generated=1700000001\n", "time": "format=1\nsnapshots=[]\n",
		"json": "format=1\ngenerated=1700000000\nsnapshots=[{\n", "id": "format=1\ngenerated=1700000000\nsnapshots=[{\"time\":\"2026-12-01T03:00:00Z\",\"short_id\":\"../x\"}]\n",
	} {
		if _, err := ParseSnapshots([]byte(data)); err == nil {
			t.Errorf("%s was read", name)
		} else if name == "format" && !formatnum.Is(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestForeignFilesAreNotReadThroughLinksOrAboveTheLimit(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "result")
	os.WriteFile(good, []byte("format=1\n"), 0o600)
	os.Symlink(good, filepath.Join(dir, "link"))
	if _, ok, err := ReadResult(filepath.Join(dir, "link")); ok || err == nil {
		t.Errorf("a link was read: %v %v", ok, err)
	}
	if _, ok, err := ReadResult(filepath.Join(dir, "none")); ok || err != nil {
		t.Errorf("a missing file: %v %v", ok, err)
	}
	os.WriteFile(filepath.Join(dir, "big"), make([]byte, maxResult+1), 0o600)
	if _, _, err := ReadResult(filepath.Join(dir, "big")); err == nil {
		t.Error("a large file was read")
	}
}

func TestAResultIsTooOldAfterTheLongestGapOfTheDaysPlusADay(t *testing.T) {
	day := 24 * time.Hour
	on := func(days ...time.Weekday) func(time.Weekday) bool {
		return func(d time.Weekday) bool { return slices.Contains(days, d) }
	}
	every := []time.Weekday{0, 1, 2, 3, 4, 5, 6}
	for name, tc := range map[string]struct {
		has  func(time.Weekday) bool
		want time.Duration
	}{"daily": {on(every...), 2 * day}, "monday": {on(time.Monday), 8 * day}, "monday and thursday": {on(time.Monday, time.Thursday), 5 * day},
		"none": {on(), 8 * day}, "nil": {nil, 8 * day}} {
		if got := StaleAfter(tc.has); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
	now := time.Unix(1700000000, 0)
	ok := &Result{ServiceResult: ServiceSuccess, Finished: now.Add(-time.Hour)}
	old := &Result{ServiceResult: ServiceSuccess, Finished: now.Add(-3 * day)}
	failed := &Result{ServiceResult: "exit-code", Finished: now.Add(-3 * day), FailedStep: stepBackup}
	for want, r := range map[string]*Result{"": ok, NoticeStale: old, NoticeFailed: failed, NoticeMissing: nil} {
		if got := Notice(r, now, 2*day); got != want {
			t.Errorf("notice %q, want %q", got, want)
		}
	}
}

func TestTheOutputOfTheToolNamesTheHostsThatShareTheRepository(t *testing.T) {
	out := "Warning: Permanently added 'backup.example.org' to the list of known hosts.\n" +
		`[{"time":"2030-01-01T03:00:00Z","hostname":"web","id":"0123456789abcdef","short_id":"01234567"},` +
		`{"time":"2030-01-02T03:00:00Z","hostname":"db.example.org","id":"89abcdef01234567","short_id":"89abcdef"}]` + "\n"
	list, err := ParseSnapshotOutput(out)
	if err != nil || len(list) != 2 || list[0].ID != "89abcdef" || list[0].Host != "db.example.org" {
		t.Fatalf("%+v %v", list, err)
	}
	if got := OtherHosts(list, "db.example.org"); !slices.Equal(got, []string{"web"}) {
		t.Errorf("others %q", got)
	}
	if got := OtherHosts(list, "web.example.org"); !slices.Equal(got, []string{"db.example.org"}) {
		t.Errorf("others %q: borg records web for web.example.org", got)
	}
	if list, err := ParseSnapshotOutput("[]\n"); err != nil || len(list) != 0 {
		t.Errorf("an empty repository: %v %v", list, err)
	}
	if _, err := ParseSnapshotOutput("Fatal: wrong password\n"); err == nil {
		t.Error("an output without a list was read")
	}
}
