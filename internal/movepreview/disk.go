package movepreview

import (
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/loadrules"
)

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
		r.add(control.MoveInfo, "disk-unknown", "disk", basisNoSizes,
			"The space needed is unknown for %s.", strings.Join(unmeasured, ", "))
	}
	if len(partial) > 0 {
		r.add(control.MoveInfo, "disk-partial", "disk", basisSizesPartly,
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
	places := []place{{control.MovePlaceFolders, "the stack folders", folder, host.FolderFreeBytes}, {control.MovePlaceData, "the data of the engine " + engine, data, host.DataFreeBytes}}
	if host.SameDisk {
		places = []place{{control.MovePlaceAll, "the stacks of the engine " + engine, folder + data, host.FolderFreeBytes}}
	}
	for _, p := range places {
		if p.free == nil {
			r.disks(control.MoveInfo, "disk-free-unknown", basisNoFileSystem, fmt.Sprintf("The free space for %s on the target is unknown.", p.name), p.code, engine)
			continue
		}
		need, free := loadrules.Size(p.need), loadrules.Size(float64(*p.free))
		values := []string{need, p.code, engine, free}
		uses := fmt.Sprintf("The selection uses %s for %s, the target has %s free there: ", need, p.name, free)
		switch loadrules.Disk(p.need, float64(*p.free)) {
		case loadrules.Over:
			r.disks(control.MoveConflict, "disk", basisSizes, uses+"it may not fit.", values...)
		case loadrules.Tight:
			r.disks(control.MoveInfo, "disk-tight", basisSizes, uses+"it nearly fills it.", values...)
		default:
			if whole {
				r.Fits = append(r.Fits, control.MoveText{Rule: "disk", Text: fmt.Sprintf("disk: %s for %s, %s free", need, p.name, free), Values: values})
			}
		}
	}
}

// place is a part of the disk of the target that takes need bytes.
type place struct {
	code, name string
	need       float64
	free       *uint64
}

func (r *Report) disks(level, rule string, basis control.MoveText, words string, values ...string) {
	r.Findings = append(r.Findings, control.MoveFinding{MoveText: control.MoveText{Rule: rule, Text: words, Values: values}, Topic: "disk", Level: level, Basis: basis})
}
