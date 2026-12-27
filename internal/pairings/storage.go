package pairings

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-kit/configfile"
)

// ErrUnchanged is returned by the function given to Storage.Change that leaves the document as it is.
var ErrUnchanged = errors.New("the document stays as it is")

// Storage keeps the documents of this package under their names: File, KeyFile, EscrowKeyFile, BackupKeysFile and
// MovesFile.
type Storage interface {
	// Read returns the bytes of the document name as they are now; a missing one is fs.ErrNotExist.
	Read(name string) ([]byte, error)
	// Change replaces the document name in one step by what change returns for its bytes, nil for a missing one. An error
	// of change leaves it as it is and is returned, but for ErrUnchanged. change must not use the Storage.
	Change(name string, change func(old []byte) ([]byte, error)) error
	// Where names the document in an error.
	Where(name string) string
}

// form is how the bytes of a document that holds a list are read, checked and written.
type form[T any] struct {
	name     string
	decode   func(where string, data []byte) (T, error)
	validate func(where string, d T) error
}

func (f form[T]) parse(where string, data []byte) (T, error) {
	d, err := f.decode(where, data)
	if err == nil {
		err = f.validate(where, d)
	}
	return d, err
}

// load returns the document; a missing one is fs.ErrNotExist.
func (f form[T]) load(s Storage) (T, error) {
	data, err := s.Read(f.name)
	if err != nil {
		var none T
		return none, err
	}
	return f.parse(s.Where(f.name), data)
}

// change replaces the document by what edit returns for it, the zero value for a missing one.
func (f form[T]) change(s Storage, edit func(T) (T, error)) error {
	return s.Change(f.name, func(old []byte) ([]byte, error) {
		var d T
		var err error
		if old != nil {
			if d, err = f.parse(s.Where(f.name), old); err != nil {
				return nil, err
			}
		}
		if d, err = edit(d); err != nil {
			return nil, err
		}
		if err := f.validate(s.Where(f.name), d); err != nil {
			return nil, err
		}
		return json.MarshalIndent(d, "", "  ")
	})
}

// codec is the form for a file of Folder, whose bytes it passes on as they are.
func (f form[T]) codec(path string) configfile.Codec[[]byte] {
	return configfile.Codec[[]byte]{
		Decode: func(b []byte) ([]byte, error) { _, err := f.decode(path, b); return b, err },
		Validate: func(b []byte) error {
			_, err := f.parse(path, b)
			return err
		},
		Encode: func(b []byte) ([]byte, error) { return b, nil },
		Canonicalize: func(b []byte) ([]byte, error) {
			d, err := f.decode(path, b)
			if err != nil {
				return nil, err
			}
			return json.MarshalIndent(d, "", "  ")
		},
	}
}

// listFiles are the documents that a Folder keeps earlier versions of. The others hold a key, or change with every step of
// a move.
var listFiles = map[string]func(path string) configfile.Codec[[]byte]{
	File:           pairingsForm.codec,
	BackupKeysFile: backupKeysForm.codec,
}

// Folder is the Storage of the host service: each document is a file in the folder, for the service alone.
type Folder string

// Where returns the path of the file.
func (f Folder) Where(name string) string { return filepath.Join(string(f), name) }

// Read implements Storage.
func (f Folder) Read(name string) ([]byte, error) {
	codec, list := listFiles[name]
	if !list {
		return os.ReadFile(f.Where(name))
	}
	st, err := configfile.NewStore(f.Where(name), codec(f.Where(name)))
	if err != nil {
		return nil, err
	}
	data, _, err := st.LoadVersioned()
	return data, err
}

// Change implements Storage.
func (f Folder) Change(name string, change func(old []byte) ([]byte, error)) error {
	var err error
	if codec, list := listFiles[name]; list {
		var st *configfile.Store[[]byte]
		if st, err = configfile.NewStore(f.Where(name), codec(f.Where(name))); err == nil {
			_, err = st.Update(change)
		}
	} else {
		err = f.changeKey(name, change)
	}
	if errors.Is(err, ErrUnchanged) {
		return nil
	}
	return err
}

// changeKey changes a file that holds a key. A new one is never written over an existing file or link.
func (f Folder) changeKey(name string, change func(old []byte) ([]byte, error)) error {
	old, err := os.ReadFile(f.Where(name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	data, cerr := change(old)
	switch {
	case cerr != nil:
		return cerr
	case err != nil:
		return configfile.WriteNewPrivateFile(f.Where(name), data)
	}
	return f.replaceKey(name, data)
}

// replaceKey writes data as the key file name: a new private file next to it, synced and renamed over it, so the file
// holds either the old or the new keys, never follows a link and leaves no copy of a dropped key behind.
func (f Folder) replaceKey(name string, data []byte) error {
	path := f.Where(name)
	tmp := path + ".new"
	if err := os.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := configfile.WriteNewPrivateFile(tmp, data); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	dir, err := os.Open(string(f))
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	return dir.Sync()
}

// create makes the document name with data. One that exists stays; a Folder may report it as fs.ErrExist.
func create(s Storage, name string, data []byte) error {
	err := s.Change(name, func(old []byte) ([]byte, error) {
		if old != nil {
			return nil, ErrUnchanged
		}
		return data, nil
	})
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	return err
}
