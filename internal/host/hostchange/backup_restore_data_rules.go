package hostchange

import (
	"context"
	"encoding/json"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
)

// What the data step never takes over, and the folders that hold stacks of the deploy service.

// dataRoots are the folders whose entries the data step brings back, /root only by choice.
var dataRoots = []string{"/home", "/srv", "/opt", "/usr/local", rootHome}

const (
	rootHome       = "/root"
	containerdDir  = "/opt/containerd"
	rootlessData   = ".local/share/docker"
	dockerDaemon   = "/etc/docker/daemon.json"
	deploySources  = "/var/lib/qhost-deploy/sources.json"
	reasonAdmin    = "it is the home of the administrator of the first setup, which stays as it is"
	reasonSSHKeys  = "old SSH keys come only with 'qhost backup restore-accounts --add keys:<name>', those of root never"
	reasonQhost    = "it belongs to Qatlas Host, which its installation brings"
	reasonRootless = "it is the data of a rootless engine, which builds its own; restore its stacks with restore-stack"
)

// dataRules is what the data step knows about both servers.
type dataRules struct {
	// admins are the homes here that are never written.
	admins []string
	// homes are those of the other accounts of people here, whose files may come from /etc/skel.
	homes []string
	// volumes are the data folders of Docker and of the volumes of the rootless engines of the old server.
	volumes []string
	// stacks are the folders of the old server that hold stacks.
	stacks []string
}

// skelFolder holds what useradd puts into a new home.
const skelFolder = "/etc/skel"

// template is the file of /etc/skel that the file at p came from when its home was made, empty outside the homes.
func (r dataRules) template(p string) string {
	for _, h := range r.homes {
		if rel, ok := strings.CutPrefix(p, h+"/"); ok {
			return path.Join(restoreRoot, skelFolder, rel)
		}
	}
	return ""
}

// isDataEntry reports whether p is a folder or file right below one of the data roots.
func isDataEntry(p string) bool { return slices.Contains(dataRoots, path.Dir(p)) }

func (f restoreFrom) dataRules(ctx context.Context) (dataRules, error) {
	var r dataRules
	admins, err := readSetupAdmins()
	if err != nil {
		return r, err
	}
	users, err := readRestoreUsers()
	if err != nil {
		return r, err
	}
	for _, u := range users {
		// Without a single administrator of the first setup, the homes of all of them stay.
		protected := u.Name == admins.setup || slices.Contains(admins.all, u.Name)
		switch {
		case strings.Count(u.Home, "/") < 2:
		case protected:
			r.admins = append(r.admins, path.Clean(u.Home))
		case !u.System && u.UID != 0:
			r.homes = append(r.homes, path.Clean(u.Home))
		}
	}
	return r, f.foreignFolders(ctx, &r)
}

// foreignFolders reads out of the snapshot which folders belong to Docker and which hold stacks.
func (f restoreFrom) foreignFolders(ctx context.Context, r *dataRules) error {
	record, ok, err := snapshotFile(ctx, f.name, f.target, f.snapshot, backuprun.EnginesPath)
	if err != nil {
		return err
	}
	if ok {
		engines, err := backuprun.ParseEngines(record)
		if err != nil {
			return Refusef("the record of the engines in the snapshot cannot be used: %v", err)
		}
		for _, e := range engines.Engines {
			r.volumes = append(r.volumes, e.Volumes)
			for _, s := range e.Stacks {
				r.stacks = append(r.stacks, s.Dir)
			}
		}
	}
	daemon, _, err := snapshotFile(ctx, f.name, f.target, f.snapshot, dockerDaemon)
	if err != nil {
		return err
	}
	var docker struct {
		DataRoot string `json:"data-root"`
	}
	// A data folder of Docker outside its usual place holds the volumes and images of the stacks.
	if json.Unmarshal(daemon, &docker) == nil && path.IsAbs(docker.DataRoot) {
		r.volumes = append(r.volumes, path.Clean(docker.DataRoot))
	}
	sources, _, err := snapshotFile(ctx, f.name, f.target, f.snapshot, deploySources)
	if err != nil {
		return err
	}
	var bound struct{ Sources []struct{ Path string } }
	// A file that cannot be read names no stacks; it only adds a note.
	if json.Unmarshal(sources, &bound) == nil {
		for _, s := range bound.Sources {
			r.stacks = append(r.stacks, s.Path)
		}
	}
	return nil
}

func (r dataRules) copyRules() copyRules {
	return copyRules{
		leaveOut: r.leftOut,
		noRights: func(p string) bool { return lexicallyUnder("/home", p) || lexicallyUnder(rootHome, p) },
	}
}

// leftOut says why the path p of the old server never comes back, empty when it does.
func (r dataRules) leftOut(p string, mode fs.FileMode) string {
	base, above := path.Base(p), path.Base(path.Dir(p))
	switch {
	case slices.ContainsFunc(r.admins, func(h string) bool { return lexicallyUnder(h, p) }):
		return reasonAdmin
	case above == ".ssh" && (base == "authorized_keys" || base == "authorized_keys2"):
		return reasonSSHKeys
	case base == ".ssh" && mode&fs.ModeSymlink != 0:
		return "a .ssh that is a link could bring old SSH keys along"
	case lexicallyUnder(containerdDir, p):
		return "it belongs to the package of containerd"
	case certEntry(p):
		return "a certificate authority is a trust anchor: restore-services brings it back on your choice"
	case qhostFile(p):
		return reasonQhost
	case rootlessDocker(p):
		return reasonRootless
	case slices.ContainsFunc(r.volumes, func(v string) bool { return v != "/" && lexicallyUnder(v, p) }):
		return "it is data of Docker: restore-stack brings the volumes of the stacks back"
	}
	return ""
}

// qhostFile reports the files of qhost in /usr/local, which no backup of this release holds but a foreign one can.
func qhostFile(p string) bool {
	return slices.ContainsFunc(backuprun.FixedExclude, func(pattern string) bool {
		if !strings.HasPrefix(pattern, "/usr/local/") {
			return false
		}
		match, _ := path.Match(pattern, p)
		return match || lexicallyUnder(pattern, p)
	})
}

// rootlessDocker reports the data folder of a rootless engine in a home.
func rootlessDocker(p string) bool {
	parts := strings.Split(p, "/")
	switch {
	case len(parts) > 2 && parts[1] == "home":
		parts = parts[3:]
	case len(parts) > 1 && parts[1] == "root":
		parts = parts[2:]
	default:
		return false
	}
	return lexicallyUnder(rootlessData, strings.Join(parts, "/"))
}

// stacksIn are the folders of stacks that are the entry p or lie in it.
func (r dataRules) stacksIn(p string) []string {
	var out []string
	for _, s := range unique(r.stacks) {
		if lexicallyUnder(p, s) {
			out = append(out, s)
		}
	}
	return out
}
