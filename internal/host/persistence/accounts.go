package persistence

import (
	"path"
	"strconv"
	"strings"
)

const (
	passwdPath  = "/etc/passwd"
	preloadPath = "/etc/ld.so.preload"
	maxPreload  = 100
)

type account struct {
	name string
	uid  uint32
	home string
}

// passwd reads the accounts the way the C library does, which takes a line that ends after the number too: such a line
// would otherwise hide an account.
func (s *Scanner) passwd() ([]account, error) {
	data, err := s.readPath(passwdPath, 16<<20)
	if err != nil {
		return nil, err
	}
	var out []account
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Split(line, ":")
		if len(f) < 3 || strings.TrimSpace(f[0]) == "" || strings.HasPrefix(strings.TrimSpace(f[0]), "#") {
			continue
		}
		uid, err := strconv.ParseInt(strings.TrimSpace(f[2]), 10, 64)
		if err != nil || uid < 0 || uid > 1<<32-1 {
			continue
		}
		a := account{name: f[0], uid: uint32(uid)}
		if len(f) > 5 && path.IsAbs(f[5]) {
			a.home = path.Clean(f[5])
		}
		out = append(out, a)
	}
	return out, nil
}

// userName is the first account with the number, or the number.
func (l *look) userName(uid uint32) string {
	for _, a := range l.accounts {
		if a.uid == uid {
			return a.name
		}
	}
	return strconv.FormatUint(uint64(uid), 10)
}

func (l *look) rootAccounts() {
	seen := map[string]bool{"root": true}
	for _, a := range l.accounts {
		if a.uid == 0 && !seen[a.name] {
			seen[a.name] = true
			l.add(found{Trace: Trace{Kind: KindRootAccount, Path: passwdPath, User: a.name}, path: passwdPath})
		}
	}
}

// preload adds one trace for each entry of /etc/ld.so.preload. An entry leaves the helper only when it is a path.
func (l *look) preload() {
	e, err := l.s.stat(preloadPath)
	if missing(err) {
		return
	}
	if err != nil {
		l.missed(preloadPath)
		return
	}
	whole := l.file(KindPreload, preloadPath, e)
	data, err := l.s.readPath(preloadPath, 64<<10)
	if err != nil {
		// A link, a pipe or a file far too large is no list a package wrote.
		l.add(whole)
		return
	}
	n := 0
	for _, line := range strings.Split(string(data), "\n") {
		line, _, _ = strings.Cut(line, "#")
		for _, entry := range strings.FieldsFunc(line, func(r rune) bool { return strings.ContainsRune(" \t\r:", r) }) {
			if n++; n > maxPreload {
				l.missed(preloadPath)
				return
			}
			f := whole
			f.Digest = sum([]byte(entry))
			if path.IsAbs(entry) {
				f.Target, f.file = path.Clean(entry), l.s.merged(l.s.follow(path.Clean(entry)))
				if lib, err := l.s.readPath(f.file, maxLibrary); err == nil {
					f.sums(lib)
					f.Digest = f.sha256
				}
			}
			l.add(f)
		}
	}
}
