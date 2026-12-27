// Package persistence finds the traces of a program that settles on the host: units of services and timers, cron jobs,
// further accounts with UID 0 and libraries that every program loads. The root helper reads them, Explain says for each
// what brought it. It changes nothing, and no trace holds the content of a file.
//
// Names and paths may be an attacker's. A folder that a user can write is walked without following a link, only regular
// files are opened and read up to a limit, and every name is masked before it leaves the package.
package persistence

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// Kinds of a trace.
const (
	// KindUnit is a unit of a service or timer, of the system or a user, or a drop-in of one.
	KindUnit = "unit"
	// KindCron is a table of cron or a program in a folder that cron runs.
	KindCron = "cron"
	// KindRootAccount is an account with UID 0 besides root.
	KindRootAccount = "root-account"
	// KindPreload is an entry of /etc/ld.so.preload.
	KindPreload = "preload"
)

// Values of Trace.Content.
const (
	ContentSame    = "same"
	ContentChanged = "changed"
)

// Trace is one way a program runs again by itself or with the rights of root.
type Trace struct {
	Kind string `json:"kind"`
	// Path is the file that holds it.
	Path string `json:"path"`
	// User is the account it runs for: the owner of a crontab or of a unit of a user, the account itself for
	// KindRootAccount, otherwise the owner of the file.
	User string `json:"user"`
	// Target is where a link leads, or the library of a preload entry.
	Target string `json:"target,omitempty"`
	// Digest is the SHA-256 of the file, or of the text of a link whose target is not read. It is empty for an account
	// and for a file that is not regular, too large or cannot be read safely.
	Digest string `json:"digest,omitempty"`
	// Package is the package that brought the file, Content how the file compares with what the package brought: one of
	// the Content values, or empty when the package manager keeps no checksum of it.
	Package string `json:"package,omitempty"`
	Content string `json:"content,omitempty"`
	// Generated is the package whose installation script wrote the file, which was not touched since packages last changed.
	Generated string `json:"generated,omitempty"`
	// Snap is the installed snap the unit starts, when it holds nothing but what snapd writes.
	Snap string `json:"snap,omitempty"`
	// Own says that the file is what qhost itself writes to this path.
	Own bool `json:"own,omitempty"`
	// Change is the journal id of the change of qhost during which the file was written.
	Change string `json:"change,omitempty"`
}

// Key names the trace with its content: a file that changed has another key.
func (t Trace) Key() string {
	return strings.Join([]string{t.Kind, t.Path, t.User, t.Target, t.Digest}, "\t")
}

// Report is what one look found, sorted by what matters most: accounts, preload entries, the system, then the users.
type Report struct {
	Traces []Trace `json:"traces"`
	// Unreadable names the files and folders that could not be read or only in part; what they hold is unknown.
	Unreadable []string `json:"unreadable"`
	// Truncated says that the list ends early.
	Truncated bool `json:"truncated"`
	// Busy says that packages or qhost were changing the host, so the look says nothing and has no traces.
	Busy bool `json:"busy"`
}

// Missed reports whether the look cannot say that the trace with this key is gone.
func (r Report) Missed(key string) bool {
	if r.Busy || r.Truncated {
		return true
	}
	f := strings.SplitN(key, "\t", 3)
	for _, p := range r.Unreadable {
		if len(f) == 3 && (f[1] == p || strings.HasPrefix(f[1], p+"/")) {
			return true
		}
	}
	return false
}

// Cause is what brought a trace.
type Cause string

// The causes. A trace without one is a finding.
const (
	Unexplained Cause = ""
	ByPackage   Cause = "package"
	BySnap      Cause = "snap"
	ByQhost     Cause = "qhost"
)

// Explain says what brought the trace. An account with UID 0 never has an explanation. A unit of a package counts as the
// package's, changed or not; a cron job only while it is not known to be changed, a preloaded library only while it is
// known not to be.
func Explain(t Trace) Cause {
	switch t.Kind {
	case KindPreload:
		if t.Package != "" && t.Content == ContentSame {
			return ByPackage
		}
		return Unexplained
	case KindUnit, KindCron:
	default:
		return Unexplained
	}
	switch {
	case t.Package != "" && (t.Kind == KindUnit || t.Content != ContentChanged), t.Generated != "":
		return ByPackage
	case t.Snap != "":
		return BySnap
	case t.Own || t.Change != "":
		return ByQhost
	}
	return Unexplained
}

