package stackimport

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// The limits of what the preview keeps of a stack to read it. Files in folders beyond them are only counted; those at
// the top of the stack, which decide what the stack is, are never left out.
const (
	maxDefinitions     = 20000
	maxDefinitionBytes = 64 << 20
	maxLinkBytes       = 16 << 20
)

// definitions keeps the files that say what the stack is in a private folder, without the data of the stack and without
// secrets.env. A file that is too large to be read, or that cannot be told, is there as a file of holes the readers of
// the stack refuse, so that the preview never shows another stack than the import would start.
type definitions struct {
	base string // the private folder, which holds dir
	name string // the base name of the target folder, empty for the name of the stack
	dir  string // the stack folder, with the base name of the target

	files, bytes, linkBytes int64
	// skipped counts the files left out because of the limits.
	skipped int
	links   map[string]string
	secrets map[string]string
	// secretsUnclear says that secrets.env may set variables that are not in secrets.
	secretsUnclear bool
	// sizes are the bytes of the data by the part of the archive.
	sizes map[string]int64
}

func newDefinitions(base, name string) *definitions {
	return &definitions{base: base, name: name, links: map[string]string{}, secrets: map[string]string{}, sizes: map[string]int64{}}
}

// visitor is visit that hands every entry to the unpacker k as well, unless that is nil. The files d keeps are small and
// are read once into memory; of the others d reads nothing.
func (d *definitions) visitor(k *backuptarget.Unpacker) Visit {
	if k == nil {
		return d.visit
	}
	return func(m stackarchive.Manifest, e backuptarget.Entry, r io.Reader) error {
		top, _, _ := strings.Cut(e.Path, "/")
		mine := io.Reader(strings.NewReader(""))
		if e.Kind == backuptarget.EntryFile && e.Size <= stacks.MaxFileSize && (top == stackarchive.StackDir || top == stackarchive.SettingsName) {
			data, err := io.ReadAll(r)
			if err != nil {
				return err
			}
			mine, r = bytes.NewReader(data), bytes.NewReader(data)
		}
		if err := d.visit(m, e, mine); err != nil {
			return err
		}
		return k.Place(e, r)
	}
}

func (d *definitions) visit(m stackarchive.Manifest, e backuptarget.Entry, r io.Reader) error {
	if d.dir == "" {
		if d.name == "" {
			d.name = m.Stack
		}
		d.dir = filepath.Join(d.base, d.name)
		if err := os.Mkdir(d.dir, 0o700); err != nil {
			return err
		}
	}
	top, rel, below := strings.Cut(e.Path, "/")
	d.sizes[top] += e.Size
	if top == stackarchive.SettingsName {
		return d.put(stacks.SettingsPath(m.Stack), e.Size, r, true)
	}
	if top != stackarchive.StackDir || !below {
		return nil
	}
	atTop := !strings.Contains(rel, "/")
	switch e.Kind {
	case backuptarget.EntryDir:
		return d.folder(rel, atTop)
	case backuptarget.EntrySymlink:
		return d.link(rel, e.Target, atTop)
	}
	if rel == stacks.SecretsFile {
		return d.readSecrets(e, r)
	}
	for _, f := range m.Folders {
		if strings.HasPrefix(rel, f+"/") {
			return nil
		}
	}
	if e.Kind == backuptarget.EntryHardlink {
		return d.join(rel, e.Target, atTop)
	}
	return d.put(rel, e.Size, r, atTop)
}

// folder makes a folder at the top, where it may stand in the place of a file; the others come with their files.
func (d *definitions) folder(rel string, atTop bool) error {
	if !atTop {
		return nil
	}
	if err := d.count(0); err != nil {
		return err
	}
	if err := os.Mkdir(filepath.Join(d.dir, rel), 0o700); !errors.Is(err, fs.ErrExist) {
		return err
	}
	return nil
}

// link remembers a symbolic link. One at the top is there as a link, too, since the readers of the stack refuse a link
// in the place of a file.
func (d *definitions) link(rel, target string, atTop bool) error {
	if d.linkBytes += int64(len(rel) + len(target)); d.linkBytes > maxLinkBytes {
		return errors.New("the stack has too many symbolic links to be checked")
	}
	d.links[rel] = target
	if rel == stacks.SecretsFile {
		d.secretsUnclear = true
	}
	if !atTop {
		return nil
	}
	if err := d.count(0); err != nil {
		return err
	}
	return os.Symlink(target, filepath.Join(d.dir, rel))
}

// count adds an entry of so many bytes that is never left out, so there is a limit for these, too.
func (d *definitions) count(bytes int64) error {
	if d.files >= 2*maxDefinitions || d.bytes+bytes > 2*maxDefinitionBytes {
		return errors.New("the stack has too many files at the top of its folder to be checked")
	}
	d.files++
	d.bytes += bytes
	return nil
}

// readSecrets reads the names and values of secrets.env in memory only.
func (d *definitions) readSecrets(e backuptarget.Entry, r io.Reader) error {
	if e.Kind != backuptarget.EntryFile || e.Size > stacks.MaxFileSize {
		d.secretsUnclear = true
		return nil
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	values, complete := stacks.ParseSecrets(data)
	d.secrets, d.secretsUnclear = values, !complete
	return nil
}

// join gives rel the content of the file target of the archive that came before it.
func (d *definitions) join(rel, target string, atTop bool) error {
	if from, ok := strings.CutPrefix(target, stackarchive.StackDir+"/"); ok {
		if f, size, err := d.open(from); err == nil {
			defer f.Close()
			return d.put(rel, size, f, atTop)
		}
	}
	return d.put(rel, stacks.MaxFileSize+1, nil, atTop)
}

// open opens a file that was kept. A link at the top of the stack leads anywhere on this host, so none is followed.
func (d *definitions) open(rel string) (*os.File, int64, error) {
	sub := path.Dir(rel)
	if sub == "." {
		sub = ""
	}
	dir, err := nofollow.Open(d.dir, sub)
	if err != nil {
		return nil, 0, err
	}
	defer dir.Close()
	f, err := dir.OpenFile(path.Base(rel), os.O_RDONLY, 0)
	if err != nil {
		return nil, 0, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New("no regular file")
	}
	if err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	return f, info.Size(), nil
}

// put writes a file below the stack folder. always says that the file must not be left out.
func (d *definitions) put(rel string, size int64, r io.Reader, always bool) error {
	content := size
	if size > stacks.MaxFileSize {
		content = 0
	}
	if !always && (d.files >= maxDefinitions || d.bytes+content > maxDefinitionBytes) {
		d.skipped++
		return nil
	}
	if err := d.count(content); err != nil {
		return err
	}
	name := filepath.Join(d.dir, rel)
	if err := os.MkdirAll(path.Dir(name), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("the archive holds %s twice", rel)
	}
	if err != nil {
		return err
	}
	if content < size {
		err = f.Truncate(stacks.MaxFileSize + 1)
	} else {
		_, err = io.Copy(f, r)
	}
	return errors.Join(err, f.Close())
}
