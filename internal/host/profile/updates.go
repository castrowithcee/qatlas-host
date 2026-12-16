package profile

import (
	"context"
	"errors"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// The differences of the block updates, which the interface translates. They name no value of the file.
const (
	UpdatesOff         = "automatic updates are off on this host"
	UpdatesOn          = "automatic updates are on, but the profile wants them off; qhost has no action that turns them off"
	UpdatesUnsupported = "this host has no package manager with automatic updates that qhost knows"
)

// Read returns the automatic updates of the host as pkgmgr.AutoUpdates.
func (updatesBlock) Read(ctx context.Context, e Env) (any, error) {
	if e.Updates == nil {
		return nil, errors.New("no access to the automatic updates")
	}
	return e.Updates(ctx)
}

// Compare looks only at whether the updates run, not at which updates they install.
func (updatesBlock) Compare(want *yaml.Node, have any) []string {
	a, _ := have.(pkgmgr.AutoUpdates)
	switch on := wantsUpdates(want); {
	case on && !a.Supported:
		return []string{UpdatesUnsupported}
	case on && !a.Active:
		return []string{UpdatesOff}
	case !on && a.Active:
		return []string{UpdatesOn}
	}
	return nil
}

// Plan sets the updates up where they are wanted and off. Every other difference has no action.
func (updatesBlock) Plan(ctx context.Context, e Env, want *yaml.Node, have any) ([]Step, error) {
	a, _ := have.(pkgmgr.AutoUpdates)
	if !wantsUpdates(want) || !a.Supported || a.Active {
		return nil, nil
	}
	if e.SetUpUpdates == nil {
		return nil, errors.New("no access to the schedule of the host")
	}
	step, err := e.SetUpUpdates(ctx, a)
	if err != nil {
		return nil, err
	}
	return []Step{step}, nil
}

func wantsUpdates(want *yaml.Node) bool {
	var u struct{ Automatic bool }
	return want.Decode(&u) == nil && u.Automatic
}
