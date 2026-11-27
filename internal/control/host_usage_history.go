package control

import "time"

// HostUsageHistoryCommand reads the history of the host load the host service keeps.
const HostUsageHistoryCommand = "usage.history"

// CodeNoHistory answers HostUsageHistoryCommand when the history is off or its database cannot be used. The
// message names the reason and the next step.
const CodeNoHistory = "no-history"

// HostUsageHistoryArgs are the arguments of HostUsageHistoryCommand. From and To are RFC 3339 times; without
// them the period is the last hour. Resolution is auto (the default), raw, minute or hour. Metrics selects
// series by name; empty means all.
type HostUsageHistoryArgs struct {
	From       string   `json:"from,omitempty"`
	To         string   `json:"to,omitempty"`
	Resolution string   `json:"resolution,omitempty"`
	Metrics    []string `json:"metrics,omitempty"`
}

// HostUsageHistoryResult answers HostUsageHistoryCommand with the resolution used. A gap in the history is a
// missing point.
type HostUsageHistoryResult struct {
	Resolution string            `json:"resolution"`
	From       time.Time         `json:"from"`
	To         time.Time         `json:"to"`
	Series     []HostUsageSeries `json:"series"`
}

// HostUsageSeries is one metric over the period; Mount and TotalBytes are set for a file system, TotalBytes
// being its largest size in the period.
type HostUsageSeries struct {
	Metric     string           `json:"metric"`
	Mount      string           `json:"mount,omitempty"`
	TotalBytes int64            `json:"total_bytes,omitempty"`
	Points     []HostUsagePoint `json:"points"`
}

// HostUsagePoint is one bucket at Time (unix seconds). The raw resolution has Value; minutes and hours have the
// Mean and the Max of the bucket.
type HostUsagePoint struct {
	Time  int64    `json:"t"`
	Value *float64 `json:"v,omitempty"`
	Mean  *float64 `json:"mean,omitempty"`
	Max   *float64 `json:"max,omitempty"`
}

// The commands for the settings of the history. Setting is root only; reading is for every administrator.
const (
	HostUsageHistorySetCommand      = "usage.history.set"
	HostUsageHistorySettingsCommand = "usage.history.settings"
)

// HostUsageHistorySetArgs are the arguments of HostUsageHistorySetCommand. A field that is absent keeps its
// value. The retentions are whole seconds: raw 1 hour to 7 days, minutes 1 to 90 days, hours 7 days to 5 years
// (1825 days), each at least as long as the one before it. A shorter retention deletes the surplus at the
// next hourly pruning.
type HostUsageHistorySetArgs struct {
	Enabled       *bool  `json:"enabled,omitempty"`
	RawSeconds    *int64 `json:"raw_seconds,omitempty"`
	MinuteSeconds *int64 `json:"minute_seconds,omitempty"`
	HourSeconds   *int64 `json:"hour_seconds,omitempty"`
}

// HostUsageHistorySettings answers both commands with the values that apply now.
type HostUsageHistorySettings struct {
	Enabled       bool  `json:"enabled"`
	RawSeconds    int64 `json:"raw_seconds"`
	MinuteSeconds int64 `json:"minute_seconds"`
	HourSeconds   int64 `json:"hour_seconds"`
}
