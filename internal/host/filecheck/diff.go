package filecheck

import (
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
)

// Kind is how a file differs from the stored state.
type Kind string

// The kinds.
const (
	New     Kind = "new"
	Changed Kind = "changed"
	Deleted Kind = "deleted"
)

// change is one file that differs from the stored state.
type change struct {
	// key is the path as the databases have it, path the real one.
	key, path string
	kind      Kind
	// old and now are the records of the stored and of the new database; the one that is missing is nil.
	old, now record
	// was and is are what they say.
	was, is entry
	// seen names the new content, for a deleted file the stored one. found is the name it had when the files were read with
	// the configuration of the run before.
	seen, found string
}

// diff compares two databases. It holds one checksum for each file and the records of those that differ only.
func diff(oldPath, nowPath string) ([]*change, error) {
	oldSpec, err := databaseSpec(oldPath)
	if err != nil {
		return nil, err
	}
	nowSpec, err := databaseSpec(nowPath)
	if err != nil {
		return nil, err
	}
	fields := compared(oldSpec, nowSpec)
	if len(fields) == 0 {
		return nil, fmt.Errorf("%s and %s have no field in common", oldPath, nowPath)
	}
	stored := map[string]digest{}
	if err := readDatabase(oldPath, anyFields, func(key string, r record) error {
		stored[key] = oldSpec.digest(r, fields)
		return nil
	}); err != nil {
		return nil, err
	}
	found := map[string]*change{}
	if err := readDatabase(nowPath, anyFields, func(key string, r record) error {
		had, ok := stored[key]
		delete(stored, key)
		if ok && had == nowSpec.digest(r, fields) {
			return nil
		}
		c := &change{key: key, kind: New, now: slices.Clone(r), is: nowSpec.entry(r), seen: nowSpec.content(r)}
		if ok {
			c.kind = Changed
		}
		found[key] = c
		return nil
	}); err != nil {
		return nil, err
	}
	for key := range stored {
		found[key] = &change{key: key, kind: Deleted}
	}
	if err := addOld(oldPath, oldSpec, found); err != nil {
		return nil, err
	}
	return inOrder(found)
}

// addOld gives the changes the records of the stored database.
func addOld(path string, fields spec, found map[string]*change) error {
	return readDatabase(path, anyFields, func(key string, r record) error {
		c := found[key]
		if c == nil || c.kind == New {
			return nil
		}
		c.old, c.was = slices.Clone(r), fields.entry(r)
		if c.kind == Deleted {
			c.seen = fields.content(r)
		}
		return nil
	})
}

func inOrder(found map[string]*change) ([]*change, error) {
	out := make([]*change, 0, len(found))
	for _, c := range found {
		var err error
		if c.path, err = url.PathUnescape(c.key); err != nil {
			return nil, fmt.Errorf("the name %q: %w", c.key, err)
		}
		c.found = c.seen
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b *change) int { return strings.Compare(a.path, b.path) })
	return out, nil
}

// settle writes the new stored state: everything as the new database has it, but each open change as it was before. A field
// that only the new database has is filled from there, so a configuration that records more hides nothing. It returns the
// number of the files.
func settle(oldPath, nowPath, to string, open map[string]*change) (int, error) {
	nowSpec, err := databaseSpec(nowPath)
	if err != nil {
		return 0, err
	}
	var oldSpec spec
	if len(open) > 0 {
		if oldSpec, err = databaseSpec(oldPath); err != nil {
			return 0, err
		}
	}
	before := func(c *change, now record) record {
		out := make(record, len(nowSpec))
		for i, f := range nowSpec {
			switch {
			case slices.Contains(oldSpec, f):
				out[i] = oldSpec.of(c.old, f)
			case now != nil:
				out[i] = now[i]
			default:
				out[i] = "0"
			}
		}
		return out
	}
	w, err := newWriter(to, nowSpec)
	if err != nil {
		return 0, err
	}
	left := maps.Clone(open)
	err = readDatabase(nowPath, anyFields, func(key string, r record) error {
		c := open[key]
		delete(left, key)
		switch {
		case c == nil:
			return w.add(r)
		case c.kind == New:
			return nil
		}
		return w.add(before(c, r))
	})
	for _, c := range left {
		if err == nil && c.kind == Deleted {
			r := before(c, nil)
			c.seen, err = nowSpec.content(r), w.add(r)
		}
	}
	return w.n, w.finish(err)
}
