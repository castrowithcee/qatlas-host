package hostservice

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

type checkRig struct {
	dir  string
	now  time.Time
	sent []notifier.Event
}

func (r *checkRig) watch() *backupCheckWatch {
	return &backupCheckWatch{path: filepath.Join(r.dir, "check-result"), now: func() time.Time { return r.now }, state: r.dir,
		log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		submit: func(ev notifier.Event) bool { r.sent = append(r.sent, ev); return true }}
}

func (r *checkRig) result(t *testing.T, finished time.Time, service, step, errText string) {
	t.Helper()
	text := "format=1\ntarget=disk\nstarted=" + strconv.FormatInt(finished.Add(-time.Minute).Unix(), 10) + "\nfinished=" + strconv.FormatInt(finished.Unix(), 10) +
		"\nservice_result=" + service + "\nexit_status=\nfailed_step=" + step + "\ndata_percent=5\nfiles_wanted=5\nfiles_chosen=3\nfiles_restored=3\nerror=" + errText + "\n"
	if err := os.WriteFile(filepath.Join(r.dir, "check-result"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBackupCheckWatchReportsOnlyAFailedRunAndEachOnce(t *testing.T) {
	r, ctx := &checkRig{dir: t.TempDir(), now: time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)}, context.Background()
	w := r.watch()
	w.look(ctx)
	r.result(t, r.now.Add(-time.Hour), "success", "", "")
	w.look(ctx)
	if len(r.sent) != 0 {
		t.Fatalf("a good run was reported: %+v", r.sent)
	}
	r.result(t, r.now.Add(-time.Minute), "exit-code", "restore", "Fatal: ciphertext verification failed\x1b[31m")
	w.look(ctx)
	w.look(ctx)
	r.watch().look(ctx) // a restart of the host service
	if len(r.sent) != 1 || r.sent[0].Type != notifier.EventBackupCheckFailed || r.sent[0].Backup.FailedStep != "restore" || r.sent[0].Backup.Seconds != 60 ||
		r.sent[0].Error != "Fatal: ciphertext verification failed?[31m" {
		t.Fatalf("sent %+v", r.sent)
	}
}

func TestBackupCheckWatchLeavesAnOldFailureWithoutARecordAsHistory(t *testing.T) {
	r, ctx := &checkRig{dir: t.TempDir(), now: time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)}, context.Background()
	r.result(t, r.now.Add(-3*24*time.Hour), "exit-code", "check", "old")
	r.watch().look(ctx)
	if len(r.sent) != 0 {
		t.Fatalf("sent %+v", r.sent)
	}
}
