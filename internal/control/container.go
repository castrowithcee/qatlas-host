package control

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// The kinds of a container group. A group is own when its Compose project is a stack of the bound repository
// and was started from that stack's folder, foreign when it is another Compose project, single when its
// containers belong to no project.
const (
	ContainerKindOwn     = "own"
	ContainerKindForeign = "foreign"
	ContainerKindSingle  = "single"
)

// The states of a container or group, worst first: unhealthy, restarting, stopped, starting, running, ok. ok is
// a running container whose health check passes; running is one without a health check. A group is ok only
// when all its containers are. finished is a one-shot container that ended with exit code 0 as planned; it does not
// count for its group, which is finished only when all its containers are.
const (
	ContainerUnhealthy  = "unhealthy"
	ContainerRestarting = "restarting"
	ContainerStopped    = "stopped"
	ContainerStarting   = "starting"
	ContainerRunning    = "running"
	ContainerOK         = "ok"
	ContainerFinished   = "finished"
)

// ContainerListTimeout is how long a client should wait for ContainerListCommand with metrics.
const ContainerListTimeout = 2 * time.Minute

// ContainerListArgs are the arguments of ContainerListCommand. Metrics adds CPU and memory readings, which
// take about two seconds per running container.
type ContainerListArgs struct {
	Metrics bool `json:"metrics,omitempty"`
}

// QhostRestartsDays is the time over which QhostRestarts counts.
const QhostRestartsDays = 7

// CountText shows a count that may be unknown.
func CountText(n *int) string {
	if n == nil {
		return "-"
	}
	return strconv.Itoa(*n)
}

// ContainerListResult answers ContainerListCommand: own groups first, then foreign ones, then single
// containers, each by name. MetricsIncomplete is set when metrics were asked for and a running container has
// none, because its reading failed or the time for the readings ran out.
type ContainerListResult struct {
	Groups            []ContainerGroup `json:"groups"`
	MetricsIncomplete bool             `json:"metrics_incomplete,omitempty"`
}

// ContainerGroup is one stack, Compose project or single container. Conflict marks a foreign project that has
// the name of a stack of this host but was started from another folder. State is the worst state of its
// containers; UptimeSeconds is the shortest one among running containers; Restarts and QhostRestarts are sums. WorkingDir,
// ConfigFiles and EnvFiles come from the Compose labels of a foreign project, as absolute paths. Metrics sums
// the readings of the containers that have one. Engine is the container engine the group runs in, named as in
// SourceConflict.Engine; the deploy service sets it from its own configuration. ReadOnly is set only by a
// client, for a group of an engine that has no deploy service: the client read it as root and no command acts on it.
type ContainerGroup struct {
	Kind          string             `json:"kind"`
	Engine        string             `json:"engine"`
	ReadOnly      bool               `json:"read_only,omitempty"`
	Name          string             `json:"name"`
	Conflict      bool               `json:"conflict,omitempty"`
	State         string             `json:"state"`
	UptimeSeconds int64              `json:"uptime_seconds"`
	Restarts      int                `json:"restarts"`
	QhostRestarts *int               `json:"qhost_restarts,omitempty"`
	WorkingDir    string             `json:"working_dir,omitempty"`
	ConfigFiles   []string           `json:"config_files,omitempty"`
	EnvFiles      []string           `json:"env_files,omitempty"`
	Metrics       *ContainerMetrics  `json:"metrics,omitempty"`
	Containers    []ContainerSummary `json:"containers"`
}

// ContainerSummary is one container in a group. EngineState is the word of the container engine, such as
// running or exited; Health is empty without a health check. Restarts is the count of the container engine, which
// counts only its restart policy and begins at 0 with a recreate. QhostRestarts are the restarts qhost made in the
// last QhostRestartsDays days to repair a failure; nil when they are not known.
type ContainerSummary struct {
	Name          string            `json:"name"`
	Image         string            `json:"image"`
	State         string            `json:"state"`
	EngineState   string            `json:"engine_state"`
	Health        string            `json:"health,omitempty"`
	UptimeSeconds int64             `json:"uptime_seconds"`
	Restarts      int               `json:"restarts"`
	QhostRestarts *int              `json:"qhost_restarts,omitempty"`
	Metrics       *ContainerMetrics `json:"metrics,omitempty"`
}

// ContainerMetrics is one reading. CPUPercent is 100 per fully used CPU; MemoryLimit is zero in a group's sum.
type ContainerMetrics struct {
	CPUPercent  float64 `json:"cpu_percent"`
	MemoryUsed  uint64  `json:"memory_used"`
	MemoryLimit uint64  `json:"memory_limit,omitempty"`
}

