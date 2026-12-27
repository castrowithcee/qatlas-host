package filecheck

import (
	"context"
	"crypto/md5" //nolint:gosec // dpkg keeps MD5 only
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// Now is a file as it lies on the host now.
type Now struct {
	Exists bool
	// Mode has the kind as well, as stat(2) has it.
	Mode     uint32
	UID, GID int
	Link     string
	// SHA256 is that of the content of a plain file, in hex.
	SHA256 string
	// Changed is when the content or the rights changed last, for a missing file when its folder did. Nobody can set it
	// without changing the clock.
	Changed time.Time
}

// verdict is what becomes of a change.
type verdict int

const (
	// unexplained stays open until somebody accepts it.
	unexplained verdict = iota
	// explained goes into the stored state.
	explained
	// passed is no change any more, or one that cannot be told: the stored state stays, and nobody is told.
	passed
	// unread is passed for a file that is there and could not be read.
	unread
)

// judge knows what may explain a change since the stored state.
type judge struct {
	host  Host
	known *known
	in    pkgmgr.Inventory
	// byPath are all changes.
	byPath map[string]*change
	// spans are the times in which packages were installed or removed since then.
	spans []span
	// ids are the accounts and groups of the host by name.
	users, groups map[string]int
	// services are the accounts that came with packages.
	services func() *accountJudge
}

type span struct{ from, to time.Time }

// The time around the installation of a package in which its scripts and the triggers of the package manager run: building
// the image for the boot of a new kernel takes minutes.
const (
	beforeInstall = time.Minute
	afterInstall  = 15 * time.Minute
	aroundRemoval = 5 * time.Minute
)

func newJudge(ctx context.Context, h Host, k *known, in pkgmgr.Inventory, databaseChanged time.Time, changes []*change) *judge {
	j := &judge{host: h, known: k, in: in, byPath: make(map[string]*change, len(changes)),
		users: idsOf(h.path("/etc/passwd")), groups: idsOf(h.path("/etc/group"))}
	j.services = sync.OnceValue(func() *accountJudge { return j.serviceAccounts(ctx) })
	for _, c := range changes {
		j.byPath[c.path] = c
	}
	before, removed := map[string]bool{}, map[string]bool{}
	for _, p := range k.Packages[:k.Installed] {
		before[p], removed[packageName(p)] = true, true
	}
	for p, at := range in.Times {
		if !before[p] {
			j.spans = append(j.spans, span{at.Add(-beforeInstall), at.Add(afterInstall)})
		}
		delete(removed, packageName(p))
	}
	// Nobody keeps when a package was removed, but the database of the package manager changed then or later.
	if len(removed) > 0 {
		j.spans = append(j.spans, span{databaseChanged.Add(-aroundRemoval), databaseChanged.Add(aroundRemoval)})
	}
	return j
}

// packageName leaves out the version, which dpkg has behind a space and rpm in the last two parts.
func packageName(p string) string {
	if name, _, ok := strings.Cut(p, " "); ok {
		return name
	}
	for range 2 {
		if i := strings.LastIndexByte(p, '-'); i > 0 {
			p = p[:i]
		}
	}
	return p
}

// all judges every change. Folders come last, because one that nothing else explains is explained by what lies in it.
func (j *judge) all(ctx context.Context) (map[*change]verdict, error) {
	out := make(map[*change]verdict, len(j.byPath))
	parents := map[Kind]map[string]bool{New: {}, Changed: {}, Deleted: {}}
	var folders []*change
	for _, c := range j.byPath {
		if isDir(c) {
			folders = append(folders, c)
			continue
		}
		v, err := j.file(ctx, c)
		if err != nil {
			return nil, err
		}
		out[c] = v
		for dir := path.Dir(c.path); v == explained && !parents[c.kind][dir]; dir = path.Dir(dir) {
			parents[c.kind][dir] = true
		}
	}
	for _, c := range folders {
		out[c] = j.folder(ctx, c, c.kind != Changed && parents[c.kind][c.path])
	}
	return out, ctx.Err()
}

// folder judges a folder; filled says that something explained came or went in it.
func (j *judge) folder(ctx context.Context, c *change, filled bool) verdict {
	v, now := j.look(c)
	if v == unexplained && (j.host.explain(c.path, now) || j.packageFile(ctx, c, now) || filled && (c.kind == Deleted || j.safeRights(c, now, nil))) {
		return explained
	}
	return v
}

func isDir(c *change) bool {
	e := c.is
	if c.kind == Deleted {
		e = c.was
	}
	return e.mode&unix.S_IFMT == unix.S_IFDIR
}

// file judges one change that is no folder.
func (j *judge) file(ctx context.Context, c *change) (verdict, error) {
	v, now := j.look(c)
	if v != unexplained {
		return v, nil
	}
	for _, by := range []func(context.Context, *change, Now) bool{
		func(_ context.Context, c *change, now Now) bool { return j.host.explain(c.path, now) },
		j.packageFile, j.leftover, j.link, j.generated, j.account, j.own,
	} {
		if by(ctx, c, now) {
			return explained, nil
		}
		if ctx.Err() != nil {
			return unexplained, ctx.Err()
		}
	}
	return unexplained, nil
}

// look reads what lies there now, but its content. The database can be older than that by some minutes.
func (j *judge) look(c *change) (verdict, Now) {
	now, err := j.host.now(c.path)
	switch {
	case err != nil, c.kind != Deleted && c.is.unread:
		return unread, now
	case c.kind == Deleted && now.Exists:
		// AIDE did not come to it, or it is back.
		return unread, now
	case c.kind == New && !now.Exists:
		return passed, now
	}
	now.SHA256 = c.is.sha256
	return unexplained, now
}

// asSeen reports whether the file still has the rights that the database has.
func (c *change) asSeen(now Now) bool {
	return now.Exists && now.Mode == c.is.mode && now.UID == c.is.uid && now.GID == c.is.gid && now.Link == c.is.link
}

// moved reports whether the file belongs to another package now than in the stored state, or to another version of it.
func (j *judge) moved(p string) bool {
	f, ok := j.in.Files[p]
	return ok && f.Package != j.known.packageOf(p)
}

// gone reports whether the file belonged to a package in the stored state and belongs to none now.
func (j *judge) gone(p string) bool {
	_, ok := j.in.Files[p]
	return !ok && j.known.packageOf(p) != ""
}

// whileInstalling reports whether packages were installed or removed at the time.
func (j *judge) whileInstalling(t time.Time) bool {
	return slices.ContainsFunc(j.spans, func(s span) bool { return !t.Before(s.from) && !t.After(s.to) })
}

var documentation = regexp.MustCompile(`^/usr/share/(?:doc|man|info)/`)

// packageFile explains a file of a package that was installed, updated or removed since. Its content must be that of the
// package. Where the package keeps no checksum, such as for a link of dpkg, the file must have been written while packages
// were installed and not touched since.
func (j *judge) packageFile(ctx context.Context, c *change, now Now) bool {
	p := j.in.Canon(c.path)
	if c.kind == Deleted {
		// The package manager can be told to leave out the documentation.
		return j.gone(p) || j.moved(p) && documentation.MatchString(p)
	}
	f := j.in.Files[p]
	if !j.moved(p) || !c.asSeen(now) || !j.safeRights(c, now, f.Rights) {
		return false
	}
	switch now.Mode & unix.S_IFMT {
	case unix.S_IFDIR:
		return f.MD5+f.SHA256 == ""
	case unix.S_IFLNK:
		if f.Rights != nil {
			return f.Rights.Link == now.Link
		}
		return f.MD5+f.SHA256 == "" && j.whileInstalling(now.Changed) && j.ofPackages(p, now.Link)
	case unix.S_IFREG:
		if f.MD5+f.SHA256 == "" {
			return j.whileInstalling(now.Changed)
		}
		return j.hasContent(ctx, c, f.FileOwner)
	}
	return false
}

// ofPackages reports whether the link at p leads to a file or folder of a package, to one that is built from them or to
// nothing at all.
func (j *judge) ofPackages(p, link string) bool {
	to := j.in.Canon(follow(p, link))
	_, ok := j.in.Files[to]
	return ok || to == "/dev/null" || generatedFiles.MatchString(to)
}

// follow is where a link leads, without a look at further links.
func follow(p, link string) string {
	if !path.IsAbs(link) {
		link = path.Join(path.Dir(p), link)
	}
	return path.Clean(link)
}

// hasContent compares the content that the database has with that of the package. For MD5, which the database does not have,
// it reads the file again and makes sure that it is still that content.
func (j *judge) hasContent(ctx context.Context, c *change, o pkgmgr.FileOwner) bool {
	if c.is.sha256 == "" || o.MD5+o.SHA256 == "" {
		return false
	}
	if o.SHA256 != "" {
		return o.SHA256 == c.is.sha256
	}
	m, s, err := j.host.sums(ctx, c.path)
	return err == nil && s == c.is.sha256 && m == o.MD5
}

const (
	special    = unix.S_ISUID | unix.S_ISGID
	writeOther = unix.S_IWGRP | unix.S_IWOTH
)

// safeRights reports whether the rights are those of the package, or, where nobody keeps them, whether they give nobody more
// than before.
func (j *judge) safeRights(c *change, now Now, r *pkgmgr.FileRights) bool {
	switch {
	case c.kind == Changed && now.Mode == c.was.mode && now.UID == c.was.uid && now.GID == c.was.gid:
		return true
	case r != nil:
		uid, okUser := j.users[r.User]
		gid, okGroup := j.groups[r.Group]
		return okUser && okGroup && now.UID == uid && now.GID == gid && now.Mode == r.Mode
	case now.Mode&unix.S_IFMT == unix.S_IFLNK:
		return true
	}
	return j.noNewRights(c, now)
}

// noNewRights reports whether no program runs with the rights of another account and nobody may write, unless it was so
// before, but root and an account that came with a package for its service.
func (j *judge) noNewRights(c *change, now Now) bool {
	had, owner := uint32(0), 0
	if c.kind == Changed {
		had, owner = c.was.mode, c.was.uid
	}
	if now.Mode&unix.S_IFMT == unix.S_IFDIR {
		had |= unix.S_ISGID // there it only says which group new files get
	}
	more := now.Mode &^ had & (special | writeOther)
	if more != 0 && (more != unix.S_IWGRP || !j.newService("/etc/group", now.GID)) {
		return false
	}
	return now.UID == 0 || c.kind == Changed && now.UID == owner || j.newService("/etc/passwd", now.UID)
}

// newService reports whether the number belongs to an account or a group that came with a package.
func (j *judge) newService(file string, id int) bool {
	of, ids := j.services().users, j.users
	if file == "/etc/group" {
		of, ids = j.services().groups, j.groups
	}
	for name := range of {
		if ids[name] == id {
			return true
		}
	}
	return false
}

// Host is what a run needs from the host.
type Host struct {
	// Root is in front of every path; tests set it.
	Root string
	// Explain reports whether a change of qhost left the file so.
	Explain func(path string, now Now) bool
	// Own reports whether qhost itself wrote the content outside of such a change, as it does with its units.
	Own func(path string, content []byte) bool
	// Program is the version of qhost, Files are what its installation and its updates write.
	Program string
	Files   []string
	// Scripts returns the installation scripts of packages.
	Scripts func(ctx context.Context, packages []string) ([]byte, error)

	// uid turns the owner of a file into the one it stands for; tests set it.
	uid func(int) int
}

func (h Host) path(p string) string { return h.Root + p }

func (h Host) explain(p string, now Now) bool { return h.Explain != nil && h.Explain(p, now) }

// now looks at the file without its content and without following a link.
func (h Host) now(p string) (Now, error) {
	var st unix.Stat_t
	err := unix.Lstat(h.path(p), &st)
	if errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ENOTDIR) {
		for dir := path.Dir(p); ; dir = path.Dir(dir) {
			if err = unix.Stat(h.path(dir), &st); err == nil || dir == "/" {
				return Now{Changed: time.Unix(st.Ctim.Unix())}, err
			}
		}
	}
	if err != nil {
		return Now{}, err
	}
	n := Now{Exists: true, Mode: st.Mode, UID: int(st.Uid), GID: int(st.Gid), Changed: time.Unix(st.Ctim.Unix())}
	if h.uid != nil {
		n.UID = h.uid(n.UID)
	}
	if st.Mode&unix.S_IFMT == unix.S_IFLNK {
		n.Link, err = os.Readlink(h.path(p))
	}
	return n, err
}

