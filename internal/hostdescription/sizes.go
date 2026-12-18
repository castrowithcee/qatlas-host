package hostdescription

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
)

// sizes measures what the backup saves, one path after the other. A path that takes too long is missing, not shown
// with a part of its size.
func (h Host) sizes(c *collector, n *Needs) {
	ctx, cancel := context.WithTimeout(c.ctx, h.Limits.Sizes)
	defer cancel()
	paths, ok := value(c, "needs.paths", func(context.Context) ([]string, error) { return h.savedPaths() })
	if !ok {
		return
	}
	n.Paths = []Size{}
	sc := c.within(ctx, h.Limits.Path)
	for _, p := range paths {
		if p == backuprun.DockerVolumes {
			h.volumes(sc, n)
		} else if size, ok := value(sc, "needs.paths."+p, func(ctx context.Context) (Size, error) { return h.measure(ctx, p, "") }); ok {
			n.Paths = append(n.Paths, size)
		}
	}
	c.missing = append(c.missing, sc.missing...)
}

// savedPaths are the paths of the backup that exist, their wildcards expanded, without one that lies in another.
func (h Host) savedPaths() ([]string, error) {
	var found []string
	for _, pattern := range h.Settings.IncludeAll() {
		list, err := filepath.Glob(h.path(pattern))
		if err != nil {
			return nil, err
		}
		for _, p := range list {
			found = append(found, path.Join("/", strings.TrimPrefix(p, strings.TrimSuffix(h.path("/"), "/"))))
		}
	}
	slices.Sort(found)
	found = slices.Compact(found)
	return slices.DeleteFunc(slices.Clone(found), func(p string) bool {
		return slices.ContainsFunc(found, func(o string) bool { return strings.HasPrefix(p, strings.TrimSuffix(o, "/")+"/") && p != o })
	}), nil
}

// volumes measures each volume by itself and their folder as the sum, which is missing when one volume is.
func (h Host) volumes(c *collector, n *Needs) {
	const p = backuprun.DockerVolumes
	names, ok := value(c, "needs.volumes", func(context.Context) ([]string, error) {
		entries, err := os.ReadDir(h.path(p))
		var out []string
		for _, e := range entries {
			if e.IsDir() {
				out = append(out, e.Name())
			}
		}
		return out, err
	})
	if !ok {
		c.lost("needs.paths."+p, c.missing[len(c.missing)-1].Reason)
		return
	}
	n.Volumes = []Size{}
	before := len(c.missing)
	total, _ := value(c, "needs.paths."+p, func(ctx context.Context) (Size, error) { return h.measure(ctx, p, p) })
	for _, name := range names {
		s, _ := value(c, "needs.volumes."+name, func(ctx context.Context) (Size, error) { return h.measure(ctx, p+"/"+name, "") })
		if s.Name == "" {
			continue
		}
		s.Name = name
		n.Volumes = append(n.Volumes, s)
		total.Bytes, total.Files = total.Bytes+s.Bytes, total.Files+s.Files
	}
	if len(c.missing) == before {
		n.Paths = append(n.Paths, total)
	} else if total.Name != "" {
		c.lost("needs.paths."+p, c.missing[before].Reason)
	}
}

// measure adds up the regular files below p, a file with several names once. It does not enter the folders directly
// below skip. What vanishes or may not be read meanwhile counts as nothing, as in the backup.
func (h Host) measure(ctx context.Context, p, skip string) (Size, error) {
	out := Size{Name: p}
	exclude := h.Settings.ExcludeAll()
	root := strings.TrimSuffix(h.path("/"), "/")
	type file struct{ dev, ino uint64 }
	seen := map[file]bool{}
	err := filepath.WalkDir(h.path(p), func(full string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return nil
		}
		name := strings.TrimPrefix(full, root)
		if name != p && (excluded(exclude, name) || skip != "" && d.IsDir() && path.Dir(name) == skip) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Nlink > 1 {
			if seen[file{st.Dev, st.Ino}] {
				return nil
			}
			seen[file{st.Dev, st.Ino}] = true
		}
		out.Bytes, out.Files = out.Bytes+info.Size(), out.Files+1
		return nil
	})
	return out, err
}

// excluded reports whether a pattern of the backup leaves the path out.
// shortcut: ** of a pattern counts as *, so the size is an upper bound; follow it when a size has to be exact.
func excluded(patterns []string, p string) bool {
	return slices.ContainsFunc(patterns, func(pattern string) bool {
		ok, _ := path.Match(pattern, p)
		return ok
	})
}
