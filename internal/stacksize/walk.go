// Package stacksize measures what a stack takes on the host: its data folder, its volumes, its images, the
// space left for backups. The measurement is bounded and never fails the caller: whatever it could not read or
// finish is marked as a lower bound, and the last result of each stack is stored with a format number.
package stacksize

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Limits bound the measurement of one folder tree.
type Limits struct {
	Time    time.Duration
	Entries int
}

// DefaultLimits keep one tree from holding the host for long: ten seconds and 200 000 directory entries.
var DefaultLimits = Limits{Time: 10 * time.Second, Entries: 200_000}

// Tree adds up the apparent size of the regular files below root. It follows no link and does not count one.
// A folder it cannot read, the end of the time or of the entries, and a canceled ctx end the sum early and set
// AtLeast; none of them is an error. Only a root that does not exist is: fs.ErrNotExist.
//
// shortcut: a read that hangs in the kernel (a dead network mount) is not interrupted, only noticed at the next
// entry; the folders measured here are local.
func Tree(ctx context.Context, root string, lim Limits) (control.SizePart, error) {
	if lim.Time <= 0 {
		lim.Time = DefaultLimits.Time
	}
	if lim.Entries <= 0 {
		lim.Entries = DefaultLimits.Entries
	}
	ctx, cancel := context.WithTimeout(ctx, lim.Time)
	defer cancel()
	var (
		out     control.SizePart
		entries int
		missing bool
	)
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == root && d == nil && errors.Is(err, fs.ErrNotExist) {
				missing = true
				return filepath.SkipAll
			}
			out.AtLeast = true
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		entries++
		if entries > lim.Entries || ctx.Err() != nil {
			out.AtLeast = true
			return filepath.SkipAll
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if d.Type().IsRegular() {
			info, err := d.Info()
			if err != nil {
				out.AtLeast = true
				return nil
			}
			out.Bytes += info.Size()
		}
		return nil
	})
	if missing {
		return control.SizePart{}, fs.ErrNotExist
	}
	return out, nil
}
