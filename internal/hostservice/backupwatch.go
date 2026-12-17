package hostservice

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const (
	// backupInterval is the time between two looks at the result of the regular backup. A look opens one small file.
	backupInterval = time.Minute
	// backupMaxAge is how old a result may be to be reported when the host service has no record of one: older ones
	// are history, not news.
	backupMaxAge = 24 * time.Hour
	// backupSeenFile holds the result the host service last reported, so a restart of it does not report it again.
	backupSeenFile   = "backup-notified.json"
	backupSeenSchema = 1
	// maxBackupText bounds the text of the result a request or an event carries; restic wrote it.
	maxBackupText = 300
)

// backupSeenDoc is the content of the record file: the end of the last result reported, as Unix time.
type backupSeenDoc struct {
	Schema   int   `json:"schema"`
	Finished int64 `json:"finished"`
}

// backupWatch reports the result of each run of the regular backup once, backup-failed at once and backup-done
// collected, and answers what the result and the snapshots of the last run are. The files are foreign data: the unit
// of the backup wrote them as root, but only their format is trusted. One goroutine drives run.
type backupWatch struct {
	cfg    BackupConfig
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

func (w *backupWatch) run(ctx context.Context) {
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
func (w *backupWatch) look(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	r, ok, err := backuprun.ReadResult(w.cfg.ResultPath)
	if err != nil {
		w.warn("the result of the regular backup cannot be read", err)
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
	if first && w.now().Sub(r.Finished) > backupMaxAge {
		return
	}
	w.submit(backupEvent(r, w.failedDumps(r)))
}

// maxDumpsFailed bounds how many failed dumps an event names.
const maxDumpsFailed = 10

// failedDumps names the dumps that failed in the run of r as stack/service, cut and printable. The summary of the dumps
// belongs to the run when it ended between the start and the end of it; an older one is of an earlier run, and a
// summary that cannot be read is no news.
func (w *backupWatch) failedDumps(r backuprun.Result) []string {
	if w.cfg.DumpsPath == "" || r.Started.IsZero() {
		return nil
	}
	d, ok, err := backuprun.ReadDumps(w.cfg.DumpsPath)
	if err != nil {
		w.warn("the summary of the dumps cannot be read", err)
		return nil
	}
	if !ok || d.Finished.Before(r.Started) || d.Finished.After(r.Finished) {
		return nil
	}
	var out []string
	for _, e := range d.Failed() {
		name := e.Stack
		if e.State == backuprun.DumpUnreachable {
			name = "the databases of the " + e.Engine + " engine"
		} else if e.Service != "" {
			name += "/" + e.Service
		}
		if len(out) == maxDumpsFailed {
			return append(out, "and more")
		}
		out = append(out, backupText(name, 64))
	}
	return out
}

// backupEvent is the event of a result and the dumps that failed before it; the text of restic is cut and shows
// printable characters only. A run that saved the scope but lacks dumps is reported as a failure at the step dumps.
func backupEvent(r backuprun.Result, dumpsFailed []string) notifier.Event {
	info := &notifier.BackupInfo{Target: backupText(r.Target, 64), FailedStep: backupText(r.FailedStep, 64), Seconds: int64(r.Duration().Seconds()),
		DumpsFailed: dumpsFailed}
	if r.OK() && len(dumpsFailed) > 0 {
		info.FailedStep = notifier.FailedStepDumps
	}
	if r.Summary != nil {
		info.Bytes, info.Added = r.Summary.TotalBytesProcessed, r.Summary.DataAdded
	}
	ev := notifier.Event{Type: notifier.EventBackupDone, Backup: info, Time: r.Finished, Subject: notifier.Subject{Area: "backup", Name: info.Target}}
	if !r.OK() || len(dumpsFailed) > 0 {
		ev.Type = notifier.EventBackupFailed
		ev.Error = backupText(r.Error, maxBackupText)
		if ev.Error == "" && !r.OK() {
			ev.Error = "the run ended with the systemd result " + backupText(r.ServiceResult, 64)
		}
	}
	return ev
}

// backupText cuts s to n characters and replaces what a terminal would act on.
func backupText(s string, n int) string {
	s = maskText(s)
	if utf8.RuneCountInString(s) > n {
		s = string([]rune(s)[:n]) + "..."
	}
	return s
}

// readSeen returns the end of the result in the record file, or 0 when there is none or it cannot be used.
func (w *backupWatch) readSeen() int64 {
	path := filepath.Join(w.state, backupSeenFile)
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
		w.warn("the record of the reported backup result is not used", err)
		return 0
	}
	return d.Finished
}

func (w *backupWatch) save() {
	if w.refused {
		return
	}
	data, _ := json.Marshal(backupSeenDoc{Schema: backupSeenSchema, Finished: w.seen})
	if err := os.WriteFile(filepath.Join(w.state, backupSeenFile), append(data, '\n'), 0o600); err != nil {
		w.warn("the record of the reported backup result cannot be written", err)
	}
}

func (w *backupWatch) warn(msg string, err error) {
	if !w.warned {
		w.warned = true
		w.log.Warn(msg, "error", err)
	}
}

// view reads what a request tells about the regular backup: its settings, the result and the snapshots of the last
// run, and the notice for the Overview.
func (w *backupWatch) view() control.HostBackupResult {
	res := control.HostBackupResult{Snapshots: []control.HostBackupSnapshot{}}
	if _, err := os.Stat(w.cfg.ServicePath); err == nil {
		res.Enabled = true
	}
	if s, _, err := backuprun.ReadSettings(w.cfg.SettingsPath); err == nil {
		res.Target = backupText(s.Target, 64)
	}
	var last *backuprun.Result
	r, ok, err := backuprun.ReadResult(w.cfg.ResultPath)
	switch {
	case err != nil:
		res.ResultError = backupText(err.Error(), maxBackupText)
	case ok:
		last = &r
		run := &control.HostBackupRun{Target: backupText(r.Target, 64), Finished: r.Finished, Seconds: int64(r.Duration().Seconds()), OK: r.OK(),
			FailedStep: backupText(r.FailedStep, 64), ServiceResult: backupText(r.ServiceResult, 64), Error: backupText(r.Error, maxBackupText)}
		if r.Summary != nil {
			run.Bytes, run.Added = r.Summary.TotalBytesProcessed, r.Summary.DataAdded
		}
		run.DumpsFailed = w.failedDumps(r)
		res.Last = run
		res.SnapshotsError = backupText(r.SnapshotsError, maxBackupText)
	}
	w.viewCheck(&res)
	list, ok, err := backuprun.ReadSnapshots(w.cfg.SnapshotsPath)
	switch {
	case err != nil:
		res.SnapshotsError = cmp.Or(res.SnapshotsError, backupText(err.Error(), maxBackupText))
	case ok:
		at := list.Generated
		res.SnapshotsAt = &at
		for i, s := range list.List {
			if i == control.HostBackupMaxSnapshots {
				res.SnapshotsMore = len(list.List) - i
				break
			}
			e := control.HostBackupSnapshot{ID: s.ID, Time: s.Time, Host: backupText(s.Host, 255)}
			if s.Summary != nil {
				e.Bytes, e.Added = s.Summary.TotalBytesProcessed, s.Summary.DataAdded
			}
			res.Snapshots = append(res.Snapshots, e)
		}
	}
	if res.Enabled {
		stale := backuprun.StaleAfter(nil)
		if w.cfg.StaleAfter != nil {
			if d, err := w.cfg.StaleAfter(); err == nil {
				stale = d
			}
		}
		res.Notice = backuprun.Notice(last, w.now(), stale)
	}
	return res
}

// backupRead answers with the regular backup as the files of its last run tell it.
func (s *server) backupRead(c *call) (any, error) {
	res := control.HostBackupResult{Snapshots: []control.HostBackupSnapshot{}}
	if s.backup != nil {
		res = s.backup.view()
	}
	if c.forStation {
		return res.ForStation(), nil
	}
	return res, nil
}

// viewCheck adds the last result of the weekly check, if the host service watches it.
func (w *backupWatch) viewCheck(res *control.HostBackupResult) {
	if w.cfg.CheckResultPath == "" {
		return
	}
	c, ok, err := backuprun.ReadCheckResult(w.cfg.CheckResultPath)
	switch {
	case err != nil:
		res.CheckError = backupText(err.Error(), maxBackupText)
	case ok:
		run := &control.HostBackupCheck{Target: backupText(c.Target, 64), Finished: c.Finished, OK: c.OK(), Skipped: c.RestoreSkipped(),
			FailedStep: backupText(c.FailedStep, 64), ServiceResult: backupText(c.ServiceResult, 64), Error: backupText(c.Error, maxBackupText),
			DataPercent: c.DataPercent, FilesWanted: c.FilesWanted, FilesChosen: c.FilesChosen, FilesRestored: c.FilesRestored}
		if !c.Started.IsZero() {
			run.Seconds = int64(c.Finished.Sub(c.Started).Seconds())
		}
		res.Check = run
	}
}