// sums reads a plain file.
func (h Host) sums(ctx context.Context, p string) (md5Sum, sha256Sum string, err error) {
	f, err := os.OpenFile(h.path(p), os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return "", "", errors.Join(err, fs.ErrInvalid)
	}
	m, s := md5.New(), sha256.New() //nolint:gosec // compared with the checksum of dpkg
	for {
		if ctx.Err() != nil {
			return "", "", ctx.Err()
		}
		if _, err := io.CopyN(io.MultiWriter(m, s), f, 4<<20); errors.Is(err, io.EOF) {
			return hex.EncodeToString(m.Sum(nil)), hex.EncodeToString(s.Sum(nil)), nil
		} else if err != nil {
			return "", "", err
		}
	}
}

// maxSmall bounds what is read as a whole.
const maxSmall = 4 << 20

// small reads a small plain file whose content is the one that the checksum names.
func (h Host) small(p, sum string) ([]byte, bool) {
	f, err := os.OpenFile(h.path(p), os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() > maxSmall {
		return nil, false
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSmall))
	have := sha256.Sum256(data)
	return data, err == nil && (sum == "" || hex.EncodeToString(have[:]) == sum)
}

// idsOf maps the names in /etc/passwd or /etc/group to their numbers.
func idsOf(file string) map[string]int {
	out := map[string]int{}
	data, _ := os.ReadFile(file)
	for line := range strings.Lines(string(data)) {
		if f := strings.Split(strings.TrimSuffix(line, "\n"), ":"); len(f) > 2 {
			if id := number(f[2]); id >= 0 {
				out[f[0]] = id
			}
		}
	}
	return out
}
