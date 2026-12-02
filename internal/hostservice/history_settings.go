package hostservice

import (
	"errors"
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/usagehistory"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// historySettingsError is the answer while the settings file cannot be used. It names the file; the file is
// never changed or replaced by the default.
func historySettingsError(path string, err error) *control.Error {
	return control.NewError(control.CodeNoHistory, fmt.Sprintf("the settings file %s of the usage history cannot be used (%v). "+
		"Fix or remove the file; until then the host service runs without a history", path, err))
}

func settingsResult(c usagehistory.Config) control.HostUsageHistorySettings {
	return control.HostUsageHistorySettings{Enabled: c.Enabled, RawSeconds: int64(c.Raw / time.Second),
		MinuteSeconds: int64(c.Minutes / time.Second), HourSeconds: int64(c.Hours / time.Second)}
}

// historySettings shows the values that apply now.
func (s *server) historySettings(*call) (any, error) {
	c, err := s.historyCfg.Read()
	if err != nil {
		return nil, historySettingsError(s.historyCfg.Path(), err)
	}
	return settingsResult(c), nil
}

// historySet stores the new values and hands them to the running collector, which follows at once.
func (s *server) historySet(c *call) (any, error) {
	var a control.HostUsageHistorySetArgs
	if len(c.args) == 0 || proposals.DecodeStrict(c.args, &a) != nil || a == (control.HostUsageHistorySetArgs{}) {
		return nil, badRequest()
	}
	cfg, err := s.historyCfg.Update(func(cfg *usagehistory.Config) {
		if a.Enabled != nil {
			cfg.Enabled = *a.Enabled
		}
		for _, f := range []struct {
			v *int64
			d *time.Duration
		}{{a.RawSeconds, &cfg.Raw}, {a.MinuteSeconds, &cfg.Minutes}, {a.HourSeconds, &cfg.Hours}} {
			if f.v != nil {
				*f.d = time.Duration(*f.v) * time.Second
			}
		}
	})
	if err != nil {
		var ie *usagehistory.InvalidError
		if errors.As(err, &ie) {
			return nil, control.NewError(control.CodeBadRequest, ie.Message)
		}
		return nil, historySettingsError(s.historyCfg.Path(), err)
	}
	if s.history != nil {
		s.history.SetConfig(cfg)
	}
	return settingsResult(cfg), nil
}
