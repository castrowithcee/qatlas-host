// Package resourcecheck is the answer of the resource check of a failed container: which resource was at its
// limit and what could not be checked. Engine state, notifications, protocol and terminal interface share it.
package resourcecheck

import (
	"errors"
	"fmt"
	"slices"
)

// The kinds of a Bottleneck. The most telling one is also the cause word of the failure, see Check.Cause.
const (
	Pids       = "pids"        // the process limit; Hits are the processes that could not start
	Memory     = "memory"      // the memory limit; Hits are the times the memory ran out
	MemoryHigh = "memory-high" // the soft memory limit; Hits are the times it slowed the container down
	CPU        = "cpu"         // the CPU limit; Used of Limit periods had to wait, Hits are the seconds waited
	Disk       = "disk"        // a file system is full, in bytes
	Inodes     = "inodes"      // a file system has no inodes left
)

// byWeight are the kinds from the one that most likely ended a container to the least likely.
var byWeight = []string{Pids, Memory, Disk, Inodes, MemoryHigh, CPU}

// The places of a file system.
const (
	PlaceStack  = "stack"  // of the stack folder
	PlaceDocker = "docker" // of the Docker data
)

// Why the limits of a container were not checked.
const (
	SkippedCgroupV1   = "cgroup-v1"   // the host uses cgroup v1, whose counters qhost does not read
	SkippedNotRunning = "not-running" // a container that does not run has no counters any more
	SkippedUnreadable = "unreadable"
)

// Check is what the resources of a container looked like when it failed. Skipped says why its own limits were
// not checked, empty when they were; the file systems are checked either way. The JSON names are stable.
type Check struct {
	Bottlenecks []Bottleneck `json:"bottlenecks,omitempty"`
	Skipped     string       `json:"skipped,omitempty"`
}

// Bottleneck is one resource at its limit. The counters of a container run since its start. A Limit of 0 means
// none is known.
type Bottleneck struct {
	Kind  string `json:"kind"`
	Place string `json:"place,omitempty"`
	Used  int64  `json:"used"`
	Limit int64  `json:"limit,omitempty"`
	Hits  int64  `json:"hits,omitempty"`
}

// Clone returns a check that shares no memory with c.
func (c *Check) Clone() *Check {
	if c == nil {
		return nil
	}
	return &Check{Bottlenecks: slices.Clone(c.Bottlenecks), Skipped: c.Skipped}
}

// Validate refuses a check this package cannot have made.
func (c *Check) Validate() error {
	if c == nil {
		return nil
	}
	if len(c.Bottlenecks) > len(byWeight)+2 || !slices.Contains([]string{"", SkippedCgroupV1, SkippedNotRunning, SkippedUnreadable}, c.Skipped) {
		return errors.New("invalid resource check")
	}
	for _, b := range c.Bottlenecks {
		if !slices.Contains(byWeight, b.Kind) || !slices.Contains([]string{"", PlaceStack, PlaceDocker}, b.Place) ||
			b.Used < 0 || b.Limit < 0 || b.Hits < 0 {
			return errors.New("invalid bottleneck")
		}
	}
	return nil
}

// Cause is the kind of the bottleneck that most likely made the container fail, empty without one.
func (c *Check) Cause() string {
	if c == nil {
		return ""
	}
	for _, k := range byWeight {
		if slices.ContainsFunc(c.Bottlenecks, func(b Bottleneck) bool { return b.Kind == k }) {
			return k
		}
	}
	return ""
}

// Note is the cause in a few English words, empty for a word that is no kind.
func Note(cause string) string {
	switch cause {
	case Pids:
		return "its process limit is reached"
	case Memory:
		return "it ran out of memory"
	case MemoryHigh:
		return "its soft memory limit slows it down"
	case CPU:
		return "its CPU limit slows it down"
	case Disk:
		return "a file system is full"
	case Inodes:
		return "a file system has no inodes left"
	}
	return ""
}

// Lines is the check as English text, one line per bottleneck and per thing that was not checked.
func (c *Check) Lines() []string {
	if c == nil {
		return nil
	}
	var out []string
	for _, b := range c.Bottlenecks {
		out = append(out, b.text())
	}
	switch c.Skipped {
	case "":
		if len(out) == 0 {
			out = append(out, "No resource of the container is at its limit.")
		}
	case SkippedCgroupV1:
		out = append(out, "Processes, memory and CPU are not checked: this host uses cgroup v1, and qhost reads only v2.")
	case SkippedNotRunning:
		out = append(out, "Processes, memory and CPU are not checked: the container does not run any more.")
	default:
		out = append(out, "Processes, memory and CPU are not checked: their counters cannot be read.")
	}
	return append(out, "Open files cannot be determined.")
}

func (b Bottleneck) text() string {
	switch b.Kind {
	case Pids:
		return fmt.Sprintf("Process limit: %d of %d in use, %d could not start since the container started.", b.Used, b.Limit, b.Hits)
	case Memory, MemoryHigh:
		use := Size(b.Used) + " in use"
		if b.Limit > 0 {
			use = Size(b.Used) + " of " + Size(b.Limit) + " in use"
		}
		if b.Kind == Memory {
			return fmt.Sprintf("Memory: %s, ran out %d times since the container started.", use, b.Hits)
		}
		return fmt.Sprintf("Memory: %s, slowed down %d times by the soft limit since the container started.", use, b.Hits)
	case CPU:
		return fmt.Sprintf("CPU limit: the container had to wait in %d%% of the time slices, %d s in total.", Percent(b.Used, b.Limit), b.Hits)
	case Disk:
		return fmt.Sprintf("Disk full: %s of %s free %s.", Size(b.Limit-b.Used), Size(b.Limit), b.where())
	}
	return fmt.Sprintf("Inodes used up: %d of %d free %s.", b.Limit-b.Used, b.Limit, b.where())
}

func (b Bottleneck) where() string {
	if b.Place == PlaceDocker {
		return "where Docker keeps its data"
	}
	return "in the stack folder"
}

// Percent is part of whole in percent, 0 without a whole.
func Percent(part, whole int64) int64 {
	if whole <= 0 {
		return 0
	}
	return int64(float64(part) / float64(whole) * 100)
}

// Size is n bytes in the largest binary unit that keeps a whole number in front.
func Size(n int64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}
	f, i := float64(n), 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}
