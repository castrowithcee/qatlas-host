package control

import (
	"cmp"
	"regexp"
	"slices"
	"time"
)

// StationMovePreviewCommand asks a deploy service what a preview of a move of stacks needs that no other question
// answers: with a stack what moving it away takes and blocks, without one what the host can take. It takes
// StationMovePreviewArgs and answers a StationMovePreview. Only a control station of StationRolePropose may ask it. It
// only reads, and its answer holds no path, value of an environment or secret.
const StationMovePreviewCommand = "station.move.preview"

// StationMovePreviewSince is the first release of a host that answers StationMovePreviewCommand.
const StationMovePreviewSince = "v0.12.0-rc.5"

// StationMovePreviewArgs name the engine whose deploy service answers, and the stack that would move away. Without a
// stack the answer tells what the host can take.
type StationMovePreviewArgs struct {
	Engine string `json:"engine"`
	Stack  string `json:"stack,omitempty"`
}

// StationMovePreview answers StationMovePreviewCommand with exactly one of Stack and Host.
type StationMovePreview struct {
	Engine string            `json:"engine"`
	Stack  *StationMoveStack `json:"stack,omitempty"`
	Host   *StationMoveHost  `json:"host,omitempty"`
}

// StationMoveStack is what moving one stack away takes and what stands against it. Blocks and Warnings are codes of
// StackMoveIssue, without their texts and items; Unchecked are the parts the check could not do. Load and Size are nil
// while the host does not know them.
type StationMoveStack struct {
	Name          string                 `json:"name"`
	Blocks        []string               `json:"blocks,omitempty"`
	Warnings      []string               `json:"warnings,omitempty"`
	Unchecked     []StationMoveUnchecked `json:"unchecked,omitempty"`
	Ports         []StationMovePort      `json:"ports,omitempty"`
	PortsComplete bool                   `json:"ports_complete"`
	Load          *StationMoveLoad       `json:"load,omitempty"`
	Size          *StationMoveSize       `json:"size,omitempty"`
}

// StationMoveUnchecked is a part of StackMoveUnchecked without its text. Blocker says that a block may hide in it.
type StationMoveUnchecked struct {
	What    string `json:"what"`
	Blocker bool   `json:"blocker,omitempty"`
}

// StationMovePort is a range of ports of the host, From equal to To for one port. Loopback says that only the host
// itself reaches them.
type StationMovePort struct {
	Protocol string `json:"protocol"`
	From     int    `json:"from"`
	To       int    `json:"to"`
	Loopback bool   `json:"loopback,omitempty"`
}

// StationMoveLoad is the highest load of the containers of a stack together over the last Days days. UpperBound says
// that hourly values are part of it, whose containers did not peak at the same moment.
type StationMoveLoad struct {
	MemoryBytes uint64  `json:"memory_bytes"`
	CPUCores    float64 `json:"cpu_cores"`
	Days        int     `json:"days"`
	UpperBound  bool    `json:"upper_bound,omitempty"`
}

// StationMoveSize is the space a stack uses: its data folder, its volumes and its images, as last measured. AtLeast
// says that a part was not measured in full, so the sizes are a lower bound.
type StationMoveSize struct {
	DataBytes   int64     `json:"data_bytes"`
	VolumeBytes int64     `json:"volume_bytes"`
	ImageBytes  int64     `json:"image_bytes"`
	Measured    time.Time `json:"measured"`
	AtLeast     bool      `json:"at_least,omitempty"`
}

// StationMoveHost is what a host can take: the free space where the folders of the stacks and the data of the engine
// lie, nil when it could not be read, and the ports in use. SameDisk says that both are one file system.
type StationMoveHost struct {
	FolderFreeBytes *uint64           `json:"folder_free_bytes,omitempty"`
	DataFreeBytes   *uint64           `json:"data_free_bytes,omitempty"`
	SameDisk        bool              `json:"same_disk,omitempty"`
	Ports           []StationMovePort `json:"ports,omitempty"`
	PortsComplete   bool              `json:"ports_complete"`
}

// The limits of one answer and the plausible bounds of its numbers.
const (
	MaxStationMoveCodes     = 32
	MaxStationMovePorts     = 2000
	maxStationMoveBytes     = 1 << 60
	maxStationMoveCores     = 1 << 16
	maxStationMoveDays      = 3660
	maxStationMovePortRange = 65535
)

var stationMoveCode = regexp.MustCompile(`^[a-z][a-z-]{0,63}$`)

// Checked returns r as the answer to args with nothing but values of the form they must have; false when it is none,
// is about something else or is larger than the limits. A value out of its bounds makes it none: a shortened answer
// could read as room that is not there.
func (r StationMovePreview) Checked(args StationMovePreviewArgs) (StationMovePreview, bool) {
	if r.Engine != args.Engine || (args.Stack == "") != (r.Stack == nil) || (args.Stack == "") != (r.Host != nil) {
		return StationMovePreview{}, false
	}
	if r.Host != nil {
		return r, r.Host.valid()
	}
	return r, r.Stack.Name == args.Stack && r.Stack.valid()
}

func (s *StationMoveStack) valid() bool {
	codes := slices.Concat(s.Blocks, s.Warnings)
	for _, u := range s.Unchecked {
		codes = append(codes, u.What)
	}
	if len(codes) > 3*MaxStationMoveCodes || slices.ContainsFunc(codes, func(c string) bool { return !stationMoveCode.MatchString(c) }) {
		return false
	}
	if l := s.Load; l != nil && !(l.MemoryBytes <= maxStationMoveBytes && l.CPUCores >= 0 && l.CPUCores <= maxStationMoveCores &&
		l.Days >= 1 && l.Days <= maxStationMoveDays) {
		return false
	}
	if z := s.Size; z != nil {
		for _, n := range []int64{z.DataBytes, z.VolumeBytes, z.ImageBytes} {
			if n < 0 || n > maxStationMoveBytes/4 {
				return false
			}
		}
		z.Measured = cmp.Or(plausibleStationTime(&z.Measured), &time.Time{}).UTC()
	}
	return validStationMovePorts(s.Ports)
}

func (h *StationMoveHost) valid() bool {
	for _, n := range []*uint64{h.FolderFreeBytes, h.DataFreeBytes} {
		if n != nil && *n > maxStationMoveBytes {
			return false
		}
	}
	return validStationMovePorts(h.Ports)
}

func validStationMovePorts(ports []StationMovePort) bool {
	return len(ports) <= MaxStationMovePorts && !slices.ContainsFunc(ports, func(p StationMovePort) bool {
		return (p.Protocol != "tcp" && p.Protocol != "udp") || p.From < 1 || p.From > p.To || p.To > maxStationMovePortRange
	})
}
