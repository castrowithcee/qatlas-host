package hostchange

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
)

// StackParts is what the deploy service names for the restore of a stack: the way it saves its database, its
// data folders, its volumes and, for the way dump, its databases.
type StackParts struct {
	Way     string
	Folders []string
	Volumes []StackVolume
	Dumps   []StackDump
	// Anonymous says a container of the stack uses an anonymous volume, which a restore leaves as it is.
	Anonymous bool
	// Create says the stack has no container on this host or lacks a volume, so it is created before its data comes back;
	// First that it was never deployed, so its first run starts it.
	Create, First bool
	// Rootless is set for a stack of a rootless engine.
	Rootless *RootlessEngine
}

// RootlessEngine is the rootless engine of a stack: its owner, the folder of the stack, the folder of its volumes and the
// IDs of the host its containers have.
type RootlessEngine struct {
	User, StackDir, Volumes string
	IDs                     ownermap.Namespace
}

// StackVolume is a Docker volume and its folder on the host, which is empty for one that is Missing.
type StackVolume struct {
	Name, Mountpoint string
	Missing          bool
}

// StackDump is a database container by its Compose service, the kind of its database and the name of the file of its
// dump in the folder of the stack.
type StackDump struct{ Service, Kind, File string }

var (
	volumeName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
	// The names of the dumps as the deploy service keeps them: a folder per stack, a file per Compose service.
	restoreStack    = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	restoreService  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,62}$`)
	restoreKind     = regexp.MustCompile(`^[a-z]{1,20}$`)
	restoreDumpFile = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,80}$`)
)

// RootlessPrefix starts the id of a rootless engine, rootless:<user>.
const RootlessPrefix = "rootless:"

// volumeData is the folder of the content of a volume of the system engine.
func volumeData(name string) string { return volumeIn(dockerVolumes, name) }

func volumeIn(folder, name string) string { return path.Join(folder, name, "_data") }

// RestoreStackParts turns the answer of the deploy service into the arguments of ActionBackupRestoreStack after
// the stack: way=<way>, for a stack of a rootless engine engine=, stack-folder=, volume-folder=, user-ids= and group-ids=, then folder=<path>, volume=<name> and dump=<kind>/<service>/<file> for each, and anonymous=yes
// when the stack uses anonymous volumes. new=<name> follows the volumes for each one this host lacks, and create=yes and
// first=yes say that the stack is created and that its first run starts it. It refuses a volume
// that lies elsewhere than where the regular backup saves the volumes.
func RestoreStackParts(p StackParts) ([]string, error) {
	out, volume := []string{"way=" + p.Way}, volumeData
	if r := p.Rootless; r != nil {
		out = append(out, "engine="+RootlessPrefix+r.User, "stack-folder="+r.StackDir, "volume-folder="+r.Volumes,
			"user-ids="+r.IDs.UID.Arg(), "group-ids="+r.IDs.GID.Arg())
		volume = func(name string) string { return volumeIn(r.Volumes, name) }
	}
	for _, f := range p.Folders {
		out = append(out, "folder="+f)
	}
	for _, v := range p.Volumes {
		if !v.Missing && v.Mountpoint != volume(v.Name) {
			return nil, Refusef("the volume %s lies at %s, which the regular backup does not save; only volumes in %s can be restored", v.Name, v.Mountpoint,
				strings.TrimSuffix(volume(v.Name), "/"+v.Name+"/_data"))
		}
		out = append(out, "volume="+v.Name)
	}
	for _, v := range p.Volumes {
		if v.Missing {
			out = append(out, "new="+v.Name)
		}
	}
	for _, d := range p.Dumps {
		out = append(out, "dump="+d.Kind+"/"+d.Service+"/"+d.File)
	}
	if p.Anonymous {
		out = append(out, "anonymous=yes")
	}
	if p.Create {
		out = append(out, "create=yes")
	}
	if p.First {
		out = append(out, "first=yes")
	}
	return out, nil
}

// stackParts are the parts of the restore of a stack.
type stackParts struct {
	way     string
	folders []string
	volumes []string
	dumps   []StackDump
	// anonymous says the stack uses anonymous volumes, which are not restored.
	anonymous bool
	// create and first are as in StackParts; missing are the volumes among volumes this host lacks.
	create, first bool
	missing       []string
	// engine is rootless:<user> for a stack of a rootless engine and empty for one of the system engine; owner holds the
	// rest of what is known of a rootless engine.
	engine string
	owner  RootlessEngine
}

func (p stackParts) rootless() bool { return p.engine != "" }

