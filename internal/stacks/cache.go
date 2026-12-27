package stacks

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// racyAge is how old the last change of a file must be before its metadata vouch for its content: a second change
// within the resolution of the file system's clock could leave them as they are.
const racyAge = 2 * time.Second

// Cache reads the stacks of one working copy again and again and parses only those whose files changed. It keeps a
// stack that could be read, with the metadata of every file and path the reading rests on. The stacks it returns share
// their maps and slices with later ones, so nobody changes them. The zero value is ready; it is safe for concurrent use.
type Cache struct {
	mu     sync.Mutex
	dir    string
	stacks map[string]cachedStack // by folder
	now    func() time.Time       // nil means time.Now; tests only
}

type cachedStack struct {
	stack Stack
	size  int64
	files []fileStamp
}

// fileStamp is what the metadata of a path were. A place is a path of which only the kind counts, not the content.
type fileStamp struct {
	path  string
	place bool
	meta  fileMeta
}

type fileMeta struct {
	mode         fs.FileMode // 0 when the path does not exist
	ino          uint64
	size         int64
	mtime, ctime int64
}

func metaOf(path string, place bool) (fileMeta, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return fileMeta{}, nil
	}
	if err != nil {
		return fileMeta{}, err
	}
	m := fileMeta{mode: info.Mode()}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return m, errors.New("the file system gives no inode")
	}
	m.ino = st.Ino
	if place {
		m.mode = info.Mode().Type() | 1 // 1 tells it from a path that does not exist
		return m, nil
	}
	m.size, m.mtime, m.ctime = info.Size(), info.ModTime().UnixNano(), st.Ctim.Nano()
	return m, nil
}

// LoadKnown is the LoadKnown of the package with what the cache still knows.
func (c *Cache) LoadKnown(dir string, known func(folder string) bool) ([]Stack, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dir != dir {
		c.dir, c.stacks = dir, nil
	}
	now := time.Now
	if c.now != nil {
		now = c.now
	}
	old := c.stacks
	c.stacks = make(map[string]cachedStack, len(old))
	return loadWithin(dir, known, MaxReadStacks, MaxReadBytes, func(folder string, load func() (Stack, int64, bool)) (Stack, int64, bool) {
		if e, ok := old[folder]; ok && e.fresh() {
			c.stacks[folder] = e
			return e.stack, e.size, true
		}
		before := now()
		st, size, ok := load()
		if ok && st.Err == nil && st.EnvErr == nil {
			if files, ok := stampsOf(dir, st, before); ok {
				c.stacks[folder] = cachedStack{stack: st, size: size, files: files}
			}
		}
		return st, size, ok
	})
}

func (e cachedStack) fresh() bool {
	for _, f := range e.files {
		if m, err := metaOf(f.path, f.place); err != nil || m != f.meta {
			return false
		}
	}
	return true
}

// stampsOf takes the metadata of what the reading of st, begun at before, rests on: the entries of the stack folder, its
// .env, compose files and settings, every file they refer to, and what stands at the paths of its bind mounts. It
// gives none while one of them may have changed since.
func stampsOf(root string, st Stack, before time.Time) ([]fileStamp, bool) {
	var out []fileStamp
	seen := map[string]bool{}
	add := func(path string, place bool) bool {
		if seen[path] {
			return true
		}
		seen[path] = true
		m, err := metaOf(path, place)
		if err != nil {
			return false
		}
		out = append(out, fileStamp{path, place, m})
		newest := max(m.mtime, m.ctime)
		return place || newest < before.Add(-racyAge).UnixNano()
	}
	ok := add(st.Dir, false) && add(filepath.Join(st.Dir, envFile), false)
	for _, f := range st.basis.own {
		ok = ok && add(filepath.Join(st.Dir, f), false)
	}
	for _, f := range st.ComposeFiles {
		ok = ok && add(filepath.Join(st.Dir, f), false)
	}
	for _, f := range append([]string{SettingsPath(st.Name)}, st.Refs.Files...) {
		ok = ok && add(filepath.Join(root, f), false)
	}
	for _, p := range st.basis.mounts {
		// A link on the way changes what stands at the path as much as the path itself.
		for ; ok && p != "." && p != "/"; p = filepath.Dir(p) {
			ok = add(filepath.Join(root, p), true)
		}
	}
	return out, ok
}

// basis is what the reading of a stack looked at and the other fields of Stack do not tell.
type basis struct {
	// own are the compose files Compose finds without the settings, relative to the stack folder.
	own []string
	// mounts are the paths of the bind mounts whose kind was looked up, from the repository root.
	mounts []string
}
