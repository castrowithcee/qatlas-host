package hostchange

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// FileNow is a file as it lies on the host now.
type FileNow struct {
	Exists bool
	// SHA256 is that of the content of a plain file, in hex, Link where a link leads.
	SHA256, Link string
	UID, GID     int
	// Mode holds the permission and the special bits.
	Mode uint32
	// Changed is when the content or the rights changed last, for a missing file when its folder did.
	Changed time.Time
}

// FileChanges knows which files the finished changes of the journal wrote.
type FileChanges struct {
	j *Journal
	// done are the changes, the newest first.
	done []doneChange
}

type doneChange struct {
	from, to time.Time
	// recorded are the files whose result the journal holds.
	recorded map[string]recordedFile
	// text is all that the entry says, programs what it ran.
	text     []byte
	programs map[string]bool
}

type recordedFile struct {
	After *fileResult  `json:"after"`
	Mark  *contentMark `json:"mark"`
	link  string
}

// JournalState says whether a change of qhost runs right now and when the journal changed last, without writing anything.
func JournalState(dir string, ownerUID int) (running bool, changed time.Time, err error) {
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, time.Time{}, nil
	}
	if err != nil {
		return false, time.Time{}, err
	}
	j, err := OpenJournal(dir, ownerUID)
	if err != nil {
		return false, time.Time{}, err
	}
	running, err = j.running()
	return running, info.ModTime(), err
}

// ReadFileChanges reads the changes that ended after since, without writing anything. An entry that did not finish, that is
// from an earlier release or that cannot be read explains nothing.
func ReadFileChanges(dir string, ownerUID int, since time.Time) (*FileChanges, error) {
	c := &FileChanges{}
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	var err error
	if c.j, err = OpenJournal(dir, ownerUID); err != nil {
		return nil, err
	}
	ids, err := c.j.ids()
	if err != nil {
		return nil, err
	}
	for _, id := range slices.Backward(ids) {
		if e, err := c.j.Get(id); err == nil && e.EndedAt.After(since) {
			c.done = append(c.done, newDoneChange(e))
		}
	}
	return c, nil
}

func newDoneChange(e Entry) doneChange {
	d := doneChange{from: e.Time, to: e.EndedAt, recorded: map[string]recordedFile{}, programs: map[string]bool{}}
	var state any
	if json.Unmarshal(e.Previous, &state) == nil {
		d.record(state)
	}
	said, _ := json.Marshal(append(slices.Concat(e.Args, e.Commands), e.Sentence))
	d.text = append(said, e.Previous...)
	for _, c := range e.Commands {
		word, _, _ := strings.Cut(strings.TrimPrefix(c, builtinPrefix), " ")
		d.programs[path.Base(word)] = true
	}
	return d
}

// record collects the files with their result from the recorded state of an action, whatever its form: each file is an
// object with its path and what the change left there, and a copied tree one with its entries.
func (d *doneChange) record(state any) {
	switch v := state.(type) {
	case []any:
		for _, x := range v {
			d.record(x)
		}
	case map[string]any:
		if p, ok := v["path"].(string); ok && strings.HasPrefix(p, "/") && d.recordFile(p, v) {
			return
		}
		for _, k := range slices.Sorted(maps.Keys(v)) {
			d.record(v[k])
		}
	}
}

// recordFile records the file or the copied tree at p and reports whether it was a tree.
func (d *doneChange) recordFile(p string, v map[string]any) (tree bool) {
	var r recordedFile
	if v["after"] != nil && recode(v, &r) && r.After != nil {
		d.recorded[p] = r
	}
	var t treeManifest
	if v["dev"] == nil || v["entries"] == nil || !recode(v, &t) {
		return false
	}
	for _, e := range t.Entries {
		if e.SHA256 != "" || e.Link != "" {
			d.recorded[path.Join(p, e.Rel)] = recordedFile{After: &fileResult{Exists: true, SHA256: e.SHA256}, link: e.Link}
		}
	}
	return true
}

func recode(from any, to any) bool {
	data, err := json.Marshal(from)
	return err == nil && json.Unmarshal(data, to) == nil
}

