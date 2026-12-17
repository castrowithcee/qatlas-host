package hostservice

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

type backupRig struct {
	dir  string
	now  time.Time
	sent []notifier.Event
}

func newBackupRig(t *testing.T) *backupRig {
	return &backupRig{dir: t.TempDir(), now: time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)}
}

func (r *backupRig) config() BackupConfig {
	return BackupConfig{ResultPath: filepath.Join(r.dir, "result"), SnapshotsPath: filepath.Join(r.dir, "snapshots"),
		ServicePath: filepath.Join(r.dir, "service"), SettingsPath: filepath.Join(r.dir, "settings.json")}
}

func (r *backupRig) watch() *backupWatch {
	return &backupWatch{cfg: r.config(), now: func() time.Time { return r.now }, state: r.dir, log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		submit: func(ev notifier.Event) bool { r.sent = append(r.sent, ev); return true }}
}

// result writes a result that ended at the given time, with a failed step or a systemd result other than success.
func (r *backupRig) result(t *testing.T, finished time.Time, service, step, errText string) {
	t.Helper()
	text := "format=1\ntarget=disk\nstarted=" + strconv.FormatInt(finished.Add(-time.Minute).Unix(), 10) + "\nfinished=" + strconv.FormatInt(finished.Unix(), 10) +
		"\nservice_result=" + service + "\nexit_status=\nfailed_step=" + step + "\nsummary={\"total_bytes_processed\":10240,\"data_added\":2048}\nerror=" + errText + "\nsnapshots_error=\n"
	if err := os.WriteFile(filepath.Join(r.dir, "result"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBackupWatchReportsEachResultOnceAlsoAfterARestart(t *testing.T) {
	r, ctx := newBackupRig(t), context.Background()
	w := r.watch()
	w.look(ctx)
	if len(r.sent) != 0 {
		t.Fatalf("sent %v without a result", r.sent)
	}
	r.result(t, r.now.Add(-time.Hour), "success", "", "")
	w.look(ctx)
	w.look(ctx)
	r.watch().look(ctx) // a restart of the host service
	if len(r.sent) != 1 || r.sent[0].Type != notifier.EventBackupDone || r.sent[0].Backup.Added != 2048 || r.sent[0].Backup.Seconds != 60 {
		t.Fatalf("sent %+v", r.sent)
	}
	r.result(t, r.now.Add(-time.Minute), "exit-code", "backup", "Fatal: repository is locked\x1b[31m")
	w.look(ctx)
	r.watch().look(ctx)
	if len(r.sent) != 2 || r.sent[1].Type != notifier.EventBackupFailed || r.sent[1].Backup.FailedStep != "backup" ||
		r.sent[1].Error != "Fatal: repository is locked?[31m" {
		t.Fatalf("sent %+v", r.sent)
	}
}

// dumps writes the summary of the dumps that ended at the given time with one failed and one saved database.
func (r *backupRig) dumps(t *testing.T, finished time.Time) {
	t.Helper()
	text := `{"format":1,"finished":"` + finished.Format(time.RFC3339) + `","entries":[` +
		`{"engine":"system","stack":"shop","service":"db","kind":"postgresql","state":"failed"},` +
		`{"engine":"system","stack":"blog","service":"db","kind":"mariadb","state":"saved"}]}`
	if err := os.WriteFile(filepath.Join(r.dir, "dumps"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBackupWatchReportsAFailedDumpOfTheRunEvenWhenTheBackupSucceeded(t *testing.T) {
	r, ctx := newBackupRig(t), context.Background()
	w := r.watch()
	w.cfg.DumpsPath = filepath.Join(r.dir, "dumps")
	end := r.now.Add(-time.Hour)
	r.dumps(t, end.Add(-30*time.Second))
	r.result(t, end, "success", "", "")
	w.look(ctx)
	if len(r.sent) != 1 || r.sent[0].Type != notifier.EventBackupFailed || r.sent[0].Backup.FailedStep != notifier.FailedStepDumps ||
		len(r.sent[0].Backup.DumpsFailed) != 1 || r.sent[0].Backup.DumpsFailed[0] != "shop/db" {
		t.Fatalf("sent %+v", r.sent)
	}
}

func TestBackupViewNamesTheStacksWhoseDumpFailedBeforeTheRun(t *testing.T) {
	r := newBackupRig(t)
	w := r.watch()
	w.cfg.DumpsPath = filepath.Join(r.dir, "dumps")
	end := r.now.Add(-time.Hour)
	r.dumps(t, end.Add(-30*time.Second))
	r.result(t, end, "success", "", "")
	if got := w.view().Last; got == nil || len(got.DumpsFailed) != 1 || got.DumpsFailed[0] != "shop/db" {
		t.Fatalf("last %+v", got)
	}
}

func TestBackupWatchIgnoresTheDumpsOfAnotherRunAndOfAHostWithoutThem(t *testing.T) {
	r, ctx := newBackupRig(t), context.Background()
	w := r.watch()
	w.cfg.DumpsPath = filepath.Join(r.dir, "dumps")
	end := r.now.Add(-time.Hour)
	r.dumps(t, end.Add(-2*time.Hour)) // before the start of the run: the summary of an earlier one
	r.result(t, end, "success", "", "")
	w.look(ctx)
	r2 := r.watch() // no DumpsPath: a host that does not know the summary
	r.result(t, end.Add(time.Minute), "success", "", "")
	r.dumps(t, end.Add(30*time.Second))
	r2.look(ctx)
	if len(r.sent) != 2 || r.sent[0].Type != notifier.EventBackupDone || r.sent[1].Type != notifier.EventBackupDone {
		t.Fatalf("sent %+v", r.sent)
	}
}

func TestBackupWatchLeavesAnOldResultWithoutARecordAsHistory(t *testing.T) {
	r, ctx := newBackupRig(t), context.Background()
	r.result(t, r.now.Add(-3*24*time.Hour), "exit-code", "backup", "old")
	r.watch().look(ctx)
	r.watch().look(ctx)
	if len(r.sent) != 0 {
		t.Fatalf("sent %+v", r.sent)
	}
}

func TestBackupWatchNeverOverwritesARecordOfAnotherFormat(t *testing.T) {
	r, ctx := newBackupRig(t), context.Background()
	record := filepath.Join(r.dir, backupSeenFile)
	if err := os.WriteFile(record, []byte(`{"schema":99,"finished":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	r.result(t, r.now.Add(-time.Hour), "success", "", "")
	r.watch().look(ctx)
	if got, _ := os.ReadFile(record); string(got) != `{"schema":99,"finished":1}` || len(r.sent) != 1 {
		t.Fatalf("record %q, sent %d", got, len(r.sent))
	}
}

func TestBackupWatchTellsTheNoticeOnlyWhileTheBackupIsOn(t *testing.T) {
	r := newBackupRig(t)
	cfg := r.config()
	w := r.watch()
	if n := w.view().Notice; n != "" {
		t.Errorf("notice %q while the backup is off", n)
	}
	if err := os.WriteFile(cfg.ServicePath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	w.cfg.StaleAfter = func() (time.Duration, error) { return 48 * time.Hour, nil } // a daily place
	for _, tc := range []struct {
		age           time.Duration
		service, step string
		want          string
	}{{-time.Hour, "success", "", ""}, {-30 * time.Hour, "success", "", ""}, {-50 * time.Hour, "success", "", control.BackupNoticeStale},
		{-time.Hour, "exit-code", "backup", control.BackupNoticeFailed}, {-time.Hour, "timeout", "", control.BackupNoticeFailed}} {
		r.result(t, r.now.Add(tc.age), tc.service, tc.step, "")
		if n := w.view().Notice; n != tc.want {
			t.Errorf("%+v: notice %q", tc, n)
		}
	}
	if err := os.Remove(cfg.ResultPath); err != nil {
		t.Fatal(err)
	}
	if v := w.view(); v.Notice != control.BackupNoticeMissing || v.Last != nil || !v.Enabled {
		t.Errorf("view %+v", v)
	}
	// The weekdays of the schedule set how old a result may be.
	w.cfg.StaleAfter = func() (time.Duration, error) { return 8 * 24 * time.Hour, nil }
	r.result(t, r.now.Add(-5*24*time.Hour), "success", "", "")
	if n := w.view().Notice; n != "" {
		t.Errorf("weekly: notice %q", n)
	}
}

// startBackupService starts a host service that reads a backup that is on, whose last run failed.
func startBackupService(t *testing.T) env { return startBackupServiceAs(t, 4100) }

// startBackupServiceAs is startBackupService with the peer of the user ID uid.
func startBackupServiceAs(t *testing.T, uid uint32) env {
	t.Helper()
	dir := t.TempDir()
	r := &backupRig{dir: dir, now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	r.result(t, r.now.Add(-time.Hour), "exit-code", "backup", "boom")
	snaps := "format=1\ngenerated=" + strconv.FormatInt(r.now.Add(-time.Hour).Unix(), 10) +
		"\nsnapshots=[{\"time\":\"2026-01-01T03:00:00Z\",\"short_id\":\"01234567\",\"summary\":{\"total_bytes_processed\":10240,\"data_added\":2048}}]\n"
	for name, content := range map[string]string{"snapshots": snaps, "service": "", "settings.json": `{"format":1,"target":"disk","keep":{"daily":7,"weekly":4,"monthly":12}}`} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := r.config()
	return startWith(t, func(net.Conn) (uint32, error) { return uid, nil }, func(c *Config) { c.notifySender = &fakeSender{}; c.Backup = &cfg })
}

func TestBackupReadAnswersWithTheResultAndTheSnapshots(t *testing.T) {
	e := startBackupService(t)
	var res control.HostBackupResult
	if err := e.do(control.HostBackupCommand, nil, &res); err != nil {
		t.Fatal(err)
	}
	if !res.Enabled || res.Target != "disk" || res.Notice != control.BackupNoticeFailed {
		t.Errorf("result %+v", res)
	}
	if last := res.Last; last == nil || last.OK || last.FailedStep != "backup" || last.Bytes != 10240 {
		t.Errorf("last %+v", last)
	}
	if len(res.Snapshots) != 1 || res.Snapshots[0].ID != "01234567" || res.Snapshots[0].Added != 2048 || res.SnapshotsAt == nil {
		t.Errorf("snapshots %+v", res.Snapshots)
	}
}

func TestAlertsReadCarriesTheNoticeOfTheBackup(t *testing.T) {
	e := startBackupService(t)
	var alerts control.HostAlertsResult
	if err := e.do(control.HostAlertsCommand, nil, &alerts); err != nil || alerts.BackupNotice != control.BackupNoticeFailed {
		t.Fatalf("alerts %+v %v", alerts, err)
	}
	for _, en := range e.entries(t) {
		if en.Entry.Action != auditlog.OperationAlertsRead || en.Entry.Result != auditlog.ResultSuccess {
			t.Errorf("entry %+v", en.Entry)
		}
	}
}

func TestBackupViewCarriesTheWeeklyCheckCutToPrintableText(t *testing.T) {
	r := newBackupRig(t)
	cfg := r.config()
	cfg.CheckResultPath = filepath.Join(r.dir, "check-result")
	w := &backupWatch{cfg: cfg, now: func() time.Time { return r.now }, state: r.dir, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if res := w.view(); res.Check != nil || res.CheckError != "" {
		t.Fatalf("a check without a result: %+v", res)
	}
	text := "format=1\ntarget=disk\nstarted=" + strconv.FormatInt(r.now.Add(-time.Minute).Unix(), 10) + "\nfinished=" + strconv.FormatInt(r.now.Unix(), 10) +
		"\nservice_result=exit-code\nexit_status=1\nfailed_step=restore\ndata_percent=5\nfiles_wanted=5\nfiles_chosen=4\nfiles_restored=3\nerror=bad\x1b[31m\n"
	if err := os.WriteFile(cfg.CheckResultPath, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	c := w.view().Check
	if c == nil || c.OK || c.FailedStep != "restore" || c.Seconds != 60 || c.FilesChosen != 4 || c.FilesRestored != 3 || c.DataPercent != 5 || c.Error != "bad?[31m" {
		t.Fatalf("check %+v", c)
	}
}

func TestBackupReadForAControlStationHoldsOnlyTheNoticeAndTheResultOfTheLastRun(t *testing.T) {
	e := startBackupServiceAs(t, stationUID)
	var res json.RawMessage
	if err := ask(context.Background(), e.endpoint, testStation, control.HostBackupCommand, nil, &res); err != nil {
		t.Fatal(err)
	}
	var got control.StationBackupResult
	if err := control.DecodeStrict(res, &got); err != nil {
		t.Fatalf("%s: %v", res, err)
	}
	if !got.Enabled || got.Notice != control.BackupNoticeFailed || got.Last == nil || got.Last.Result != control.StationBackupFailed {
		t.Fatalf("answer = %s", res)
	}
	if strings.Contains(string(res), "disk") || strings.Contains(string(res), "snapshots") {
		t.Fatalf("answer leaks more than the reduction: %s", res)
	}
}
