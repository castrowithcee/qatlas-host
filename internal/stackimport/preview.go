package stackimport

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// The codes of the blocks the preview finds itself; those of control.StackImportCheckResult come besides.
const (
	BlockUnreadable  = "stack-unreadable"
	BlockProjectName = "project-name"
	BlockEngine      = "engine"
	BlockOwners      = "owners"
	BlockFolder      = control.StackImportFolder
	BlockFolderThere = "folder-exists"
	BlockVolumeName  = "volume-name"
	BlockSpace       = "space"
	BlockPortTaken   = "port-taken"
)

// Preview is what an import would do on this host, for a person to decide on. Everything in it comes from the archive
// and is printable; it never holds the value of a secret.
type Preview struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Folder string `json:"folder"`
	Stack  string `json:"stack"`
	// Engine is the engine of this host the stack goes into, empty when a block says why there is none. Owners are the
	// ranges of the old and the new rootless engine, from the one to the other all owners and ACLs move.
	Engine string          `json:"engine"`
	Owners *ownermap.Shift `json:"owners,omitempty"`
	// Into is the source that exists the stack goes into, with an empty path for a source of its own. Its Remote says that
	// the import pushes a commit; only AddCheck tells it. Notes are what is worth knowing of that source.
	Into  control.StackImportSourceInfo `json:"into,omitzero"`
	Notes []control.StackMoveIssue      `json:"notes"`

	Created time.Time `json:"created"`
	// Version is the version of qhost that wrote the archive, Commit the commit the stack folder was at.
	Version      string `json:"qhost_version"`
	Commit       string `json:"commit,omitempty"`
	Architecture string `json:"architecture"`
	// Stopped says the stack stood still while its data was read.
	Stopped bool `json:"stopped"`
	// Bytes are all data of the archive, files together.
	Bytes   int64                 `json:"bytes"`
	Folders []string              `json:"folders"`
	Volumes []stackarchive.Volume `json:"volumes"`
	Dumps   []Dump                `json:"dumps"`
	// Omitted, Warnings and OldNotChecked are what the export left out, warned of and could not check.
	Omitted       []string             `json:"omitted"`
	Warnings      []stackarchive.Issue `json:"warnings"`
	OldNotChecked []stackarchive.Issue `json:"old_not_checked"`
	// Routes and Ports are those of the old host, with what the import does with each.
	Routes []Route `json:"routes"`
	Ports  []Port  `json:"ports"`

	// Mounts, Rights and OutsideFiles are what the containers get of this host besides their own folder.
	Mounts       []stacks.HostMount `json:"mounts"`
	Rights       []stacks.HostRight `json:"rights"`
	OutsideFiles []string           `json:"outside_files"`
	Commands     []Command          `json:"commands"`
	Images       []Image            `json:"images"`
	// Builds are the services whose image is built on this host from the files of the stack.
	Builds []string `json:"builds"`

	Blocks []control.StackMoveIssue `json:"blocks"`
	// NotChecked names what nobody could tell: the stack may do more than the preview shows. A Blocker stops the import.
	NotChecked []control.StackMoveUnchecked `json:"not_checked"`
	// HostChecked says that AddCheck added the answer of the deploy service.
	HostChecked bool `json:"host_checked"`
	// Versioned are the files of the stack folder Git tracked on the old host.
	Versioned []string `json:"-"`
	// Receipt is the receipt of the archive of a handover, which is shown nowhere.
	Receipt string `json:"-"`
	// secretKeys are the secret-like keys with a value in .env.
	secretKeys []string
	// volumeDir is where the engine keeps its volumes.
	volumeDir string
	// composeVolumes are the Docker names of the volumes of the compose files.
	composeVolumes []string
	// services are those of the compose files, bindings the ports of the host they publish.
	services []string
	bindings []stacks.HostBinding
}

// Dump is a dump of the archive. Load says it is loaded into the database of its service; Reason says why not.
type Dump struct {
	Service string `json:"service,omitempty"`
	Kind    string `json:"kind"`
	File    string `json:"file,omitempty"`
	Load    bool   `json:"load"`
	Reason  string `json:"reason,omitempty"`
}

// Command is a command qhost will run for the stack, by the name of its setting.
type Command struct {
	Setting string   `json:"setting"`
	Words   []string `json:"words"`
}

