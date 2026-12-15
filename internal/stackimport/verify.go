// Package stackimport reads the archive of a stack from another host before anything of it is used. Anyone can make such
// an archive, so nothing in it is believed: every entry is checked as the unpacking checks it, the manifest is held
// against the content, and the preview names what the stack would do on this host. The command line and the terminal
// interface show the preview, the import as root verifies the archive again.
package stackimport

import (
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/dbdump"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// Visit gets every entry of an archive behind its manifest, as backuptarget.WalkTar hands it out.
type Visit func(m stackarchive.Manifest, e backuptarget.Entry, r io.Reader) error

// Verify reads the plain tar of an archive to its end and checks that it is safe to unpack and holds what its manifest
// says, nothing else. Whatever visit kept may be used only when Verify and the decryption both ended without an error.
func Verify(r io.Reader, lim backuptarget.Limits, visit Visit) (stackarchive.Manifest, error) {
	var v *verifier
	err := backuptarget.WalkTar(r, lim, func(e backuptarget.Entry, r io.Reader) error {
		if v == nil {
			if e.Path != stackarchive.ManifestName || e.Kind != backuptarget.EntryFile {
				return errors.New("the archive does not start with a manifest")
			}
			m, err := stackarchive.ReadManifest(r)
			if err != nil {
				return err
			}
			v = &verifier{m: m, missing: map[string]bool{stackarchive.StackDir: true}}
			return v.manifest()
		}
		if err := v.entry(e); err != nil || visit == nil {
			return err
		}
		return visit(v.m, e, r)
	})
	if err != nil {
		return stackarchive.Manifest{}, err
	}
	for name := range v.missing {
		return stackarchive.Manifest{}, fmt.Errorf("the archive lacks %s, which its manifest names", name)
	}
	return v.m, nil
}

type verifier struct {
	m stackarchive.Manifest
	// missing are the entries the manifest names that did not come yet.
	missing map[string]bool
	volumes map[string]bool
	dumps   map[string]bool
}

var volumeName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,254}$`)

// manifest checks everything of the manifest that names a path, a volume, a file or a service.
func (v *verifier) manifest() error {
	m := v.m
	if !backup.ValidStack(m.Stack) || !dbdump.ValidStack(m.Stack) || m.Project != m.Stack {
		return errors.New("the manifest has no usable name of the stack")
	}
	for _, f := range m.Folders {
		if f == "" || f == "." || path.IsAbs(f) || path.Clean(f) != f || f == ".." || strings.HasPrefix(f, "../") {
			return fmt.Errorf("the manifest names the data folder %q, which is no folder of the stack", f)
		}
	}
	if err := v.manifestVolumes(); err != nil {
		return err
	}
	return v.manifestDumps()
}

func (v *verifier) manifestVolumes() error {
	v.volumes = map[string]bool{}
	names := map[string]bool{}
	for _, vol := range v.m.Volumes {
		if !stackarchive.ValidVolumeKey(vol.Key) || !volumeName.MatchString(vol.Name) || names[vol.Name] {
			return fmt.Errorf("the manifest names the volume %q with the key %q, which is not valid", vol.Name, vol.Key)
		}
		if _, twice := v.volumes[vol.Key]; twice {
			return fmt.Errorf("the manifest names the volume %q twice", vol.Key)
		}
		names[vol.Name], v.volumes[vol.Key] = true, !vol.Missing
		if !vol.Missing {
			v.missing[path.Join(stackarchive.VolumesDir, vol.Key)] = true
		}
	}
	return nil
}

func (v *verifier) manifestDumps() error {
	v.dumps = map[string]bool{}
	services := map[string]bool{}
	for _, d := range v.m.Dumps {
		if d.File == "" {
			continue
		}
		// The name of a service is a valid file name, too.
		if !dbdump.ValidService(d.File) || v.dumps[d.File] || d.Service != "" && !dbdump.ValidService(d.Service) {
			return fmt.Errorf("the manifest names the dump %q of %q, which is not valid", d.File, d.Service)
		}
		if loadable(d) && (d.File != dbdump.FileName(d.Service, dbdump.Kind(d.Kind)) || services[d.Service]) {
			return fmt.Errorf("the manifest names the dump %q, which is not the one dump of the service %q", d.File, d.Service)
		}
		services[d.Service], v.dumps[d.File] = true, true
		v.missing[path.Join(stackarchive.DumpsDir, d.File)] = true
	}
	return nil
}

// loadable tells whether qhost loads the dump into a database: the output of a backup command it cannot.
func loadable(d stackarchive.Dump) bool {
	return d.File != "" && d.Service != "" && dbdump.Known(dbdump.Kind(d.Kind))
}

// entry checks that e has its place in an archive of this manifest.
func (v *verifier) entry(e backuptarget.Entry) error {
	delete(v.missing, e.Path)
	top, rest, below := strings.Cut(e.Path, "/")
	dir, file := e.Kind == backuptarget.EntryDir, e.Kind == backuptarget.EntryFile
	ok := false
	switch top {
	case stackarchive.StackDir:
		ok = (below || dir) && !reserved(rest, dir)
	case stackarchive.SettingsName:
		ok = !below && file
	case stackarchive.VolumesDir:
		ok = v.inVolume(rest, dir)
	case stackarchive.DumpsDir:
		ok = v.dumps[rest] && file
	}
	if !ok {
		return fmt.Errorf("the archive holds the entry %q, which does not fit its manifest or has no place in an archive of a stack", e.Path)
	}
	return nil
}

// inVolume tells whether the path below the folder of the volumes is one of the manifest, or lies in one.
func (v *verifier) inVolume(rel string, dir bool) bool {
	key, _, inside := strings.Cut(rel, "/")
	return v.volumes[key] && (inside || dir)
}

// reserved tells whether the path of the stack folder is qhost's own in a source: the repository and the settings. The
// folder the settings lie in must be a folder.
func reserved(rel string, dir bool) bool {
	return rel == stacks.SettingsTop && !dir || slices.ContainsFunc([]string{".git", stacks.SettingsDir}, func(p string) bool {
		return rel == p || strings.HasPrefix(rel, p+"/")
	})
}
