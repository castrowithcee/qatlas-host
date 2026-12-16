package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/containermetrics"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
)

// metricsSettings serves the retention of the container metrics.
type metricsSettings struct {
	file *containermetrics.Settings
	// db is the runtime database that applies the retention; nil when it could not be opened.
	db  *runtimedb.Store
	now func() time.Time
}

// registerContainerMetricsCommands registers container.metrics.settings and container.metrics.set. The caller has a settings file.
func registerContainerMetricsCommands(r *control.Registry, s *metricsSettings) error {
	if err := r.Register(control.ContainerMetricsSettingsCommand, reading(s.handleShow)); err != nil {
		return err
	}
	return r.Register(control.ContainerMetricsSetCommand, changing(s.handleSet))
}

// unusable is the answer while the settings file cannot be used. It names the file, which is never changed or
// replaced by the default.
func (s *metricsSettings) unusable(err error) *control.Error {
	return control.NewError(control.CodeInternal, fmt.Sprintf("the settings file %s of the container metrics cannot be used (%v). "+
		"Fix or remove the file; until then the hourly values are kept for %d days", s.file.Path(), printable(err.Error()), containermetrics.MaxKeep/(24*time.Hour)))
}

func (s *metricsSettings) handleShow(context.Context, json.RawMessage) (any, error) {
	keep, err := s.file.Read()
	if err != nil {
		return nil, s.unusable(err)
	}
	return control.ContainerMetricsSettings{HourSeconds: int64(keep / time.Second)}, nil
}

// handleSet stores the retention and applies it to the running database at once, including the pruning.
func (s *metricsSettings) handleSet(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.ContainerMetricsSetArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if a.HourSeconds <= 0 {
		return nil, control.NewError(control.CodeBadRequest, "the retention of the hours is missing")
	}
	keep, err := s.file.Update(time.Duration(a.HourSeconds) * time.Second)
	if err != nil {
		var ie *containermetrics.InvalidError
		if errors.As(err, &ie) {
			return nil, control.NewError(control.CodeBadRequest, ie.Message)
		}
		return nil, s.unusable(err)
	}
	if s.db != nil {
		if err := s.db.SetKeep(containermetrics.HourTable, keep); err != nil {
			return nil, err
		}
		if err := s.db.Prune(ctx, s.now()); err != nil {
			return nil, fmt.Errorf("apply the retention of the container metrics: %w", err)
		}
	}
	return control.ContainerMetricsSettings{HourSeconds: int64(keep / time.Second)}, nil
}
