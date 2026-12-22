package hostchange

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

const (
	stopRestores = "systemctl stop 'qhost-backup-*-restore.service'"
	stopBrowses  = "systemctl stop 'qhost-backup-*-browse.service'"
)

// recordSource keeps what the steps run to read a snapshot and answers through the source that was set before.
func recordSource(t *testing.T) *[]string {
	t.Helper()
	calls, old := new([]string), sourceOutput
	t.Cleanup(func() { sourceOutput = old })
	sourceOutput = func(ctx context.Context, argv []string) ([]byte, error) {
		*calls = append(*calls, Command{Argv: argv}.Display())
		if argv[0] == "systemctl" {
			return nil, nil
		}
		return old(ctx, argv)
	}
	return calls
}

// A login that dies leaves the extract running in its unit: the next run ends it before it empties the private folder
// and starts its own under the same name.
func TestTheNextRunEndsAnExtractThatWasCutOff(t *testing.T) {
	w := newDataWorld(t)
	w.restored(t)
	w.snapshot = map[string]string{"/srv/app/new": "new"}
	calls := recordSource(t)
	if got := w.data(t, "/srv/app"); got["/srv/app"].Status != RestoreApplied {
		t.Fatalf("%+v", got)
	}
	stop := slices.Index(*calls, stopRestores)
	extract := slices.IndexFunc(*calls, func(c string) bool { return strings.Contains(c, "--unit=qhost-backup-disk-restore ") })
	if stop < 0 || extract < stop {
		t.Errorf("stop at %d, extract at %d: %q", stop, extract, *calls)
	}
}

// The unit of another target fills the same folder, and an import empties it as well.
func TestEachRestoreEndsAnExtractBeforeItEmptiesThePrivateFolder(t *testing.T) {
	restoreTargets(t)
	file := archiveFile(t, testTar(t, [2]string{"etc/hosts", "h"}))
	rootless, err := RestoreStackParts(aliceParts(t))
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		plan func([]string, []byte) (Plan, error)
		args []string
	}{
		"files":          {planBackupRestoreFiles, []string{"disk", "0123abcd", "/", "/etc/hosts"}},
		"stack":          {planBackupRestoreStack, shopArgs(t)},
		"rootless stack": {planBackupRestoreStack, append([]string{"disk", "0123abcd", "shop"}, rootless...)},
		"import files":   {planBackupImportFiles, []string{file, "/", "/etc/hosts"}},
		"import stack":   {planBackupImportStack, append([]string{file}, shopArgs(t)[2:]...)},
	} {
		plan, err := c.plan(c.args, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if lines := displays(plan.Commands); lines[0] != stopRestores || !strings.HasPrefix(lines[1], "rm -rf -- ") {
			t.Errorf("%s starts with %q", name, lines[:2])
		}
	}
}

func TestTheEndOfARestoreEndsItsExtractBeforeItRemovesThePrivateFolder(t *testing.T) {
	stage, _ := useUnpackStage(t)
	stopped := false
	sourceOutput = func(ctx context.Context, argv []string) ([]byte, error) {
		_, err := os.Lstat(stage)
		stopped = err == nil && ctx.Err() == nil && Command{Argv: argv}.Display() == stopRestores
		return nil, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := sealRestoreStage(ctx); err != nil || !stopped {
		t.Errorf("stopped before the removal: %v, %v", stopped, err)
	}
	if _, err := os.Lstat(stage); err == nil {
		t.Error("the private folder is still there")
	}
}

// Only what holds the lock of the journal reads as browse; a check of a snapshot takes none and must not be ended.
func TestBrowseEndsOnlyAListingThatWasCutOff(t *testing.T) {
	w := newDataWorld(t)
	plan, err := planBackupBrowse([]string{"disk", "0123abcd", "/etc"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if lines := displays(plan.Commands); len(lines) != 2 || lines[0] != stopBrowses || !strings.Contains(lines[1], "--unit=qhost-backup-disk-browse ") {
		t.Errorf("%q", lines)
	}
	w.snapshot = map[string]string{}
	calls := recordSource(t)
	if _, err := ReadSnapshotRecord(context.Background(), "disk", "0123abcd"); err != nil {
		t.Fatal(err)
	}
	if len(*calls) == 0 || slices.ContainsFunc(*calls, func(c string) bool { return !strings.Contains(c, "--unit=qhost-backup-disk-read ") }) {
		t.Errorf("a comparison runs %q", *calls)
	}
	if !slices.Contains(targetJobs, jobRead) || backuptarget.UnitName("disk", jobRead) == backuptarget.UnitName("disk", jobBrowse) {
		t.Error("a reading unit does not keep the target")
	}
}
