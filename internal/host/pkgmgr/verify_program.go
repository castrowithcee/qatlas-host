package pkgmgr

import (
	"context"
	"crypto/md5" //nolint:gosec // dpkg keeps MD5 only
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"syscall"
)

var (
	// programFolders hold nothing but programs. The rest of programRoots also holds data, so there the name or the right to
	// execute tells a program. Outside of them packages bring configuration and data only.
	programFolders = regexp.MustCompile(`^(?:/usr(?:/local)?)?/(?:s?bin|games|libexec)/`)
	programRoots   = regexp.MustCompile(`^/(?:usr|opt|boot|s?bin|lib(?:32|64|x32)?)/`)
	// programNames are libraries, kernel modules, kernels and the modules of the script languages.
	programNames = regexp.MustCompile(`\.(?:so(?:\.[^/]*)?|ko(?:\.(?:gz|xz|zst))?|py|pm|pl|rb|js|jar|efi)$|/vmlinu[xz][^/]*$`)
)

// mayBeProgram leaves out what a path alone rules out; Python writes __pycache__ itself.
func mayBeProgram(p string) bool {
	return programRoots.MatchString(p) && !strings.Contains(p, "/__pycache__/") && path.Clean(p) == p
}

func namedProgram(p string) bool {
	return mayBeProgram(p) && (programFolders.MatchString(p) || programNames.MatchString(p))
}

// isProgram reports whether what lies at p now with mode is a program, or lies in the place of one. The file systems of /boot
// often give every file the right to execute.
func isProgram(p string, mode fs.FileMode) bool {
	if !mayBeProgram(p) || namedProgram(p) {
		return namedProgram(p)
	}
	if strings.HasPrefix(p, "/boot/") {
		return false
	}
	return mode.IsRegular() && mode.Perm()&0o111 != 0 || !mode.IsRegular() && !strings.HasPrefix(p, "/usr/share/")
}

// content is what lies at a path.
type content struct {
	mode        fs.FileMode
	md5, sha256 string
}

// lookAt reads what lies at name without waiting for a device or a pipe.
func lookAt(ctx context.Context, fsys fs.FS, name string) (content, error) {
	info, err := fs.Lstat(fsys, name)
	if err != nil {
		return content{}, err
	}
	c := content{mode: info.Mode()}
	m, s := md5.New(), sha256.New() //nolint:gosec // compared with the checksum of dpkg
	switch c.mode.Type() {
	case 0:
		err = readInto(ctx, fsys, name, io.MultiWriter(m, s))
	case fs.ModeSymlink:
		var to string
		if to, err = fs.ReadLink(fsys, name); err != nil {
			break
		}
		fmt.Fprintf(s, "link %q\n", to)
		if end, statErr := fs.Stat(fsys, name); statErr == nil && end.Mode().IsRegular() {
			err = readInto(ctx, fsys, name, s)
		}
	default:
		fmt.Fprintf(s, "%s", c.mode.Type())
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			fmt.Fprintf(s, " %d", uint64(st.Rdev))
		}
	}
	c.md5, c.sha256 = hex.EncodeToString(m.Sum(nil)), hex.EncodeToString(s.Sum(nil))
	return c, err
}

func readInto(ctx context.Context, fsys fs.FS, name string, w io.Writer) error {
	f, err := fsys.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if _, err := io.CopyN(w, f, 4<<20); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
	}
}
