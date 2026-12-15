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

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
)

// Options name the archive and where the stack goes.
type Options struct {
	File       string
	Passphrase string
	// Folder is the folder that becomes the source with the stack at its root.
	Folder string
	// TempDir is where the private folder of the preview is made, the folder of the system when empty.
	TempDir string
}

// Read reads the whole archive once and returns the preview of its import into Folder. The data of the stack never
// touches the disk; the files that define the stack lie in a private folder until Read returns. What stands against the
// import is in Blocks, an error means that the archive cannot be read or is refused as it is.
func Read(ctx context.Context, o Options) (Preview, error) {
	f, err := os.OpenFile(o.File, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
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
	if service.ValidateStackDir(o.Folder) == nil {
		name = path.Base(o.Folder)
	}
	defs := newDefinitions(base, name)
	m, sum, err := decrypt(ctx, f, o.Passphrase, defs.visit)
	if err != nil {
		return Preview{}, err
	}
	p := preview(m, defs, o.Folder)
	p.File, p.SHA256, p.Size = o.File, sum, info.Size()
	return p.clean(), nil
}

var errStopped = errors.New("the archive was refused")

// decrypt decrypts the archive r and verifies its plain tar on the way. It returns the manifest and the checksum of r.
func decrypt(ctx context.Context, r io.Reader, passphrase string, visit Visit) (stackarchive.Manifest, string, error) {
	sum := sha256.New()
	in := io.TeeReader(ctxReader{ctx, r}, sum)
	pr, pw := io.Pipe()
	ended := make(chan error, 1)
	go func() {
		_, err := stackarchive.Decrypt(pw, in, passphrase)
		_ = pw.CloseWithError(err)
		ended <- err
	}()
	m, err := Verify(pr, backuptarget.Limits{MaxEntries: backuptarget.MaxEntries}, visit)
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
