package pkgmgr

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"regexp"
	"strings"
)

const (
	dpkgInfo       = "var/lib/dpkg/info"
	dpkgStatus     = "var/lib/dpkg/status"
	dpkgDiversions = "var/lib/dpkg/diversions"
)

// dpkgFiles reads the files of dpkg itself: "dpkg-query -S" takes a path as a pattern and fails as soon as one path has
// no package.
type dpkgFiles struct {
	fsys fs.FS
	// want are the paths that are asked for; nil means every one.
	want  map[string]bool
	canon func(string) string
	// diverted maps a path of a package to where a diversion puts it; the package that asked for it, by, keeps the path.
	diverted map[string]dpkgDiversion
	owners   map[string]FileOwner
	// from is the info file and the path in it that each owner comes from.
	from map[string]dpkgSource
}

type dpkgDiversion struct{ to, by string }

type dpkgSource struct{ info, path string }

func dpkgOwners(ctx context.Context, env Env, want map[string]bool, canon func(string) string) (map[string]FileOwner, error) {
	d, entries, _, err := readDpkgFiles(ctx, env, want, canon)
	if err != nil {
		return nil, err
	}
	// Last, because a script names files of its package as well.
	for _, suffix := range []string{".postinst", ".preinst"} {
		if err := d.each(ctx, entries, suffix, d.readScript); err != nil {
			return nil, err
		}
	}
	return d.owners, nil
}

// readDpkgFiles reads the owners from the lists, the checksums and the configuration files of the packages. It also returns
// the info files and the status of dpkg.
func readDpkgFiles(ctx context.Context, env Env, want map[string]bool, canon func(string) string) (d dpkgFiles, entries []fs.DirEntry, status []byte, err error) {
	d = dpkgFiles{fsys: env.FS, want: want, canon: canon, diverted: map[string]dpkgDiversion{},
		owners: map[string]FileOwner{}, from: map[string]dpkgSource{}}
	if entries, err = fs.ReadDir(env.FS, dpkgInfo); err != nil {
		return d, nil, nil, err
	}
	if err := d.readDiversions(); err != nil {
		return d, nil, nil, err
	}
	for _, step := range []struct {
		suffix string
		read   func(info string, data []byte)
	}{{".list", d.readList}, {".md5sums", d.readSums}} {
		if err := d.each(ctx, entries, step.suffix, step.read); err != nil {
			return d, nil, nil, err
		}
	}
	if status, err = fs.ReadFile(env.FS, dpkgStatus); err != nil {
		return d, nil, nil, err
	}
	d.readConffiles(status)
	return d, entries, status, nil
}

func (d dpkgFiles) asks(at string) bool { return d.want == nil || d.want[at] }

// each hands the files of the packages with a suffix to read, with the name of the package as the file has it.
func (d dpkgFiles) each(ctx context.Context, entries []fs.DirEntry, suffix string, read func(info string, data []byte)) error {
	for _, e := range entries {
		info, ok := strings.CutSuffix(e.Name(), suffix)
		if !ok || !debPackageName.MatchString(debName(info)) {
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		data, err := fs.ReadFile(d.fsys, dpkgInfo+"/"+e.Name())
		if err != nil {
			return err
		}
		read(info, data)
	}
	return nil
}

// debName drops the architecture from "name:arch".
func debName(info string) string {
	name, _, _ := strings.Cut(info, ":")
	return name
}

// readDiversions reads groups of three lines: the path, where it goes and the package that asked, ":" for the
// administrator.
func (d dpkgFiles) readDiversions() error {
	data, err := fs.ReadFile(d.fsys, dpkgDiversions)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	l := strings.Split(string(data), "\n")
	for i := 0; i+2 < len(l); i += 3 {
		d.diverted[l[i]] = dpkgDiversion{to: l[i+1], by: l[i+2]}
	}
	return nil
}

// place is the canonical path at which the file of the package lies on the host.
func (d dpkgFiles) place(info, path string) string {
	if to, ok := d.diverted[path]; ok && to.by != debName(info) {
		path = to.to
	}
	return d.canon(path)
}

func (d dpkgFiles) readList(info string, data []byte) {
	eachLine(data, func(line []byte) {
		path := string(line)
		if at := d.place(info, path); d.asks(at) {
			d.owners[at], d.from[at] = FileOwner{Package: debName(info)}, dpkgSource{info, path}
		}
	})
}

// readSums reads lines "checksum  path", where the path has no slash in front.
func (d dpkgFiles) readSums(info string, data []byte) {
	eachLine(data, func(line []byte) {
		sum, path, ok := strings.Cut(string(line), "  ")
		if !ok {
			return
		}
		at := d.place(info, "/"+path)
		if o, ok := d.owners[at]; ok && d.from[at] == (dpkgSource{info, "/" + path}) {
			o.setSum(sum)
			d.owners[at] = o
		}
	})
}

// readConffiles reads the configuration files, which the md5sums files leave out, from the blocks of the packages:
// lines " path checksum", with a word behind for one that the package no longer brings.
func (d dpkgFiles) readConffiles(status []byte) {
	pkg, in := "", false
	eachLine(status, func(line []byte) {
		if len(line) == 0 || line[0] != ' ' {
			in = string(line) == "Conffiles:"
			if name, ok := bytes.CutPrefix(line, []byte("Package: ")); ok {
				pkg = string(name)
			}
			return
		}
		if !in {
			return
		}
		text, dropped := strings.CutSuffix(strings.TrimSuffix(string(line[1:]), " remove-on-upgrade"), " obsolete")
		i := strings.LastIndexByte(text, ' ')
		if i < 0 {
			return
		}
		at := d.place(pkg, text[:i])
		if have, ok := d.owners[at]; !d.asks(at) || dropped && ok && have.Package != pkg {
			return
		}
		o := FileOwner{Package: pkg}
		o.setSum(text[i+1:])
		d.owners[at] = o
	})
}

var (
	// removes marks the lines of a script that name a file to delete it, writes those that name it to write it or to keep
	// its path in a variable.
	removes = regexp.MustCompile(`^\s*#|\brm\b|rm_conffile|dpkg-maintscript-helper`)
	writes  = regexp.MustCompile(`\b(?:cp|mv|install|ucf|tee|sed)\b|>\s*["']?\S*/etc/|^\s*[A-Za-z_]+=["']?/etc/`)
	// etcPath is a path below /etc in such a line, up to the first character that a plain file name does not have.
	etcPath = regexp.MustCompile(`/etc/(?:cron|systemd/)[A-Za-z0-9_./@:\\-]+`)
)

// readScript marks the wanted files without a package that an installation script writes by their full path, such as a
// cron job at a random minute, which dpkg does not list.
func (d dpkgFiles) readScript(info string, data []byte) {
	if !bytes.Contains(data, []byte("/etc/cron")) && !bytes.Contains(data, []byte("/etc/systemd/")) {
		return
	}
	eachLine(data, func(line []byte) {
		if !bytes.Contains(line, []byte("/etc/")) || removes.Match(line) || !writes.Match(line) {
			return
		}
		for _, m := range etcPath.FindAll(line, -1) {
			at := string(m)
			if _, ok := d.owners[at]; !ok && d.want[at] {
				d.owners[at] = FileOwner{Package: debName(info), Generated: true}
			}
		}
	})
}
