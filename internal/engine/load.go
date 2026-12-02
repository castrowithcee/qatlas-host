package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The load of a calm host, see procBusy. The pressure values are the share of the last ten seconds in which at
// least one task waited for the resource: a migration or a start that still works keeps CPU and I/O well above
// a fifth, and any stall for memory means the host reclaims memory and the next start risks running out of it.
// Without pressure values a load of one runnable task per CPU and a tenth of the memory available are the
// fallback.
const (
	calmCPUPressure    = 20.0
	calmIOPressure     = 20.0
	calmMemoryPressure = 10.0
	calmLoadPerCPU     = 1.0
	calmMemAvailable   = 10.0 // percent of the total
)

// procBusy returns the Busy of a Gap that reads the load below root, the folder of the proc file system: the
// pressure values (pressure/cpu, io and memory), or without them loadavg with the CPUs of stat and meminfo.
// A host that offers neither counts as calm.
func procBusy(root string) func() string {
	return func() string {
		if busy, ok := pressureBusy(root); ok {
			return busy
		}
		return loadBusy(root)
	}
}

// pressureBusy is false when a pressure file is missing or malformed, as on a kernel without pressure values.
func pressureBusy(root string) (string, bool) {
	var parts []string
	for _, r := range []struct {
		name string
		calm float64
	}{{"cpu", calmCPUPressure}, {"io", calmIOPressure}, {"memory", calmMemoryPressure}} {
		v, ok := someAvg10(filepath.Join(root, "pressure", r.name))
		if !ok {
			return "", false
		}
		if v > r.calm {
			parts = append(parts, fmt.Sprintf("%s pressure %.0f%%", r.name, v))
		}
	}
	return strings.Join(parts, ", "), true
}

// someAvg10 reads avg10 of the line "some avg10=… avg60=… avg300=… total=…".
func someAvg10(path string) (float64, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || f[0] != "some" {
			continue
		}
		s, ok := strings.CutPrefix(f[1], "avg10=")
		v, err := strconv.ParseFloat(s, 64)
		return v, ok && err == nil && v >= 0
	}
	return 0, false
}

// loadBusy judges the load average of the last minute per CPU and the available memory; a value that cannot be
// read is left out.
func loadBusy(root string) string {
	var parts []string
	if b, err := os.ReadFile(filepath.Join(root, "loadavg")); err == nil {
		f := strings.Fields(string(b))
		cpus := cpuCount(root)
		if len(f) > 0 && cpus > 0 {
			if v, err := strconv.ParseFloat(f[0], 64); err == nil && v > calmLoadPerCPU*float64(cpus) {
				parts = append(parts, fmt.Sprintf("load %.2f on %d CPUs", v, cpus))
			}
		}
	}
	if total, avail, ok := memInfo(root); ok && total > 0 {
		if p := float64(avail) * 100 / float64(total); p < calmMemAvailable {
			parts = append(parts, fmt.Sprintf("memory available %.0f%%", p))
		}
	}
	return strings.Join(parts, ", ")
}

// cpuCount counts the lines cpu0, cpu1, … of stat; zero when it cannot be read.
func cpuCount(root string) int {
	b, err := os.ReadFile(filepath.Join(root, "stat"))
	if err != nil {
		return 0
	}
	n := 0
	for _, line := range strings.Split(string(b), "\n") {
		name, _, _ := strings.Cut(line, " ")
		if id, ok := strings.CutPrefix(name, "cpu"); ok && id != "" {
			if _, err := strconv.Atoi(id); err == nil {
				n++
			}
		}
	}
	return n
}

// memInfo reads MemTotal and MemAvailable of meminfo, in kB.
func memInfo(root string) (total, avail uint64, ok bool) {
	b, err := os.ReadFile(filepath.Join(root, "meminfo"))
	if err != nil {
		return 0, 0, false
	}
	var seen int
	for _, line := range strings.Split(string(b), "\n") {
		key, rest, found := strings.Cut(line, ":")
		f := strings.Fields(rest)
		if !found || len(f) == 0 {
			continue
		}
		v, err := strconv.ParseUint(f[0], 10, 64)
		if err != nil {
			continue
		}
		switch key {
		case "MemTotal":
			total, seen = v, seen|1
		case "MemAvailable":
			avail, seen = v, seen|2
		}
	}
	return total, avail, seen == 3
}
