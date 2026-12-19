package service

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/appnet"
	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// removalPlan is the plan with what carrying it out needs besides the names it shows.
type removalPlan struct {
	control.StackRemovePlan
	t          removeTarget
	containers []string // IDs
	join       bool     // qhost keeps a file of the join
	follow     bool     // the working copy still has the stack
	entries    []string // the names in the folder, as the file system has them
	external   struct{ volumes, networks []string }
	imported   bool // see control.StackRemovePlanArgs
}

// plan reads everything there is of the stack and changes nothing.
func (s *removeService) plan(ctx context.Context, name string, imported bool) (*removalPlan, error) {
	t, err := s.target(ctx, name)
	if err != nil {
		return nil, err
	}
	if t.listed {
		s.secrets.register(t.st)
	}
	if imported, err = s.neverRan(t, imported); err != nil {
		return nil, err
	}
	p := &removalPlan{t: t, imported: imported, StackRemovePlan: control.StackRemovePlan{
		Stack: name, Listed: t.listed, Resumed: t.rec != nil, Source: t.src.conf.Path, Blocked: []string{}, Keeps: []control.StackRemoveKept{},
	}}
	if t.rec != nil {
		p.external.volumes, p.external.networks = t.rec.ExternalVolumes, t.rec.ExternalNetworks
	}
	for _, step := range []func(context.Context, *removalPlan) error{s.planFolder, s.planGit, s.planEngine, s.planState, s.planOthers} {
		if err := step(ctx, p); err != nil {
			return nil, err
		}
	}
	p.Nothing = p.Folder == "" && p.Commit == nil && !p.follow && p.Settings == "" && len(p.containers)+len(p.Volumes)+len(p.Networks)+
		len(p.Grants)+len(p.PromoteRefs)+p.Backups == 0 && p.ProxyNetwork == "" && !p.Dumps && !p.Resumed
	slices.SortFunc(p.Keeps, func(a, b control.StackRemoveKept) int {
		return cmp.Or(strings.Compare(a.Kind, b.Kind), strings.Compare(a.Name, b.Name))
	})
	p.keepAlways()
	p.Fingerprint = p.fingerprint()
	return p, nil
}

// neverRan tells whether the stack is one of an import that is taken back, which a stack that ran never is.
func (s *removeService) neverRan(t removeTarget, imported bool) (bool, error) {
	if !imported {
		return false, nil
	}
	st, _, err := t.src.eng.Stack(t.st.Name)
	if err != nil {
		return false, err
	}
	return st.Deployed == "", s.check(t.st.Name, st.Deployed == "")
}

