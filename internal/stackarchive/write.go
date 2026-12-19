package stackarchive

import (
	"archive/tar"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"filippo.io/age"
	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

// workFactor is the cost of scrypt, 2^15. The passphrase of qhost is random, so guessing is hopeless at any cost, and
// the default of age would take 256 MiB of memory on a small host.
const workFactor = 15

// The limits of what the import of an archive accepts (package backuptarget).
const (
	maxName     = 4096
	maxEntries  = 1 << 20
	maxManifest = 16 << 20
)

// Content is what Write puts into an archive. Every folder is read without following a link in it.
type Content struct {
	Manifest Manifest
	// Source is the folder of the source, StackDir the folder of the stack in it, empty for the source itself, and
	// Settings the settings file of the stack in it, empty when there is none.
	Source, StackDir, Settings string
	// Volumes maps the key of each volume of the manifest that is not missing to the folder of its content.
	Volumes map[string]string
	// Dumps is the folder of the dump files of the manifest.
	Dumps string
	// Rootless is the range of the rootless engine the stack runs in, nil for the system engine. Its user can change the
	// folders at any time, so nothing is read that does not belong to the range, however it got there.
	Rootless *ownermap.Namespace
	// Live says the stack may write while it is read: a file that shrinks is filled with zeros to the size it had and
	// one that is gone is left out. Without it both end the export, since the data was to stand still.
	Live bool
}

// Write writes the archive of c, encrypted with passphrase, into w. It reads everything once before it writes, so a name
// no import accepts ends it early and the manifest names what is left out.
func Write(ctx context.Context, w io.Writer, passphrase string, c Content) error {
	to, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return err
	}
	to.SetWorkFactor(workFactor)
	// Whoever has the passphrase is trusted with it; only a handover proves its import with a receipt.
	c.Manifest.Receipt = ""
	return writeTo(ctx, w, to, c)
}

// WriteFor is Write for the one host whose public key recipient is, an X25519 recipient of age in its text form. The
// manifest must carry the receipt of the handover.
func WriteFor(ctx context.Context, w io.Writer, recipient string, c Content) error {
	to, err := age.ParseX25519Recipient(recipient)
	if err != nil {
		return errors.New("the recipient of the archive is no public key of age")
	}
	if c.Manifest.Receipt == "" {
		return errors.New("an archive for a recipient needs a receipt")
	}
	return writeTo(ctx, w, to, c)
}

// ValidRecipient reports whether WriteFor takes recipient.
func ValidRecipient(recipient string) bool {
	_, err := age.ParseX25519Recipient(recipient)
	return err == nil
}

func writeTo(ctx context.Context, w io.Writer, to age.Recipient, c Content) error {
	c.Manifest.Format, c.Manifest.IDs = manifestFormat, c.Rootless
	scan, err := look(ctx, c)
	if err != nil {
		return err
	}
	c.Manifest.Omitted = scan.omitted
	data, err := json.MarshalIndent(c.Manifest, "", "  ")
	if err != nil {
		return err
	}
	if len(data) > maxManifest {
		return errors.New("the stack has too many files for the manifest of an archive")
	}
	enc, err := age.Encrypt(w, to)
	if err != nil {
		return fmt.Errorf("start the encryption: %w", err)
	}
	a := newArchiver(ctx, c)
	a.tw = tar.NewWriter(enc)
	if err := a.tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: ManifestName, Mode: 0o600, Size: int64(len(data)), ModTime: c.Manifest.Created}); err != nil {
		return err
	}
	if _, err := a.tw.Write(data); err != nil {
		return err
	}
	if err := a.content(c); err != nil {
		return err
	}
	if err := a.tw.Close(); err != nil {
		return err
	}
	return enc.Close()
}

type fileID struct{ dev, ino uint64 }

// archiver walks the content: without tw it only checks the names and collects what is left out.
type archiver struct {
	ctx     context.Context
	live    bool
	tw      *tar.Writer
	entries int
	omitted []string
	skip    []string
	// links maps a file with several names to its first entry.
	links map[fileID]string
	// ids is Content.Rootless, and foreign collects what does not belong to it while nothing is written.
	ids     *ownermap.Namespace
	foreign ownermap.Problems
}

func newArchiver(ctx context.Context, c Content) *archiver {
	return &archiver{ctx: ctx, live: c.Live, omitted: []string{}, links: map[fileID]string{}, ids: c.Rootless}
}

// Check reads the names and, for a rootless engine, the owners and ACLs of everything Write would put into the archive,
// and refuses what Write would refuse. It changes nothing.
func Check(ctx context.Context, c Content) error {
	_, err := look(ctx, c)
	return err
}

func look(ctx context.Context, c Content) (*archiver, error) {
	a := newArchiver(ctx, c)
	if err := a.content(c); err != nil {
		return nil, err
	}
	return a, a.foreignErr()
}

func (a *archiver) content(c Content) error {
	// Git's own data and the settings of all stacks of the source do not belong to the stack.
	a.skip = []string{StackDir + "/.git", StackDir + "/.qatlas/qhost"}
	if err := a.root(c.Source, c.StackDir, StackDir); err != nil {
		return err
	}
	a.skip = nil
	if c.Settings != "" {
		if err := a.single(c.Source, c.Settings, SettingsName); err != nil {
			return err
		}
	}
	for _, v := range c.Manifest.Volumes {
		if v.Missing {
			continue
		}
		if err := a.root(c.Volumes[v.Key], "", path.Join(VolumesDir, v.Key)); err != nil {
			return err
		}
	}
	for _, d := range c.Manifest.Dumps {
		if d.File == "" {
			continue
		}
		if err := a.single(c.Dumps, d.File, path.Join(DumpsDir, d.File)); err != nil {
			return err
		}
	}
	return nil
}

