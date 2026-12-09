package hostservice

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/securitystore"
	"github.com/castrowithcee/qatlas-host/internal/host/usagehistory"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// The keys of the stores of the host service: the file or folder below the state directory.
const (
	storeMetrics         = MetricsFile
	storeUsageSettings   = usagehistory.SettingsFile
	storeActionLog       = "logs"
	storeSecurity        = securitystore.File
	storeProposals       = "proposals"
	storeProposalCommand = "proposal-commands.json"
	storeHostChannels    = notifier.HostSettingsFile
	storeFollowAllow     = notifier.FollowAllowFile
)

// storageStore is the part of *usagehistory.Store the storage commands use; a store without it is not shown.
type storageStore interface {
	Size() (int64, error)
	Oldest(ctx context.Context) (time.Time, bool, error)
	Compact(ctx context.Context, now time.Time, free usagehistory.FreeFunc) (int64, error)
}

// storage answers the storage commands for the stores of the host service.
type storage struct {
	s     *server
	props *proposals.Store
}

func (st storage) stateDir() string { return filepath.Dir(st.s.logDir) }

// withMetrics runs fn on the open history database. While the history is off no store is open for readers,
// so the file is opened for this one call; a missing file has nothing to show.
func (st storage) withMetrics(ctx context.Context, fn func(storageStore) error) error {
	c := st.s.history
	if c == nil {
		return errHistoryStarting
	}
	c.readMu.RLock()
	defer c.readMu.RUnlock()
	if ss, ok := c.reader.(storageStore); ok {
		return fn(ss)
	}
	if _, err := os.Stat(c.path); err != nil {
		return nil
	}
	cfg, err := st.s.historyCfg.Read()
	if err != nil {
		return historySettingsError(st.s.historyCfg.Path(), err)
	}
	store, err := c.hooks.Open(c.path, cfg)
	if err != nil {
		return historyOpenError(err)
	}
	defer func() { _ = store.Close() }()
	ss, ok := store.(storageStore)
	if !ok {
		return nil
	}
	return fn(ss)
}

