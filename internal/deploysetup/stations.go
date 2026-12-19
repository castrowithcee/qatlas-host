package deploysetup

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/hookservice"
	"github.com/castrowithcee/qatlas-host/packaging"
)

const (
	// StationsDir is the root of the channels of the deploy services for the control stations.
	StationsDir = control.StationsRunDir
	// StationsTmpfilesConf holds the rules that create the folders of these channels at every boot. Its name is not
	// that of an instance.
	StationsTmpfilesConf = tmpfilesDir + "/qhost-stations.conf"
)

// StationFolder is a folder of the channels for the control stations with what it must have.
type StationFolder struct {
	Path, Owner, Group string
	// Channel tells the folder of a channel from those above it, which belong to root and are open to enter.
	Channel bool
}

// StationFolders returns the tmpfiles rule of the channels for the control stations and the folders it creates, those
// above others first: for each role whose account is set up one for each of stationEngines. Without a service or an
// account it returns neither.
func (h Host) StationFolders(extra ...string) ([]byte, []StationFolder, error) {
	accounts, err := h.readAccounts()
	if err != nil {
		return nil, nil, err
	}
	groups, err := h.readGroupDB()
	if err != nil {
		return nil, nil, err
	}
	engines, err := h.stationEngines(accounts, extra)
	if err != nil || len(engines) == 0 {
		return nil, nil, err
	}
	dirs := []StationFolder{{Path: StationsDir, Owner: "root", Group: "root"}}
	for _, a := range control.StationAccounts() {
		if !hasKey(accounts, a.User) || !hasKey(groups, a.User) {
			continue
		}
		dirs = append(dirs, StationFolder{Path: a.DeployDir(), Owner: "root", Group: "root"})
		for _, e := range engines {
			if ep, ok := a.DeployEndpoint(e); ok {
				dirs = append(dirs, StationFolder{Path: ep.Dir, Owner: ep.ServiceUser, Group: ep.Group, Channel: true})
			}
		}
	}
	if len(dirs) == 1 {
		return nil, nil, nil
	}
	var b bytes.Buffer
	for _, d := range dirs {
		if d.Channel {
			b.Write(tmpfilesRule(d.Path, d.Owner, d.Group))
			continue
		}
		fmt.Fprintf(&b, "d %s 0755 %s %s -\n", d.Path, d.Owner, d.Group)
	}
	return b.Bytes(), dirs, nil
}

// stationEngines are the engines whose deploy service has channels for the control stations: the system engine when its
// service is set up, then those of the rootless instances whose user exists, with extra (the name system or the user
// of the instance that is being set up).
func (h Host) stationEngines(accounts map[string]account, extra []string) ([]string, error) {
	insts, err := Instances(h.Root)
	if err != nil {
		return nil, err
	}
	var engines []string
	if Installed(h.Root) || slices.Contains(extra, hookservice.SystemInstance) {
		engines = append(engines, control.EngineSystem)
	}
	users := slices.DeleteFunc(slices.Clone(extra), func(n string) bool { return n == hookservice.SystemInstance })
	for _, i := range insts {
		users = append(users, i.user)
	}
	slices.Sort(users)
	for _, u := range slices.Compact(users) {
		if hasKey(accounts, u) {
			engines = append(engines, control.RootlessEngine+u)
		}
	}
	return engines, nil
}

func stationPaths(dirs []StationFolder) []string {
	out := make([]string, len(dirs))
	for i, d := range dirs {
		out[i] = d.Path
	}
	return out
}

// stationsUnit is the deploy unit that lists the folder dir in ReadWritePaths=; empty for the folders above.
func stationsUnit(dir string) string {
	engine, ok := control.StationEngineOf(path.Base(dir))
	if !ok {
		return ""
	}
	user, rootless := strings.CutPrefix(engine, control.RootlessEngine)
	if !rootless {
		return Service
	}
	inst, err := NewInstance(user)
	if err != nil {
		return ""
	}
	return inst.Unit()
}

// planStations adds the steps for the channels for the control stations of the instances of the host and the one being
// set up. It comes before the deploy service starts, which opens only the channels whose folder exists.
func (h Host) planStations(ctx context.Context, plan *Plan, instance ...string) error {
	rule, dirs, err := h.StationFolders(instance...)
	if err != nil || len(dirs) == 0 {
		return err
	}
	h.addFolderRule(ctx, plan, StationsTmpfilesConf, rule, stationPaths(dirs), stationsUnit)
	return nil
}

// StationChannelPaths are the files RefreshStationChannels may write.
func StationChannelPaths() []string {
	return []string{UnitPath(), TemplatePath(), StationsTmpfilesConf}
}

// staleStationUnits are the units of the deploy services that are set up and differ from those of this program, which
// list the folders of the channels as writable.
func (h Host) staleStationUnits() (map[string][]byte, error) {
	insts, err := Instances(h.Root)
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	if Installed(h.Root) && h.differs(UnitPath(), packaging.DeployUnit) {
		out[UnitPath()] = packaging.DeployUnit
	}
	if len(insts) > 0 && h.differs(TemplatePath(), packaging.DeployInstanceUnit) {
		out[TemplatePath()] = packaging.DeployInstanceUnit
	}
	return out, nil
}

// StationChannelsCurrent reports whether the services that are set up have the channels for the control stations.
func (h Host) StationChannelsCurrent() (bool, error) {
	rule, dirs, err := h.StationFolders()
	if err != nil || len(dirs) == 0 {
		return err == nil, err
	}
	units, err := h.staleStationUnits()
	missing := slices.ContainsFunc(dirs, func(d StationFolder) bool { return !h.exists(d.Path) })
	return len(units) == 0 && !missing && !h.differs(StationsTmpfilesConf, rule), err
}

// RefreshStationChannels gives the services that an earlier release set up the channels for the control stations: the
// units, the rule and the folders. It restarts nothing; a service opens its channels at its next start. undo takes a
// function that takes back what is not in StationChannelPaths.
func (h Host) RefreshStationChannels(ctx context.Context, undo func(func(context.Context) error)) error {
	rule, dirs, err := h.StationFolders()
	if err != nil || len(dirs) == 0 {
		return err
	}
	units, err := h.staleStationUnits()
	if err != nil {
		return err
	}
	if len(units) > 0 {
		undo(h.Reload)
		for p, content := range units {
			if err := h.write(p, content); err != nil {
				return fmt.Errorf("write %s: %w", p, err)
			}
		}
		if err := h.Reload(ctx); err != nil {
			return fmt.Errorf("systemctl daemon-reload: %w", err)
		}
	}
	for _, d := range dirs {
		if !h.exists(d.Path) {
			undo(func(context.Context) error { return os.RemoveAll(h.path(d.Path)) })
		}
	}
	var plan Plan
	h.addFolderRule(ctx, &plan, StationsTmpfilesConf, rule, stationPaths(dirs), nil)
	return plan.Apply(ctx)
}

// RestartServices restarts the deploy services that run, each with the units of this program.
func (h Host) RestartServices(ctx context.Context) error {
	if Installed(h.Root) {
		if err := h.run(ctx, "systemctl", "try-restart", Service); err != nil {
			return fmt.Errorf("systemctl try-restart %s: %w", Service, err)
		}
	}
	_, err := h.RefreshInstances(ctx)
	return err
}
