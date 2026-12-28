package breakinrun

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

// KnownFile holds the addresses that are known as harmless origins, below the folder of the channel of the host service.
// That service writes it, since only its database has them. Root reads this list and not the database: a list needs no
// SQL engine to read what a service without root wrote.
const KnownFile = "known-origins.json"

const (
	knownFormat  = 1
	maxKnownFile = 4 << 20
	knownMode    = 0o640
)

type knownDoc struct {
	Format    int      `json:"format"`
	Addresses []string `json:"addresses"`
}

// WriteKnown writes the file at path in one step.
func WriteKnown(path string, addresses []string) error {
	data, err := json.Marshal(knownDoc{Format: knownFormat, Addresses: append([]string{}, addresses...)})
	if err != nil {
		return err
	}
	return replaceFile(path, data, knownMode)
}

// ReadKnown reads the file at path and follows no link. A missing file is an error, since nobody can tell then which
// address must not be hit.
func ReadKnown(path string) ([]string, error) {
	dir, err := nofollow.Open(filepath.Dir(path), "")
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	var d knownDoc
	err = readDoc(dir, filepath.Base(path), maxKnownFile, knownFormat, &d)
	return d.Addresses, err
}

// readDoc reads the numbered JSON file name of dir. A pipe in its place must not hold root up.
func readDoc(dir *nofollow.Dir, name string, most int64, format int, v any) error {
	f, err := dir.OpenFile(name, unix.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	path := filepath.Join(dir.Path(), name)
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("%s is not a regular file", path)
	}
	if err != nil {
		return err
	}
	data, err := io.ReadAll(io.LimitReader(f, most+1))
	if err == nil && int64(len(data)) > most {
		err = errors.New(path + " is too large")
	}
	if err != nil {
		return err
	}
	if err := formatnum.CheckJSON(path, "format", data, format); err != nil {
		return err
	}
	if err := decodeStrict(data, v); err != nil {
		return fmt.Errorf("%s is malformed: %w", path, err)
	}
	return nil
}

func replaceFile(path string, data []byte, mode uint32) error {
	dir, err := nofollow.Open(filepath.Dir(path), "")
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	return replaceIn(dir, filepath.Base(path), data, mode)
}

func replaceIn(dir *nofollow.Dir, name string, data []byte, mode uint32) error {
	f, err := dir.CreateTemp(".new-*", mode)
	if err != nil {
		return err
	}
	temp := filepath.Base(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = dir.Rename(temp, name)
	}
	if err != nil {
		_ = dir.Remove(temp)
		return err
	}
	return dir.Sync()
}
