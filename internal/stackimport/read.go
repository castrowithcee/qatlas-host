package stackimport

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/handover"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
)

// Options name the archive and where the stack goes.
type Options struct {
	File       string
	Passphrase string
	// Identity is the private key that opens the archive of a handover, in the text form of age; File then lies in the
	// folder of the handover, which may belong to the user of a rootless engine.
	Identity string
	// Folder is the folder that becomes the source with the stack at its root; empty means /srv/<stack>.
	Folder string
	// Into is the folder of a source that exists, in which the stack gets a folder of its name; Folder is not read then.
	Into string
	// Engine chooses the engine the stack goes into; nil is the system engine.
	Engine EngineChoice
	// TempDir is where the private folder of the preview is made, the folder of the system when empty.
	TempDir string
}

// Read reads the whole archive once and returns the preview of its import into Folder. The data of the stack never
// touches the disk; the files that define the stack lie in a private folder until Read returns. What stands against the
// import is in Blocks, an error means that the archive cannot be read or is refused as it is.
func Read(ctx context.Context, o Options) (Preview, error) {
	return readArchive(ctx, o, nil, backuptarget.Limits{MaxEntries: backuptarget.MaxEntries})
}

// Unpack is Read that also unpacks the archive into u.Dest, with its data and with the owners of the archive, or for a
// rootless engine those they have in that engine, and then with the ACLs. The content of u.Dest may be used only when it
// returns without an error.
func Unpack(ctx context.Context, o Options, u backuptarget.Unpack) (Preview, error) {
	k, err := backuptarget.NewUnpacker(u)
	if err != nil {
		return Preview{}, err
	}
	// Half of the free space, so that the copy to its place fits on the same disk.
	limit, err := backuptarget.FreeSpaceLimit(u.Dest)
	if err != nil {
		return Preview{}, err
	}
	p, err := readArchive(ctx, o, k, backuptarget.Limits{MaxBytes: limit, MaxEntries: backuptarget.MaxEntries})
	if err == nil {
		err = k.Finish()
	}
	return p, err
}

func readArchive(ctx context.Context, o Options, k *backuptarget.Unpacker, lim backuptarget.Limits) (Preview, error) {
	f, err := o.open()
	if err != nil {
		return Preview{}, fmt.Errorf("open the archive: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Preview{}, err
	}
	if !info.Mode().IsRegular() {
		return Preview{}, fmt.Errorf("%s is not a regular file", o.File)
	}
	base, err := os.MkdirTemp(o.TempDir, "qhost-import-")
	if err != nil {
		return Preview{}, err
	}
	defer os.RemoveAll(base)

	// The project name of the stack can come from the name of its folder.
	name := ""
	if o.Into == "" && service.ValidateStackDir(o.Folder) == nil {
		name = path.Base(o.Folder)
	}
	defs := newDefinitions(base, name)
	own := &owners{choice: o.Engine}
	m, sum, err := decrypt(ctx, f, o.decrypt, lim, own.visitor(defs.visitor(k), k != nil))
	if err != nil {
		return Preview{}, err
	}
	p := preview(m, defs, o, own)
	p.File, p.SHA256, p.Size, p.Receipt = o.File, sum, info.Size(), m.Receipt
	return p.clean(), nil
}

func (o Options) open() (*os.File, error) {
	if o.Identity != "" {
		return handover.OpenArchive(path.Dir(o.File), os.O_RDONLY)
	}
	return os.OpenFile(o.File, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
}

func (o Options) decrypt(w io.Writer, r io.Reader) (stackarchive.Manifest, error) {
	if o.Identity != "" {
		return stackarchive.DecryptWith(w, r, o.Identity)
	}
	return stackarchive.Decrypt(w, r, o.Passphrase)
}

var errStopped = errors.New("the archive was refused")

// decrypt decrypts the archive r with open and verifies its plain tar on the way. It returns the manifest and the checksum of r.
func decrypt(ctx context.Context, r io.Reader, open func(io.Writer, io.Reader) (stackarchive.Manifest, error), lim backuptarget.Limits, visit Visit) (stackarchive.Manifest, string, error) {
	sum := sha256.New()
	in := io.TeeReader(ctxReader{ctx, r}, sum)
	pr, pw := io.Pipe()
	ended := make(chan error, 1)
	go func() {
		_, err := open(pw, in)
		_ = pw.CloseWithError(err)
		ended <- err
	}()
	m, err := Verify(pr, lim, visit)
	if err == nil {
		// The stream goes on behind the tar, and its end proves the archive complete.
		_, err = io.Copy(io.Discard, pr)
	}
	_ = pr.CloseWithError(errStopped)
	if derr := <-ended; derr != nil && !errors.Is(derr, errStopped) {
		return stackarchive.Manifest{}, "", derr
	}
	if err != nil {
		return stackarchive.Manifest{}, "", err
	}
	if _, err := io.Copy(io.Discard, in); err != nil {
		return stackarchive.Manifest{}, "", err
	}
	return m, hex.EncodeToString(sum.Sum(nil)), nil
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
