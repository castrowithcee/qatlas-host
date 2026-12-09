// Package resourcealert decides when scarce disk space, inodes, memory or a high load becomes a warning or
// a critical situation, and when a disk is forecast to fill up. It is pure: it reads measurements and
// history points handed to it, keeps its state in memory and returns transitions, without any input,
// output or clock of its own.
package resourcealert

import (
	"errors"
	"fmt"
	"time"
)

// Rule is the threshold pair and the hold time of one kind of resource. Warning and Critical are percent
// (0 to 100) for disk, inodes and memory, and a multiple of the core count for load. A level applies once
// the value stayed at or above its threshold for DurationSeconds without a break, and it ends once the
// value stayed below that threshold for as long.
type Rule struct {
	Warning         float64 `json:"warning"`
	Critical        float64 `json:"critical"`
	DurationSeconds int     `json:"duration_seconds"`
}

// Forecast switches the disk forecast and sets how far ahead a full disk counts as a warning.
type Forecast struct {
	Enabled     bool `json:"enabled"`
	HorizonDays int  `json:"horizon_days"`
}

// Settings holds the rules of all kinds. Disk and Inodes are per file system.
type Settings struct {
	Disk     Rule     `json:"disk"`
	Inodes   Rule     `json:"inodes"`
	Memory   Rule     `json:"memory"`
	Load     Rule     `json:"load"`
	Forecast Forecast `json:"forecast"`
}

// Limits of what Validate accepts.
const (
	maxDurationSeconds = 24 * 60 * 60
	maxLoadFactor      = 100
	maxHorizonDays     = 90
)

// DefaultSettings returns the settings of a host that never changed them.
func DefaultSettings() Settings {
	return Settings{
		Disk:     Rule{Warning: 85, Critical: 95, DurationSeconds: 5 * 60},
		Inodes:   Rule{Warning: 85, Critical: 95, DurationSeconds: 5 * 60},
		Memory:   Rule{Warning: 90, Critical: 95, DurationSeconds: 10 * 60},
		Load:     Rule{Warning: 1.5, Critical: 2, DurationSeconds: 15 * 60},
		Forecast: Forecast{Enabled: true, HorizonDays: 7},
	}
}

// Duration is the hold time of the rule.
func (r Rule) Duration() time.Duration { return time.Duration(r.DurationSeconds) * time.Second }

// Validate reports every setting out of range, one line each; nil means the settings are usable.
func (s Settings) Validate() error {
	return errors.Join(
		s.Disk.validate("disk", 100, "%"),
		s.Inodes.validate("inodes", 100, "%"),
		s.Memory.validate("memory", 100, "%"),
		s.Load.validate("load", maxLoadFactor, "x cores"),
		s.Forecast.validate(),
	)
}

func (r Rule) validate(name string, upper float64, unit string) error {
	var errs []error
	if r.Warning <= 0 {
		errs = append(errs, fmt.Errorf("%s: warning threshold must be above 0 %s, got %g", name, unit, r.Warning))
	}
	if r.Warning >= r.Critical {
		errs = append(errs, fmt.Errorf("%s: warning threshold (%g) must be below the critical threshold (%g)", name, r.Warning, r.Critical))
	}
	if r.Critical > upper {
		errs = append(errs, fmt.Errorf("%s: critical threshold must be at most %g %s, got %g", name, upper, unit, r.Critical))
	}
	if r.DurationSeconds < 0 || r.DurationSeconds > maxDurationSeconds {
		errs = append(errs, fmt.Errorf("%s: duration must be between 0 and %d seconds, got %d", name, maxDurationSeconds, r.DurationSeconds))
	}
	return errors.Join(errs...)
}

func (f Forecast) validate() error {
	if f.HorizonDays < 1 || f.HorizonDays > maxHorizonDays {
		return fmt.Errorf("forecast: horizon must be between 1 and %d days, got %d", maxHorizonDays, f.HorizonDays)
	}
	return nil
}
