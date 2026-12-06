package usagehistory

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
var ErrNoSpace = errors.New("not enough free space to compact the usage history")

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

// Oldest is the time of the oldest stored row of any tier; ok is false for an empty database.
func (s *Store) Oldest(ctx context.Context) (t time.Time, ok bool, err error) {
	var ts sql.NullInt64
	err = s.db.QueryRowContext(ctx, `SELECT MIN(m) FROM (SELECT MIN(ts) AS m FROM raw UNION ALL
		SELECT MIN(ts) FROM minute UNION ALL SELECT MIN(ts) FROM hour)`).Scan(&ts)
	if err != nil || !ts.Valid {
		return time.Time{}, false, err
	}
	return time.Unix(ts.Int64, 0).UTC(), true, nil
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
	s.checkpoint()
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
		return before - mid, fmt.Errorf("compact the usage history: %w", err)
	}
	s.checkpoint()
	after, err := s.Size()
	return before - after, err
}

// checkpoint folds the log into the file, so Size shows what the file really holds. A busy log only makes
// the size look larger, so its error is dropped.
func (s *Store) checkpoint() { _ = s.kit.Checkpoint() }
