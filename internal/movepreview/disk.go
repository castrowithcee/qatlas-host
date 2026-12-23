package movepreview

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/loadrules"
)

const diskBasis = "the data folders, volumes and images as the source last measured them; images that share layers count more than once"

// disk compares the space of the stacks of each target engine with the free space there.
// shortcut: engines that share a disk are compared one by one; add them up once a host tells its mounts.
func (r *Report) disk(stacks []control.ControlMoveStackView, t Target) {
	var unmeasured, partial []string
	for _, s := range stacks {
		switch {
		case s.Data == nil || s.Data.Size == nil:
			unmeasured = append(unmeasured, s.Stack)
		case s.Data.Size.AtLeast:
			partial = append(partial, s.Stack)
		}
	}
	if len(unmeasured) > 0 {
		r.add(control.MoveInfo, "disk-unknown", "disk", "the source has no measurement of these stacks",
			"The space needed is unknown for %s.", strings.Join(unmeasured, ", "))
	}
	if len(partial) > 0 {
		r.add(control.MoveInfo, "disk-partial", "disk", "the source could not measure these stacks in full",
			"%s may need more space than measured.", strings.Join(partial, ", "))
	}
	whole := len(unmeasured) == 0 && len(partial) == 0
	for _, engine := range targetEngines(stacks) {
		var folder, data float64
		for _, s := range stacks {
			if s.TargetEngine == engine && s.Data != nil && s.Data.Size != nil {
				z := s.Data.Size
				folder, data = folder+float64(z.DataBytes), data+float64(z.VolumeBytes)+float64(z.ImageBytes)
			}
		}
		r.space(engine, folder, data, t.Engines[engine], whole)
	}
}

func (r *Report) space(engine string, folder, data float64, host *control.StationMoveHost, whole bool) {
	if host == nil {
		return // the engine has its own finding
	}
	places := []struct {
		name string
		need float64
		free *uint64
	}{{"the stack folders", folder, host.FolderFreeBytes}, {"the data of the engine " + engine, data, host.DataFreeBytes}}
	if host.SameDisk {
		places = slices.Delete(places, 1, 2)
		places[0].name, places[0].need = "the stacks of the engine "+engine, folder+data
	}
	for _, p := range places {
		if p.free == nil {
			r.add(control.MoveInfo, "disk-free-unknown", "disk", "the target could not read the file system", "The free space for %s on the target is unknown.", p.name)
			continue
		}
		args := []any{loadrules.Size(p.need), p.name, loadrules.Size(float64(*p.free))}
		switch loadrules.Disk(p.need, float64(*p.free)) {
		case loadrules.Over:
			r.add(control.MoveConflict, "disk", "disk", diskBasis, "The selection uses %s for %s, the target has %s free there: it may not fit.", args...)
		case loadrules.Tight:
			r.add(control.MoveInfo, "disk-tight", "disk", diskBasis, "The selection uses %s for %s, the target has %s free there: it nearly fills it.", args...)
		default:
			if whole {
				r.fit("disk: %s for %s, %s free", args...)
			}
		}
	}
}
