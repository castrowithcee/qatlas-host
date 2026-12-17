package containermetrics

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
	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
)

const (
	// SettingsFile is the settings file inside the state directory of the instance.
	SettingsFile   = "container-metrics.json"
	settingsSchema = 1

	day = 24 * time.Hour
	// DefaultKeep is how long the hours are kept without a settings file.
	DefaultKeep = 90 * day
	// MinKeep and MaxKeep bound the retention of the hours.
	MinKeep = 7 * day
	MaxKeep = 1825 * day
)

// Settings keeps the retention of the hours in the state directory, so it survives a restart. A missing file
// means DefaultKeep; a file that cannot be read, is newer or holds an invalid value is an error, never a silent
// default, and is left as it is.
type Settings struct {
	path string
	mu   sync.Mutex
}

type settingsRecord struct {
	Schema      int   `json:"schema"`
	HourSeconds int64 `json:"hour_seconds"`
}

// NewSettings returns the settings kept in stateDir.
func NewSettings(stateDir string) *Settings {
	return &Settings{path: filepath.Join(stateDir, SettingsFile)}
}

// Path is the settings file, for messages.
func (s *Settings) Path() string { return s.path }

// InvalidError is a retention outside the bounds. Its text says what to change.
type InvalidError struct{ Message string }

func (e *InvalidError) Error() string { return e.Message }

// Validate checks the bounds of the retention; it returns an *InvalidError.
func Validate(keep time.Duration) error {
	if keep < MinKeep || keep > MaxKeep {
		return &InvalidError{fmt.Sprintf("the retention of the hours must be between %s and %s", MinKeep, MaxKeep)}
	}
	return nil
}

// Read returns the stored retention.
func (s *Settings) Read() (time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read()
}

func (s *Settings) read() (time.Duration, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return DefaultKeep, nil
	}
	if err != nil {
		return 0, err
	}
	if err := formatnum.CheckJSON(s.path, "schema", data, settingsSchema); err != nil {
		return 0, err
	}
	var r settingsRecord
	if err := json.Unmarshal(data, &r); err != nil {
		return 0, fmt.Errorf("read %s: %w", s.path, err)
	}
	keep := time.Duration(r.HourSeconds) * time.Second
	if err := Validate(keep); err != nil {
		return 0, fmt.Errorf("read %s: %v", s.path, err) // not %w: a stored file is never the caller's bad request
	}
	return keep, nil
}

// Update checks and stores the retention. An unreadable file is an error and stays unchanged.
func (s *Settings) Update(keep time.Duration) (time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.read(); err != nil {
		return 0, err
	}
	if err := Validate(keep); err != nil {
		return 0, err
	}
	data, err := json.Marshal(settingsRecord{Schema: settingsSchema, HourSeconds: int64(keep / time.Second)})
	if err != nil {
		return 0, err
	}
	tmp := s.path + ".tmp"
	_ = os.Remove(tmp)
	if err := configfile.WriteNewPrivateFile(tmp, data); err != nil {
		return 0, err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return 0, err
	}
	return keep, nil
}

// Apply hands the stored retention to the database, which uses it from the next pruning. When the file cannot
// be used the hours are kept for MaxKeep, so nothing is deleted that the file may protect, and the error says why.
func (s *Settings) Apply(db *runtimedb.Store) error {
	keep, err := s.Read()
	if err != nil {
		return errors.Join(err, db.SetKeep(HourTable, MaxKeep))
	}
	return db.SetKeep(HourTable, keep)
}

// CheckFormat checks the format number of the settings file in stateDir without changing it.
func CheckFormat(stateDir string) error {
	return formatnum.CheckFile(filepath.Join(stateDir, SettingsFile), "schema", settingsSchema)
}