// Explain reports whether the file at p is as a change of qhost left it. Where the journal holds the content the change
// left, only that content counts. Else the change has to be about the file, and nobody may have touched it since.
func (c *FileChanges) Explain(p string, now FileNow) bool {
	for _, d := range c.done {
		if r, ok := d.recorded[p]; ok {
			return c.isRecorded(p, r, now)
		}
		if d.ranAt(now.Changed) && d.isAbout(p) {
			return true
		}
	}
	return false
}

func (d doneChange) ranAt(t time.Time) bool { return !t.Before(d.from) && !t.After(d.to) }

func (c *FileChanges) isRecorded(p string, r recordedFile, now FileNow) bool {
	if !r.After.Exists || !now.Exists {
		return r.After.Exists == now.Exists
	}
	if m := r.After.Meta; m != nil && (m.UID != now.UID || m.GID != now.GID || m.Mode != now.Mode) {
		return false
	}
	switch {
	case r.link != "":
		return r.link == now.Link
	case r.After.SHA256 != "":
		return r.After.SHA256 == now.SHA256
	case r.Mark != nil:
		return c.isMarked(p, r.Mark)
	}
	return false
}

// isMarked reads the file for a content that the journal keeps as a mark only, see contentMark.
func (c *FileChanges) isMarked(p string, m *contentMark) bool {
	key, err := c.j.contentKey(false)
	if err != nil || !m.usable() {
		return false
	}
	fd, dir, err := openRegular(p, unix.O_RDONLY)
	if err != nil {
		return false
	}
	defer unix.Close(dir)
	defer unix.Close(fd)
	var stat unix.Stat_t
	if unix.Fstat(fd, &stat) != nil {
		return false
	}
	same, err := m.tells(key, p, fdReader(fd), stat.Size, nil)
	return err == nil && same
}

// toolFiles are the files that a program writes without anybody naming them to it.
var toolFiles = []struct{ programs, files *regexp.Regexp }{
	{regexp.MustCompile(`^(?:user(?:add|mod|del)|group(?:add|mod|del)|gpasswd|chpasswd|chage|passwd|backup-restore-accounts)$`),
		regexp.MustCompile(`^/etc/(?:passwd|group|shadow|gshadow|subuid|subgid)$`)},
	{regexp.MustCompile(`^systemctl$`), regexp.MustCompile(`^/etc/systemd/(?:system|user)(?:/|$)`)},
	{regexp.MustCompile(`^ufw$`), regexp.MustCompile(`^/etc/(?:ufw(?:/|$)|default/ufw$)`)},
	{regexp.MustCompile(`^firewall-cmd$`), regexp.MustCompile(`^/etc/firewalld(?:/|$)`)},
	{regexp.MustCompile(`^(?:semanage|setsebool)$`), regexp.MustCompile(`^/etc/selinux(?:/|$)`)},
}

// installers run for minutes and bring files that their packages answer for.
var installers = []string{"apt-get", "dnf", "dpkg", "rpm", stepRestorePackages}

// isAbout reports whether the entry names the file or ran a program that writes it. A change that installed no package is
// short and does little else, so it counts for what else was written then as well, such as the files of a tool that a
// built-in step runs.
func (d doneChange) isAbout(p string) bool {
	if d.names(p) {
		return true
	}
	for _, t := range toolFiles {
		for program := range d.programs {
			if t.programs.MatchString(program) && t.files.MatchString(p) {
				return true
			}
		}
	}
	return !slices.ContainsFunc(installers, func(name string) bool { return d.programs[name] })
}

// names reports whether the entry holds the path as a whole.
func (d doneChange) names(p string) bool {
	quoted, _ := json.Marshal(p)
	name := quoted[1 : len(quoted)-1]
	for at := 0; ; {
		i := bytes.Index(d.text[at:], name)
		if i < 0 {
			return false
		}
		from, to := at+i, at+i+len(name)
		if (from == 0 || !inPath(d.text[from-1])) && (to == len(d.text) || !inPath(d.text[to]) || d.text[to] == '.' && (to+1 == len(d.text) || !inPath(d.text[to+1]))) {
			return true
		}
		at = from + 1
	}
}

func inPath(c byte) bool {
	return c >= 0x80 || c == '/' || c == '.' || c == '_' || c == '-' || c == '@' || c == '+' || c == '~' ||
		c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
