package filecheck

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// ErrNoChange is the answer for a number that names no open change any more. A file that changed again has another one.
var ErrNoChange = errors.New("no open change of system files with this ID; it may have changed again since")

var idPattern = regexp.MustCompile(`^([fg])([1-9][0-9]{0,17})$`)

// IsID reports whether s names an open file, such as f12, or an open group, such as g3.
func IsID(s string) bool { return idPattern.MatchString(s) }

// FileID and GroupID are the names of a file and of a group.
func FileID(id int64) string  { return "f" + strconv.FormatInt(id, 10) }
func GroupID(id int64) string { return "g" + strconv.FormatInt(id, 10) }

// Accept takes the file or the group with this name into the stored state in dir, with exactly the content that the last run
// saw, and returns how many files that were. A file that changed since then is found again by the next run. Only root can.
func Accept(dir, id string, gid int) (int, error) {
	m := idPattern.FindStringSubmatch(id)
	if m == nil {
		return 0, ErrNoChange
	}
	number, err := strconv.ParseInt(m[2], 10, 64)
	if err != nil {
		return 0, err
	}
	s := store{dir}
	if _, err := os.Lstat(s.file(databaseFile)); errors.Is(err, fs.ErrNotExist) {
		return 0, ErrNoChange
	}
	unlock, err := s.lock()
	if err != nil {
		return 0, err
	}
	defer unlock()
	o, err := s.readOpen()
	if errors.Is(err, fs.ErrNotExist) {
		return 0, ErrNoChange
	}
	if err != nil {
		return 0, err
	}
	chosen := o.choose(m[1] == "g", number)
	if len(chosen) == 0 {
		return 0, ErrNoChange
	}
	if err := s.take(chosen); err != nil {
		return 0, err
	}
	o.Files = slices.DeleteFunc(o.Files, func(f openFile) bool { _, ok := chosen[f.Key]; return ok })
	o.Report.Open, o.Report.Groups = len(o.Files)+o.Rest, o.number()
	if err := s.writeOpen(o); err != nil {
		return 0, err
	}
	return len(chosen), s.showAccepted(o.Report, gid)
}

// choose returns the open changes that the number names, by the names of their files.
func (o *openState) choose(ofGroup bool, number int64) map[string]openFile {
	out := map[string]openFile{}
	if !ofGroup {
		for _, f := range o.Files {
			if f.ID == number {
				out[f.Key] = f
			}
		}
		return out
	}
	i := slices.IndexFunc(o.Groups, func(g openGroup) bool { return g.ID == number })
	if i < 0 {
		return nil
	}
	for _, g := range group(o.Files) {
		if g.folder == o.Groups[i].Folder && g.kind == o.Groups[i].Kind && g.members() == o.Groups[i].Members {
			for _, f := range g.files {
				out[f.Key] = f
			}
		}
	}
	return out
}

// take writes the stored state with the chosen changes as the last run saw them.
func (s store) take(chosen map[string]openFile) error {
	fields, records, err := s.seenRecords(chosen)
	if err != nil {
		return err
	}
	to := s.file(databaseFile)
	stored, err := databaseSpec(to)
	if err != nil {
		return err
	}
	if !slices.Equal(stored, fields) {
		return errors.New("the stored state and the last run do not have the same fields; run the check again")
	}
	w, err := newWriter(to, stored)
	if err != nil {
		return err
	}
	err = readDatabase(to, anyFields, func(key string, r record) error {
		c, ok := chosen[key]
		switch {
		case !ok:
			return w.add(r)
		case c.Kind != Deleted:
			r = records[key]
			delete(records, key)
			return w.add(r)
		case fields.content(r) != c.Seen:
			return fmt.Errorf("the stored state of %q is another one; run the check again", realPath(key))
		}
		return nil
	})
	for _, r := range records {
		if err == nil {
			err = w.add(r)
		}
	}
	return w.finish(err)
}

// seenRecords returns what the last run saw of the chosen files that were there.
func (s store) seenRecords(chosen map[string]openFile) (fields spec, records map[string]record, err error) {
	records = map[string]record{}
	err = readDatabase(s.file(seenFile), func(f spec) error { fields = f; return nil }, func(key string, r record) error {
		if c, ok := chosen[key]; ok && c.Kind != Deleted && fields.content(r) == c.Seen {
			records[key] = slices.Clone(r)
		}
		return nil
	})
	for key, c := range chosen {
		if err == nil && c.Kind != Deleted && records[key] == nil {
			err = fmt.Errorf("the last run left no record of %q; run the check again", realPath(key))
		}
	}
	return fields, records, err
}

// showAccepted brings the result for the host service to what is open now. While a run is under way, the result says so and
// keeps saying it.
func (s store) showAccepted(r Report, gid int) error {
	data, ok, err := Read(s.file(recipes.AideResultFile), r.Started)
	if err == nil && ok {
		data.Open, data.Groups = r.Open, r.Groups
		r = data
	}
	return s.writeResult(recipes.AideResultFile, gid, r)
}
