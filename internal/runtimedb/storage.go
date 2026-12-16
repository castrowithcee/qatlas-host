package runtimedb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// ErrNoSpace is returned by Compact when the folder of the database has less free space than the file is
// large. The expired rows are deleted before that check.
var ErrNoSpace = errors.New("not enough free space to compact the runtime database")

// FreeFunc returns the bytes a non-root user may still write below dir.
type FreeFunc func(dir string) (uint64, error)

func realFree(dir string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}

// Size is the size of the database file with its write-ahead log.
func (s *Store) Size() (int64, error) {
	var total int64
	for _, p := range []string{s.path, s.path + "-wal"} {
		info, err := os.Stat(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return 0, err
		}
		total += info.Size()
	}
	return total, nil
}

// Oldest is the time of the oldest stored row of any table; ok is false for an empty database.
func (s *Store) Oldest(ctx context.Context) (t time.Time, ok bool, err error) {
	for _, tab := range s.retentions() {
		var ts sql.NullInt64
		if err := s.db.QueryRowContext(ctx, "SELECT MIN("+tab.TimeColumn+") FROM "+tab.Name).Scan(&ts); err != nil {
			return time.Time{}, false, err
		}
		if at := time.Unix(ts.Int64, 0).UTC(); ts.Valid && (!ok || at.Before(t)) {
			t, ok = at, true
		}
	}
	return t, ok, nil
}

// Compact applies the retention at once and then shrinks the file with VACUUM, which needs free space as
// large as the file. free is nil for the real file system. When the space is short it returns the bytes the
// deletion alone freed, which may be none, and ErrNoSpace.
func (s *Store) Compact(ctx context.Context, now time.Time, free FreeFunc) (freed int64, err error) {
	before, err := s.Size()
	if err != nil {
		return 0, err
	}
	if err := s.Prune(ctx, now); err != nil {
		return 0, err
	}
	_ = s.kit.Checkpoint() // a busy log only makes the size look larger
	if free == nil {
		free = realFree
	}
	mid, err := s.Size()
	if err != nil {
		return 0, err
	}
	avail, err := free(filepath.Dir(s.path))
	if err != nil {
		return before - mid, fmt.Errorf("check the free space: %w", err)
	}
	if avail < uint64(mid) {
		return before - mid, ErrNoSpace
	}
	if _, err := s.db.ExecContext(ctx, "VACUUM"); err != nil {
		return before - mid, fmt.Errorf("compact the runtime database: %w", err)
	}
	_ = s.kit.Checkpoint()
	after, err := s.Size()
	return before - after, err
}
