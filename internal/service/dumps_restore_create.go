package service

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// stackCreator creates the containers, networks and volumes of a stack without starting it; *compose.Deployer
// implements it.
type stackCreator interface {
	CreateStack(ctx context.Context, st stacks.Stack, log compose.Logger) error
}

// plannedStack reads from the compose files what a stack without containers will have; the engine of the size
// measurement implements it.
type plannedStack interface {
	StackVolumes(ctx context.Context, st stacks.Stack) ([]compose.StackVolume, error)
	ServiceImages(ctx context.Context, st stacks.Stack) (map[string]string, error)
}

// restoreRules are what the restore of st puts back. Without settings the default lists only folders that exist; for a
// stack without containers here it also names the missing ones a container of it mounts, since Docker made those on the
// host of the backup.
func restoreRules(st stacks.Stack, bare bool) *stacks.Backup {
	rules := stacks.ManualBackup(st).Rules
	if !bare || st.Rules != nil && st.Rules.Backup != nil {
		return rules
	}
	var existing []string
	if rules != nil {
		existing = rules.Paths
	}
	all := stacks.RestoreBackup(st)
	if all == nil {
		return rules
	}
	mounts, out := st.DataMounts(), *all
	out.Paths = slices.DeleteFunc(slices.Clone(all.Paths), func(p string) bool {
		return !slices.Contains(existing, p) && (!missingFolder(st, p) || !slices.ContainsFunc(mounts, func(m string) bool {
			return m == p || strings.HasPrefix(m, p+"/")
		}))
	})
	return &out
}

// missingFolder tells whether nothing is at rel in the stack folder and no link leads there.
func missingFolder(st stacks.Stack, rel string) bool {
	abs, err := filepath.Abs(st.Dir)
	if err != nil {
		return false
	}
	_, exists, err := stacks.ResolveDir(abs, rel)
	return err == nil && !exists
}

// plannedContainers stand for the containers a stack without any will have, by the services and images of its compose
// files.
func (d *dumpService) plannedContainers(ctx context.Context, st stacks.Stack) ([]docker.Container, error) {
	engine, ok := d.volumes.(plannedStack)
	if !ok {
		return nil, d.unavailableRestore()
	}
	images, err := engine.ServiceImages(ctx, st)
	if err != nil {
		return nil, d.restoreFailed(st.Name, "the services of the stack cannot be read", err)
	}
	var out []docker.Container
	for service, image := range images {
		out = append(out, docker.Container{Image: image, Labels: map[string]string{projectLabel: st.Name, serviceLabel: service,
			"com.docker.compose.project.working_dir": d.c.stackDirs()[st.Name]}})
	}
	return out, nil
}

// creatable refuses the volume key, which could not be inspected because of cause, unless Docker does not have it and the
// stack makes it itself where the regular backup saves the volumes.
func (d *dumpService) creatable(ctx context.Context, st stacks.Stack, key string, cause error) error {
	engine, ok := d.volumes.(plannedStack)
	if !ok {
		return d.restoreFailed(st.Name, "the volume "+printable(key)+" does not exist or cannot be inspected", cause)
	}
	all, err := engine.StackVolumes(ctx, st)
	if err != nil {
		return d.restoreFailed(st.Name, "the volumes of the stack cannot be read", err)
	}
	i := slices.IndexFunc(all, func(v compose.StackVolume) bool { return v.Key == key })
	switch {
	case i < 0 || all[i].Exists:
		return d.restoreFailed(st.Name, "the volume "+printable(key)+" cannot be inspected", cause)
	case all[i].External:
		return d.restoreFailed(st.Name, "the external volume "+printable(all[i].Name)+" does not exist",
			errors.New("create it with 'docker volume create' first, since no stack makes it"))
	case all[i].Options || all[i].Driver != "" && all[i].Driver != "local":
		return d.restoreFailed(st.Name, "the volume "+printable(all[i].Name)+" cannot be restored",
			errors.New("it has a driver or driver options of its own, so its data lies elsewhere than the regular backup saves"))
	}
	return nil
}

// handleCreate answers backup.restore.create under the run slot of the stack. The stack has to carry the stopped mark, so
// that no run starts it before its data is there.
func (d *dumpService) handleCreate(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.RestorePartsArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if !backup.ValidStack(a.Stack) {
		return nil, control.NewError(control.CodeInvalid, "the stack name is not valid")
	}
	if d.volumes == nil || d.creator == nil {
		return nil, d.unavailableRestore()
	}
	ctx, cancel := context.WithTimeout(ctx, control.RestoreCreateTimeout)
	defer cancel()
	res := control.RestoreCreated{}
	err := d.c.eng.WithStack(ctx, a.Stack, "restore", func(ctx context.Context, st stacks.Stack, _ string) error {
		state, _, err := d.c.eng.Stack(st.Name)
		if err != nil {
			return err
		}
		if state.Stopped == nil {
			return control.NewError(control.CodeInvalid, "the stack is not stopped")
		}
		d.c.secrets.register(st)
		log := &projectLog{}
		if err := d.creator.CreateStack(ctx, st, log); err != nil {
			return errors.New("the containers and volumes could not be created: " + log.reason(err))
		}
		rules := restoreRules(st, false)
		if rules == nil {
			return nil
		}
		res.Volumes, err = d.restoreVolumes(ctx, st, rules.Volumes)
		return err
	})
	if err != nil {
		var ce *control.Error
		if ans := runsAnswer(err); errors.As(ans, &ce) {
			return nil, ans
		}
		return nil, d.restoreFailed(a.Stack, "the stack could not be created", err)
	}
	d.c.log.Info("stack created for a restore", "stack", a.Stack)
	return res, nil
}
