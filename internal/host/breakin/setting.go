package breakin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

// SettingFile holds whether a suspicion is answered without a person and how long the address is blocked. It belongs to
// root, which alone writes it, and to the group qhost, which reads it. A missing file means off.
const SettingFile = "/etc/qhost/break-in-reaction.json"

const (
	// DefaultBlockTime is how long an address is blocked without a chosen time, MaxBlockTime the longest: a mistake must
	// not lock anybody out for good.
	DefaultBlockTime = time.Hour
	MaxBlockTime     = 24 * time.Hour
	minBlockTime     = time.Minute
	// MaxPerHour is how many suspicions are answered in an hour; after that there are only messages and proposals.
	MaxPerHour = 10

	settingFormat  = 1
	maxSettingFile = 4 << 10
)

// Setting is the setting of the automatic reaction.
type Setting struct {
	On        bool
	BlockTime time.Duration
}

type settingDoc struct {
	Format       int   `json:"format"`
	Enabled      bool  `json:"enabled"`
	BlockSeconds int64 `json:"block_seconds"`
}

// CheckBlockTime refuses a time that the reaction must not block an address for.
func CheckBlockTime(d time.Duration) error {
	if d < minBlockTime || d > MaxBlockTime || d%time.Second != 0 {
		return errors.New("the automatic reaction blocks an address for 1 minute to 24 hours")
	}
	return nil
}

// Content is the content of the file for s.
func (s Setting) Content() []byte {
	b, _ := json.MarshalIndent(settingDoc{Format: settingFormat, Enabled: s.On, BlockSeconds: int64(s.BlockTime / time.Second)}, "", "  ")
	return append(b, '\n')
}

// ReadSetting reads the file at path, which owner must own and nobody else may write, its folder included. A missing file
// is off with the default time. Every doubt is an error, and the caller then treats the reaction as off.
func ReadSetting(path string, owner uint32) (Setting, error) {
	off := Setting{BlockTime: DefaultBlockTime}
	dir, err := stationperms.OpenFolder(filepath.Dir(path), owner)
	if errors.Is(err, fs.ErrNotExist) {
		return off, nil
	}
	if err != nil {
		return off, err
	}
	defer func() { _ = dir.Close() }()
	f, err := dir.OpenFile(filepath.Base(path), unix.O_RDONLY|unix.O_NONBLOCK, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return off, nil
	}
	if err != nil {
		return off, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return off, err
	}
	if st, ok := info.Sys().(*syscall.Stat_t); !ok || !info.Mode().IsRegular() || st.Uid != owner || info.Mode().Perm()&0o022 != 0 {
		return off, fmt.Errorf("%s must be a file of root that only root can write", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSettingFile))
	if err != nil {
		return off, err
	}
	s, err := ParseSetting(path, data)
	if err != nil {
		return off, err
	}
	return s, nil
}

// ParseSetting reads the content of the file named path.
func ParseSetting(path string, data []byte) (Setting, error) {
	if err := formatnum.CheckJSON(path, "format", data, settingFormat); err != nil {
		return Setting{}, err
	}
	var d settingDoc
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return Setting{}, fmt.Errorf("%s is malformed: %w", path, err)
	}
	if d.BlockSeconds < 0 || d.BlockSeconds > int64(MaxBlockTime/time.Second) {
		return Setting{}, fmt.Errorf("%s is malformed: %w", path, CheckBlockTime(MaxBlockTime+time.Second))
	}
	s := Setting{On: d.Enabled, BlockTime: time.Duration(d.BlockSeconds) * time.Second}
	if err := CheckBlockTime(s.BlockTime); err != nil {
		return Setting{}, fmt.Errorf("%s is malformed: %w", path, err)
	}
	return s, nil
}
