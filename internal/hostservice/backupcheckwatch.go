package hostservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// backupCheckSeenFile holds the result of the weekly check the host service last reported, in the form of
// backupSeenDoc, so a restart of it does not report it again.
const backupCheckSeenFile = "backup-check-notified.json"

// backupCheckWatch reports the result of each run of the weekly check of the backups once: a failed one at once as
// backup-check-failed. A run that ended well is no news. The file is foreign data, like the result of the backup. One
// goroutine drives run.
type backupCheckWatch struct {
	path   string
	now    func() time.Time
	state  string
	submit func(notifier.Event) bool
	log    *slog.Logger
	// seen is the end of the result reported last; known is false without a record of one.
	seen   int64
	known  bool
	loaded bool
	// refused is true when the record file has a format this version does not read; it is never overwritten.
	refused bool
	warned  bool
}

// newBackupCheckWatch is the watch of the check of cfg, nil when cfg names no result of it.
func newBackupCheckWatch(cfg BackupConfig, state string, now func() time.Time, log *slog.Logger) *backupCheckWatch {
	if cfg.CheckResultPath == "" {
		return nil
	}
	return &backupCheckWatch{path: cfg.CheckResultPath, now: now, state: state, log: log}
}

func (w *backupCheckWatch) run(ctx context.Context) {
	t := time.NewTicker(backupInterval)
	defer t.Stop()
	for {
		w.look(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// look reports the result if it is not the one reported last.
func (w *backupCheckWatch) look(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	r, ok, err := backuprun.ReadCheckResult(w.path)
	if err != nil {
		w.warn("the result of the check of the backups cannot be read", err)
		return
	}
	w.warned = false
	if !ok {
		return
	}
	if !w.loaded {
		seen := w.readSeen()
		w.seen, w.known, w.loaded = seen, seen != 0, true
	}
	finished := r.Finished.Unix()
	if w.known && finished == w.seen {
		return
	}
	first := !w.known
	// The record goes first: a restart of the service between the two steps loses a report rather than sending it twice.
	w.seen, w.known = finished, true
	w.save()
	if r.OK() || first && w.now().Sub(r.Finished) > backupMaxAge {
		return
	}
	w.submit(backupCheckEvent(r))
}

// backupCheckEvent is the event of a failed result; the text of restic is cut and shows printable characters only.
func backupCheckEvent(r backuprun.CheckResult) notifier.Event {
	info := &notifier.BackupInfo{Target: backupText(r.Target, 64), FailedStep: backupText(r.FailedStep, 64)}
	if !r.Started.IsZero() {
		info.Seconds = int64(r.Finished.Sub(r.Started).Seconds())
	}
	ev := notifier.Event{Type: notifier.EventBackupCheckFailed, Backup: info, Time: r.Finished,
		Subject: notifier.Subject{Area: "backup-check", Name: info.Target}, Error: backupText(r.Error, maxBackupText)}
	if ev.Error == "" {
		ev.Error = "the run ended with the systemd result " + backupText(r.ServiceResult, 64)
	}
	return ev
}

func (w *backupCheckWatch) readSeen() int64 {
	path := filepath.Join(w.state, backupCheckSeenFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0
	}
	var d backupSeenDoc
	if err == nil {
		if err = formatnum.CheckJSON(path, "schema", data, backupSeenSchema); err == nil && json.NewDecoder(bytes.NewReader(data)).Decode(&d) != nil {
			err = &formatnum.DamagedError{File: path}
		}
	}
	if err != nil {
		w.refused = true
		w.warn("the record of the reported result of the check of the backups is not used", err)
		return 0
	}
	return d.Finished
}

func (w *backupCheckWatch) save() {
	if w.refused {
		return
	}
	data, _ := json.Marshal(backupSeenDoc{Schema: backupSeenSchema, Finished: w.seen})
	if err := os.WriteFile(filepath.Join(w.state, backupCheckSeenFile), append(data, '\n'), 0o600); err != nil {
		w.warn("the record of the reported result of the check of the backups cannot be written", err)
	}
}

func (w *backupCheckWatch) warn(msg string, err error) {
	if !w.warned {
		w.warned = true
		w.log.Warn(msg, "error", err)
	}
}
