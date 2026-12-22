package hostchange

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"strings"

	"golang.org/x/sys/unix"
)

// Placing a copy adds what is missing here and replaces nothing but a file that is still as its template. Every entry is reached through the open folder
// above it, so no link of this server is followed, which whoever owns a folder could set at any time.

// placement is what became of a copy: how many entries were added and which differ here and stayed.
type placement struct {
	added     int
	replaced  []string
	conflicts []string
	// template names the file that a file at this path of the server was made from, empty without one. A file that is
	// still as its template was never changed here, so the old one replaces it.
	template func(p string) string
	// may says that a file or link here at this path of the server may be replaced, after save has kept it; nil
	// replaces nothing beyond template.
	may  func(p string) bool
	save func(p string) error
	// paths are the places of this server that were added.
	paths []string
}

// place adds the copy of the path p of the snapshot at its place below restoreRoot.
func (c *ownedCopy) place(ctx context.Context, p string, template func(string) string) (placement, error) {
	out := placement{template: template}
	return out, c.placeInto(ctx, p, &out)
}

// placeInto is place with the rules of what it may replace.
func (c *ownedCopy) placeInto(ctx context.Context, p string, out *placement) error {
	if _, err := os.Lstat(c.Dir); err != nil {
		return nil // all of it was left out
	}
	dest := path.Join(restoreRoot, p)
	dir, name, err := openParentDir(dest)
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	return out.add(ctx, c.Dir, dir, name, dest)
}

// add puts src at name in the open folder dir; dest is its path, for the labels and the messages.
func (p *placement) add(ctx context.Context, src string, dir int, name, dest string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var have unix.Stat_t
	switch err := unix.Fstatat(dir, name, &have, unix.AT_SYMLINK_NOFOLLOW); {
	case errors.Is(err, unix.ENOENT):
		return p.move(ctx, src, dir, name, dest)
	case err != nil:
		return fmt.Errorf("read %s: %w", dest, err)
	}
	var want unix.Stat_t
	if err := unix.Lstat(src, &want); err != nil {
		return err
	}
	same, err := equalEntry(src, want.Mode&unix.S_IFMT, dir, name, have.Mode&unix.S_IFMT)
	switch {
	case err != nil:
		return err
	case same && want.Mode&unix.S_IFMT == unix.S_IFDIR:
		return p.below(ctx, src, dir, name, dest)
	case same:
		return nil
	case p.untouched(want.Mode&unix.S_IFMT, dir, name, have.Mode&unix.S_IFMT, dest):
		return p.replace(ctx, src, dir, name, dest)
	case p.allowed(want.Mode&unix.S_IFMT, have.Mode&unix.S_IFMT, dest):
		return p.replace(ctx, src, dir, name, dest)
	}
	p.conflicts = append(p.conflicts, p.serverPath(dest))
	return nil
}

// equalEntry reports an entry that is here as the one of the copy; two folders are, whatever they hold.
func equalEntry(src string, kind uint32, dir int, name string, here uint32) (bool, error) {
	if kind != here {
		return false, nil
	}
	switch kind {
	case unix.S_IFDIR:
		return true, nil
	case unix.S_IFLNK:
		return sameLink(src, dir, name), nil
	case unix.S_IFREG:
		return sameContent(src, dir, name)
	}
	return false, nil
}

func (p *placement) serverPath(dest string) string {
	return strings.TrimPrefix(dest, strings.TrimSuffix(restoreRoot, "/"))
}

// untouched reports a file here that is still as its template, where a file or a link takes its place.
func (p *placement) untouched(kind uint32, dir int, name string, here uint32, dest string) bool {
	if p.template == nil || here != unix.S_IFREG || kind != unix.S_IFREG && kind != unix.S_IFLNK {
		return false
	}
	template := p.template(p.serverPath(dest))
	if template == "" {
		return false
	}
	if fi, err := os.Lstat(template); err != nil || !fi.Mode().IsRegular() {
		return false
	}
	same, err := sameContent(template, dir, name)
	return err == nil && same
}

// allowed reports a file or link here that may takes the place of.
func (p *placement) allowed(kind, here uint32, dest string) bool {
	single := func(k uint32) bool { return k == unix.S_IFREG || k == unix.S_IFLNK }
	return p.may != nil && single(kind) && single(here) && p.may(p.serverPath(dest))
}

