package hostchange

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// deployRestoreRun is one run of the step.
type deployRestoreRun struct {
	restoreFrom
	out []RestoreOutcome
}

func (r *deployRestoreRun) done(id, status, reason string) {
	r.out = append(r.out, RestoreOutcome{ID: id, Status: status, Reason: reason})
}

// runRestoreDeployStep sets up one deploy service after the other and then binds the sources; each entry gets its
// outcome.
func runRestoreDeployStep(ctx context.Context, c Command) ([]byte, error) {
	if len(c.Argv) < 4 {
		return nil, wrongStepArgs(c)
	}
	entries, err := restoreDeployEntries(c.Argv[3:])
	if err != nil {
		return nil, err
	}
	f, err := deployFrom(c.Argv[1], c.Argv[2])
	if err != nil {
		return nil, err
	}
	r := &deployRestoreRun{restoreFrom: f}
	old, err := f.oldEngines(ctx)
	if err != nil {
		return nil, err
	}
	bySource := map[string][]deployEntry{}
	var engines []string
	for _, e := range entries {
		switch {
		case !slices.Contains(old, e.engine):
			r.done(e.id, RestoreSkipped, "the snapshot names no such engine")
		case e.path != "":
			if bySource[e.engine] == nil {
				engines = append(engines, e.engine)
			}
			bySource[e.engine] = append(bySource[e.engine], e)
		default:
			note, changed, err := r.engine(ctx, e.engine)
			status := RestoreApplied
			switch {
			case err != nil:
				status, note = RestoreSkipped, err.Error()
			case !changed:
				status = RestorePresent
			}
			r.done(e.id, status, note)
		}
		if err := ctx.Err(); err != nil {
			return formatOutcomes(r.out), err
		}
	}
	for _, e := range engines {
		r.sources(ctx, e, bySource[e])
	}
	return formatOutcomes(r.out), because("remove the private folder of the restore", os.RemoveAll(unpackStage))
}

// engine adds the missing state of one deploy service while it is stopped and sets it up.
func (r *deployRestoreRun) engine(ctx context.Context, engine string) (note string, changed bool, err error) {
	if err := deployRestorer.Ready(ctx, engine); err != nil {
		return "", false, err
	}
	uid, gid, err := deployRestorer.Owner(engine)
	if err != nil {
		return "", false, err
	}
	names, _, err := r.deployNames(ctx, []string{engine})
	if err != nil {
		return "", false, err
	}
	state := engineState(engine)
	if err := r.stageDeploy(ctx, state, slices.Sorted(maps.Keys(names[engine])), uid, gid); err != nil {
		return "", false, err
	}
	dir := unpackStage + state
	missing, err := missingHere(dir, state)
	if err != nil {
		return "", false, err
	}
	if missing {
		if err := deployRestorer.Stop(ctx, engine); err != nil {
			return "", false, err
		}
	}
	// From here on the service must run again, whatever happens to the run.
	ctx = context.WithoutCancel(ctx)
	placed, err := (&ownedCopy{Dir: dir}).place(ctx, state, nil)
	setUp, startErr := deployRestorer.Start(ctx, engine)
	err = errors.Join(err, because("the deploy service was not started", startErr))
	if n := len(placed.conflicts); n > 0 {
		note = fmt.Sprintf("%d here differ and stay: %s", n, strings.Join(placed.conflicts[:min(n, maxNamedConflicts)], ", "))
	}
	return note, placed.added > 0 || setUp, err
}

// stageDeploy brings the named parts of a state into the private folder, checks them and gives them their owner.
func (r *deployRestoreRun) stageDeploy(ctx context.Context, state string, names []string, uid, gid int) error {
	if len(names) == 0 {
		return os.RemoveAll(unpackStage)
	}
	for i := range names {
		names[i] = path.Join(state, names[i])
	}
	if _, err := r.fetch(ctx, state, deployRules(state), names...); err != nil {
		return err
	}
	if err := because("its state in the snapshot cannot be used here", deployRestorer.CheckState(unpackStage+state)); err != nil {
		return err
	}
	return closeTree(unpackStage+state, uid, gid)
}

// missingHere reports whether this server lacks a file of the copy in dir, whose place is state.
func missingHere(dir, state string) (bool, error) {
	if !lstatOK(dir) {
		return false, nil
	}
	missing := false
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && !exists(path.Join(state, strings.TrimPrefix(p, dir))) {
			missing = true
			return fs.SkipAll
		}
		return nil
	})
	return missing || !exists(state), err
}

// sources binds the chosen sources of an engine. The one with the default key comes first, since the service gives that
// key to the first source without a key of its own.
func (r *deployRestoreRun) sources(ctx context.Context, engine string, entries []deployEntry) {
	old, err := r.oldSources(ctx, engine)
	find := func(e deployEntry) (oldSource, bool) {
		i := slices.IndexFunc(old, func(s oldSource) bool { return s.Path == e.path })
		if i < 0 {
			return oldSource{}, false
		}
		return old[i], true
	}
	slices.SortStableFunc(entries, func(a, b deployEntry) int {
		sa, _ := find(a)
		sb, _ := find(b)
		switch {
		case sa.key == defaultDeployKey && sb.key != defaultDeployKey:
			return -1
		case sb.key == defaultDeployKey && sa.key != defaultDeployKey:
			return 1
		}
		return 0
	})
	for _, e := range entries {
		s, ok := find(e)
		switch {
		case err != nil:
			r.done(e.id, RestoreSkipped, err.Error())
		case !ok:
			r.done(e.id, RestoreSkipped, "the snapshot does not name it")
		case s.problem != "":
			r.done(e.id, RestoreSkipped, s.problem)
		default:
			r.bind(ctx, e, s.DeploySource)
		}
	}
}

func (r *deployRestoreRun) bind(ctx context.Context, e deployEntry, s DeploySource) {
	if bound, err := deployRestorer.Bound(ctx, e.engine, s.Path); err != nil || bound {
		if err != nil {
			r.done(e.id, RestoreSkipped, err.Error())
			return
		}
		r.done(e.id, RestorePresent, "bound here already")
		return
	}
	if err := deployRestorer.Bind(ctx, e.engine, s); err != nil {
		r.done(e.id, RestoreSkipped, err.Error())
		return
	}
	r.done(e.id, RestoreApplied, "its stacks are stopped; bring their data back with restore-stacks")
}