func (p stackParts) engineName() string {
	if p.rootless() {
		return p.engine
	}
	return "system"
}

func (p stackParts) volumeData(name string) string {
	if p.rootless() {
		return volumeIn(p.owner.Volumes, name)
	}
	return volumeData(name)
}

// dests are the places the restore empties and fills: the folders, then the folders of the volumes.
func (p stackParts) dests() []string {
	out := slices.Clone(p.folders)
	for _, v := range p.volumes {
		out = append(out, p.volumeData(v))
	}
	return out
}

// dumpFile is the file of the dump of d in the state folder of the deploy service, as the snapshot holds it.
func dumpFile(stack string, d StackDump) string {
	return path.Join(DeployDumpDir, stack, d.File)
}

// stageDir is the folder the restore leaves the dumps of stack in for the deploy service.
func stageDir(stack string) string { return path.Join(DeployStageDir, stack) }

// parseStackParts checks the parts lexically. A folder is absolute and clean, at least two levels deep, in no
// system or locked place and not among the folders of qhost or Docker; the deploy service names it at capture.
func parseStackParts(args []string) (stackParts, error) {
	var p stackParts
	if len(args) == 0 || !strings.HasPrefix(args[0], "way=") {
		return p, Argf("%s takes the way the stack saves its database first, as way=<way>", ActionBackupRestoreStack)
	}
	p.way = strings.TrimPrefix(args[0], "way=")
	if !slices.Contains([]string{wayDump, wayCommand, wayStop, wayFiles}, p.way) {
		return p, Argf("the way %s is not one of dump, command, stop and files", p.way)
	}
	seen := map[string]bool{}
	for _, a := range args[1:] {
		if seen[a] {
			return p, Argf("%s is named twice", a)
		}
		seen[a] = true
		if err := p.add(a); err != nil {
			return p, err
		}
	}
	if err := p.checkEngine(); err != nil {
		return p, err
	}
	if len(p.missing) > 0 && !p.create {
		return p, Argf("new=<name> needs create=yes")
	}
	if len(p.folders)+len(p.volumes)+len(p.dumps) == 0 {
		return p, Refusef("the stack has no data folder, no volume and no dump of a database to restore")
	}
	return p, nil
}

// add takes one part after the way.
func (p *stackParts) add(a string) error {
	kind, value, _ := strings.Cut(a, "=")
	switch kind {
	case "folder":
		if err := checkStackFolder(value); err != nil {
			return err
		}
		p.folders = append(p.folders, value)
	case "volume":
		if !volumeName.MatchString(value) {
			return Argf("%s is not the name of a Docker volume", value)
		}
		p.volumes = append(p.volumes, value)
	case "new":
		if !slices.Contains(p.volumes, value) {
			return Argf("new=%s does not name a volume named before", value)
		}
		p.missing = append(p.missing, value)
	case "anonymous", "create", "first":
		return p.mark(kind, value)
	case "dump":
		f := strings.Split(value, "/")
		if p.way != wayDump || len(f) != 3 || !restoreKind.MatchString(f[0]) || !restoreService.MatchString(f[1]) || !restoreDumpFile.MatchString(f[2]) ||
			slices.ContainsFunc(p.dumps, func(d StackDump) bool { return d.Service == f[1] }) {
			return Argf("dump=%s does not name a database by its kind, Compose service and file once, as way=dump allows", value)
		}
		p.dumps = append(p.dumps, StackDump{Kind: f[0], Service: f[1], File: f[2]})
	default:
		return p.addEngine(kind, value)
	}
	return nil
}

// mark takes one of the parts that only say yes.
func (p *stackParts) mark(kind, value string) error {
	if value != "yes" {
		return Argf("%s=%s is not %s=yes", kind, value, kind)
	}
	switch kind {
	case "anonymous":
		p.anonymous = true
	case "create":
		p.create = true
	case "first":
		p.first = true
	}
	return nil
}

func checkStackFolder(dir string) error {
	if err := checkRestorePath(dir); err != nil {
		return err
	}
	switch {
	case strings.Count(dir, "/") < 2 || IsSystemPath(dir):
		return Refusef("%s is no data folder of a stack: it is a system folder or a folder right below /", dir)
	case lockedReason(dir) != "":
		return Refusef("%s is locked: %s", dir, lockedReason(dir))
	}
	for _, own := range []string{deployStateDir, dockerVolumes, "/var/lib/qhost", "/var/lib/qhost-host"} {
		if lexicallyUnder(own, dir) || lexicallyUnder(dir, own) {
			return Refusef("%s is no data folder of a stack: it lies in or above %s", dir, own)
		}
	}
	return nil
}