// Scanner reads the traces of a host.
type Scanner struct {
	// Root is put in front of every path; empty is the real root.
	Root string
	// Env reads the package manager; its FS is the same root.
	Env pkgmgr.Env
	// Own reports whether qhost itself writes this content to the path of a unit of the system.
	Own func(path string, content []byte) bool
	// Changes says whether a change of qhost runs right now and names the finished change that ran at a moment, or "". With
	// user it names only one that writes files of users.
	Changes func() (running bool, at func(when time.Time, user bool) string, err error)

	// uid replaces the owner of a file in tests, which cannot give files away.
	uid func(path string, uid uint32) uint32
}

// Limits of one look. Those of a user keep one account from crowding out what the system holds.
const (
	maxTraces     = 10000
	maxNames      = 20000
	maxUserTraces = 200
	maxUserNames  = 20000
	maxUnreadable = 1000
	maxFieldBytes = 1024
	// maxReportBytes stays below the limit of an answer of the root helper.
	maxReportBytes = 3 << 20
)

// found is a trace with what only the origin needs.
type found struct {
	Trace
	// path is Path as it is on the host, file the file that runs: the target of a link, otherwise path.
	path, file string
	// md5 and sha256 are the checksums of file as it is, empty when it was not read.
	md5, sha256 string
	// written is when the file, or the link itself, was last changed in any way; a program cannot set it.
	written time.Time
	// ofUser says that the account of the trace can write the file itself.
	ofUser bool
}

// Scan looks once.
func (s *Scanner) Scan(ctx context.Context) (Report, error) {
	rep := Report{Traces: []Trace{}, Unreadable: []string{}}
	busy, before, _, err := s.state()
	if err != nil || busy {
		rep.Busy = busy
		return rep, err
	}
	l := &look{s: s, snaps: s.snaps()}
	if err := l.all(ctx); err != nil {
		return rep, err
	}
	paths := make([]string, 0, len(l.found))
	for _, f := range l.found {
		paths = append(paths, f.path, f.file)
	}
	owners, err := pkgmgr.FileOwners(ctx, s.Env, paths)
	if err != nil {
		return rep, err
	}
	busy, after, changeAt, err := s.state()
	if err != nil || busy || !after.Equal(before) {
		rep.Busy = err == nil
		return rep, err
	}
	rep.Truncated = l.truncated
	size := 0
	for _, f := range l.found {
		f.origin(owners, after, changeAt)
		data, err := json.Marshal(f.masked())
		if err != nil {
			return rep, err
		}
		if size += len(data) + 1; size > maxReportBytes {
			rep.Truncated = true
			break
		}
		rep.Traces = append(rep.Traces, f.masked())
	}
	for i, p := range l.unreadable {
		if i == maxUnreadable {
			rep.Truncated = true
			break
		}
		rep.Unreadable = append(rep.Unreadable, mask(p))
	}
	return rep, nil
}

// state says whether something is changing the host right now, when packages last changed and which change of qhost ran
// at a moment.
func (s *Scanner) state() (busy bool, packages time.Time, changeAt func(time.Time, bool) string, err error) {
	busy, packages, err = pkgmgr.FileDatabase(s.Env)
	if err != nil {
		return false, packages, nil, err
	}
	if s.Changes == nil {
		return busy, packages, func(time.Time, bool) string { return "" }, nil
	}
	running, changeAt, err := s.Changes()
	return busy || running, packages, changeAt, err
}

// look collects the traces of one Scan.
type look struct {
	s          *Scanner
	snaps      map[string]bool
	accounts   []account
	found      []found
	unreadable []string
	truncated  bool
}

func (l *look) all(ctx context.Context) error {
	var err error
	if l.accounts, err = l.s.passwd(); err != nil {
		return err
	}
	l.rootAccounts()
	l.preload()
	for _, dir := range l.systemUnitDirs() {
		if err := ctx.Err(); err != nil {
			return err
		}
		l.units(unitFolder{dir: dir})
	}
	l.cron()
	homes := map[string]bool{}
	for _, a := range l.accounts {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !homes[a.home] {
			homes[a.home] = true
			l.userUnits(a)
		}
	}
	return nil
}

func (l *look) add(f found) {
	if len(l.found) == maxTraces {
		l.truncated = true
		return
	}
	if f.file == "" {
		f.file = f.path
	}
	l.found = append(l.found, f)
}

func (l *look) missed(path string) { l.unreadable = append(l.unreadable, path) }
