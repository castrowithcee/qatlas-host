package persistence

import (
	"errors"
	"io/fs"
	"regexp"
	"strings"

	"golang.org/x/sys/unix"
)

// cronTables are single tables of the system, cronFolders hold tables (cron.d) or the programs cron runs.
var (
	cronTables  = []string{"/etc/crontab", "/etc/anacrontab"}
	cronFolders = []string{"/etc/cron.d", "/etc/cron.hourly", "/etc/cron.daily", "/etc/cron.weekly", "/etc/cron.monthly", "/etc/cron.yearly"}
	// cronSpools hold the crontabs of the accounts, by name: that of Debian, that of the RHEL family.
	cronSpools = []string{"/var/spool/cron/crontabs", "/var/spool/cron"}
)

// leftBehind are the copies that a package manager leaves next to a configuration file; cron runs none of them.
var leftBehind = regexp.MustCompile(`\.(?:dpkg-(?:old|dist|new|tmp|bak|backup|remove)|ucf-(?:old|new|dist)|rpm(?:save|orig|new))$`)

func missing(err error) bool { return errors.Is(err, fs.ErrNotExist) || errors.Is(err, unix.ENOTDIR) }

func (l *look) cron() {
	for _, p := range cronTables {
		l.cronFile(p, "")
	}
	for _, dir := range cronFolders {
		l.eachIn(dir, func(name string) {
			if !leftBehind.MatchString(name) {
				l.cronFile(dir+"/"+name, "")
			}
		})
	}
	// cron runs a table only for an account of its name; editors leave files with other names there.
	have := map[string]bool{}
	for _, a := range l.accounts {
		have[a.name] = true
	}
	for _, dir := range cronSpools {
		l.eachIn(dir, func(name string) {
			if have[name] {
				l.cronFile(dir+"/"+name, name)
			}
		})
	}
}

// eachIn calls do for the names in a folder of the system. A link in place of the folder is a trace itself.
func (l *look) eachIn(dir string, do func(name string)) {
	d, at, err := l.s.open(dir)
	if err != nil {
		l.unopened(KindCron, dir, at, "", err)
		return
	}
	defer d.Close()
	list, more, err := names(d, maxNames)
	if err != nil || more {
		l.missed(dir)
	}
	for _, name := range list {
		do(name)
	}
}

// unopened notes a folder that could not be opened: a link in its place, at, is a trace, a missing one is nothing.
func (l *look) unopened(kind, dir, at, user string, err error) {
	switch {
	case isLink(err):
		if e, err := l.s.stat(at); err == nil {
			f := l.file(kind, at, e)
			f.file = at // a package may bring the link, but never what lies behind it
			if user != "" {
				f.User, f.ofUser = user, true
			}
			l.add(f)
			return
		}
		l.missed(at)
	case !missing(err):
		l.missed(dir)
	}
}

// cronFile adds a table or program of cron; user is the account of a crontab, empty for the files of the system.
func (l *look) cronFile(file, user string) {
	e, err := l.s.stat(file)
	if missing(err) || err == nil && e.is(unix.S_IFDIR) {
		return
	}
	if err != nil {
		l.missed(file)
		return
	}
	f := l.file(KindCron, file, e)
	if data, err := l.s.readPath(f.file, maxTextFile); err == nil {
		f.sums(data)
		f.Digest = f.sha256
		if user != "" {
			f.Digest = sum(jobs(data))
		}
	}
	if user != "" {
		f.User, f.ofUser = user, true
	}
	l.add(f)
}

// jobs leaves out the comments of a crontab: the program crontab writes the time of the last edit into some.
func jobs(table []byte) []byte {
	var b strings.Builder
	for line := range strings.Lines(string(table)) {
		if !strings.HasPrefix(strings.TrimLeft(line, " \t"), "#") {
			b.WriteString(line)
		}
	}
	return []byte(b.String())
}

// file is the trace of a file of the system as far as its entry in the folder tells: a link gets the digest of its text.
func (l *look) file(kind, path string, e entry) found {
	f := found{Trace: Trace{Kind: kind, Path: path, User: l.userName(e.uid)}, path: path, file: path, written: e.written}
	if e.is(unix.S_IFLNK) {
		f.Target, f.Digest = e.target, sum([]byte(e.target))
		f.file = l.s.merged(l.s.follow(path))
	}
	return f
}
