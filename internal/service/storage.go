package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/changelog"
	"github.com/castrowithcee/qatlas-host/internal/containermetrics"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploylog"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/failurehistory"
	"github.com/castrowithcee/qatlas-host/internal/handover"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
	"github.com/castrowithcee/qatlas-host/internal/stationrecords"
)

// The keys of the stores of an instance, as the inventory of stored formats names them below the state
// directory. Every source keeps its own state and run logs in a folder of its own, so the first two add up
// the sources.
const (
	storeState      = "deploy/state.json"
	storeRuns       = "deploy/runs"
	storeAudit      = "audit"
	storeServiceLog = "service-log"
	storeBackups    = "backups"
	storeChangelog  = "changelog-cache"
	storeRuntime    = runtimedb.File
	storeHandover   = handover.DirName
)

// storagePlainFiles are the stores that are one file with no retention.
var storagePlainFiles = []struct{ key, name string }{
	{"grants.json", "Standing grants"},
	{"notify.json", "Notification settings"},
	{"notify-updates.json", "Notified updates"},
	{"sources.json", "Stack sources"},
	{"window.json", "Maintenance window"},
	{stackLimitsFile, "Limits for stacks"},
	{"sizes.json", "Stack sizes"},
	{notifier.FollowFile, "Following the host channels"},
	{stationAccessFile, "Access of the control stations"},
	{containermetrics.SettingsFile, "Container metrics settings"},
}

// storageService answers the storage commands for the stores of one instance.
type storageService struct {
	stateDir string
	sources  *sourceSet
	logs     *logStore
	backups  Backups
	now      func() time.Time
	// runtime is the runtime database of the instance; nil when it could not be opened.
	runtime *runtimedb.Store
	free    runtimedb.FreeFunc
}

// registerStorage opens the runtime database of the instance and registers the storage commands; a service
// without a state directory has neither. A database that cannot be read or is of a newer format never stops the
// service: the log names it, the doctor reports it, and the instance runs without it. The returned function
// closes the database.
func registerStorage(r *control.Registry, cfg Config, eng *sourceSet, logs *logStore, now func() time.Time, log *slog.Logger) (*metricsParts, func(), error) {
	closeDB := func() {}
	parts := &metricsParts{}
	if cfg.StateDir == "" {
		return parts, closeDB, nil // a service without a state directory keeps nothing
	}
	parts.file = containermetrics.NewSettings(cfg.StateDir)
	s := &storageService{stateDir: cfg.StateDir, sources: eng, logs: logs, backups: cfg.Backups, now: now}
	if db, err := runtimedb.Open(runtimedb.Path(cfg.StateDir)); err != nil {
		log.Warn("the runtime database is not used", "file", runtimedb.Path(cfg.StateDir), "error", err)
	} else {
		s.runtime, closeDB = db, func() { _ = db.Close() }
		parts.db, parts.store, parts.history = db, containermetrics.New(db), failurehistory.New(db)
		if err := parts.file.Apply(db); err != nil {
			log.Warn("the settings file of the container metrics cannot be used; the hourly values are kept for the longest time",
				"file", parts.file.Path(), "error", printable(err.Error()))
		}
		// After a long stop the readings of the last hour are older than their retention, so it is closed first.
		if err := parts.store.Compact(context.Background(), now()); err != nil {
			log.Warn("the hours of the container metrics cannot be closed", "error", err)
		}
		if err := db.Prune(context.Background(), now()); err != nil {
			log.Warn("the retention of the runtime database was not applied", "error", err)
		}
	}
	parts.limits = &limitsService{store: parts.store, now: now}
	return parts, closeDB, errors.Join(registerStorageCommands(r, s), registerContainerMetricsCommands(r, &metricsSettings{file: parts.file, db: parts.db, now: now}),
		registerContainerStatsCommand(r, &statsService{store: parts.store, stackKnown: eng.hasStack, now: now}), registerContainerLimitsCommand(r, parts.limits))
}

// registerStorageCommands registers storage and storage.cleanup. The cleanup is a change, so it needs root.
func registerStorageCommands(r *control.Registry, s *storageService) error {
	if err := r.Register(control.StorageCommand, reading(func(context.Context, json.RawMessage) (any, error) { return s.overview() })); err != nil {
		return err
	}
	return r.Register(control.StorageCleanupCommand, changing(func(context.Context, json.RawMessage) (any, error) { return s.cleanup() }))
}