// ContainerGetArgs names a container by name or ID.
type ContainerGetArgs struct {
	Name string `json:"name"`
	// Reveal asks for the health check command and output as the container holds them, for every kind of
	// container. Only the TUI sets it; it is not part of the tool schema, so MCP refuses it.
	Reveal bool `json:"reveal,omitempty"`
}

// ContainerDetail answers ContainerGetCommand. HealthCheck is nil without a health check. Project, Kind and Conflict classify the container like its
// group in ContainerListResult. EnvNames are the names of the environment variables; their values never
// leave the service. WorkingDir, ConfigFiles and EnvFiles come from the Compose labels of a container of a
// foreign project, as in ContainerGroup. Engine is the container engine the container runs in, as in
// ContainerGroup.
type ContainerDetail struct {
	ContainerSummary
	ID       string             `json:"id"`
	Engine   string             `json:"engine"`
	Kind     string             `json:"kind"`
	Project  string             `json:"project,omitempty"`
	Conflict bool               `json:"conflict,omitempty"`
	Ports    []ContainerPort    `json:"ports"`
	Mounts   []ContainerMount   `json:"mounts"`
	Networks []ContainerNetwork `json:"networks"`
	Labels   map[string]string  `json:"labels"`
	EnvNames []string           `json:"env_names"`

	HealthCheck *ContainerHealthCheck `json:"health_check,omitempty"`

	WorkingDir  string   `json:"working_dir,omitempty"`
	ConfigFiles []string `json:"config_files,omitempty"`
	EnvFiles    []string `json:"env_files,omitempty"`

	// Traefik is set for a running container of a Traefik image whose command the service could read.
	Traefik *TraefikCommand `json:"traefik,omitempty"`
}

// TraefikCommand is how a container starts Traefik. Args are its arguments as name=value, or only the name where the
// value may hold a secret or says nothing about routes. Other says that it does not start Traefik in a way the service
// knows.
type TraefikCommand struct {
	Args  []string `json:"args,omitempty"`
	Other bool     `json:"other,omitempty"`
}

// IsTraefikImage says the image reference is the official image of Traefik.
func IsTraefikImage(ref string) bool {
	ref, _, _ = strings.Cut(ref, "@")
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		ref = ref[:i]
	}
	return slices.Contains([]string{"traefik", "library/traefik", "docker.io/traefik", "docker.io/library/traefik",
		"traefik/traefik", "docker.io/traefik/traefik", "ghcr.io/traefik/traefik"}, ref)
}

// ContainerPort is a port of a container; PublicPort and HostIP are zero or empty if it is not published.
type ContainerPort struct {
	PrivatePort int    `json:"private_port"`
	PublicPort  int    `json:"public_port,omitempty"`
	Protocol    string `json:"protocol"`
	HostIP      string `json:"host_ip,omitempty"`
}

// ContainerMount is a mount of a container; Type is volume, bind, tmpfs or another type of the engine.
type ContainerMount struct {
	Type        string `json:"type"`
	Name        string `json:"name,omitempty"`
	Source      string `json:"source,omitempty"`
	Destination string `json:"destination"`
	ReadOnly    bool   `json:"read_only,omitempty"`
}

// ContainerNetwork is a network a container is attached to.
type ContainerNetwork struct {
	Name      string `json:"name"`
	IPAddress string `json:"ip_address,omitempty"`
}

// ContainerHealthCheck is the health check of a container. Test and the Output of the results are fixed text
// of the container and can hold secrets, so the service masks them (own stacks) or leaves them out (foreign
// and single containers) unless ContainerGetArgs.Reveal is set. Durations are in seconds, zero meaning the
// engine's default. Results are the latest, oldest first.
type ContainerHealthCheck struct {
	Test            []string                `json:"test,omitempty"`
	IntervalSecs    int64                   `json:"interval_seconds,omitempty"`
	TimeoutSecs     int64                   `json:"timeout_seconds,omitempty"`
	StartPeriodSecs int64                   `json:"start_period_seconds,omitempty"`
	Retries         int                     `json:"retries,omitempty"`
	FailingStreak   int                     `json:"failing_streak"`
	Results         []ContainerHealthResult `json:"results"`
}

// ContainerHealthResult is one run of a health check. Output is empty when the service leaves it out;
// Truncated says the engine's text was cut.
type ContainerHealthResult struct {
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	ExitCode  int       `json:"exit_code"`
	Output    string    `json:"output,omitempty"`
	Truncated bool      `json:"truncated,omitempty"`
}
