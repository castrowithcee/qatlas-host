package control

import (
	"time"

	"github.com/castrowithcee/qatlas-host/internal/resourcecheck"
)

// ObserveInfo is a running observation time: the update run and commit, when the time began and ends, and the
// step the update took (the image version variable and its versions before and after). A field the service
// does not know is left out; FromVersion is derived from the update's run log and is empty when that is gone.
type ObserveInfo struct {
	Run         string    `json:"run,omitempty"`
	Commit      string    `json:"commit"`
	Since       time.Time `json:"since,omitzero"`
	Until       time.Time `json:"until"`
	Variable    string    `json:"variable,omitempty"`
	FromVersion string    `json:"from_version,omitempty"`
	ToVersion   string    `json:"to_version,omitempty"`
}

// RepairInfo is the state of the automatic repair: the attempts made of Max, when the last was made and the
// next is due (zero when none is due), and since when the repair is halted after Max failed attempts.
type RepairInfo struct {
	Attempts int       `json:"attempts"`
	Max      int       `json:"max"`
	Last     time.Time `json:"last,omitzero"`
	Next     time.Time `json:"next,omitzero"`
	Halted   *HoldInfo `json:"halted,omitempty"`
}

// FailureInfo is a failure of a stack's containers: exited, unhealthy, restart-loop or missing, the container
// (the service for a missing one) and since when.
type FailureInfo struct {
	Kind      string    `json:"kind"`
	Container string    `json:"container,omitempty"`
	Since     time.Time `json:"since"`
	// Cause is oom for a container killed for lack of memory, or the kind of the resource at its limit (pids,
	// memory, memory-high, cpu, disk, inodes), empty otherwise. Finding is what Docker said about
	// the container when it failed, nil when it was not read.
	Cause   string          `json:"cause,omitempty"`
	Finding *FailureFinding `json:"finding,omitempty"`
}

// FailureFinding is the state of a failed container, the last results of its healthcheck, oldest first, and its
// last log lines. The secrets of the stack are replaced in the text.
type FailureFinding struct {
	State     string         `json:"state"`
	Health    string         `json:"health,omitempty"`
	ExitCode  int            `json:"exit_code"`
	OOMKilled bool           `json:"oom_killed"`
	Restarts  int            `json:"restarts"`
	Probes    []FailureProbe `json:"healthchecks,omitempty"`
	Lines     []string       `json:"log_lines,omitempty"`
	// Resources is the check of the resources of the container, nil when none was made.
	Resources *resourcecheck.Check `json:"resources,omitempty"`
}

// FailureProbe is one result of a healthcheck.
type FailureProbe struct {
	ExitCode int    `json:"exit_code"`
	Output   string `json:"output,omitempty"`
}

// HoldInfo says since when an operator mark is set.
type HoldInfo struct {
	Since time.Time `json:"since"`
}

// PauseInfo says since when a stack is paused, after which run and why.
type PauseInfo struct {
	Since  time.Time `json:"since"`
	Run    string    `json:"run"`
	Reason string    `json:"reason,omitempty"`
}

// FingerprintInfo is the fingerprint of the image a service of a stack runs. RepoDigest and ImageID are empty when the
// engine has none: the image has no repository digest, or it could not be read. Clients only show the values.
type FingerprintInfo struct {
	Service    string `json:"service"`
	Image      string `json:"image,omitempty"`
	RepoDigest string `json:"repo_digest,omitempty"`
	ImageID    string `json:"image_id,omitempty"`
}
