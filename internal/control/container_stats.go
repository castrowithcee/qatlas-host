package control

import "time"

// ContainerStatsCommand reads the history of the resources of the containers of one stack, which the deploy
// service keeps (see ContainerMetricsSetCommand).
const ContainerStatsCommand = "container.stats"

// The bounds of ContainerStatsArgs.Seconds: at least an hour, at most the longest retention of the hourly values.
const (
	ContainerStatsMinSeconds = 3600
	ContainerStatsMaxSeconds = 1825 * 86400

	// CodeNoMetrics answers ContainerStatsCommand when the runtime database of the service cannot be used.
	CodeNoMetrics = "no-metrics"
)

// ContainerStatsArgs are the arguments of ContainerStatsCommand: the stack and the period back from now in
// whole seconds.
type ContainerStatsArgs struct {
	Stack   string `json:"stack"`
	Seconds int64  `json:"seconds"`
}

// ContainerStatsResult answers ContainerStatsCommand. Containers lists every container with a reading in the
// period, also one that no longer exists, ordered by name; without any it is empty. From and To bound the
// period and Oldest is the time of the oldest value in it, so a reader sees how far the data really reaches.
// Total is the stack: at each point in time the values of the containers are added, and the peak and the 95th
// percentile are those of the sums. UpperBound is set when the period reaches into the hourly values, which add
// the highest value of each container within its hour, so Total is an upper bound. Total is nil without data.
type ContainerStatsResult struct {
	Stack      string           `json:"stack"`
	From       time.Time        `json:"from"`
	To         time.Time        `json:"to"`
	Oldest     *time.Time       `json:"oldest,omitempty"`
	Containers []ContainerStats `json:"containers"`
	Total      *ContainerTotal  `json:"total,omitempty"`
	UpperBound bool             `json:"upper_bound,omitempty"`
}

// ContainerStats is one container over the period. Samples is the number of readings behind it. The counters
// are sums over the period: OOM is how often the memory limit was reached, OOMKills the processes it killed,
// PidsRefused the processes the process limit refused, ThrottledPercent the share of the CPU periods in which
// the CPU limit made the container wait (nil without a CPU limit period).
type ContainerStats struct {
	Service          string        `json:"service,omitempty"`
	Name             string        `json:"name"`
	Samples          int           `json:"samples"`
	Memory           ResourceStats `json:"memory"`
	CPU              ResourceStats `json:"cpu"`
	Pids             ResourceStats `json:"pids"`
	OOM              int64         `json:"oom"`
	OOMKills         int64         `json:"oom_kills"`
	PidsRefused      int64         `json:"pids_refused"`
	ThrottledPercent *float64      `json:"throttled_percent,omitempty"`
}

// ResourceStats is one resource over the period: memory in bytes without the page cache, CPU in percent of one
// core (100 is one core, as is the limit), Pids a number of processes. P95 is the value that 95 of 100 readings
// do not exceed. Limit is the one of the newest reading and Utilization the peak in percent of it; both are nil
// without a limit. Peak and P95 are 0 for a CPU without a reading.
type ResourceStats struct {
	Peak        float64  `json:"peak"`
	P95         float64  `json:"p95"`
	Limit       *float64 `json:"limit,omitempty"`
	Utilization *float64 `json:"utilization,omitempty"`
}

// ContainerTotal is the stack over the period in the units of ResourceStats.
type ContainerTotal struct {
	Memory ResourceStats `json:"memory"`
	CPU    ResourceStats `json:"cpu"`
	Pids   ResourceStats `json:"pids"`
}
