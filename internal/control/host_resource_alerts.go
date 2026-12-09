package control

import "github.com/castrowithcee/qatlas-host/internal/host/resourcealert"

// The commands of the watch for scarce resources. Setting is root only; reading is for every administrator.
const (
	HostResourceAlertsSetCommand      = "resource.alerts.set"
	HostResourceAlertsSettingsCommand = "resource.alerts.settings"
	// HostResourceAlertsCommand reads the situations that are active now.
	HostResourceAlertsCommand = "resource.alerts"
)

// HostResourceAlertSettings answers HostResourceAlertsSettingsCommand and HostResourceAlertsSetCommand with the
// values that apply now: for disk, inodes, memory and load the warning and critical threshold and the hold time
// in seconds, and the disk forecast.
type HostResourceAlertSettings = resourcealert.Settings

// HostResourceRuleChange changes one rule; a field that is absent keeps its value.
type HostResourceRuleChange struct {
	Warning         *float64 `json:"warning,omitempty"`
	Critical        *float64 `json:"critical,omitempty"`
	DurationSeconds *int     `json:"duration_seconds,omitempty"`
}

// HostResourceAlertsSetArgs are the arguments of HostResourceAlertsSetCommand. A part that is absent keeps its
// value. Thresholds of disk, inodes and memory are percent up to 100, those of the load a multiple of the cores
// up to 100, the warning below the critical one; a hold time is 0 to 86400 seconds; the horizon of the forecast
// 1 to 90 days.
type HostResourceAlertsSetArgs struct {
	Disk                *HostResourceRuleChange `json:"disk,omitempty"`
	Inodes              *HostResourceRuleChange `json:"inodes,omitempty"`
	Memory              *HostResourceRuleChange `json:"memory,omitempty"`
	Load                *HostResourceRuleChange `json:"load,omitempty"`
	ForecastEnabled     *bool                   `json:"forecast_enabled,omitempty"`
	ForecastHorizonDays *int                    `json:"forecast_horizon_days,omitempty"`
}

// Empty reports whether the arguments change nothing.
func (a HostResourceAlertsSetArgs) Empty() bool {
	empty := func(r *HostResourceRuleChange) bool { return r == nil || *r == HostResourceRuleChange{} }
	return empty(a.Disk) && empty(a.Inodes) && empty(a.Memory) && empty(a.Load) && a.ForecastEnabled == nil && a.ForecastHorizonDays == nil
}

// HostResourceAlertsResult answers HostResourceAlertsCommand. Running is false while the watch does not run,
// because the settings file cannot be used; Active is then empty. Each alert has its kind (disk, inodes, memory,
// load or forecast), the mount for the kinds with a file system, the level (warning or critical), since when it
// stands, its last value and the threshold of its level. The value is percent, a multiple of the cores for the
// load, or the days until full for a forecast, whose threshold is the horizon in days. Active is sorted by kind
// and mount and never null.
type HostResourceAlertsResult struct {
	Running bool                  `json:"running"`
	Active  []resourcealert.Alert `json:"active"`
}
