package usagehistory

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/configfile"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	// SettingsFile is the settings file inside the state directory.
	SettingsFile   = "usage-history.json"
	settingsSchema = 1
)

// The bounds of each retention.
const (
	day          = 24 * time.Hour
	MinRaw       = time.Hour
	MaxRaw       = 7 * day
	MinMinutes   = day
	MaxMinutes   = 90 * day
	MinHours     = 7 * day
	MaxHours     = 5 * 365 * day
	settingsHint = "each tier keeps at least as long as the finer one before it"
)

// Settings keeps the configuration of the history in the state directory of the service, so it survives a
// restart. A missing file means DefaultConfig; a file that cannot be read, is newer or holds invalid values is
// an error, never a silent default, and is left as it is.
type Settings struct {
	path string
	mu   sync.Mutex
}

type settingsRecord struct {
	Schema        int   `json:"schema"`
	Enabled       bool  `json:"enabled"`
	RawSeconds    int64 `json:"raw_seconds"`
	MinuteSeconds int64 `json:"minute_seconds"`
	HourSeconds   int64 `json:"hour_seconds"`
}

// NewSettings returns the settings kept in stateDir.
func NewSettings(stateDir string) *Settings {
	return &Settings{path: filepath.Join(stateDir, SettingsFile)}
}

// Path is the settings file, for messages.
func (s *Settings) Path() string { return s.path }

// InvalidError is a configuration outside the bounds or out of order. Its text says what to change.
type InvalidError struct{ Message string }

func (e *InvalidError) Error() string { return e.Message }

// Validate checks the bounds of each retention and their order; it returns an *InvalidError.
func Validate(c Config) error {
	for _, t := range []struct {
		name      string
		d, lo, hi time.Duration
	}{{"raw", c.Raw, MinRaw, MaxRaw}, {"minutes", c.Minutes, MinMinutes, MaxMinutes}, {"hours", c.Hours, MinHours, MaxHours}} {
		if t.d < t.lo || t.d > t.hi {
			return &InvalidError{fmt.Sprintf("the retention of %s must be between %s and %s", t.name, t.lo, t.hi)}
		}
	}
	if c.Minutes < c.Raw || c.Hours < c.Minutes {
		return &InvalidError{"the retentions are not in order: " + settingsHint}
	}
	return nil
}

// Read returns the stored configuration.
func (s *Settings) Read() (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read()
}

func (s *Settings) read() (Config, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return DefaultConfig(), nil
	}
	if err != nil {
		return Config{}, err
	}
	if err := formatnum.CheckJSON(s.path, "schema", data, settingsSchema); err != nil {
		return Config{}, err
	}
	var r settingsRecord
	if err := json.Unmarshal(data, &r); err != nil {
		return Config{}, fmt.Errorf("read %s: %w", s.path, err)
	}
	c := Config{Enabled: r.Enabled, Raw: time.Duration(r.RawSeconds) * time.Second,
		Minutes: time.Duration(r.MinuteSeconds) * time.Second, Hours: time.Duration(r.HourSeconds) * time.Second}
	if err := Validate(c); err != nil {
		return Config{}, fmt.Errorf("read %s: %v", s.path, err) // not %w: a stored file is never the caller's bad request
	}
	return c, nil
}

// Update applies change to the stored configuration, checks the result and stores it. An unreadable file is
// an error and stays unchanged.
func (s *Settings) Update(change func(*Config)) (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.read()
	if err != nil {
		return Config{}, err
	}
	change(&c)
	if err := Validate(c); err != nil {
		return Config{}, err
	}
	data, err := json.Marshal(settingsRecord{Schema: settingsSchema, Enabled: c.Enabled, RawSeconds: int64(c.Raw / time.Second),
		MinuteSeconds: int64(c.Minutes / time.Second), HourSeconds: int64(c.Hours / time.Second)})
	if err != nil {
		return Config{}, err
	}
	tmp := s.path + ".tmp"
	_ = os.Remove(tmp)
	if err := configfile.WriteNewPrivateFile(tmp, data); err != nil {
		return Config{}, err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return Config{}, err
	}
	return c, nil
}
