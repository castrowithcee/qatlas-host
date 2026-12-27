package filecheck

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

var (
	databaseFile = path.Base(recipes.AideDatabasePath)
	// seenFile is the database of the last run: it has the content that an administrator was shown.
	seenFile = path.Base(recipes.AideNewDatabasePath)
)

// round is the part of a run after AIDE.
type round struct {
	Check
	store   store
	started time.Time
	config  string
	// before is what the run before knew, nil for the first run.
	before *known
	// scanned is the database that AIDE wrote.
	scanned string
	unread  int
}

// baseline takes everything as it is. Its database comes last, so that a first run that was cut off begins anew.
func (r round) baseline(ctx context.Context) (Report, error) {
	host, in, err := r.look(ctx, time.Time{})
	if err != nil {
		return Report{}, err
	}
	o := &openState{Format: openFormat, Baseline: r.started, Run: r.started, Files: []openFile{}}
	k, err := r.known(host, &known{}, in, nil)
	if err != nil {
		return Report{}, err
	}
	o.Report = r.report(o, 0, 0)
	if err := errors.Join(r.store.writeKnown(k), r.store.writeOpen(o)); err != nil {
		return Report{}, err
	}
	rep := o.Report
	if rep.Compared, err = settle("", r.scanned, r.store.file(databaseFile), nil); err != nil {
		return Report{}, err
	}
	return rep, os.Rename(r.scanned, r.store.file(seenFile))
}

// look asks what qhost and the packages did.
func (r round) look(ctx context.Context, since time.Time) (Host, pkgmgr.Inventory, error) {
	in, err := pkgmgr.ReadInventory(ctx, r.Env)
	if err != nil {
		return Host{}, in, &stageError{ReasonDatabase, err}
	}
	host, err := r.Host(since)
	return host, in, err
}

// known describes the host for the next run.
func (r round) known(h Host, before *known, in pkgmgr.Inventory, open map[string]*change) (*known, error) {
	sums := map[string]string{}
	var fields spec
	err := readDatabase(r.scanned, func(s spec) error { fields = s; return nil }, func(key string, rec record) error {
		if slices.Contains(accountFiles, key) {
			sums[key] = fields.entry(rec).sha256
		}
		return nil
	})
	k := newKnown(before, in, r.config, h.Program, open)
	k.Accounts = readAccounts(h, before, func(p string) string { return cmp.Or(sums[p], "none") }, open)
	return k, err
}

// compare judges what differs in the database scanned from the stored one and takes over what is explained.
func (r round) compare(ctx context.Context, scanned string) (Report, error) {
	before := r.before
	o, err := r.store.readOpen()
	if err != nil {
		return Report{}, err
	}
	changes, err := diff(r.store.file(databaseFile), scanned)
	if err != nil {
		return Report{}, err
	}
	host, in, err := r.look(ctx, o.Run)
	if err != nil {
		return Report{}, err
	}
	_, packagesAt, err := r.packages()
	if err != nil {
		return Report{}, &stageError{ReasonDatabase, err}
	}
	verdicts, err := newJudge(ctx, host, before, in, packagesAt, changes).all(ctx)
	if err != nil {
		return Report{}, err
	}
	keep, open, taken := map[string]*change{}, []*change{}, 0
	for _, c := range changes {
		switch verdicts[c] {
		case explained:
			taken++
			continue
		case unexplained:
			open = append(open, c)
		case unread:
			r.unread++
		}
		keep[c.key] = c
	}
	if err := r.seen(scanned, open); err != nil {
		return Report{}, err
	}
	k, err := r.known(host, before, in, byPath(keep))
	if err != nil {
		return Report{}, err
	}
	n, err := settle(r.store.file(databaseFile), r.scanned, r.store.file(databaseFile), keep)
	if err != nil {
		return Report{}, err
	}
	next := o.next(r.started, open)
	next.Report = r.report(next, n, taken)
	if err := errors.Join(r.store.writeKnown(k), r.store.writeOpen(next), os.Rename(r.scanned, r.store.file(seenFile))); err != nil {
		return Report{}, err
	}
	return next.Report, nil
}

func byPath(changes map[string]*change) map[string]*change {
	out := make(map[string]*change, len(changes))
	for _, c := range changes {
		out[c.path] = c
	}
	return out
}

// seen fits the open changes to the database that was made with the present configuration, where another one was compared:
// what it does not cover any more is no change.
func (r round) seen(compared string, open []*change) error {
	if compared == r.scanned || len(open) == 0 {
		return nil
	}
	left := map[string]*change{}
	for _, c := range open {
		if c.kind != Deleted {
			left[c.key] = c
			c.now = nil
		}
	}
	var fields spec
	return readDatabase(r.scanned, func(s spec) error { fields = s; return nil }, func(key string, rec record) error {
		if c := left[key]; c != nil {
			c.now, c.seen = slices.Clone(rec), fields.content(rec)
		}
		return nil
	})
}

// next is the state after a run: a change that was open before with the same content keeps its number and its time.
func (o *openState) next(run time.Time, open []*change) *openState {
	n := &openState{Format: openFormat, Baseline: o.Baseline, Run: run, Last: o.Last, Files: []openFile{}, Groups: o.Groups}
	before := make(map[string]openFile, len(o.Files))
	for _, f := range o.Files {
		before[f.Key] = f
	}
	slices.SortFunc(open, func(a, b *change) int {
		return cmp.Or(strings.Compare(path.Dir(a.path), path.Dir(b.path)), strings.Compare(string(a.kind), string(b.kind)), strings.Compare(a.path, b.path))
	})
	for _, c := range open {
		if c.kind != Deleted && c.now == nil {
			continue
		}
		if len(n.Files) == maxOpen {
			n.Rest++
			continue
		}
		f := openFile{Key: c.key, Kind: c.kind, Seen: c.seen, Since: run}
		if b, ok := before[c.key]; ok && b.Kind == f.Kind && b.Seen == c.found {
			f.ID, f.Since = b.ID, b.Since
		} else {
			n.Last++
			f.ID = n.Last
		}
		n.Files = append(n.Files, f)
	}
	return n
}

func (r round) report(o *openState, compared, taken int) Report {
	rep := Report{Started: r.started, Outcome: Complete, Baseline: o.Baseline, Compared: compared, Explained: taken, Unread: r.unread,
		Open: len(o.Files) + o.Rest, Groups: o.number()}
	switch {
	case r.unread > 0:
		rep.Outcome, rep.Reason = Incomplete, ReasonUnread
	case o.Rest > 0:
		rep.Outcome, rep.Reason = Incomplete, ReasonTooMany
	}
	return rep
}
