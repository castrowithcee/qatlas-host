package hostservice

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/castrowithcee/qatlas-kit/configfile"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/resourcealert"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

const (
	// resourceSettingsFile is the settings file of the watch for scarce resources in the state directory.
	resourceSettingsFile   = "resource-alerts.json"
	resourceSettingsSchema = 1
)

// resourceSettings keeps the settings of the watch in the state directory of the service, so they survive a
// restart. A missing file means the defaults; a file that cannot be read, is newer or holds invalid values is an
// error, never a silent default, and is left as it is.
type resourceSettings struct {
	path string
	mu   sync.Mutex
}

type resourceSettingsRecord struct {
	Schema int `json:"schema"`
	resourcealert.Settings
}

func newResourceSettings(stateDir string) *resourceSettings {
	return &resourceSettings{path: filepath.Join(stateDir, resourceSettingsFile)}
}

func (s *resourceSettings) read() (resourcealert.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

func (s *resourceSettings) load() (resourcealert.Settings, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return resourcealert.DefaultSettings(), nil
	}
	if err != nil {
		return resourcealert.Settings{}, err
	}
	if err := formatnum.CheckJSON(s.path, "schema", data, resourceSettingsSchema); err != nil {
		return resourcealert.Settings{}, err
	}
	var r resourceSettingsRecord
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return resourcealert.Settings{}, &formatnum.DamagedError{File: s.path}
	}
	if err := r.Settings.Validate(); err != nil {
		return resourcealert.Settings{}, fmt.Errorf("read %s: %v", s.path, err) // not %w: a stored file is never the caller's bad request
	}
	return r.Settings, nil
}

// update applies change to the stored settings, checks the result and stores it. A file that cannot be used is
// an error and stays unchanged; a result out of range is an *resourceInvalidError.
func (s *resourceSettings) update(change func(*resourcealert.Settings)) (resourcealert.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.load()
	if err != nil {
		return cur, err
	}
	change(&cur)
	if err := cur.Validate(); err != nil {
		return resourcealert.Settings{}, &resourceInvalidError{err}
	}
	data, err := json.Marshal(resourceSettingsRecord{Schema: resourceSettingsSchema, Settings: cur})
	if err != nil {
		return cur, err
	}
	tmp := s.path + ".tmp"
	_ = os.Remove(tmp)
	if err := configfile.WriteNewPrivateFile(tmp, data); err != nil {
		return cur, err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return cur, err
	}
	return cur, nil
}

// resourceInvalidError is a change the settings refuse; its text says what to change.
type resourceInvalidError struct{ err error }

func (e *resourceInvalidError) Error() string { return e.err.Error() }

func resourceSettingsError(path string, err error) *control.Error {
	return control.NewError(control.CodeInternal, fmt.Sprintf("the settings file %s of the resource alerts cannot be used (%v). "+
		"Fix or remove the file; until then the watch for scarce resources does not run", path, err))
}

// applyChange applies the parts of a request to the settings.
func applyResourceChange(s *resourcealert.Settings, a control.HostResourceAlertsSetArgs) {
	for _, r := range []struct {
		to *resourcealert.Rule
		by *control.HostResourceRuleChange
	}{{&s.Disk, a.Disk}, {&s.Inodes, a.Inodes}, {&s.Memory, a.Memory}, {&s.Load, a.Load}} {
		if r.by == nil {
			continue
		}
		if r.by.Warning != nil {
			r.to.Warning = *r.by.Warning
		}
		if r.by.Critical != nil {
			r.to.Critical = *r.by.Critical
		}
		if r.by.DurationSeconds != nil {
			r.to.DurationSeconds = *r.by.DurationSeconds
		}
	}
	if a.ForecastEnabled != nil {
		s.Forecast.Enabled = *a.ForecastEnabled
	}
	if a.ForecastHorizonDays != nil {
		s.Forecast.HorizonDays = *a.ForecastHorizonDays
	}
}

// resourceSettingsRead shows the values that apply now.
func (s *server) resourceSettingsRead(*call) (any, error) {
	cur, err := s.resourceCfg.read()
	if err != nil {
		return nil, resourceSettingsError(s.resourceCfg.path, err)
	}
	return cur, nil
}

// resourceSet stores the new values and tells the running watch, which follows at once.
func (s *server) resourceSet(c *call) (any, error) {
	var a control.HostResourceAlertsSetArgs
	if len(c.args) == 0 || proposals.DecodeStrict(c.args, &a) != nil || a.Empty() {
		return nil, badRequest()
	}
	cur, err := s.resourceCfg.update(func(cur *resourcealert.Settings) { applyResourceChange(cur, a) })
	var ie *resourceInvalidError
	if errors.As(err, &ie) {
		return nil, control.NewError(control.CodeBadRequest, ie.Error())
	}
	if err != nil {
		return nil, resourceSettingsError(s.resourceCfg.path, err)
	}
	if s.resources != nil {
		s.resources.reload()
	}
	return cur, nil
}

// resourceActive lists the situations that stand now.
func (s *server) resourceActive(*call) (any, error) {
	res := control.HostResourceAlertsResult{Active: []resourcealert.Alert{}}
	if s.resources != nil {
		res.Running, res.Active = s.resources.snapshot()
		for i := range res.Active {
			res.Active[i].Mount = maskText(res.Active[i].Mount)
		}
	}
	return res, nil
}
