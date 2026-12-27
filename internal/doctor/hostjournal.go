package doctor

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/doctor/syscheck"

	"github.com/castrowithcee/qatlas-host/internal/host/breakinrun"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/stationrun"
)

const (
	areaHostChanges = "host changes"
	// journalParent holds the journal, the log of the transitions, the used orders of the control stations and
	// the answered suspicions.
	journalParent = "/var/lib/qhost-host"
)

// registerHostJournal checks the journal of the host changes the way hostchange.OpenJournal and Get do, because
// they refuse every change when it is off. It never writes to the journal: the repair of its folders comes first,
// and its own entry is written afterwards into the repaired journal.
func registerHostJournal(reg *kit.Registry, env Env) error {
	c := kit.Check{ID: "host-journal", Title: "journal of the host changes", Area: areaHostChanges, NeedsRoot: true}
	c.Run = func(ctx context.Context) ([]kit.Finding, error) {
		return syscheck.NewPaths(c, env.paths(env.journalSpecs()...)).Run(ctx)
	}
	return register(reg, c)
}

// journalSpecs lists the paths of the journal that exist, so a host without a journal has no finding. The
// parent only has to be closed to writes by others, so its wanted mode is its own without those bits. A link
// is never followed: it is listed without being read, and the check reports it without a repair.
func (e Env) journalSpecs() []syscheck.PathSpec {
	var specs []syscheck.PathSpec
	info, err := os.Lstat(filepath.Join(e.Root, journalParent))
	if err != nil {
		return nil
	}
	specs = append(specs, syscheck.PathSpec{ID: "parent", Path: journalParent, Dir: true, Owner: "root", Mode: info.Mode() &^ 0o022})
	for _, d := range []string{"journal", "transitions", path.Base(stationrun.DefaultDir), path.Base(breakinrun.DefaultDir)} {
		p := path.Join(journalParent, d)
		if _, err := os.Lstat(filepath.Join(e.Root, p)); err == nil {
			specs = append(specs, syscheck.PathSpec{ID: d, Path: p, Dir: true, Owner: "root", Mode: fs.ModeDir | 0o700})
		}
	}
	return append(specs, e.journalEntries()...)
}

// journalEntries are the newest entries of the journal, as many as it keeps.
func (e Env) journalEntries() []syscheck.PathSpec {
	dir := path.Join(journalParent, "journal")
	if info, err := os.Lstat(filepath.Join(e.Root, dir)); err != nil || !info.IsDir() {
		return nil
	}
	files, err := os.ReadDir(filepath.Join(e.Root, dir))
	if err != nil {
		return nil
	}
	var ids []string
	for _, f := range files {
		if id, ok := strings.CutSuffix(f.Name(), ".json"); ok && hostchange.ValidID(id) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	if len(ids) > hostchange.MaxEntries {
		ids = ids[len(ids)-hostchange.MaxEntries:]
	}
	slugs := slugger{}
	var specs []syscheck.PathSpec
	for _, id := range ids {
		specs = append(specs, syscheck.PathSpec{ID: slugs.of("entry " + id), Path: path.Join(dir, id+".json"), Owner: "root", Mode: 0o600})
	}
	return specs
}