func (a *archiver) root(base, rel, name string) error {
	dir, err := a.open(base, rel)
	if err != nil {
		return err
	}
	defer dir.Close()
	return a.folder(dir, name)
}

// single adds the file rel below base, which must be there.
func (a *archiver) single(base, rel, name string) error {
	sub := path.Dir(rel)
	if sub == "." {
		sub = ""
	}
	dir, err := a.open(base, sub)
	if err != nil {
		return err
	}
	defer dir.Close()
	info, err := dir.Lstat(path.Base(rel))
	if err != nil {
		return err
	}
	if !info.Mode.IsRegular() {
		return fmt.Errorf("%s is no regular file", filepath.Join(base, rel))
	}
	return a.file(dir, path.Base(rel), name)
}

func (a *archiver) folder(dir *nofollow.Dir, name string) error {
	f, err := dir.File()
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if err := a.add(info, f, &tar.Header{Typeflag: tar.TypeDir, Name: name + "/"}); err != nil {
		return err
	}
	names, err := dir.Names()
	if err != nil {
		return err
	}
	slices.Sort(names)
	for _, n := range names {
		err := a.child(dir, n, path.Join(name, n))
		if err != nil && !(a.live && errors.Is(err, fs.ErrNotExist)) {
			return err
		}
	}
	return nil
}

func (a *archiver) child(dir *nofollow.Dir, base, name string) error {
	if slices.Contains(a.skip, name) {
		return nil
	}
	info, err := dir.Lstat(base)
	if err != nil {
		return err
	}
	switch {
	case info.Mode.IsDir():
		sub, err := dir.Sub(base)
		if err != nil {
			return err
		}
		defer sub.Close()
		return a.folder(sub, name)
	case info.Mode&fs.ModeSymlink != 0:
		to, err := dir.Readlink(base)
		if err != nil {
			return err
		}
		if hasControl(to) {
			return fmt.Errorf("the link %q has a control character in its target, which no import accepts; change it first", name)
		}
		if err := a.holds(ownermap.Owners{UID: int(info.UID), GID: int(info.GID)}, name); err != nil {
			return err
		}
		return a.write(&tar.Header{Typeflag: tar.TypeSymlink, Name: name, Linkname: to, Mode: 0o777, Uid: int(info.UID), Gid: int(info.GID)})
	case !info.Mode.IsRegular():
		a.omitted = append(a.omitted, name)
		return nil
	}
	return a.file(dir, base, name)
}

func (a *archiver) file(dir *nofollow.Dir, base, name string) error {
	if a.tw == nil && a.ids == nil {
		return a.write(&tar.Header{Name: name})
	}
	// O_NONBLOCK: a pipe that took the place of the file must not hold the export.
	f, err := dir.OpenFile(base, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.Mode().IsRegular() {
		return fmt.Errorf("%s changed while it was read", name)
	}
	if st.Nlink > 1 {
		id := fileID{uint64(st.Dev), st.Ino}
		if first, ok := a.links[id]; ok {
			return a.add(info, f, &tar.Header{Typeflag: tar.TypeLink, Name: name, Linkname: first})
		}
		a.links[id] = name
	}
	if err := a.add(info, f, &tar.Header{Typeflag: tar.TypeReg, Name: name, Size: info.Size()}); err != nil || a.tw == nil {
		return err
	}
	return a.data(f, info, name)
}

// data copies the content of the open file f, as large as info says.
func (a *archiver) data(f *os.File, info fs.FileInfo, name string) error {
	n, err := io.Copy(a.tw, io.LimitReader(ctxReader{a.ctx, f}, info.Size()))
	if err != nil {
		return fmt.Errorf("copy %s: %w", name, err)
	}
	if a.live {
		_, err = io.CopyN(a.tw, zeros{}, info.Size()-n)
		return err
	}
	if now, err := f.Stat(); err != nil || n != info.Size() || now.Size() != info.Size() || !now.ModTime().Equal(info.ModTime()) {
		return fmt.Errorf("%s changed while it was read, although the stack stood still: something else writes into it", name)
	}
	return nil
}

// add writes the entry h with the owner, mode and time of info, and for a rootless engine with the ACLs of the open f.
func (a *archiver) add(info fs.FileInfo, f *os.File, h *tar.Header) error {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("the owner of a file cannot be read")
	}
	h.Mode, h.Uid, h.Gid, h.ModTime = int64(st.Mode&0o7777), int(st.Uid), int(st.Gid), info.ModTime()
	if a.ids != nil {
		if err := a.owners(f, h); err != nil {
			return err
		}
	}
	return a.write(h)
}

func (a *archiver) write(h *tar.Header) error {
	if err := a.ctx.Err(); err != nil {
		return err
	}
	if len(h.Name) > maxName || hasControl(h.Name) {
		return fmt.Errorf("the name %q is too long or has a control character, which no import accepts; rename it first", h.Name)
	}
	if a.entries++; a.entries > maxEntries {
		return fmt.Errorf("the stack has more than %d files and folders, which no import accepts", maxEntries)
	}
	if a.tw == nil {
		return nil
	}
	h.Format = tar.FormatPAX
	return a.tw.WriteHeader(h)
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}