// overview lists every store of the host service with its size, oldest entry and retention.
func (st storage) overview(c *call) (any, error) {
	ctx := context.Background()
	var out control.StorageResult
	cfg, cfgErr := st.s.historyCfg.Read()
	err := st.withMetrics(ctx, func(m storageStore) error {
		size, err := m.Size()
		if err != nil {
			return err
		}
		info := control.StorageInfo{Key: storeMetrics, Name: "Usage history", SizeBytes: size}
		if t, ok, err := m.Oldest(ctx); err != nil {
			return err
		} else if ok {
			info.Oldest = &t
		}
		if cfgErr == nil {
			info.Retention = metricsRetention(cfg)
		}
		out.Stores = append(out.Stores, info)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if sec := st.s.security; sec != nil {
		info, err := sec.storageInfo(ctx)
		if err != nil {
			return nil, fmt.Errorf("measure the security store: %w", err)
		}
		out.Stores = append(out.Stores, info)
	}
	for _, f := range []struct{ key, name string }{
		{storeUsageSettings, "Usage history settings"}, {storeProposalCommand, "Switch for proposals of free commands"},
		{storeHostChannels, "Notification channels of the host"}, {storeFollowAllow, "Users whose instance may follow the host channels"},
	} {
		if size, ok := fileSize(filepath.Join(st.stateDir(), f.key)); ok {
			out.Stores = append(out.Stores, control.StorageInfo{Key: f.key, Name: f.name, SizeBytes: size})
		}
	}
	logInfo, _, err := st.logUsage()
	if err != nil {
		return nil, fmt.Errorf("measure the action log: %w", err)
	}
	pu, err := st.props.Usage()
	if err != nil {
		return nil, fmt.Errorf("measure the proposals: %w", err)
	}
	prop := control.StorageInfo{Key: storeProposals, Name: "Proposals of changes", SizeBytes: pu.Size,
		Retention: control.StorageRetention{Seconds: int64(pu.Keep / time.Second), Detail: "closed proposals only"}}
	if !pu.Oldest.IsZero() {
		t := pu.Oldest.UTC()
		prop.Oldest = &t
	}
	out.Stores = append(out.Stores, logInfo, prop)
	return out, nil
}

func fileSize(path string) (int64, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return 0, false
	}
	return info.Size(), true
}

func metricsRetention(c usagehistory.Config) control.StorageRetention {
	d := func(v time.Duration) string { return fmt.Sprintf("%gh", v.Hours()) }
	return control.StorageRetention{Seconds: int64(c.Hours / time.Second),
		Detail: fmt.Sprintf("raw values %s, minutes %s, hours %s", d(c.Raw), d(c.Minutes), d(c.Hours))}
}

// cleanup applies every retention at once and compacts the history database. A store that fails is named
// in the result and does not stop the others.
func (st storage) cleanup(*call) (any, error) {
	ctx := context.Background()
	var out control.StorageCleanupResult
	err := st.withMetrics(ctx, func(m storageStore) error {
		freed, err := m.Compact(ctx, st.s.now(), st.s.storageFree)
		r := control.StorageCleanupInfo{Key: storeMetrics, FreedBytes: max(freed, 0)}
		switch {
		case errors.Is(err, usagehistory.ErrNoSpace):
			r.Code, r.Message = control.CodeNoSpace, "Not enough free space to compact the usage history. Free space in the state directory of at least the size of the database and run the cleanup again. Expired data was deleted."
		case err != nil:
			r.Code, r.Message = control.CodeInternal, fmt.Sprintf("The usage history could not be cleaned up: %v", err)
		}
		out.Stores = append(out.Stores, r)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if sec := st.s.security; sec != nil {
		freed, err := sec.store.Compact(ctx, st.s.now())
		r := control.StorageCleanupInfo{Key: storeSecurity, FreedBytes: max(freed, 0)}
		if err != nil {
			r.Code, r.Message = control.CodeInternal, fmt.Sprintf("The security store could not be cleaned up: %v", err)
		}
		out.Stores = append(out.Stores, r)
	}
	// The log applies its retention when it appends the entry of this very request, so the files it will
	// remove are counted now.
	_, expired, err := st.logUsage()
	if err != nil {
		return nil, fmt.Errorf("measure the action log: %w", err)
	}
	out.Stores = append(out.Stores, control.StorageCleanupInfo{Key: storeActionLog, FreedBytes: expired})
	freed, err := st.props.Cleanup()
	r := control.StorageCleanupInfo{Key: storeProposals, FreedBytes: max(freed, 0)}
	if err != nil {
		r.Code, r.Message = control.CodeInternal, fmt.Sprintf("The proposals could not be cleaned up: %v", err)
	}
	out.Stores = append(out.Stores, r)
	return out, nil
}

// dayFile reports the date of an action log day file name, such as 2030-01-02.jsonl.
func dayFile(name string) (string, bool) {
	date, ok := strings.CutSuffix(name, ".jsonl")
	if !ok {
		return "", false
	}
	_, err := time.Parse(time.DateOnly, date)
	return date, err == nil
}

// logUsage measures the log and the bytes of the day files older than its retention at now.
func (st storage) logUsage() (control.StorageInfo, int64, error) {
	cutoff := st.s.now().UTC().AddDate(0, 0, -auditlog.RetentionDays).Format(time.DateOnly)
	info := control.StorageInfo{Key: storeActionLog, Name: "Action log",
		Retention: control.StorageRetention{Seconds: auditlog.RetentionDays * 24 * 3600}}
	var expired int64
	entries, err := os.ReadDir(st.s.logDir)
	if err != nil {
		if os.IsNotExist(err) {
			return info, 0, nil
		}
		return info, 0, err
	}
	for _, e := range entries {
		date, ok := dayFile(e.Name())
		fi, ferr := e.Info()
		if !ok || ferr != nil || !fi.Mode().IsRegular() {
			continue
		}
		info.SizeBytes += fi.Size()
		if t, _ := time.Parse(time.DateOnly, date); info.Oldest == nil || t.Before(*info.Oldest) {
			info.Oldest = &t
		}
		if date < cutoff {
			expired += fi.Size()
		}
	}
	return info, expired, nil
}
