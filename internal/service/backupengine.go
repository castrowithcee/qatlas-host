package service

import (
	"context"
	"encoding/json"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/idmap"
)

// engineNamespace reads the user namespace of the containers and the folder of the volumes; the engine of the size
// measurement implements it.
type engineNamespace interface {
	Namespace(ctx context.Context) (uid, gid idmap.Map, volumes string, err error)
}

// handleEngine answers backup.engine.
func (d *dumpService) handleEngine(ctx context.Context, raw json.RawMessage) (any, error) {
	if err := decodeArgs(raw, &struct{}{}); err != nil {
		return nil, err
	}
	engine, ok := d.volumes.(engineNamespace)
	if !ok {
		return nil, d.unavailableRestore()
	}
	ctx, cancel := context.WithTimeout(ctx, control.BackupEngineTimeout)
	defer cancel()
	res := control.BackupEngine{Stacks: []control.StackFolder{}}
	var err error
	if res.UIDMap, res.GIDMap, res.Volumes, err = engine.Namespace(ctx); err != nil {
		return nil, d.restoreFailed("", "the user namespace of the engine cannot be read", err)
	}
	if len(d.c.eng.sources()) > 0 {
		refs, _, err := d.c.eng.ownedStacks()
		if err != nil {
			return nil, err
		}
		for _, r := range refs {
			dir, err := filepath.Abs(r.st.Dir)
			if err != nil {
				return nil, d.restoreFailed(r.st.Name, "the folder of the stack cannot be read", err)
			}
			res.Stacks = append(res.Stacks, control.StackFolder{Name: r.st.Name, Dir: dir})
		}
	}
	return res, fitAnswer(res, "the stacks of the engine are too many for one answer")
}
