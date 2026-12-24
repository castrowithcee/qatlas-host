package deploysetup

import (
	"bytes"
	"context"
	"fmt"
	"sort"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/eventdrop"
)

// The drop folders through which the deploy instances hand events to the host service. The host service is in
// the group qhost and removes through it, so no folder has the sticky bit; an instance writes as the owner of its
// folder (the system instance as root, a rootless one as its user) and the setgid bit gives each file the group.
const (
	// EventsDir is the root of the drop folders: everybody may enter it, nobody but root changes it.
	EventsDir = eventdrop.DefaultRoot
	// EventsTmpfilesConf holds the rules that create the drop folders at every boot.
	EventsTmpfilesConf = tmpfilesDir + "/qhost-events.conf"

	eventsRootMode   = "0751"
	eventsFolderMode = "2770"
)

// EventsDir is the drop folder of the instance.
func (i Instance) EventsDir() string { return eventdrop.Dir(EventsDir, i.user) }

// SystemEventsDir is the drop folder of the deploy instance of the system engine.
func SystemEventsDir() string { return eventdrop.Dir(EventsDir, eventdrop.SystemInstance) }

// EventsFolders returns the tmpfiles rule the drop folders need and the folders it creates, the root folder
// first: the one of the system instance when its service is set up, and one for every rootless instance whose
// user exists, plus the extra names (the instance that is being set up).
func (h Host) EventsFolders(extra ...string) ([]byte, []string, error) {
	accounts, err := h.readAccounts()
	if err != nil {
		return nil, nil, err
	}
	insts, err := Instances(h.Root)
	if err != nil {
		return nil, nil, err
	}
	users := map[string]bool{}
	names := append([]string{}, extra...)
	for _, i := range insts {
		names = append(names, i.user)
	}
	system := Installed(h.Root)
	for _, n := range names {
		switch _, ok := accounts[n]; {
		case n == eventdrop.SystemInstance:
			system = true
		case ok:
			users[n] = true
		}
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "d %s %s root %s -\n", EventsDir, eventsRootMode, control.ServiceGroup)
	dirs := []string{EventsDir}
	if system {
		fmt.Fprintf(&b, "d %s %s root %s -\n", SystemEventsDir(), eventsFolderMode, control.ServiceGroup)
		dirs = append(dirs, SystemEventsDir())
	}
	order := make([]string, 0, len(users))
	for u := range users {
		order = append(order, u)
	}
	sort.Strings(order)
	for _, u := range order {
		dir := eventdrop.Dir(EventsDir, u)
		fmt.Fprintf(&b, "d %s %s %s %s -\n", dir, eventsFolderMode, u, control.ServiceGroup)
		dirs = append(dirs, dir)
	}
	return b.Bytes(), dirs, nil
}

// eventsUnit is the deploy unit of the instance that lists the folder dir in ReadWritePaths=; empty for the root
// folder, since the host service lists its parent and needs no restart.
func eventsUnit(dir string) string { return folderDeployUnit(dir, EventsDir) }

// planFolders adds the folders of the webhook receiver, the drop folders for events and the channels for the control
// stations of the instance that is being set up, which the deploy service needs before it starts.
func (h Host) planFolders(ctx context.Context, plan *Plan, instance string) error {
	if err := h.planHookInstances(ctx, plan, instance); err != nil {
		return err
	}
	h.planProxySocket(ctx, plan, instance)
	if err := h.planEvents(ctx, plan, instance); err != nil {
		return err
	}
	return h.planStations(ctx, plan, instance)
}

// planEvents adds the steps for the drop folders of the instances of the host and the one being set up. It comes
// before the deploy service starts, so that the service starts with its folder writable.
func (h Host) planEvents(ctx context.Context, plan *Plan, instance string) error {
	rule, dirs, err := h.EventsFolders(instance)
	if err != nil {
		return err
	}
	h.addFolderRule(ctx, plan, EventsTmpfilesConf, rule, dirs, eventsUnit)
	return nil
}

// RefreshEvents makes the rule and the drop folders of the services that are set up, for hosts that were set up
// by an earlier release. It sets nothing else up: without a deploy service or an instance it changes nothing, and it
// runs no systemctl, because it runs as the start step of the deploy service and in the update before the services
// restart: they start with their folders in place.
func (h Host) RefreshEvents(ctx context.Context) error {
	insts, err := Instances(h.Root)
	if err != nil {
		return err
	}
	if len(insts) == 0 && !Installed(h.Root) {
		return nil
	}
	rule, dirs, err := h.EventsFolders()
	if err != nil {
		return err
	}
	var plan Plan
	h.addFolderRule(ctx, &plan, EventsTmpfilesConf, rule, dirs, nil)
	return plan.Apply(ctx)
}
