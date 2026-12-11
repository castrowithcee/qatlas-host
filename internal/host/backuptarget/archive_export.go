package backuptarget

import (
	"archive/tar"
	"archive/zip"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"syscall"
)

// NativeArchive tells whether the tool of the target writes the format itself: restic writes tar and zip, borg only
// tar. A zip archive of borg is made from its tar stream (TarToZip).
func (t Target) NativeArchive(format string) bool {
	return format == FormatTar || t.Program() == ToolRestic
}

// WriteExport creates the file dest with the mode 0600 for the owner uid (negative keeps the caller), lets produce fill
// it and only then puts it under its name, so that a failed or interrupted run leaves nothing under it. It never
// overwrites an existing file and follows no link at dest: the finished file is joined to its name with link(2), which
// fails when anything, a dangling link too, is there. check looks at the finished file before it gets its name (CheckFormat).
func WriteExport(dest string, uid int, produce func(w io.Writer) error, check func(name string) error) error {
	dir, base := filepath.Split(dest)
	var tmp *os.File
	var tmpName string
	for range 5 {
		var rnd [6]byte
		if _, err := rand.Read(rnd[:]); err != nil {
			return err
		}
		tmpName = filepath.Join(dir, "."+base+".part-"+hex.EncodeToString(rnd[:]))
		f, err := os.OpenFile(tmpName, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0o600)
		if err == nil {
			tmp = f
			break
		}
		if !errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("create the file next to %s: %w", dest, err)
		}
	}
	if tmp == nil {
		return fmt.Errorf("could not create a temporary file next to %s", dest)
	}
	defer os.Remove(tmpName)
	err := func() error {
		defer tmp.Close()
		if uid >= 0 {
			if err := tmp.Chown(uid, -1); err != nil {
				return fmt.Errorf("give the file to its owner: %w", err)
			}
		}
		if err := produce(tmp); err != nil {
			return err
		}
		return tmp.Sync()
	}()
	if err == nil {
		err = check(tmpName)
	}
	if err != nil {
		return err
	}
	if err := os.Link(tmpName, dest); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%s exists already; qhost never overwrites a file", dest)
		}
		return fmt.Errorf("put the file under its name %s: %w", dest, err)
	}
	return nil
}

// TarToZip writes the entries of a tar stream as a zip archive: files, folders and symbolic links. A zip archive has
// no owners, so they are lost; a hard link becomes a symbolic link to the file it joined, since zip has none. A
// device, pipe or other special entry ends the run.
func TarToZip(w io.Writer, r io.Reader) error {
	tr, zw := tar.NewReader(r), zip.NewWriter(w)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return zw.Close()
		}
		if err != nil {
			return fmt.Errorf("read the tar stream: %w", err)
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		if err := zipEntry(zw, tr, h); err != nil {
			return err
		}
	}
}

func zipEntry(zw *zip.Writer, tr io.Reader, h *tar.Header) error {
	zh := &zip.FileHeader{Name: h.Name, Method: zip.Deflate, Modified: h.ModTime}
	mode := fs.FileMode(h.Mode & 0o777)
	var content string
	switch h.Typeflag {
	case tar.TypeReg, tar.TypeRegA:
	case tar.TypeDir:
		zh.Name, mode = path.Clean(h.Name)+"/", mode|fs.ModeDir
		zh.Method = zip.Store
	case tar.TypeSymlink:
		mode, content = mode|fs.ModeSymlink, h.Linkname
	case tar.TypeLink:
		rel, err := relativeTo(path.Dir(h.Name), h.Linkname)
		if err != nil {
			return err
		}
		mode, content = mode|fs.ModeSymlink, rel
	default:
		return fmt.Errorf("%q is a special entry of the tar stream, which a zip archive cannot hold", h.Name)
	}
	zh.SetMode(mode)
	w, err := zw.CreateHeader(zh)
	if err != nil {
		return err
	}
	if content != "" {
		_, err = io.WriteString(w, content)
		return err
	}
	if h.Typeflag == tar.TypeDir {
		return nil
	}
	_, err = io.Copy(w, tr)
	return err
}

// relativeTo is the path of target as seen from the folder dir, both names in the archive.
func relativeTo(dir, target string) (string, error) {
	rel, err := filepath.Rel("/"+path.Clean(dir), "/"+path.Clean(target))
	if err != nil {
		return "", fmt.Errorf("the hard link to %q has no relative path: %w", target, err)
	}
	return filepath.ToSlash(rel), nil
}