func storeInfo(key, name string, size int64, oldest time.Time, r control.StorageRetention) control.StorageInfo {
	i := control.StorageInfo{Key: key, Name: name, SizeBytes: size, Retention: r}
	if !oldest.IsZero() {
		t := oldest.UTC()
		i.Oldest = &t
	}
	return i
}

// earlier returns the earlier of two times, ignoring a zero one.
func earlier(a, b time.Time) time.Time {
	if a.IsZero() || !b.IsZero() && b.Before(a) {
		return b
	}
	return a
}

func (s *storageService) overview() (any, error) {
	var u engine.Usage
	for _, src := range s.sources.sources() {
		v := src.eng.Usage()
		u.StateBytes, u.LogBytes = u.StateBytes+v.StateBytes, u.LogBytes+v.LogBytes
		u.Oldest, u.OldestLog = earlier(u.Oldest, v.Oldest), earlier(u.OldestLog, v.OldestLog)
	}
	runs := control.StorageRetention{Count: engine.RunsKept, Detail: "runs per stack, their logs with them"}
	audit, _, err := s.auditUsage()
	if err != nil {
		return nil, fmt.Errorf("measure the action log: %w", err)
	}
	svcSize, svcOldest := s.logs.usage()
	backupSize, _ := treeUsage(filepath.Join(s.stateDir, storeBackups))
	cacheSize, cacheOldest := treeUsage(filepath.Join(s.stateDir, changelogCacheDir))
	out := control.StorageResult{Stores: []control.StorageInfo{
		storeInfo(storeState, "Run history", u.StateBytes, u.Oldest, runs),
		storeInfo(storeRuns, "Run logs", u.LogBytes, u.OldestLog, runs),
		audit,
		storeInfo(storeServiceLog, "Service log", svcSize, svcOldest,
			control.StorageRetention{Seconds: int64(logMaxAge / time.Second), Count: logFileCount, Detail: "files of 1 MiB"}),
		storeInfo(storeBackups, "Backups", backupSize, s.oldestBackup(), control.StorageRetention{Detail: "per stack rules"}),
		storeInfo(storeChangelog, "Release note cache", cacheSize, cacheOldest,
			control.StorageRetention{Seconds: int64(changelog.CacheRetention / time.Second)}),
	}}
	for _, f := range storagePlainFiles {
		if fi, err := os.Stat(filepath.Join(s.stateDir, f.key)); err == nil && fi.Mode().IsRegular() {
			out.Stores = append(out.Stores, storeInfo(f.key, f.name, fi.Size(), time.Time{}, control.StorageRetention{}))
		}
	}
	if size, oldest := treeUsage(filepath.Join(s.stateDir, stationOrdersDir)); size > 0 {
		out.Stores = append(out.Stores, storeInfo(stationOrdersDir, "Orders of control stations", size, oldest, control.StorageRetention{Seconds: int64(stationrecords.KeepFor / time.Second)}))
	}
	if size, oldest := treeUsage(filepath.Join(s.stateDir, storeHandover)); size > 0 {
		out.Stores = append(out.Stores, storeInfo(storeHandover, "Stack handovers", size, oldest, control.StorageRetention{Detail: "until the handover ends"}))
	}
	if s.runtime != nil {
		info, err := s.runtimeInfo()
		if err != nil {
			return nil, fmt.Errorf("measure the runtime database: %w", err)
		}
		out.Stores = append(out.Stores, info)
	}
	return out, nil
}

func (s *storageService) runtimeInfo() (control.StorageInfo, error) {
	size, err := s.runtime.Size()
	if err != nil {
		return control.StorageInfo{}, err
	}
	oldest, ok, err := s.runtime.Oldest(context.Background())
	if err != nil {
		return control.StorageInfo{}, err
	}
	if !ok {
		oldest = time.Time{}
	}
	return storeInfo(storeRuntime, "Runtime data", size, oldest,
		control.StorageRetention{Seconds: int64(s.runtime.Retention() / time.Second), Detail: "per table"}), nil
}

// cleanRuntime applies the retention of every table at once and compacts the file. The error is in the result,
// so the other stores are still cleaned.
func (s *storageService) cleanRuntime() control.StorageCleanupInfo {
	freed, err := s.runtime.Compact(context.Background(), s.now(), s.free)
	r := control.StorageCleanupInfo{Key: storeRuntime, FreedBytes: max(freed, 0)}
	switch {
	case errors.Is(err, runtimedb.ErrNoSpace):
		r.Code, r.Message = control.CodeNoSpace, "Not enough free space to compact the runtime data. Free space in the state directory of at least the size of the database and run the cleanup again. Expired data was deleted."
	case err != nil:
		r.Code, r.Message = control.CodeInternal, fmt.Sprintf("The runtime data could not be cleaned up: %v", err)
	}
	return r
}

