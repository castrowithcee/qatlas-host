package containermetrics

import (
	"fmt"
	"strconv"
	"strings"
)

// Format writes a value of a resource for a person: bytes as MiB or GiB, a number of processes, CPU in cores.
func Format(res Resource, v float64) string {
	switch res {
	case Memory:
		if v >= 1024*mib {
			return trim(v/(1024*mib)) + " GiB"
		}
		return fmt.Sprintf("%.0f MiB", v/mib)
	case CPU:
		return trim(v/100) + " cores"
	}
	return fmt.Sprintf("%.0f", v)
}

// trim writes a number with at most two decimals and no trailing zeros.
func trim(v float64) string { return strconv.FormatFloat(float64(int64(v*100+0.5))/100, 'f', -1, 64) }

// Compose is the line of the compose file that sets the suggested limit.
func (s Suggestion) Compose() string {
	switch s.Resource {
	case Memory:
		m := int64(s.Value / mib)
		if m%1024 == 0 {
			return fmt.Sprintf("mem_limit: %dg", m/1024)
		}
		return fmt.Sprintf("mem_limit: %dm", m)
	case CPU:
		return "cpus: " + trim(s.Value/100)
	}
	return fmt.Sprintf("pids_limit: %.0f", s.Value)
}

// Text is the suggestion as a sentence, with the reason when it is only a first estimate.
func (s Suggestion) Text() string {
	t := "set " + s.Compose() + " in the compose file"
	if s.Preliminary {
		t += " (preliminary: the history is shorter than 24 hours)"
	}
	return t
}

// Detail says what the container reached and, for processes, what the limit refused.
func (n Near) Detail() string {
	t := fmt.Sprintf("%s reached %s of its limit of %s (%.0f%%), last at %s UTC", n.Resource, Format(n.Resource, n.Peak),
		Format(n.Resource, n.Limit), n.Percent, n.Last.UTC().Format("2006-01-02 15:04"))
	if n.Hits > 0 {
		t += fmt.Sprintf("; the limit refused %d new processes", n.Hits)
	}
	return t
}

// MissingText names the resources a container has no limit for, as a list.
func MissingText(list []Suggestion) string {
	names := make([]string, len(list))
	for i, s := range list {
		names[i] = string(s.Resource)
	}
	return strings.Join(names, " and ")
}
