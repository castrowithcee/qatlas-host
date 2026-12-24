// Package stationperms keeps what an administrator of this host allows its control stations to run without an
// approval: groups of fixed actions, each for one station, in one file that only root writes. A permission holds for
// one key of the station, so whoever swaps or registers another key for the same id holds none. That key is named by its
// fingerprint or, for an invitation, which cannot know it yet, by the single-use key that has to vouch for it. A file that
// cannot be trusted or read in full grants nothing.
package stationperms

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

const (
	// FilePath is the production path of the file; the folder belongs to root and the group qhost, mode 0750.
	FilePath = "/etc/qhost/station-permissions.json"
	// DateLayout is the form of the last day of a permission, which ends with that day in UTC.
	DateLayout = "2006-01-02"

	fileSchema = 1
	fileMode   = 0o644
	// maxSize bounds the file; a larger one is refused as a whole.
	maxSize = 64 << 10
)

// ErrUnusable is a file that grants nothing because it is damaged, too large, no plain file or, with its folder, not
// in the hands of its owner alone. The file is never changed because of it.
var ErrUnusable = errors.New("the file of the permissions of the control stations cannot be used, so no station has a permission")

// Permission lets a control station run the actions of one group.
type Permission struct {
	// Station is the id of the station on this host and Key the SHA256 fingerprint of the one key it holds for, empty
	// for a permission of an invitation.
	Station string `json:"station"`
	Key     string `json:"key,omitempty"`
	Group   string `json:"group"`
	// Invitation is the blob of the single-use key of the invitation the permission came with and Host the fingerprint of
	// the host key in its token. The permission holds for the key of the station that a voucher of both names; until then
	// it allows nothing.
	Invitation string `json:"invitation,omitempty"`
	Host       string `json:"host,omitempty"`
	// Expires is the last day in DateLayout, empty for a permission without an end.
	Expires string `json:"expires,omitempty"`
}

type document struct {
	Schema      int          `json:"schema"`
	Permissions []Permission `json:"permissions"`
}

var (
	// namePattern is the form of the id of a control station and of the name of a group.
	namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	keyPattern  = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]{43}$`)
	// blobPattern is the form of the base64 blob of an ssh-ed25519 public key.
	blobPattern = regexp.MustCompile(`^AAAAC3NzaC1lZDI1NTE5AAAAI[A-Za-z0-9+/]{43}$`)
)

// ValidKey reports whether s has the form of the SHA256 fingerprint of a key, as a control station shows it.
func ValidKey(s string) bool { return keyPattern.MatchString(s) }

// ParseDate reads the last day of a permission and returns the moment it ends.
func ParseDate(s string) (end time.Time, err error) {
	day, err := time.ParseInLocation(DateLayout, s, time.UTC)
	return day.AddDate(0, 0, 1), err
}

// Expired reports whether p has ended at now.
func (p Permission) Expired(now time.Time) bool {
	if p.Expires == "" {
		return false
	}
	end, err := ParseDate(p.Expires)
	return err != nil || !now.Before(end)
}

func (p Permission) valid() bool {
	if p.Expires != "" {
		if _, err := ParseDate(p.Expires); err != nil {
			return false
		}
	}
	if !namePattern.MatchString(p.Station) || !namePattern.MatchString(p.Group) {
		return false
	}
	if p.Invitation != "" {
		return p.Key == "" && blobPattern.MatchString(p.Invitation) && ValidKey(p.Host)
	}
	return p.Host == "" && ValidKey(p.Key)
}

// Same reports whether p and o are the permission of one station for one group; the file holds one of them.
func (p Permission) Same(o Permission) bool { return p.Station == o.Station && p.Group == o.Group }

// OpenFolder opens the folder path without following a link and refuses one that owner does not own or that
// anybody else can write.
func OpenFolder(path string, owner uint32) (*nofollow.Dir, error) {
	dir, err := nofollow.Open(path, "")
	if err != nil {
		return nil, err
	}
	info, err := dir.Stat()
	if err == nil {
		err = ownedAlone(path, info, owner)
	}
	if err != nil {
		_ = dir.Close()
		return nil, err
	}
	return dir, nil
}

// ownedAlone refuses a file or folder of another owner or one that group or others can write; an ACL that lets
// somebody else write shows in the group bits.
func ownedAlone(path string, info fs.FileInfo, owner uint32) error {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != owner || info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("%w: %s must belong to root and be writable by root only", ErrUnusable, path)
	}
	return nil
}

// Read returns the permissions in the file at path, which owner must own alone, its folder included. A missing file
// or folder holds none. Any other doubt is an error, and the caller then treats every permission as missing.
func Read(path string, owner uint32) ([]Permission, error) {
	dir, err := OpenFolder(filepath.Dir(path), owner)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	return readIn(dir, path, owner)
}

func readIn(dir *nofollow.Dir, path string, owner uint32) ([]Permission, error) {
	data, err := readAlone(dir, path, owner, maxSize)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return parse(path, data)
}

// readAlone returns the content of the file at path in dir, one byte more than limit at most; the file must be a plain one
// that owner owns alone.
func readAlone(dir *nofollow.Dir, path string, owner uint32, limit int64) ([]byte, error) {
	// O_NONBLOCK so that a FIFO in its place cannot hold the reader; it is refused below.
	f, err := dir.OpenFile(filepath.Base(path), unix.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: %s is not a plain file", ErrUnusable, path)
	}
	if err := ownedAlone(path, info, owner); err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(f, limit+1))
}

func parse(path string, data []byte) ([]Permission, error) {
	if len(data) > maxSize {
		return nil, fmt.Errorf("%w: %s is too large", ErrUnusable, path)
	}
	if err := formatnum.CheckJSON(path, "schema", data, fileSchema); err != nil {
		return nil, err
	}
	damaged := fmt.Errorf("%w: %s is damaged", ErrUnusable, path)
	var d document
	if !sameDocument(data, &d) {
		return nil, damaged
	}
	for i, p := range d.Permissions {
		if !p.valid() || slices.ContainsFunc(d.Permissions[:i], p.Same) {
			return nil, damaged
		}
	}
	return d.Permissions, nil
}

// Change replaces the permissions in the file at path by what edit returns for them, in one step through a new file
// that is moved over the old one. A file that Read refuses is refused and kept. When edit leaves the permissions as
// they are, nothing is written, so a host without permissions gets no file.
func Change(path string, owner uint32, edit func([]Permission) []Permission) error {
	dir, err := OpenFolder(filepath.Dir(path), owner)
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	old, err := readIn(dir, path, owner)
	if err != nil {
		return err
	}
	list := edit(slices.Clone(old))
	if slices.Equal(list, old) {
		return nil
	}
	data, err := Content(path, list)
	if err != nil {
		return err
	}
	return replace(dir, filepath.Base(path), data)
}

// Content is what the file at path holds with the permissions of list.
func Content(path string, list []Permission) ([]byte, error) {
	data, err := json.MarshalIndent(document{Schema: fileSchema, Permissions: append([]Permission{}, list...)}, "", "  ")
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	if _, err := parse(path, data); err != nil {
		return nil, fmt.Errorf("the new permissions are not written: %w", err)
	}
	return data, nil
}

func replace(dir *nofollow.Dir, name string, data []byte) error {
	tmp, err := dir.CreateTemp("."+name+"-*", 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = dir.Remove(filepath.Base(tmp.Name())) }()
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(fileMode)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := dir.Rename(filepath.Base(tmp.Name()), name); err != nil {
		return err
	}
	return dir.Sync()
}