// fingerprint covers everything the plan shows but the reasons that keep it from running, which are checked again, and
// who else publishes a port, which changes with any container of the host and concerns no step of the service.
func (p *removalPlan) fingerprint() string {
	c := p.StackRemovePlan
	c.Blocked, c.Fingerprint = nil, ""
	c.Ports = slices.Clone(c.Ports)
	for i := range c.Ports {
		c.Ports[i].UsedBy = nil
	}
	data, _ := json.Marshal(c)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (p *removalPlan) keep(kind, name, reason string) {
	p.Keeps = append(p.Keeps, control.StackRemoveKept{Kind: kind, Name: printable(name), Reason: reason})
}

func (p *removalPlan) block(format string, args ...any) {
	p.Blocked = append(p.Blocked, fmt.Sprintf(format, args...))
}

func (p *removalPlan) keepAlways() {
	p.keep(control.StackKeptRuns, "", "the runs with their logs, the action log and the entry of the stack as removed stay")
	p.keep(control.StackKeptGitHistory, "", "every commit and tag stays, so the files of the stack and any secret ever committed stay in the Git history")
	p.keep(control.StackKeptTargets, "", "the states on the backup targets of the host stay until their own retention removes them")
	p.keep(control.StackKeptImages, "", "the images stay on the engine")
}

// planFolder finds the files: the folder with what is in it, the settings file and what keeps them from being deleted.
func (s *removeService) planFolder(_ context.Context, p *removalPlan) error {
	t := p.t
	has, err := hasSettingsFile(t.src.conf.Path, t.st.Name)
	if err != nil {
		return err
	}
	if has {
		p.Settings = stacks.SettingsPath(t.st.Name)
	}
	if !t.folder {
		p.keep(control.StackKeptFile, t.st.Dir, "another stack uses the folder now, or it was the root of the source, where qhost cannot tell what was the stack's")
		return nil
	}
	root := t.st.Folder == stacks.RootFolder
	entries, exists, err := folderEntries(t.src.conf.Path, t.st.Folder)
	if err != nil {
		return control.NewError(control.CodeInvalid, "the folder of the stack cannot be read: "+printable(err.Error()))
	}
	if root && t.rec != nil && !t.listed {
		// What came to the root since the removal began is not the stack's.
		entries = slices.DeleteFunc(entries, func(n string) bool { return !slices.Contains(t.rec.Entries, n) })
	}
	if !exists || (root && len(entries) == 0) {
		return nil
	}
	p.Folder, p.Root, p.entries, p.Entries = t.st.Dir, root, entries, mapAll(entries, printable)
	return s.blockFolder(p)
}

// blockFolder names what keeps the folder from being deleted.
func (s *removeService) blockFolder(p *removalPlan) error {
	st := p.t.st
	mounts, err := s.mounts()
	if err != nil {
		return err
	}
	inside, err := mountedIn(mounts, st.Dir, p.Root)
	if err != nil {
		return err
	}
	if len(inside) > 0 {
		p.block("something is mounted in the folder of the stack (%s), and qhost deletes nothing beyond a mount; unmount it first", names(inside))
	}
	if !p.Root && slices.Contains(p.entries, ".git") {
		p.block("the folder %s holds a Git repository of its own, whose history would be lost; move it out of the folder first", printable(st.Dir))
	}
	if len(st.Ignored) > 0 && !p.imported {
		p.block("the folder holds subfolders with a compose file of their own (%s), and qhost cannot tell whether they belong to this stack; move them out of the folder first", names(st.Ignored))
	}
	return nil
}

// planGit finds the commit and the uncommitted changes that would be lost.
func (s *removeService) planGit(ctx context.Context, p *removalPlan) error {
	facts, err := p.t.src.eng.RemovalFacts(ctx, p.t.git())
	if err != nil {
		return err
	}
	p.follow = facts.Follow
	for _, c := range facts.Changes {
		p.Changes = append(p.Changes, control.StackRemoveChange{Path: printable(c.Path), Kind: c.Kind})
	}
	if !facts.Commit {
		return nil
	}
	p.Commit = &control.StackRemoveCommit{Message: p.message(), Remote: p.t.src.conf.URL}
	if p.t.folder {
		path := p.t.st.Folder + "/"
		if p.t.st.Folder == stacks.RootFolder {
			path = "everything but " + stacks.SettingsTop + "/"
		}
		p.Commit.Paths = append(p.Commit.Paths, path)
	}
	if facts.InSettings {
		p.Commit.Paths = append(p.Commit.Paths, stacks.SettingsPath(p.Stack))
	}
	return nil
}

// planEngine finds the containers, volumes and networks of exactly this Compose project.
func (s *removeService) planEngine(ctx context.Context, p *removalPlan) error {
	log := &projectLog{}
	parts, err := s.engine.ProjectParts(ctx, p.Stack, p.t.st.Dir, log)
	if err != nil {
		return s.engineFailed(p.Stack, "the container engine cannot be asked", err)
	}
	if len(parts.Elsewhere) > 0 {
		var l []string
		for _, c := range parts.Elsewhere {
			l = append(l, fmt.Sprintf("%s (project %s, folder %s)", c.Name, c.Project, c.WorkingDir))
		}
		p.block("containers with the project name of the stack run from another folder, or containers of another project run from its folder, so qhost cannot tell what belongs to the stack: %s", names(l))
	}
	for _, c := range parts.Containers {
		p.containers, p.Containers = append(p.containers, c.ID), append(p.Containers, printable(c.Name))
	}
	if err := s.planExternal(ctx, p, &parts); err != nil {
		return err
	}
	p.Volumes = p.own(control.StackKeptVolume, "volume", parts.Volumes, p.external.volumes)
	p.Networks = p.own(control.StackKeptNetwork, "network", parts.Networks, p.external.networks)
	return s.planProxyNetwork(ctx, p, log)
}

// own are the volumes or networks Compose made for the stack that nobody else uses; the others are named as kept.
func (p *removalPlan) own(kind, word string, objects []compose.ProjectObject, external []string) (out []string) {
	for _, o := range objects {
		switch {
		case slices.Contains(external, o.Name):
		case len(o.Users) > 0:
			p.keep(kind, o.Name, "containers of others use this "+word+": "+names(o.Users))
		default:
			out = append(out, o.Name)
		}
	}
	return out
}

// planExternal finds what the compose files declare external: from the files, the record of an unfinished removal or
// the history. Where none of them tells, no volume is taken for the stack's.
func (s *removeService) planExternal(ctx context.Context, p *removalPlan, parts *compose.ProjectParts) error {
	if p.t.listed {
		vols, nets, err := s.engine.ExternalNames(ctx, p.t.st, &projectLog{})
		switch {
		case err == nil:
			p.external.volumes, p.external.networks = vols, nets
		case p.t.rec == nil && len(parts.Volumes) > 0 && !p.imported:
			p.block("docker compose cannot read the configuration of the stack, so qhost cannot tell which volumes are external: %s", s.text(p.Stack, err))
		}
	} else if p.t.rec == nil && len(parts.Volumes) > 0 {
		vols, known, err := p.t.src.eng.ExternalVolumes(ctx, p.Stack, p.t.st.Folder)
		if err != nil {
			return err
		}
		if p.external.volumes = vols; !known {
			for _, v := range parts.Volumes {
				p.keep(control.StackKeptVolume, v.Name, "the compose files of the stack are gone and the history does not tell whether the volume is external; if it is the stack's, remove it with 'docker volume rm'")
			}
			parts.Volumes = nil
		}
	}
	for _, n := range p.external.volumes {
		p.keep(control.StackKeptVolume, n, "the volume is external: the compose files say that it does not belong to the stack")
	}
	for _, n := range p.external.networks {
		if n != appnet.NetworkName(p.Stack) {
			p.keep(control.StackKeptNetwork, n, "the network is external: the compose files say that it does not belong to the stack")
		}
	}
	return nil
}

func (s *removeService) planProxyNetwork(ctx context.Context, p *removalPlan, log compose.Logger) error {
	there, err := s.engine.HasProxyNetwork(ctx, p.Stack, log)
	if err != nil {
		return s.engineFailed(p.Stack, "the container engine cannot be asked", err)
	}
	// A file that cannot be read is still one to remove; removing it names the reason.
	p.join, _ = s.joins.Kept(p.t.st)
	if there || p.join {
		p.ProxyNetwork = appnet.NetworkName(p.Stack)
	}
	return nil
}

// planState finds what the deploy service keeps for the stack.
func (s *removeService) planState(_ context.Context, p *removalPlan) error {
	var err error
	if p.Dumps, err = s.dumps.Holds(p.Stack); err != nil {
		return fmt.Errorf("the dumps cannot be read: %w", err)
	}
	if p.imported {
		// An import makes neither backups nor grants, so those there are belong to an earlier stack of the name.
		return nil
	}
	if s.backups != nil {
		list, err := s.backups.List(p.Stack)
		if err != nil {
			return fmt.Errorf("the backups cannot be listed: %w", err)
		}
		p.Backups = len(list)
	}
	list, err := s.grants.List()
	if err != nil {
		p.Warnings = append(p.Warnings, "the grants file cannot be read, so grants on the stack are neither shown nor removed; 'sudo qhost doctor --fix' sets it aside")
	}
	for _, g := range list {
		if g.Stack == p.Stack {
			p.Grants = append(p.Grants, printable(g.User+" "+g.Action))
		}
	}
	return nil
}

// promoteRefs are the other stacks whose settings name the stack as their source.
func (s *removeService) promoteRefs(name string) []stackRef {
	var out []stackRef
	for _, ref := range s.eng.resolve().all {
		if ref.st.Name != name && ref.st.Rules != nil && ref.st.Rules.Update.PromoteSource == name {
			out = append(out, ref)
		}
	}
	return out
}

// planOthers finds what ties other stacks to this one, and what the containers use outside of it.
func (s *removeService) planOthers(ctx context.Context, p *removalPlan) error {
	r := s.eng.resolve()
	if !p.imported {
		for _, ref := range s.promoteRefs(p.Stack) {
			p.PromoteRefs = append(p.PromoteRefs, printable(ref.st.Name))
		}
	}
	for src, blocked := range r.blocked {
		if _, ok := blocked[p.Stack]; ok {
			p.block("the stack folder %s has a stack of the same name, which qhost would deploy once this one is gone; give it another Compose project name first", printable(src.conf.Path))
		}
	}
	slices.Sort(p.Blocked)
	return s.planContainers(ctx, p, r.all)
}

// planContainers finds the ports the stack publishes with who else does, and what its containers mount.
func (s *removeService) planContainers(ctx context.Context, p *removalPlan, all []stackRef) error {
	ports := []control.PublishedPort{}
	if p.t.rec != nil {
		ports = append(ports, p.t.rec.Ports...)
	}
	if p.t.listed {
		published, complete := publishedPorts(p.t.st)
		ports = append(ports, published...)
		if !complete {
			p.Warnings = append(p.Warnings, "not every published port of the stack can be read from its compose files; check the firewall for ports it leaves open")
		}
	}
	containers, err := s.docker.List(ctx)
	if err != nil {
		return s.engineFailed(p.Stack, "the container engine cannot be asked", err)
	}
	others := map[string][]control.PublishedPort{}
	for _, c := range containers {
		own := slices.Contains(p.containers, c.ID)
		if !own && c.State != "running" {
			continue
		}
		d, err := s.docker.Inspect(ctx, c.ID)
		if err != nil {
			return s.engineFailed(p.Stack, "the container "+c.Name+" cannot be inspected", err)
		}
		if own {
			ports = append(ports, containerPorts(d)...)
			p.addMounts(d)
			continue
		}
		others["container "+c.Name] = containerPorts(d)
	}
	for _, ref := range all {
		if ref.st.Name == p.Stack {
			continue
		}
		published, complete := publishedPorts(ref.st)
		if !complete {
			published = append(published, control.PublishedPort{From: 1, To: 65535, Protocol: "tcp"}, control.PublishedPort{From: 1, To: 65535, Protocol: "udp"})
		}
		others["stack "+ref.st.Name] = published
	}
	p.setPorts(ports, others)
	slices.Sort(p.AnonymousVolumes)
	return nil
}

func (p *removalPlan) setPorts(ports []control.PublishedPort, others map[string][]control.PublishedPort) {
	slices.SortFunc(ports, func(a, b control.PublishedPort) int {
		return strings.Compare(fmt.Sprintf("%05d-%05d/%s", a.From, a.To, a.Protocol), fmt.Sprintf("%05d-%05d/%s", b.From, b.To, b.Protocol))
	})
	for _, port := range slices.Compact(ports) {
		e := control.StackRemovePort{PublishedPort: port}
		for who, list := range others {
			if slices.ContainsFunc(list, port.Overlaps) {
				e.UsedBy = append(e.UsedBy, printable(who))
			}
		}
		slices.Sort(e.UsedBy)
		p.Ports = append(p.Ports, e)
	}
}

// publishedPorts is stacks.PublishedHostPorts in the form of the channel.
func publishedPorts(st stacks.Stack) ([]control.PublishedPort, bool) {
	list, complete := stacks.PublishedHostPorts(st)
	out := make([]control.PublishedPort, len(list))
	for i, p := range list {
		out[i] = control.PublishedPort{From: p.From, To: p.To, Protocol: p.Protocol}
	}
	return out, complete
}

func containerPorts(d docker.Details) []control.PublishedPort {
	var out []control.PublishedPort
	for _, p := range d.Ports {
		if p.PublicPort > 0 && !net.ParseIP(p.HostIP).IsLoopback() {
			out = append(out, control.PublishedPort{From: p.PublicPort, To: p.PublicPort, Protocol: p.Protocol})
		}
	}
	return out
}

// addMounts names the anonymous volumes of a container of the stack, which go with it, and what it uses outside of
// the stack, which stays.
func (p *removalPlan) addMounts(d docker.Details) {
	stays := func(kind, name, reason string) {
		if !slices.ContainsFunc(p.Keeps, func(k control.StackRemoveKept) bool { return k.Kind == kind && k.Name == printable(name) }) {
			p.keep(kind, name, reason)
		}
	}
	for _, m := range d.Mounts {
		src := filepath.Clean(m.Source)
		switch {
		case m.Type == "bind" && src != p.t.st.Dir && !strings.HasPrefix(src, p.t.st.Dir+"/"):
			stays(control.StackKeptBind, src, "the container "+printable(d.Name)+" mounts this path, which lies outside of the folder of the stack")
		case m.Type != "volume" || slices.Contains(p.Volumes, m.Name) || slices.Contains(p.AnonymousVolumes, m.Name):
		case anonymousVolume.MatchString(m.Name):
			p.AnonymousVolumes = append(p.AnonymousVolumes, m.Name)
		default:
			stays(control.StackKeptVolume, m.Name, "the stack uses the volume, but Compose did not make it for the stack")
		}
	}
}