// replace puts src over the file at name in one step, which replaces a link there and never follows it.
func (p *placement) replace(ctx context.Context, src string, dir int, name, dest string) error {
	label, err := restoreLabels.PlaceLabel(dest)
	if err != nil {
		return err
	}
	if p.save != nil {
		if err := p.save(p.serverPath(dest)); err != nil {
			return fmt.Errorf("keep %s before it is replaced: %w", dest, err)
		}
	}
	err = unix.Renameat(unix.AT_FDCWD, src, dir, name)
	if errors.Is(err, unix.EXDEV) {
		err = copyAcross(ctx, src, dir, name, 0)
	}
	if err != nil {
		return fmt.Errorf("replace %s: %w", dest, err)
	}
	p.replaced = append(p.replaced, p.serverPath(dest))
	return restoreLabels.SettleTree(ctx, dest, label)
}

// below adds the entries of the folder src to the folder that is here, which keeps its owner and mode.
func (p *placement) below(ctx context.Context, src string, dir int, name, dest string) error {
	fd, err := openDirAt(dir, name, dest)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		errs = append(errs, p.add(ctx, src+"/"+e.Name(), fd, e.Name(), dest+"/"+e.Name()))
	}
	return errors.Join(errs...)
}

// move moves src to the free place, or copies it there from another file system, and gives it the labels of the place.
func (p *placement) move(ctx context.Context, src string, dir int, name, dest string) error {
	label, err := restoreLabels.PlaceLabel(dest)
	if err != nil {
		return err
	}
	err = unix.Renameat2(unix.AT_FDCWD, src, dir, name, unix.RENAME_NOREPLACE)
	if errors.Is(err, unix.EXDEV) {
		err = copyAcross(ctx, src, dir, name, unix.RENAME_NOREPLACE)
	}
	if err != nil {
		return fmt.Errorf("add %s: %w", dest, err)
	}
	p.added++
	p.paths = append(p.paths, p.serverPath(dest))
	return restoreLabels.SettleTree(ctx, dest, label)
}

// copyAcross copies src into a folder that only root can enter next to the place and renames it there with flags, so it
// appears at once and complete.
// shortcut: two names of one file that are added one by one become two files; copy them in one run when that matters.
func copyAcross(ctx context.Context, src string, dir int, name string, flags uint) (err error) {
	tmp, err := tempName()
	if err != nil {
		return err
	}
	if err := unix.Mkdirat(dir, tmp, 0o700); err != nil {
		return err
	}
	fd, err := openDirAt(dir, tmp, tmp)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), tmp)
	defer f.Close()
	var st unix.Stat_t
	// Whoever owns the folder above could have put another folder at the name; what is copied must stay closed.
	if err := unix.Fstat(fd, &st); err != nil || int(st.Uid) != os.Geteuid() || st.Mode&0o077 != 0 {
		return errors.Join(err, errors.New("the folder for the copy was replaced"))
	}
	defer func() {
		err = errors.Join(err, removeOwn(fd, name, name), unix.Unlinkat(dir, tmp, unix.AT_REMOVEDIR))
	}()
	cmd := exec.CommandContext(ctx, "cp", "-a", "--", src, "/proc/self/fd/3/"+name)
	cmd.ExtraFiles = []*os.File{f}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("copy it: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return unix.Renameat2(fd, name, dir, name, flags)
}

func sameLink(src string, dir int, name string) bool {
	want, err := os.Readlink(src)
	if err != nil {
		return false
	}
	have, err := readLink(dir, name, name)
	return err == nil && have == want
}

func sameContent(src string, dir int, name string) (bool, error) {
	fd, err := unix.Openat(dir, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return false, err
	}
	have := os.NewFile(uintptr(fd), name)
	defer have.Close()
	want, err := os.Open(src)
	if err != nil {
		return false, err
	}
	defer want.Close()
	a, aerr := have.Stat()
	b, berr := want.Stat()
	if aerr != nil || berr != nil || !a.Mode().IsRegular() || a.Size() != b.Size() {
		return false, errors.Join(aerr, berr)
	}
	x, y := make([]byte, 64<<10), make([]byte, 64<<10)
	for {
		n, err := io.ReadFull(want, x)
		if m, _ := io.ReadFull(have, y[:n]); m != n || !bytes.Equal(x[:n], y[:n]) {
			return false, nil
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
	}
}
