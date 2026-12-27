package service

import (
	"context"
	"encoding/json"
	"io/fs"
	"math"
	"os"
	"slices"
	"syscall"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/containermetrics"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/stacksize"
)

const (
	// movePeriod is how far back the load of a stack counts, as for the description of the host.
	movePeriod = 30 * 24 * time.Hour
	// stackFolders is where the import of a handover puts the folder of a stack.
	stackFolders = "/srv"
)

// dataRootEngine is what the preview asks the container engine of the size measurement.
type dataRootEngine interface {
	DataRoot(ctx context.Context) (string, error)
}

// movePreview answers station.move.preview. It reads the stacks, their stored sizes and load and the host, and
// changes nothing. history and sizes may be nil: what they would tell is unknown then.
type movePreview struct {
	moves   *moveCheck
	sizes   *stacksize.Service
	history *containermetrics.Store
	now     func() time.Time
	// fsys, free and device read the host; tests replace them.
	fsys   fs.FS
	free   func(path string) (uint64, error)
	device func(path string) (uint64, bool)
}

func newMovePreview(moves *moveCheck, sizes *stacksize.Service, now func() time.Time) *movePreview {
	if now == nil {
		now = time.Now
	}
	return &movePreview{moves: moves, sizes: sizes, now: now, fsys: os.DirFS("/"), free: stacksize.FreeBytes, device: deviceOf}
}

func deviceOf(path string) (uint64, bool) {
	var st syscall.Stat_t
	if syscall.Stat(path, &st) != nil {
		return 0, false
	}
	return uint64(st.Dev), true
}

func (m *movePreview) handle(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.StationMovePreviewArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if a.Engine != m.moves.engine {
		return nil, control.NewError(control.CodeNotFound, "no such engine")
	}
	res := control.StationMovePreview{Engine: a.Engine}
	if a.Stack == "" {
		res.Host = m.host(ctx)
		return res, nil
	}
	if !control.ValidStationStackName(a.Stack) {
		return nil, control.NewError(control.CodeInvalid, "the stack name is not valid")
	}
	stack, err := m.stack(ctx, a.Stack)
	res.Stack = stack
	return res, err
}

func (m *movePreview) stack(ctx context.Context, name string) (*control.StationMoveStack, error) {
	check, err := m.moves.check(ctx, name, false)
	if err != nil {
		return nil, err
	}
	out := &control.StationMoveStack{Name: name}
	for _, b := range check.Blocks {
		// A block with a condition stops only the import into a source that exists, which a move does not do.
		if b.Condition == "" {
			out.Blocks = addCode(out.Blocks, b.Code)
		} else {
			out.Warnings = addCode(out.Warnings, b.Code)
		}
	}
	for _, w := range check.Warnings {
		out.Warnings = addCode(out.Warnings, w.Code)
	}
	for _, u := range check.NotChecked {
		if len(out.Unchecked) < control.MaxStationMoveCodes {
			out.Unchecked = append(out.Unchecked, control.StationMoveUnchecked{What: u.What, Blocker: u.Blocker})
		}
	}
	if err := m.published(name, out); err != nil {
		return nil, err
	}
	out.Load, out.Size = m.load(ctx, name), m.size(name)
	return out, nil
}

func addCode(codes []string, code string) []string {
	if len(codes) >= control.MaxStationMoveCodes || slices.Contains(codes, code) {
		return codes
	}
	return append(codes, code)
}

// published adds the ports of the host the compose files of the stack publish.
func (m *movePreview) published(name string, out *control.StationMoveStack) error {
	owned, _, err := m.moves.eng.ownedStacks()
	if err != nil {
		return err
	}
	for _, o := range owned {
		if o.st.Name != name {
			continue
		}
		bindings, complete := stacks.HostBindings(o.st)
		out.PortsComplete = complete
		for _, b := range bindings {
			p := control.StationMovePort{Protocol: b.Protocol, From: b.From, To: b.To, Loopback: b.Loopback()}
			switch {
			case b.Profiled || slices.Contains(out.Ports, p):
			case len(out.Ports) == control.MaxStationMovePorts:
				out.PortsComplete = false
			default:
				out.Ports = append(out.Ports, p)
			}
		}
	}
	return nil
}

// load is the highest load of the stack in the kept history, nil without one.
func (m *movePreview) load(ctx context.Context, name string) *control.StationMoveLoad {
	if m.history == nil {
		return nil
	}
	now := m.now()
	_, total, err := m.history.ReadStack(ctx, name, now.Add(-movePeriod), now)
	if err != nil || total.Oldest.IsZero() {
		return nil
	}
	return &control.StationMoveLoad{MemoryBytes: uint64(max(total.Memory.Max, 0)), CPUCores: max(total.CPU.Max, 0) / 100,
		Days: max(1, int(math.Ceil(now.Sub(total.Oldest).Hours()/24))), UpperBound: total.Hourly}
}

// size is the stored measurement of the stack, nil without one that has the data and the volumes.
func (m *movePreview) size(name string) *control.StationMoveSize {
	if m.sizes == nil {
		return nil
	}
	list, err := m.sizes.Get(name)
	if err != nil || len(list) != 1 {
		return nil
	}
	s := list[0]
	if slices.Contains(s.Missing, control.SizeMissingData) || slices.Contains(s.Missing, control.SizeMissingVolumes) {
		return nil
	}
	out := &control.StationMoveSize{Measured: s.Measured, AtLeast: slices.Contains(s.Missing, control.SizeMissingImages)}
	if s.Data != nil {
		out.DataBytes, out.AtLeast = s.Data.Bytes, out.AtLeast || s.Data.AtLeast
	}
	for _, v := range s.Volumes {
		out.VolumeBytes, out.AtLeast = out.VolumeBytes+v.Bytes, out.AtLeast || v.AtLeast
	}
	for _, i := range s.Images {
		out.ImageBytes, out.AtLeast = out.ImageBytes+i.Bytes, out.AtLeast || i.AtLeast
	}
	return out
}

// host is what this host can take.
func (m *movePreview) host(ctx context.Context) *control.StationMoveHost {
	out := &control.StationMoveHost{}
	if free, err := m.free(stackFolders); err == nil {
		out.FolderFreeBytes = &free
	}
	if m.sizes != nil && m.sizes.Measurer != nil {
		if engine, ok := m.sizes.Measurer.Engine.(dataRootEngine); ok {
			ctx, cancel := context.WithTimeout(ctx, imageLimit)
			defer cancel()
			if root, err := engine.DataRoot(ctx); err == nil {
				if free, err := m.free(root); err == nil {
					out.DataFreeBytes = &free
				}
				a, okA := m.device(stackFolders)
				b, okB := m.device(root)
				out.SameDisk = okA && okB && a == b
			}
		}
	}
	listening := firewall.Listening(m.fsys)
	out.PortsComplete = len(listening) > 0
	for _, l := range listening {
		p := control.StationMovePort{Protocol: l.Protocol, From: l.Port, To: l.Port}
		switch {
		case l.Port < 1 || slices.Contains(out.Ports, p):
		case len(out.Ports) == control.MaxStationMovePorts:
			out.PortsComplete = false
		default:
			out.Ports = append(out.Ports, p)
		}
	}
	return out
}

// addMovePreview opens the question of movePreview to the control stations of the role propose.
func (s *stationService) addMovePreview(m *movePreview) {
	s.preview = m
	s.commands[control.StationMovePreviewCommand] = stationCommand{[]string{control.StationRolePropose}, inStack(reading(m.handle), stackField)}
}
