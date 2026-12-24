package hostchange

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// contentKeyFile holds the key of the content marks, next to the folder of the journal and not in it: the regular backup
// saves that folder, and a mark tells nothing about a content only as long as the key is not beside it.
const contentKeyFile = "content-key"

const (
	contentKeySize = 32
	contentKeyMode = 0o600
)

// contentKeyOf is the key of the host of the run in ctx; create makes it where there is none, for which the run has to
// hold the lock of the journal. No error holds the key.
func contentKeyOf(ctx context.Context, create bool) ([]byte, error) {
	r, _ := ctx.Value(runnerKey{}).(*Runner)
	if r == nil || r.Journal == nil {
		return nil, errors.New("there is no journal beside which the key could lie")
	}
	return r.Journal.contentKey(create)
}

func (j *Journal) contentKeyPath() string { return filepath.Join(filepath.Dir(j.dir), contentKeyFile) }

func (j *Journal) contentKey(create bool) ([]byte, error) {
	path := j.contentKeyPath()
	dir, err := unix.Open(filepath.Dir(path), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open the folder of %s: %w", path, err)
	}
	defer unix.Close(dir)
	key, err := readContentKey(dir, path, j.owner)
	switch {
	case !errors.Is(err, errNoEntry):
		return key, err
	case !create:
		return nil, Refusef("the key file %s is missing", path)
	}
	if err := makeContentKey(dir); err != nil {
		return nil, fmt.Errorf("create %s: %w", path, err)
	}
	return readContentKey(dir, path, j.owner)
}

// readContentKey reads the key only from a plain file that nobody but owner can read or change.
func readContentKey(dir int, path string, owner int) ([]byte, error) {
	fd, meta, err := openFileAt(dir, contentKeyFile, path, unix.O_RDONLY)
	if err != nil {
		return nil, err
	}
	defer unix.Close(fd)
	if meta.UID != owner || meta.Mode != contentKeyMode {
		return nil, Refusef("the key file %s has the owner %d and the mode %04o instead of %d and %04o, so qhost does not use it; "+
			"move it away, and the next change makes a new one", path, meta.UID, meta.Mode, owner, contentKeyMode)
	}
	key, err := readFDMax(fd, contentKeySize)
	if err != nil && !errors.Is(err, errTooLarge) {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if err != nil || len(key) != contentKeySize {
		return nil, Refusef("the key file %s is damaged; move it away, and the next change makes a new one", path)
	}
	return key, nil
}

// makeContentKey writes a random key, which appears under its name in one step and never replaces one that is there.
func makeContentKey(dir int) error {
	key := make([]byte, contentKeySize)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	const tmp = "." + contentKeyFile + ".new"
	// The lock of the journal is held, so a file with this name is left from a run that ended.
	if err := unix.Unlinkat(dir, tmp, 0); err != nil && !errors.Is(err, unix.ENOENT) {
		return err
	}
	fd, err := unix.Openat(dir, tmp, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, contentKeyMode)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	err = writeAll(fd, key)
	if err == nil {
		err = unix.Fchmod(fd, contentKeyMode)
	}
	if err == nil {
		err = unix.Fsync(fd)
	}
	if err == nil {
		err = publishNew(dir, tmp, contentKeyFile)
	}
	if err != nil {
		_ = unix.Unlinkat(dir, tmp, 0)
		return err
	}
	return unix.Fsync(dir)
}
