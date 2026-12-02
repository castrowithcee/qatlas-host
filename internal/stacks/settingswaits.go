package stacks

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	settingsVersionV1 = 1

	minWait = time.Second
	// MaxReadyWithin is the upper limit of check.http.ready_within.
	MaxReadyWithin        = 60 * time.Minute
	defaultReadyWithin    = 5 * time.Minute
	defaultRequestTimeout = 10 * time.Second
	// maxLegacyTimeout is the upper limit the timeout of format 1 had.
	maxLegacyTimeout = 10 * time.Minute
)

// durText writes a duration without the zero units Duration.String adds: 5m, not 5m0s.
func durText(d time.Duration) string {
	s := d.String()
	if t, ok := strings.CutSuffix(s, "m0s"); ok {
		s = t + "m"
	}
	if t, ok := strings.CutSuffix(s, "h0m"); ok {
		s = t + "h"
	}
	return s
}

func parseWait(field string, v string, max time.Duration) (time.Duration, error) {
	d, err := time.ParseDuration(v)
	if err != nil || d < minWait || d > max {
		return 0, fmt.Errorf("check.http.%s: must be a duration between 1s and %s (got %q)", field, max, v)
	}
	return d, nil
}

// upgradeSettings turns settings of format 1 into format 2: the timeout, which was the whole time of the
// check, becomes ready_within, at least the new default. Format 2 refuses the old field.
func upgradeSettings(raw *Settings) error {
	if raw.Version == nil {
		return nil
	}
	var h *HTTPSettings
	if raw.Check != nil {
		h = raw.Check.HTTP
	}
	switch {
	case *raw.Version == settingsVersionV1:
		raw.Version = ptr(settingsVersion)
		if h == nil {
			return nil
		}
		if h.ReadyWithin != nil || h.RequestTimeout != nil {
			return errors.New("check.http: format 1 has only timeout")
		}
		if h.Timeout != nil {
			d, err := parseWait("timeout", *h.Timeout, maxLegacyTimeout)
			if err != nil {
				return err
			}
			h.ReadyWithin, h.Timeout = ptr(max(d, defaultReadyWithin).String()), nil
		}
	case h != nil && h.Timeout != nil:
		return errors.New("check.http.timeout: not part of format 2; use check.http.ready_within")
	}
	return nil
}

// validateWaits reads ready_within and request_timeout into hc with their defaults.
func validateWaits(h HTTPSettings, hc *HTTPCheck) error {
	hc.ReadyWithin = defaultReadyWithin
	if h.ReadyWithin != nil {
		d, err := parseWait("ready_within", *h.ReadyWithin, MaxReadyWithin)
		if err != nil {
			return err
		}
		hc.ReadyWithin = d
	}
	hc.RequestTimeout = min(defaultRequestTimeout, hc.ReadyWithin)
	if h.RequestTimeout != nil {
		d, err := parseWait("request_timeout", *h.RequestTimeout, hc.ReadyWithin)
		if err != nil {
			return err
		}
		hc.RequestTimeout = d
	}
	return nil
}