// Image is an image of the stack; State and Reason are those of control.StackImportImage, empty before AddCheck.
type Image struct {
	Image  string `json:"image"`
	State  string `json:"state,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// Blocked tells whether something that is known stands against the import. Before AddCheck that is not all of it.
func (p Preview) Blocked() bool {
	return len(p.Blocks) > 0 || slices.ContainsFunc(p.NotChecked, func(n control.StackMoveUnchecked) bool { return n.Blocker })
}

// CanImport tells whether nothing stands against the import, the deploy service included.
func (p Preview) CanImport() bool { return p.HostChecked && !p.Blocked() }

// Block adds what stands against the import besides the archive and the deploy service.
func (p Preview) Block(i control.StackMoveIssue) Preview {
	p.Blocks = append(slices.Clone(p.Blocks), i)
	return p.clean()
}

// Unchecked adds a part that could not be checked.
func (p Preview) Unchecked(what, reason string) Preview {
	p.NotChecked = append(slices.Clone(p.NotChecked), control.StackMoveUnchecked{What: what, Reason: reason})
	return p.clean()
}

// LoadServices are the databases whose dump is loaded.
func (p Preview) LoadServices() []string {
	var out []string
	for _, d := range p.Dumps {
		if d.Load {
			out = append(out, d.Service)
		}
	}
	return out
}

// CheckArgs is what the deploy service has to know for its part of the preview.
func (p Preview) CheckArgs() control.StackImportCheckArgs {
	a := control.StackImportCheckArgs{Stack: p.Stack, Folder: p.Folder, Into: p.Into.Path, SecretKeys: p.secretKeys, Volumes: slices.Clone(p.composeVolumes)}
	for _, v := range p.Volumes {
		a.Volumes = append(a.Volumes, v.Name)
	}
	slices.Sort(a.Volumes)
	a.Volumes = slices.Compact(a.Volumes)
	for _, i := range p.Images {
		a.Images = append(a.Images, i.Image)
	}
	return a
}

// AddCheck adds the answer of the deploy service to CheckArgs.
func (p Preview) AddCheck(r control.StackImportCheckResult) Preview {
	p.HostChecked = true
	p.Blocks = append(slices.Clone(p.Blocks), r.Conflicts...)
	p.NotChecked = append(slices.Clone(p.NotChecked), r.NotChecked...)
	p.Notes = append(slices.Clone(p.Notes), r.Warnings...)
	if r.Into != nil {
		p.Into = *r.Into
	}
	p.Images = nil
	for _, i := range r.Images {
		p.Images = append(p.Images, Image(i))
	}
	return p.clean()
}

func (p *Preview) block(code, reason, fix string, items ...string) {
	p.Blocks = append(p.Blocks, control.StackMoveIssue{Code: code, Reason: reason, Fix: fix, Items: items})
}

func (p *Preview) notChecked(what, reason string) {
	p.NotChecked = append(p.NotChecked, control.StackMoveUnchecked{What: what, Reason: reason})
}

func (p *Preview) unclear(what, reason string, items []string) {
	if len(items) > 0 {
		p.notChecked(what, reason+": "+strings.Join(items, ", "))
	}
}

// preview puts the preview together from the manifest and the files of the stack.
func preview(m stackarchive.Manifest, d *definitions, o Options, own *owners) Preview {
	folder := cmp.Or(o.Folder, "/srv/"+m.Stack)
	if o.Into != "" {
		folder = path.Join(o.Into, m.Stack)
	}
	p := Preview{Folder: folder, Into: control.StackImportSourceInfo{Path: o.Into}, Stack: m.Stack, Created: m.Created, Version: m.Version, Commit: m.Commit, Architecture: m.Architecture, Stopped: m.Stopped,
		Folders: m.Folders, Volumes: m.Volumes, Omitted: m.Omitted, Warnings: m.Warnings, OldNotChecked: m.NotChecked, Versioned: m.Versioned}
	for _, n := range d.sizes {
		p.Bytes += n
	}
	for _, x := range m.Dumps {
		e := Dump{Service: x.Service, Kind: x.Kind, File: x.File, Load: loadable(x), Reason: x.Skipped}
		if !e.Load && e.File != "" {
			e.Reason = "qhost cannot load it into a database; it stays in the archive"
		}
		p.Dumps = append(p.Dumps, e)
	}
	p.engine(own)
	p.intoSource()
	if !p.target(folder) {
		folder = p.proposed()
	}
	p.space(folder)
	if d.skipped > 0 {
		p.notChecked("files", fmt.Sprintf("the stack has too many files; %d were not read", d.skipped))
	}
	if st, ok := p.stack(d, m.Stack); ok {
		p.scan(st, d, folder)
	}
	p.oldHost(m)
	return p
}

// target looks at the folder the stack goes to and tells whether it has the form of one.
func (p *Preview) target(folder string) bool {
	if err := service.ValidateStackDir(folder); err != nil {
		p.block(BlockFolder, err.Error(), "Name another folder, for example "+p.proposed()+".", folder)
		return false
	}
	if p.Into.Path != "" {
		// The deploy service looks into its source.
		return true
	}
	switch _, err := os.Lstat(folder); {
	case err == nil:
		p.block(BlockFolderThere, "the folder exists already, and the import makes the folder itself so that it can take everything back", "Name a folder that does not exist, or remove this one.", folder)
	case !errors.Is(err, fs.ErrNotExist):
		p.NotChecked = append(p.NotChecked, control.StackMoveUnchecked{What: "folder", Reason: "nobody can tell whether the folder exists: " + err.Error(), Blocker: true})
	}
	return true
}

// intoSource adds what the old host said against the way into a source that exists: a stack that was the whole folder of
// its source, and absolute paths into the old folder, which would lead nowhere.
func (p *Preview) intoSource() {
	if p.Into.Path == "" {
		return
	}
	for _, w := range p.Warnings {
		if w.Condition == control.StackMoveIntoExisting {
			p.block(w.Code, w.Reason, "Import the stack as a source of its own.", w.Items...)
		}
		if w.Code != control.StackMoveAbsoluteBind {
			continue
		}
		// An item is "service: path".
		old := slices.DeleteFunc(slices.Clone(w.Items), func(i string) bool {
			_, dir, _ := strings.Cut(i, ": ")
			return strings.HasPrefix(dir+"/", p.Folder+"/")
		})
		if len(old) > 0 {
			p.block(control.MoveAbsoluteBind, "a bind mount names a path inside the folder of the old host as an absolute path, which does not lead into the folder of the source",
				"Use a relative path such as ./data in the compose file on the old host and export the stack again.", old...)
		}
	}
}

func (p *Preview) proposed() string { return "/srv/" + p.Stack }

// dockerVolumes is where the system engine keeps its volumes, stateDir where the import unpacks the archive first.
const (
	dockerVolumes = "/var/lib/docker/volumes"
	stateDir      = "/var/lib/qhost-host"
)

// space compares the data with the disks it goes to.
func (p *Preview) space(folder string) {
	for _, dir := range []string{folder, stateDir, p.volumeDir} {
		if dir == p.volumeDir && (dir == "" || len(p.Volumes) == 0) {
			continue
		}
		limit, err := backuptarget.FreeSpaceLimit(dir)
		if err != nil {
			p.notChecked("space", "the free space at "+dir+" cannot be read: "+err.Error())
		} else if p.Bytes > limit {
			p.block(BlockSpace, fmt.Sprintf("the archive holds %d bytes, and the import takes at most half of the free space, %d bytes at %s", p.Bytes, limit, dir),
				"Free space on the disk, or name a folder on another one.")
			return
		}
	}
}

// stack reads the stack as the deploy service will once it is in its folder. ok is false when there is nothing to scan.
func (p *Preview) stack(d *definitions, want string) (st stacks.Stack, ok bool) {
	const fix = "Repair the stack on the old host and export it again."
	list, err := stacks.Load(d.dir)
	switch {
	case err != nil:
		p.block(BlockUnreadable, "the stack cannot be read: "+d.text(err), fix)
		return st, false
	case len(list) != 1 || list[0].Folder != stacks.RootFolder:
		p.block(BlockUnreadable, "the archive holds no compose file at the top of the stack folder", fix)
		return st, false
	}
	st = list[0]
	p.secretKeys = service.SecretLikeKeys(st.Env)
	if st.Err != nil {
		p.block(BlockUnreadable, "the stack cannot be read: "+d.text(st.Err), fix)
	} else if st.Name != want && p.Into.Path != "" {
		p.block(control.MoveProjectName, "the stack is the Compose project "+want+", but in the source it would be "+st.Name+" and not find its volumes", fix)
	} else if st.Name != want {
		p.block(BlockProjectName, "the stack is the Compose project "+want+", but in this folder it would be "+st.Name+" and not find its volumes",
			"Name a folder that is called like the stack: "+p.proposed()+".")
	}
	return st, len(st.ComposeFiles) > 0
}

// text is an error without the path of the private folder.
func (d *definitions) text(err error) string {
	return strings.ReplaceAll(strings.ReplaceAll(err.Error(), d.dir+"/", ""), d.dir, d.name)
}

// scan adds what the stack would do on this host.
func (p *Preview) scan(st stacks.Stack, d *definitions, folder string) {
	// The volumes are named after the project also when the folder would give it another name.
	st.Name = p.Stack
	s := stacks.ScanImport(st, stacks.ImportSource{Folder: folder, Links: d.links, SecretNames: slices.Collect(maps.Keys(d.secrets)), SecretsUnclear: d.secretsUnclear})
	p.Mounts, p.Rights, p.OutsideFiles, p.Builds = s.Mounts, s.Rights, s.OutsideFiles, s.Builds
	for _, i := range s.Images {
		p.Images = append(p.Images, Image{Image: i})
	}
	p.systemPaths()
	p.unclear("unresolved", "these depend on a variable whose value is not certain, such as one of secrets.env", s.Unresolved)
	p.unclear("included-files", "qhost does not follow these, so what they bring in is not shown", s.Skipped)
	p.unclear("compose-files", "these cannot be read or hold more than one document", s.Unreadable)
	if len(s.Unreadable) > 0 {
		p.block(BlockUnreadable, "a compose file cannot be read as a whole, so nobody can tell what the stack does", "Make each compose file one readable YAML document on the old host and export the stack again.", s.Unreadable...)
	}
	p.volumes(s)
	p.commands(st, d)
	p.hostPorts(st, d)
}

// volumes holds the volumes of the archive against those of the compose files: data in a volume of another name would
// not be found.
func (p *Preview) volumes(s stacks.ImportScan) {
	have := map[string]string{}
	for _, v := range p.Volumes {
		have[v.Key] = v.Name
	}
	var lacking, other []string
	for _, key := range slices.Sorted(maps.Keys(s.Volumes)) {
		name := s.Volumes[key]
		if strings.Contains(name, "$") {
			p.notChecked("volumes", "the name of the volume "+key+" depends on a variable whose value is not certain")
			continue
		}
		p.composeVolumes = append(p.composeVolumes, name)
		switch was, ok := have[key]; {
		case !ok:
			lacking = append(lacking, name)
		case was != name:
			other = append(other, key+": "+was+" in the archive, "+name+" in the compose files")
		}
	}
	p.unclear("volumes", "the archive does not have these volumes of the compose files, so they start empty", lacking)
	if len(other) > 0 {
		p.block(BlockVolumeName, "the stack would not find its data, since its volumes have other names than in the archive", "Export the stack again on the old host.", other...)
	}
}

// commands names the commands of the settings word by word. A secret of the stack in one is not shown, which is said.
func (p *Preview) commands(st stacks.Stack, d *definitions) {
	if st.Rules == nil || st.Rules.Backup == nil || len(st.Rules.Backup.Command) == 0 {
		return
	}
	r := &redact.Redactor{}
	for _, v := range d.secrets {
		r.Add(v)
	}
	for k, v := range st.Env {
		if stacks.SecretLikeKey(k) {
			r.Add(v)
		}
	}
	c := Command{Setting: "backup.command"}
	hidden := false
	for _, w := range st.Rules.Backup.Command {
		shown := r.Apply(w)
		hidden = hidden || shown != w
		c.Words = append(c.Words, shown)
	}
	p.Commands = append(p.Commands, c)
	if hidden {
		p.notChecked(c.Setting, "a part of the command is also a value of secrets.env or .env and is not shown")
	}
}
