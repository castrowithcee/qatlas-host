package pkgmgr

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

// dpkgVerify is what has to be known before dpkg compares: it opens each file without a look at its kind. It gives up at a
// folder in the place of a file, waits forever at a pipe and reads /dev/zero without end.
type dpkgVerify struct {
	dpkgFiles
	// known are the names of the packages in the database, installed those that are installed.
	known, installed map[string]bool
	// blocked are the names of the packages dpkg must not look at, programs the programs of each package by its info name.
	blocked  map[string]bool
	programs map[string][]string
	summed   map[string]bool
}

func verifyDpkg(ctx context.Context, env Env, run VerifyTool, canon func(string) string) (verified, error) {
	d := dpkgVerify{dpkgFiles: dpkgFiles{fsys: env.FS, canon: canon, diverted: map[string]dpkgDiversion{}},
		known: map[string]bool{}, installed: map[string]bool{}, blocked: map[string]bool{},
		programs: map[string][]string{}, summed: map[string]bool{}}
	entries, err := fs.ReadDir(env.FS, dpkgInfo)
	if err != nil {
		return verified{}, &DatabaseError{err.Error()}
	}
	status, err := fs.ReadFile(env.FS, dpkgStatus)
	if err != nil {
		return verified{}, &DatabaseError{err.Error()}
	}
	d.readStatus(status)
	if err := d.readDiversions(); err != nil {
		return verified{}, err
	}
	if err := d.each(ctx, entries, ".md5sums", d.readPrograms); err != nil {
		return verified{}, err
	}
	var v verified
	if v.withoutSums, err = d.withoutSums(ctx, entries); err != nil {
		return v, err
	}
	for info, list := range d.programs {
		v.compared += len(list)
		if d.blocked[debName(info)] {
			for _, p := range list {
				v.suspects = append(v.suspects, suspect{path: p})
			}
		}
	}
	// An empty or cut database makes dpkg compare less without a word.
	for info := range d.summed {
		if !d.known[debName(info)] {
			return v, &DatabaseError{fmt.Sprintf("the package %s has files, but is not in /%s", debName(info), dpkgStatus)}
		}
	}
	if v.compared == 0 {
		return v, &DatabaseError{"no package has a checksum of a program"}
	}
	out, warning, err := verifyOutput(ctx, run, "dpkg", d.args(entries)...)
	v.suspects, v.warning = append(v.suspects, readSuspects(out)...), warning
	return v, err
}

// args lets dpkg compare every package, or all but the blocked ones, which are read here instead.
func (d dpkgVerify) args(entries []fs.DirEntry) []string {
	args := []string{"--verify"}
	if len(d.blocked) == 0 {
		return args
	}
	for _, e := range entries {
		info, ok := strings.CutSuffix(e.Name(), ".list")
		if name := debName(info); ok && debPackageName.MatchString(name) && d.installed[name] && !d.blocked[name] {
			args = append(args, info)
		}
	}
	return args
}

// readStatus reads the names of the packages and blocks each with something else than a file in the place of a
// configuration file.
func (d dpkgVerify) readStatus(status []byte) {
	pkg, conffiles := "", false
	eachLine(status, func(line []byte) {
		text := string(line)
		if conffiles && strings.HasPrefix(text, " /") {
			if p, _, ok := strings.Cut(text[1:], " "); ok && d.stops(p) {
				d.blocked[pkg] = true
			}
			return
		}
		conffiles = text == "Conffiles:"
		if name, ok := strings.CutPrefix(text, "Package: "); ok {
			pkg = name
			d.known[pkg] = true
		} else if strings.HasPrefix(text, "Status: ") && strings.HasSuffix(text, " installed") {
			d.installed[pkg] = true
		}
	})
}

func (d dpkgVerify) readPrograms(info string, data []byte) {
	eachLine(data, func(line []byte) {
		_, file, ok := strings.Cut(string(line), "  ")
		if !ok {
			return
		}
		d.summed[info] = true
		at := d.place(info, "/"+file)
		if d.stops(at) {
			d.blocked[debName(info)] = true
		}
		if d.program(at) {
			d.programs[info] = append(d.programs[info], at)
		}
	})
}

func (d dpkgVerify) program(at string) bool {
	if !mayBeProgram(at) || namedProgram(at) {
		return namedProgram(at)
	}
	info, err := fs.Lstat(d.fsys, strings.TrimPrefix(at, "/"))
	return err == nil && isProgram(at, info.Mode())
}

// stops reports whether dpkg would not come past the file. A link that leads nowhere is no problem.
func (d dpkgVerify) stops(at string) bool {
	info, err := fs.Stat(d.fsys, strings.TrimPrefix(at, "/"))
	return err == nil && !info.Mode().IsRegular()
}

// withoutSums counts the installed packages that bring a program but no checksum.
func (d dpkgVerify) withoutSums(ctx context.Context, entries []fs.DirEntry) (int, error) {
	n := 0
	without := slices.DeleteFunc(slices.Clone(entries), func(e fs.DirEntry) bool {
		info, ok := strings.CutSuffix(e.Name(), ".list")
		return !ok || d.summed[info] || !d.installed[debName(info)]
	})
	err := d.each(ctx, without, ".list", func(info string, data []byte) {
		found := false
		eachLine(data, func(line []byte) {
			at := d.place(info, string(line))
			if found || !d.program(at) {
				return
			}
			fi, err := fs.Lstat(d.fsys, strings.TrimPrefix(at, "/"))
			found = err == nil && fi.Mode().IsRegular()
		})
		if found {
			n++
		}
	})
	return n, err
}
