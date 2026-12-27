package pkgmgr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// FileOwner is the package that brought a file of the host.
type FileOwner struct {
	Package string
	// MD5 and SHA256 are the checksums of the content the package brought, in hex, as far as the package manager keeps
	// them. Both are empty for a link, for a file the package only names and for a package without checksums.
	MD5, SHA256 string
	// Generated says that no package lists the file, but an installation script of Package names its path.
	Generated bool
}

// maxOwnerPaths bounds one question.
const maxOwnerPaths = 20000

// packageFiles is how one package manager knows its files.
type packageFiles struct {
	// owners answers for the canonical paths in want.
	owners func(ctx context.Context, env Env, want map[string]bool, canon func(string) string) (map[string]FileOwner, error)
	// verify compares the files with the packages, see VerifyPrograms.
	verify func(ctx context.Context, env Env, run VerifyTool, canon func(string) string) (verified, error)
	// inventory reads every file of every package, scripts what the installation scripts of packages say.
	inventory func(ctx context.Context, env Env, canon func(string) string) (Inventory, error)
	scripts   func(ctx context.Context, env Env, packages []string) ([]byte, error)
	// locks are held while packages change; data are the files such a change writes last.
	locks, data []string
}

var packageFilesOf = map[string]packageFiles{
	"apt": {dpkgOwners, verifyDpkg, dpkgInventory, dpkgScripts, []string{"var/lib/dpkg/lock-frontend", "var/lib/dpkg/lock"}, []string{dpkgStatus}},
	"dnf": {rpmOwners, verifyRpm, rpmInventory, rpmScripts, []string{"var/lib/rpm/.rpm.lock"}, []string{"var/lib/rpm/rpmdb.sqlite", "var/lib/rpm/rpmdb.sqlite-wal"}},
}

// FileOwners returns the package of each path that one brought. A path nobody brought is missing from the map. It reads
// only the database of the package manager on the host. With a merged /usr, /lib/x and /usr/lib/x are the same file.
func FileOwners(ctx context.Context, env Env, paths []string) (map[string]FileOwner, error) {
	be := Detect(env)
	if be == nil {
		return nil, ErrUnsupported
	}
	if len(paths) > maxOwnerPaths {
		return nil, fmt.Errorf("the packages of %d files were asked for, more than %d", len(paths), maxOwnerPaths)
	}
	out := map[string]FileOwner{}
	if len(paths) == 0 {
		return out, nil
	}
	canon := usrMerged(env.FS)
	want := make(map[string]bool, len(paths))
	for _, p := range paths {
		want[canon(p)] = true
	}
	have, err := packageFilesOf[be.Name()].owners(ctx, env, want, canon)
	if err != nil {
		return nil, err
	}
	for _, p := range paths {
		if o, ok := have[canon(p)]; ok {
			out[p] = o
		}
	}
	return out, nil
}

// FileDatabase says whether packages change right now and when their database changed last. While they change, files are on
// the host that the database does not list yet; two answers with the same time enclose a read without a change.
func FileDatabase(env Env) (busy bool, changed time.Time, err error) {
	be := Detect(env)
	if be == nil {
		return false, changed, ErrUnsupported
	}
	files := packageFilesOf[be.Name()]
	for _, name := range files.locks {
		held, err := lockHeld(env.FS, name)
		if err != nil {
			return false, changed, err
		}
		busy = busy || held
	}
	for _, name := range files.data {
		if fi, err := fs.Stat(env.FS, name); err == nil && fi.ModTime().After(changed) {
			changed = fi.ModTime()
		}
	}
	return busy, changed, nil
}

// lockHeld asks the kernel whether another process holds an exclusive record lock on the file, without taking one.
func lockHeld(fsys fs.FS, name string) (bool, error) {
	f, err := fsys.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	real, ok := f.(interface{ Fd() uintptr })
	if !ok {
		return false, nil
	}
	lock := unix.Flock_t{Type: unix.F_WRLCK}
	if err := unix.FcntlFlock(real.Fd(), unix.F_GETLK, &lock); err != nil {
		return false, fmt.Errorf("read the lock %s: %w", name, err)
	}
	// Who only reads the database, as rpm does for a query, holds a shared lock.
	return lock.Type == unix.F_WRLCK, nil
}

// usrMerged returns the one name of a path on a host whose /bin, /lib and the like are links into /usr.
func usrMerged(fsys fs.FS) func(string) string {
	var merged []string
	for _, dir := range []string{"bin", "sbin", "lib", "lib32", "lib64", "libx32"} {
		if to, err := fs.ReadLink(fsys, dir); err == nil && strings.TrimPrefix(to, "/") == "usr/"+dir {
			merged = append(merged, "/"+dir+"/")
		}
	}
	return func(p string) string {
		for _, m := range merged {
			if strings.HasPrefix(p, m) {
				return "/usr" + p
			}
		}
		return p
	}
}

var hexSum = regexp.MustCompile(`^[0-9a-f]{32}(?:[0-9a-f]{32})?$`)

// setSum keeps a checksum by its length; of other kinds, which are rare, the package counts as having none.
func (o *FileOwner) setSum(sum string) {
	switch {
	case !hexSum.MatchString(sum):
	case len(sum) == 32:
		o.MD5 = sum
	default:
		o.SHA256 = sum
	}
}

// eachLine calls do for each line of data without its end.
func eachLine(data []byte, do func(line []byte)) {
	for len(data) > 0 {
		line, rest, _ := bytes.Cut(data, []byte("\n"))
		do(line)
		data = rest
	}
}
