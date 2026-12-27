package persistence

import (
	"errors"
	"path"
	"slices"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

// systemUnitDirs are the folders systemd loads the units of the system and those for all users from. Those below /run are
// left out: generators fill them again at every start, and what else lies there is gone after one.
var systemUnitDirs = []string{
	"/etc/systemd/system", "/etc/systemd/system.control", "/etc/systemd/system.attached",
	"/usr/local/lib/systemd/system", "/usr/lib/systemd/system", "/lib/systemd/system",
	"/etc/systemd/user", "/usr/local/lib/systemd/user", "/usr/local/share/systemd/user", "/usr/lib/systemd/user", "/usr/share/systemd/user",
}

// userUnitDirs are those of a single account, below its home.
var userUnitDirs = []string{".config/systemd/user", ".config/systemd/user.control", ".local/share/systemd/user"}

// systemUnitDirs are the folders of the host, without /lib where it is /usr/lib.
func (l *look) systemUnitDirs() []string {
	var out []string
	for _, dir := range systemUnitDirs {
		if l.s.merged(dir) == dir {
			out = append(out, dir)
		}
	}
	return out
}

// unitFolder is a folder with units; owner is the account it belongs to and left what the look still does for it, both nil
// for the system.
type unitFolder struct {
	dir   string
	owner *account
	left  *budget
}

// budget bounds the work for one account.
type budget struct{ traces, names int }

func isUnit(name string) bool {
	return strings.HasSuffix(name, ".service") || strings.HasSuffix(name, ".timer")
}

// isDropInFolder also takes the folders for all units of a type, service.d and timer.d.
func isDropInFolder(name string) bool {
	unit, ok := strings.CutSuffix(name, ".d")
	return ok && (isUnit(unit) || unit == "service" || unit == "timer")
}

func isLink(err error) bool { return errors.Is(err, nofollow.ErrLink) }

// userUnits reads the units of one account. The path to the home is the administrator's, so a link of root there is
// followed; below the home none is.
func (l *look) userUnits(a account) {
	if a.home == "" {
		return
	}
	home := l.home(a.home)
	left := budget{maxUserTraces, maxUserNames}
	for _, dir := range userUnitDirs {
		l.units(unitFolder{dir: path.Join(home, dir), owner: &a, left: &left})
	}
}

// home is the home with the links in its path resolved that belong to root.
func (l *look) home(home string) string {
	at := ""
	rest := strings.Split(strings.TrimPrefix(home, "/"), "/")
	for hops := 0; len(rest) > 0; {
		next := at + "/" + rest[0]
		rest = rest[1:]
		e, err := l.s.stat(next)
		if err != nil || !e.is(unix.S_IFLNK) || e.uid != 0 {
			at = next
			continue
		}
		if hops++; hops > 8 {
			return home
		}
		rest = append(strings.Split(strings.TrimPrefix(leadsTo(next, e.target), "/"), "/"), rest...)
		at = ""
	}
	return at
}

// units adds the units in the folder and their drop-ins.
func (l *look) units(u unitFolder) {
	l.eachUnit(u, u.dir, func(d *nofollow.Dir, name string) bool {
		switch {
		case isUnit(name):
			return l.unit(u, d, path.Join(u.dir, name))
		case isDropInFolder(name):
			dir := path.Join(u.dir, name)
			l.eachUnit(u, dir, func(d *nofollow.Dir, name string) bool {
				return !strings.HasSuffix(name, ".conf") || l.unit(u, d, path.Join(dir, name))
			})
		}
		return true
	})
}

// eachUnit calls do for the names in a folder with units until it returns false, which leaves the rest unread.
func (l *look) eachUnit(u unitFolder, dir string, do func(d *nofollow.Dir, name string) bool) {
	d := l.openUnits(u, dir)
	if d == nil {
		return
	}
	defer d.Close()
	limit := maxNames
	if u.left != nil {
		limit = u.left.names
	}
	list, more, err := names(d, limit)
	if u.left != nil {
		u.left.names -= len(list)
	}
	for _, name := range list {
		if !do(d, name) {
			more = true
			break
		}
	}
	if err != nil || more {
		l.missed(dir)
	}
}

func (l *look) openUnits(u unitFolder, dir string) *nofollow.Dir {
	d, at, err := l.s.open(dir)
	if err == nil {
		return d
	}
	user := ""
	if u.owner != nil {
		user = u.owner.name
	}
	l.unopened(KindUnit, dir, at, user, err)
	return nil
}

// unit adds the unit or drop-in file in the opened folder d. It reports false when its account has too many.
func (l *look) unit(u unitFolder, d *nofollow.Dir, file string) bool {
	e, err := l.s.entry(d, file)
	if err != nil || e.is(unix.S_IFDIR) {
		return true // gone in the meantime, or nothing systemd reads
	}
	f := found{Trace: Trace{Kind: KindUnit, Path: file, User: l.userName(e.uid)}, path: file, file: file, written: e.written}
	if u.owner != nil {
		f.User, f.ofUser = u.owner.name, true
	}
	if e.is(unix.S_IFLNK) {
		if !l.unitLink(u, &f, e.target) {
			return true
		}
	} else if data, err := read(d, path.Base(file), u.maxFile(), l.mayRead(u, file)); err == nil {
		f.sums(data)
		f.Digest = f.sha256
		if u.owner == nil && e.uid == 0 {
			f.Own = l.s.Own != nil && l.s.Own(file, data)
			if snap := snapOf(path.Base(file), data); l.snaps[snap] && systemConfig(path.Dir(file)) {
				f.Snap = snap
			}
		}
	}
	if u.left != nil {
		if u.left.traces == 0 {
			return false
		}
		u.left.traces--
	}
	l.add(f)
	return true
}

func (u unitFolder) maxFile() int64 {
	if u.owner != nil {
		return maxUserFile
	}
	return maxTextFile
}

// systemConfig are the two folders snapd writes units to.
func systemConfig(dir string) bool { return dir == "/etc/systemd/system" || dir == "/etc/systemd/user" }

// unitLink fills in where the link f leads. It reports false for one that brings no unit of its own: it switches a unit
// off, or only gives another name to a unit of a folder that is looked at anyway.
func (l *look) unitLink(u unitFolder, f *found, to string) bool {
	target := leadsTo(f.path, to)
	if target == "/dev/null" {
		return false
	}
	f.Target, f.Digest = to, sum([]byte(to))
	dirs := l.systemUnitDirs()
	if u.owner != nil {
		dirs = append(dirs, path.Dir(f.path))
	} else {
		target = l.s.follow(target)
	}
	f.file = l.s.merged(target)
	if slices.Contains(dirs, path.Dir(f.file)) && isUnit(path.Base(f.file)) && isUnit(path.Base(f.path)) {
		return false
	}
	// The target of a link of a user is not read: it could be any file of the host.
	if u.owner == nil {
		if data, err := l.s.readPath(f.file, maxTextFile); err == nil {
			f.sums(data)
			f.Digest = f.sha256
		}
	}
	return true
}

// mayRead keeps a file out that a user put into the own folder as a second name of a file of someone else.
func (l *look) mayRead(u unitFolder, file string) func(*syscall.Stat_t) bool {
	if u.owner == nil {
		return nil
	}
	return func(st *syscall.Stat_t) bool {
		uid := l.s.uidOf(file, st.Uid)
		return uid == u.owner.uid || uid == 0 && st.Nlink == 1
	}
}
