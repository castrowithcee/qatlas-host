package control

// The commands for the settings of the container metrics, which the deploy service keeps for the containers of
// its stacks. Changing is root only; reading is for every administrator.
const (
	ContainerMetricsSetCommand      = "container.metrics.set"
	ContainerMetricsSettingsCommand = "container.metrics.settings"
)

// ContainerMetricsSetArgs are the arguments of ContainerMetricsSetCommand. HourSeconds is how long the hourly values
// are kept, in whole seconds from 7 days to 1825 days. A shorter retention deletes the surplus at the next hourly
// pruning, and the readings of single minutes are always kept for 48 hours.
type ContainerMetricsSetArgs struct {
	HourSeconds int64 `json:"hour_seconds"`
}

// ContainerMetricsSettings answers both commands with the value that applies now.
type ContainerMetricsSettings struct {
	HourSeconds int64 `json:"hour_seconds"`
}
