package pkgmgr

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Inventory is what the packages of the host brought.
type Inventory struct {
	// Files are by their canonical path. The Package of each names the package together with its version, so that it differs
	// after an update.
	Files map[string]InventoryFile
	// Times is when each of these packages was installed or updated.
	Times map[string]time.Time
	// Canon is the canonical name of a path on this host, see FileOwners.
	Canon func(string) string
}

// InventoryFile is a file as its package brought it.
type InventoryFile struct {
	FileOwner
	// Rights is nil where the package manager keeps none, which is so for dpkg.
	Rights *FileRights
}

// FileRights are the rights of a file and where a link leads.
type FileRights struct {
	// Mode has the kind of the file as well, as stat(2) does.
	Mode              uint32
	User, Group, Link string
}

// ReadInventory reads the files of all packages from the database of the package manager on the host.
func ReadInventory(ctx context.Context, env Env) (Inventory, error) {
	be := Detect(env)
	if be == nil {
		return Inventory{}, ErrUnsupported
	}
	in, err := packageFilesOf[be.Name()].inventory(ctx, env, usrMerged(env.FS))
	if err == nil && len(in.Files) == 0 {
		err = &DatabaseError{"no package has a file"}
	}
	in.Canon = usrMerged(env.FS)
	return in, err
}

// InstallScripts returns what the scripts say that run when the packages are installed, named as in Inventory.
func InstallScripts(ctx context.Context, env Env, packages []string) ([]byte, error) {
	be := Detect(env)
	if be == nil {
		return nil, ErrUnsupported
	}
	if len(packages) == 0 {
		return nil, nil
	}
	return packageFilesOf[be.Name()].scripts(ctx, env, packages)
}

func dpkgInventory(ctx context.Context, env Env, canon func(string) string) (Inventory, error) {
	d, entries, status, err := readDpkgFiles(ctx, env, nil, canon)
	if err != nil {
		return Inventory{}, err
	}
	in := Inventory{Files: make(map[string]InventoryFile, len(d.owners)), Times: map[string]time.Time{}}
	versions, names := dpkgVersions(status), map[string]string{}
	for _, e := range entries {
		info, ok := strings.CutSuffix(e.Name(), ".list")
		if !ok || versions[info] == "" {
			continue
		}
		names[info] = info + " " + versions[info]
		// dpkg writes the list when it unpacks the package.
		if fi, err := e.Info(); err == nil {
			in.Times[names[info]] = fi.ModTime()
		}
	}
	for path, o := range d.owners {
		if name := names[d.from[path].info]; name != "" {
			o.Package = name
			in.Files[path] = InventoryFile{FileOwner: o}
		}
	}
	return in, nil
}

// dpkgVersions maps the name of each package, with and without its architecture, to its version. A removed package that
// left its configuration files has one too.
func dpkgVersions(status []byte) map[string]string {
	out := map[string]string{}
	var name, arch string
	eachLine(status, func(line []byte) {
		switch key, value, _ := strings.Cut(string(line), ": "); key {
		case "Package":
			name, arch = value, ""
		case "Architecture":
			arch = value
		case "Version":
			out[name], out[name+":"+arch] = value, value
		}
	})
	return out
}

func dpkgScripts(_ context.Context, env Env, packages []string) ([]byte, error) {
	var out bytes.Buffer
	for _, p := range packages {
		info, _, _ := strings.Cut(p, " ")
		for _, suffix := range []string{".preinst", ".postinst"} {
			// A package without a script is common.
			if data, err := fs.ReadFile(env.FS, dpkgInfo+"/"+info+suffix); err == nil {
				out.Write(append(data, '\n'))
			}
		}
	}
	return out.Bytes(), nil
}

// rpmInventoryFiles is rpmFiles with the version, the time and the rights.
const rpmInventoryFiles = `[%{=NEVRA}\t%{=INSTALLTIME}\t%{FILEDIGESTS}\t%{FILEMODES:octal}\t%{FILEUSERNAME}\t%{FILEGROUPNAME}\t%{FILELINKTOS}\t%{FILENAMES}\n]`

func rpmInventory(ctx context.Context, env Env, canon func(string) string) (Inventory, error) {
	raw, err := env.Run(ctx, "rpm", "-qa", "--queryformat", rpmInventoryFiles)
	if err != nil {
		return Inventory{}, &DatabaseError{fmt.Sprintf("rpm: %v", err)}
	}
	in := Inventory{Files: map[string]InventoryFile{}, Times: map[string]time.Time{}}
	names := map[string]string{}
	eachLine(raw, func(line []byte) {
		f := strings.SplitN(string(line), "\t", 8)
		if len(f) != 8 || !strings.HasPrefix(f[7], "/") {
			return
		}
		mode, err := strconv.ParseUint(f[3], 8, 32)
		if err != nil {
			return
		}
		// One string for all files of a package.
		name, ok := names[f[0]]
		if !ok {
			name = f[0]
			names[name] = name
			if sec, err := strconv.ParseInt(f[1], 10, 64); err == nil {
				in.Times[name] = time.Unix(sec, 0)
			}
		}
		file := InventoryFile{FileOwner{Package: name}, &FileRights{Mode: uint32(mode), User: f[4], Group: f[5], Link: f[6]}}
		file.setSum(f[2])
		in.Files[canon(f[7])] = file
	})
	return in, nil
}

// rpmFullName is a package with epoch, version and architecture, as rpm prints NEVRA.
var rpmFullName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9+._~^:-]*$`)

func rpmScripts(ctx context.Context, env Env, packages []string) ([]byte, error) {
	var names []string
	for _, p := range packages {
		// The name of a package never starts with "-", so none is taken for an option.
		if rpmFullName.MatchString(p) {
			names = append(names, p)
		}
	}
	if len(names) == 0 {
		return nil, nil
	}
	return env.Run(ctx, "rpm", append([]string{"-q", "--scripts", "--"}, names...)...)
}
