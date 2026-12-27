package stacks

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// The technical bounds of one reading of a working copy, a guard against a broken repository. They lie far above
// the highest number of stacks a deploy service can be set to, and they never keep a known stack from being read.
const (
	MaxReadStacks = 10000
	MaxReadBytes  = 128 << 20

	// maxIgnored bounds Stack.Ignored.
	maxIgnored = 256
)

// ErrNotRead is the Err of a stack folder beyond the technical bounds: it is listed under its folder name, so that
// the number of stacks stays true, and nothing of it is read.
var ErrNotRead = errors.New("the working copy holds more than qhost reads at once, so this stack is not read")

// Load reads every stack below dir. When the root of dir holds a compose file, dir is one root stack and its
// subfolders are not read as stacks. Otherwise every subfolder with a compose file is a stack; hidden
// folders, symlinked folders and folders without a compose file are skipped. It fails only when dir itself
// cannot be read; a stack that cannot be read comes back with Err set. The folders beyond MaxReadStacks or
// MaxReadBytes come back with ErrNotRead.
func Load(dir string) ([]Stack, error) { return LoadKnown(dir, nil) }

// LoadKnown is Load for a working copy whose known folders are read whatever the bounds say. known is asked only
// about folders beyond them; nil knows none.
func LoadKnown(dir string, known func(folder string) bool) ([]Stack, error) {
	return loadWithin(dir, known, MaxReadStacks, MaxReadBytes, readFolder)
}

// folderReader returns the stack of a folder and how much of the working copy it takes to read it; load reads it.
type folderReader func(folder string, load func() (Stack, int64, bool)) (st Stack, size int64, ok bool)

func readFolder(_ string, load func() (Stack, int64, bool)) (Stack, int64, bool) { return load() }

func loadWithin(dir string, known func(folder string) bool, maxStacks int, maxBytes int64, read folderReader) ([]Stack, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read stacks directory: %w", err)
	}
	settings := func(project string) (*Rules, error) { return readSettings(dir, project) }
	if s, ok := loadStack(dir, RootFolder, settings); ok && isRootStack(dir, s) {
		s.Ignored = ignoredFolders(dir, entries)
		return []Stack{s}, nil
	}
	var stacks, unread []Stack
	var size int64
	for _, e := range entries {
		name := e.Name()
		if !isStackDir(e) {
			continue
		}
		if (len(stacks) >= maxStacks || size >= maxBytes) && (known == nil || !known(name)) {
			if path := filepath.Join(dir, name); hasAnyCompose(path) {
				unread = append(unread, Stack{Name: name, Folder: name, Dir: path, Env: map[string]string{}, Err: ErrNotRead})
			}
			continue
		}
		s, n, ok := read(name, func() (Stack, int64, bool) {
			s, ok := loadStack(dir, name, settings)
			if !ok {
				return s, 0, false
			}
			return s, readSize(dir, s), true
		})
		if ok {
			stacks = append(stacks, s)
			size += n
		}
	}
	// The stacks that were not read come last, so that none of them takes a name from one that was.
	stacks = append(stacks, unread...)
	owner := map[string]string{}
	for i := range stacks {
		st := &stacks[i]
		if first, taken := owner[st.Name]; taken {
			st.Err = fmt.Errorf("stack %s: the project name %q is already used by the folder %s", st.Name, st.Name, first)
			continue
		}
		owner[st.Name] = st.Folder
	}
	sort.Slice(stacks, func(i, j int) bool { return stacks[i].Name < stacks[j].Name })
	return stacks, nil
}

// readSize is about how much of the working copy was read for the stack: its own files, each up to MaxFileSize.
func readSize(root string, s Stack) int64 {
	files := []string{filepath.Join(s.Dir, envFile), filepath.Join(root, SettingsPath(s.Name))}
	names := s.ComposeFiles
	if len(names) == 0 {
		// A stack that failed early does not tell its files.
		if names, _ = composeFiles(s.Dir, s.Env, nil); len(names) == 0 {
			names = defaultComposeNames
		}
	}
	for _, f := range names {
		files = append(files, filepath.Join(s.Dir, f))
	}
	var n int64
	for _, f := range files {
		if info, err := os.Lstat(f); err == nil && info.Mode().IsRegular() {
			n += min(info.Size(), MaxFileSize)
		}
	}
	return n
}

// isStackDir reports whether the entry of the repository root may be a stack folder.
func isStackDir(e os.DirEntry) bool {
	// e.IsDir is false for symlinks: a link is never followed out of the working copy.
	return !strings.HasPrefix(e.Name(), ".") && e.IsDir()
}

// isRootStack reports whether s, read from the root of dir, is a stack. The root's own compose files count, or
// those of its settings when they exist there; a root that holds none, broken or not, keeps the subfolder
// layout, so settings or a broken .env meant for a subfolder stack never hide the other stacks.
func isRootStack(dir string, s Stack) bool {
	return len(s.ComposeFiles) > 0 || hasAnyCompose(dir) || s.Env["COMPOSE_FILE"] != ""
}

// ignoredFolders lists the subfolders of a root stack that would be stacks of their own, found as Load finds
// stacks but without settings, at most maxIgnored.
func ignoredFolders(dir string, entries []os.DirEntry) []string {
	var out []string
	for _, e := range entries {
		if len(out) == maxIgnored {
			break
		}
		if !isStackDir(e) {
			continue
		}
		if _, ok := loadStack(dir, e.Name(), func(string) (*Rules, error) { return nil, nil }); ok {
			out = append(out, e.Name())
		}
	}
	return out
}
