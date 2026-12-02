package tui

import (
	"io/fs"
	"slices"

	kitview "github.com/castrowithcee/qatlas-kit/doctor/doctorview"

	"github.com/castrowithcee/qatlas-host/tuidocs"
)

// helpPages are the help pages: those of the interface and those of the findings view, a topic each.
var helpPages fs.FS = unionFS{tuidocs.FS, kitview.HelpPages()}

// unionFS reads from the first tree that has the name; the root lists the topics of all.
// shortcut: Open of the root opens the first tree's root only, enough for the help loader that lists through
// ReadDir; upgrade when a reader needs the merged root as a file.
type unionFS []fs.FS

func (u unionFS) Open(name string) (fs.File, error) {
	var err error
	for _, t := range u {
		var f fs.File
		if f, err = t.Open(name); err == nil {
			return f, nil
		}
	}
	return nil, err
}

func (u unionFS) ReadDir(name string) ([]fs.DirEntry, error) {
	var all []fs.DirEntry
	var err error
	found := false
	for _, t := range u {
		entries, e := fs.ReadDir(t, name)
		if e != nil {
			err = e
			continue
		}
		found = true
		all = append(all, entries...)
		if name != "." {
			break
		}
	}
	if !found {
		return nil, err
	}
	slices.SortFunc(all, func(a, b fs.DirEntry) int {
		switch {
		case a.Name() < b.Name():
			return -1
		case a.Name() > b.Name():
			return 1
		}
		return 0
	})
	return all, nil
}