// cleanup applies the retention of the action log, the service log, the release note cache and the runtime data at
// once. The run history cuts itself whenever a run ends, and the backups follow the rules of their stack when one is
// made, so neither has anything to apply here.
func (s *storageService) cleanup() (any, error) {
	// The action log applies its retention when it appends the entry of this very request, so the files it
	// will remove are counted now.
	_, expired, err := s.auditUsage()
	if err != nil {
		return nil, fmt.Errorf("measure the action log: %w", err)
	}
	cacheDir := filepath.Join(s.stateDir, changelogCacheDir)
	before, _ := treeUsage(cacheDir)
	changelog.CleanCache(cacheDir, changelog.CacheRetention, s.now())
	after, _ := treeUsage(cacheDir)
	out := control.StorageCleanupResult{Stores: []control.StorageCleanupInfo{
		{Key: storeAudit, FreedBytes: expired},
		{Key: storeServiceLog, FreedBytes: s.logs.cleanup()},
		{Key: storeChangelog, FreedBytes: max(before-after, 0)},
	}}
	if s.runtime != nil {
		out.Stores = append(out.Stores, s.cleanRuntime())
	}
	return out, nil
}

// oldestBackup is the creation time of the oldest complete backup of any stack; zero when there is none.
func (s *storageService) oldestBackup() time.Time {
	if s.backups == nil {
		return time.Time{}
	}
	var oldest time.Time
	entries, _ := os.ReadDir(filepath.Join(s.stateDir, storeBackups))
	for _, e := range entries {
		if !e.IsDir() || !backup.ValidStack(e.Name()) {
			continue
		}
		list, err := s.backups.List(e.Name())
		if err != nil {
			continue
		}
		for _, m := range list {
			if !m.Incomplete {
				oldest = earlier(oldest, m.Created)
			}
		}
	}
	return oldest
}

// auditUsage measures the action log and the bytes of the day files older than its retention.
func (s *storageService) auditUsage() (control.StorageInfo, int64, error) {
	cutoff := s.now().UTC().AddDate(0, 0, -deploylog.RetentionDays).Format(time.DateOnly)
	info := control.StorageInfo{Key: storeAudit, Name: "Action log",
		Retention: control.StorageRetention{Seconds: deploylog.RetentionDays * 24 * 3600}}
	var expired int64
	entries, err := os.ReadDir(filepath.Join(s.stateDir, deploylog.DirName))
	if err != nil {
		if os.IsNotExist(err) {
			return info, 0, nil
		}
		return info, 0, err
	}
	for _, e := range entries {
		date, ok := strings.CutSuffix(e.Name(), ".jsonl")
		day, derr := time.Parse(time.DateOnly, date)
		fi, ferr := e.Info()
		if !ok || derr != nil || ferr != nil || !fi.Mode().IsRegular() {
			continue
		}
		info.SizeBytes += fi.Size()
		if info.Oldest == nil || day.Before(*info.Oldest) {
			info.Oldest = &day
		}
		if date < cutoff {
			expired += fi.Size()
		}
	}
	return info, expired, nil
}

// treeUsage returns the bytes of the regular files below dir and the oldest modification time; a missing
// folder is empty.
func treeUsage(dir string) (size int64, oldest time.Time) {
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			size += fi.Size()
			oldest = earlier(oldest, fi.ModTime())
		}
		return nil
	})
	return size, oldest
}

// usage returns the bytes of the log files and the creation time of the oldest, which its name holds.
func (s *logStore) usage() (size int64, oldest time.Time) {
	for _, n := range s.files() {
		if fi, err := os.Stat(filepath.Join(s.dir, n)); err == nil {
			size += fi.Size()
		}
	}
	if all := s.files(); len(all) > 0 {
		if ns, err := strconv.ParseInt(strings.TrimSuffix(all[0], ".jsonl"), 10, 64); err == nil {
			oldest = time.Unix(0, ns)
		}
	}
	return size, oldest
}

// cleanup applies the count and the age limit now and returns the bytes it removed. It does what the next
// rotation would do, so it takes nothing the store would keep.
func (s *logStore) cleanup() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	before, _ := s.usage()
	s.prune(slices.DeleteFunc(s.files(), func(n string) bool { return !s.usable(n) }))
	after, _ := s.usage()
	return max(before-after, 0)
}
