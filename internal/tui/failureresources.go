package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/resourcecheck"
)

const (
	textCausePids        kittui.TextID = "cause.pids"
	textCauseMemory      kittui.TextID = "cause.memory"
	textCauseMemoryHigh  kittui.TextID = "cause.memoryhigh"
	textCauseCPU         kittui.TextID = "cause.cpu"
	textCauseDisk        kittui.TextID = "cause.disk"
	textCauseInodes      kittui.TextID = "cause.inodes"
	textBnPids           kittui.TextID = "failresource.pids"
	textBnMemory         kittui.TextID = "failresource.memory"
	textBnMemoryNoLimit  kittui.TextID = "failresource.memorynolimit"
	textBnMemoryHigh     kittui.TextID = "failresource.memoryhigh"
	textBnCPU            kittui.TextID = "failresource.cpu"
	textBnDiskStack      kittui.TextID = "failresource.diskstack"
	textBnDiskDocker     kittui.TextID = "failresource.diskdocker"
	textBnInodesStack    kittui.TextID = "failresource.inodesstack"
	textBnInodesDocker   kittui.TextID = "failresource.inodesdocker"
	textBnNone           kittui.TextID = "failresource.none"
	textBnSkippedV1      kittui.TextID = "failresource.skippedv1"
	textBnSkippedStopped kittui.TextID = "failresource.skippedstopped"
	textBnSkippedUnread  kittui.TextID = "failresource.skippedunread"
	textBnOpenFiles      kittui.TextID = "failresource.openfiles"
)

// causeTexts are the causes of a failure that name a resource at its limit.
var causeTexts = map[string]kittui.TextID{
	resourcecheck.Pids: textCausePids, resourcecheck.Memory: textCauseMemory, resourcecheck.MemoryHigh: textCauseMemoryHigh,
	resourcecheck.CPU: textCauseCPU, resourcecheck.Disk: textCauseDisk, resourcecheck.Inodes: textCauseInodes,
}

func failureResourcesEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textCausePids:        "process limit reached",
		textCauseMemory:      "ran out of memory",
		textCauseMemoryHigh:  "slowed down by its soft memory limit",
		textCauseCPU:         "slowed down by its CPU limit",
		textCauseDisk:        "file system full",
		textCauseInodes:      "no inodes left",
		textBnPids:           "Processes: %d of %d in use, %d could not start",
		textBnMemory:         "Memory: %s of %s in use, ran out %d times",
		textBnMemoryNoLimit:  "Memory: %s in use, ran out %d times",
		textBnMemoryHigh:     "Memory: %s in use, slowed down %d times by the soft limit",
		textBnCPU:            "CPU limit: had to wait in %d%% of the time slices, %d s in total",
		textBnDiskStack:      "Stack folder: %s of %s free",
		textBnDiskDocker:     "Docker data: %s of %s free",
		textBnInodesStack:    "Stack folder: %d of %d inodes free",
		textBnInodesDocker:   "Docker data: %d of %d inodes free",
		textBnNone:           "No resource at its limit. Open files cannot be determined",
		textBnSkippedV1:      "Processes, memory and CPU not checked: the host uses cgroup v1, Qatlas Host reads only v2",
		textBnSkippedStopped: "Processes, memory and CPU not checked: the container does not run any more",
		textBnSkippedUnread:  "Processes, memory and CPU not checked: their counters cannot be read",
		textBnOpenFiles:      "Open files cannot be determined",
	}
}

func failureResourcesGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textCausePids:        "Prozessgrenze erreicht",
		textCauseMemory:      "Speicher ausgegangen",
		textCauseMemoryHigh:  "durch die weiche Speichergrenze gebremst",
		textCauseCPU:         "durch das CPU-Limit gebremst",
		textCauseDisk:        "Dateisystem voll",
		textCauseInodes:      "keine Inodes mehr frei",
		textBnPids:           "Prozesse: %d von %d belegt, %d konnten nicht starten",
		textBnMemory:         "Speicher: %s von %s belegt, %d-mal ausgegangen",
		textBnMemoryNoLimit:  "Speicher: %s belegt, %d-mal ausgegangen",
		textBnMemoryHigh:     "Speicher: %s belegt, %d-mal durch die weiche Grenze gebremst",
		textBnCPU:            "CPU-Limit: in %d%% der Zeitabschnitte gewartet, insgesamt %d s",
		textBnDiskStack:      "Stack-Ordner: %s von %s frei",
		textBnDiskDocker:     "Docker-Daten: %s von %s frei",
		textBnInodesStack:    "Stack-Ordner: %d von %d Inodes frei",
		textBnInodesDocker:   "Docker-Daten: %d von %d Inodes frei",
		textBnNone:           "Keine Ressource an ihrer Grenze. Offene Dateien sind nicht ermittelbar",
		textBnSkippedV1:      "Prozesse, Speicher und CPU nicht geprüft: Der Host nutzt cgroup v1, Qatlas Host liest nur v2",
		textBnSkippedStopped: "Prozesse, Speicher und CPU nicht geprüft: Der Container läuft nicht mehr",
		textBnSkippedUnread:  "Prozesse, Speicher und CPU nicht geprüft: Ihre Zähler sind nicht lesbar",
		textBnOpenFiles:      "Offene Dateien sind nicht ermittelbar",
	}
}

// resourceTexts is the resource check of a failed container, one text per line; nil when none was made.
func (m *Model) resourceTexts(c *resourcecheck.Check) []string {
	if c == nil {
		return nil
	}
	t := m.text
	var out []string
	for _, b := range c.Bottlenecks {
		out = append(out, m.bottleneckText(b))
	}
	switch c.Skipped {
	case "":
		if len(out) == 0 {
			return []string{t.Lookup(textBnNone)}
		}
	case resourcecheck.SkippedCgroupV1:
		out = append(out, t.Lookup(textBnSkippedV1))
	case resourcecheck.SkippedNotRunning:
		out = append(out, t.Lookup(textBnSkippedStopped))
	default:
		out = append(out, t.Lookup(textBnSkippedUnread))
	}
	return append(out, t.Lookup(textBnOpenFiles))
}

func (m *Model) bottleneckText(b resourcecheck.Bottleneck) string {
	t, size := m.text, resourcecheck.Size
	docker := b.Place == resourcecheck.PlaceDocker
	switch b.Kind {
	case resourcecheck.Pids:
		return t.Lookup(textBnPids, b.Used, b.Limit, b.Hits)
	case resourcecheck.Memory:
		if b.Limit == 0 {
			return t.Lookup(textBnMemoryNoLimit, size(b.Used), b.Hits)
		}
		return t.Lookup(textBnMemory, size(b.Used), size(b.Limit), b.Hits)
	case resourcecheck.MemoryHigh:
		return t.Lookup(textBnMemoryHigh, size(b.Used), b.Hits)
	case resourcecheck.CPU:
		return t.Lookup(textBnCPU, resourcecheck.Percent(b.Used, b.Limit), b.Hits)
	case resourcecheck.Disk:
		if docker {
			return t.Lookup(textBnDiskDocker, size(b.Limit-b.Used), size(b.Limit))
		}
		return t.Lookup(textBnDiskStack, size(b.Limit-b.Used), size(b.Limit))
	}
	if docker {
		return t.Lookup(textBnInodesDocker, b.Limit-b.Used, b.Limit)
	}
	return t.Lookup(textBnInodesStack, b.Limit-b.Used, b.Limit)
}
