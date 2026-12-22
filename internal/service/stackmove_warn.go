package service

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/registry"
	"github.com/castrowithcee/qatlas-host/internal/registrylogin"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// imageLimit bounds the questions to the engine about the images of one check.
const imageLimit = 30 * time.Second

// warnings adds what the move does not take along, and the content the service can list.
func (c *moveRun) warnings() {
	st := c.ref.st
	scan := stacks.ScanMove(st)
	c.warn(control.StackMoveExternalVolume, "the stack uses volumes that are declared external: they are not part of the stack and are not created on the other host",
		"Create them on the other host, or bring their data yourself.", scan.ExternalVolumes...)
	c.warn(control.StackMoveAnonymousVolume, "a service has a volume without a name, which is not saved with the stack folder and not found again after the move",
		"Give the volume a name or mount a folder of the stack.", scan.AnonymousVolumes...)
	c.networks()
	if way := stackWay(st, nil); way == control.DumpWayCommand || way == control.DumpWayStop {
		c.warn(control.StackMoveDumpWay, "the database is saved by a setting of the stack (a command or stopping the container); the setting moves with the stack, and a command then runs on the other host too",
			"Make sure the command works on the other host.", way)
	}
	c.grantsAndPromotes()
	for _, p := range st.Ports {
		for _, n := range p.Reachable {
			c.res.Ports = append(c.res.Ports, control.StackMovePort{Service: printable(p.Service), Port: n})
		}
	}
	c.images()
}

func (c *moveRun) networks() {
	st := c.ref.st
	view, err := stacks.ReadNetworks(st.Dir, st.ComposeFiles)
	if err != nil {
		c.notChecked("networks", "the compose files could not be read for networks", false)
		return
	}
	var names []string
	for _, n := range view.External {
		names = append(names, n)
	}
	slices.Sort(names)
	c.warn(control.StackMoveExternalNetwork, "the stack joins networks that are declared external: they are not part of the stack and must exist on the other host",
		"Create the networks on the other host before the stack starts.", names...)
}

// grantsAndPromotes warns of the grants that name the stack and of the stacks that take their versions over from it.
func (c *moveRun) grantsAndPromotes() {
	name := c.ref.st.Name
	list, err := c.m.grants.List()
	if err != nil {
		c.notChecked("grants", "the grants could not be read", false)
	}
	var items []string
	for _, g := range list {
		if g.Stack == name {
			items = append(items, holder(g)+": "+g.Action)
		}
	}
	c.warn(control.StackMoveGrants, "grants name this stack; they belong to this host and do not move",
		"Add the grants on the other host with 'qhost grant add'.", items...)
	var from []string
	for _, o := range c.owned {
		if o.st.Err == nil && o.st.Rules != nil && o.st.Rules.Update.PromoteSource == name {
			from = append(from, o.st.Name)
		}
	}
	c.warn(control.StackMovePromoteSource, "other stacks name this stack as the source of a promotion; they cannot take versions over from it once it is gone",
		"Change promote_source in the settings of these stacks.", from...)
}

// images lists the images with their architecture and warns of the registries this instance holds a login for.
func (c *moveRun) images() {
	if c.m.images == nil {
		c.notChecked("images", "the container engine is not available to this check", false)
		return
	}
	ctx, cancel := context.WithTimeout(c.ctx, imageLimit)
	defer cancel()
	refs, err := c.m.images.ImageRefs(ctx, c.ref.st)
	if err != nil {
		c.notChecked("images", "the images could not be read from the compose files", false)
		return
	}
	slices.Sort(refs)
	for _, ref := range slices.Compact(refs) {
		img := control.StackMoveImage{Image: printable(ref)}
		if arch, err := c.m.images.ImageArch(ctx, ref); err == nil {
			img.Architecture = arch
		}
		c.res.Images = append(c.res.Images, img)
	}
	c.logins(refs)
}

// logins names the registries of refs this instance has a stored login for; only the host is named.
func (c *moveRun) logins(refs []string) {
	have, err := c.m.creds.List()
	if err != nil {
		c.notChecked("registry-logins", "the stored credentials could not be read", false)
		return
	}
	stored := map[string]bool{}
	for _, e := range have {
		stored[e.Name] = true
	}
	var hosts []string
	for _, ref := range refs {
		if host := imageHost(ref); host != "" && !slices.Contains(hosts, host) {
			if name, ok := registrylogin.Name(host); ok && stored[name] {
				hosts = append(hosts, host)
			}
		}
	}
	slices.Sort(hosts)
	c.warn(control.StackMoveRegistryLogin, "the stack pulls images from registries this instance has a login for; logins belong to the instance and do not move",
		"Store the logins on the other host with 'qhost credential set'.", hosts...)
}

// imageHost is the registry host of an image reference; empty when the reference cannot be read.
func imageHost(ref string) string {
	ref, _, _ = strings.Cut(ref, "@")
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		ref = ref[:i]
	}
	repo, err := registry.ParseRepo(ref)
	if err != nil {
		return ""
	}
	return repo.Host
}
