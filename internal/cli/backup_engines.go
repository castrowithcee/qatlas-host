package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
)

// enginesRecordPaths are the record of the rootless engines in the running backup and the one of the last run; tests
// point them elsewhere.
var enginesRecordPaths = struct{ backup, last string }{backuprun.EnginesPath, backuprun.EnginesLast}

// engineRecord asks the deploy service of the rootless engine t what a backup records of it. The service runs as the
// user of the engine, so its IDs count only once the system confirms them.
func engineRecord(ctx context.Context, t engineTarget) (backuprun.Engine, error) {
	var res control.BackupEngine
	if err := callFor(ctx, control.BackupEngineTimeout, t.endpoint(), control.BackupEngineCommand, nil, &res); err != nil {
		return backuprun.Engine{}, err
	}
	user := t.inst.User()
	if err := deploySetup.host.CheckEngineIDs(user, res.UIDMap, res.GIDMap); err != nil {
		return backuprun.Engine{}, fmt.Errorf("the IDs of the rootless engine of %s cannot be used: %w", user, err)
	}
	ids, err := ownermap.Check(ownermap.Namespace{UID: res.UIDMap, GID: res.GIDMap})
	if err != nil {
		return backuprun.Engine{}, fmt.Errorf("the IDs of the rootless engine of %s cannot be used: %w", user, err)
	}
	e := backuprun.Engine{User: user, Namespace: ids, Volumes: res.Volumes, Stacks: []backuprun.EngineStack{}}
	for _, s := range res.Stacks {
		e.Stacks = append(e.Stacks, backuprun.EngineStack(s))
	}
	return e, nil
}

// recordEngines leaves the record of the rootless engines for the backup that runs. An engine that cannot be asked keeps
// its entry of the last run, since its range seldom changes and its files are saved either way.
func recordEngines(c *cobra.Command, targets []engineTarget) {
	warn := func(format string, a ...any) { _, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: "+format+"\n", a...) }
	places := []string{enginesRecordPaths.backup, enginesRecordPaths.last}
	last, err := backuprun.ReadEngines(enginesRecordPaths.last)
	if err != nil {
		warn("the record of the rootless engines of the last backup cannot be read (%s)", briefReason(err))
	}
	if formatnum.Is(err) {
		places = places[:1] // another release wrote it, so it stays as it is
	}
	var now backuprun.Engines
	for _, t := range targets {
		if t.inst == nil {
			continue
		}
		e, err := engineRecord(c.Context(), t)
		if err == nil {
			now.Engines = append(now.Engines, e)
			continue
		}
		kept := "its stacks can be restored only on this host from this backup"
		if i := slices.IndexFunc(last.Engines, func(e backuprun.Engine) bool { return e.User == t.inst.User() }); i >= 0 {
			now.Engines, kept = append(now.Engines, last.Engines[i]), "the backup keeps the record of the last one"
		}
		warn("the IDs of the %s engine could not be recorded (%s); %s", t.id(), briefReason(err), kept)
	}
	for _, p := range places {
		if err := backuprun.WriteEngines(p, now); err != nil && !errors.Is(err, fs.ErrNotExist) {
			warn("the record of the rootless engines could not be written (%s); their stacks can be restored only on this host from this backup", briefReason(err))
		}
	}
}
