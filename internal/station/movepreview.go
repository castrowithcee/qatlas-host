package station

import (
	"cmp"
	"errors"
	"slices"
	"sync"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/movepreview"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// PreviewMove compares what moving the stacks of a from one coupled host to another takes with what the target has. It
// asks each host about itself only, so neither learns of the other, and changes nothing. named gets the id this station
// has on the source. A host that cannot take part is named with its reason, not an error.
func (s *Station) PreviewMove(a control.ControlMovePreviewArgs, named func(id string)) (control.ControlMovePreview, error) {
	none := control.ControlMovePreview{}
	stacks, err := moveStacks(a.Stacks)
	if err != nil {
		return none, err
	}
	source, target, err := s.moveSides(a, named)
	if err != nil {
		return none, err
	}
	var of []control.StationMovePreviewArgs
	for _, v := range stacks {
		of = append(of, control.StationMovePreviewArgs{Engine: v.SourceEngine, Stack: v.Stack})
	}
	var to []control.StationMovePreviewArgs
	for _, v := range stacks {
		call := control.StationMovePreviewArgs{Engine: v.TargetEngine}
		if !slices.Contains(to, call) {
			to = append(to, call)
		}
	}
	var wg sync.WaitGroup
	wg.Go(func() { source.ask(s, of, false) })
	wg.Go(func() { target.ask(s, to, true) })
	wg.Wait()
	res := control.ControlMovePreview{Source: source.host, Target: target.host, Stacks: stacks, Findings: []control.MoveFinding{}, Fits: []control.MoveText{}}
	source.fill(res.Stacks)
	if source.host.Reason == "" && target.host.Reason == "" {
		report := movepreview.Compare(res.Stacks, target.target(to))
		res.Findings, res.Fits = report.Findings, report.Fits
	}
	return res, nil
}

// moveSides finds the two hosts of a, which must not be the same one.
func (s *Station) moveSides(a control.ControlMovePreviewArgs, named func(id string)) (source, target *moveSide, err error) {
	if source, err = s.moveSide(a.Source, named); err != nil {
		return nil, nil, err
	}
	if target, err = s.moveSide(a.Target, func(string) {}); err != nil {
		return nil, nil, err
	}
	if source.p.HostKeyFingerprint == target.p.HostKeyFingerprint {
		return nil, nil, control.NewError(control.CodeInvalid, "the two hosts are the same one; a move needs two")
	}
	return source, target, nil
}

// moveStacks checks the selection and fills in the engines left empty.
func moveStacks(in []control.ControlMoveStack) ([]control.ControlMoveStackView, error) {
	invalid := func(message string) error { return control.NewError(control.CodeInvalid, message) }
	if len(in) == 0 || len(in) > control.MaxMoveStacks {
		return nil, invalid("select 1 to 30 stacks")
	}
	out := []control.ControlMoveStackView{}
	taken := map[[2]string]bool{}
	for _, m := range in {
		m.SourceEngine = cmp.Or(m.SourceEngine, control.EngineSystem)
		m.TargetEngine = cmp.Or(m.TargetEngine, m.SourceEngine)
		switch {
		case !control.ValidStationStackName(m.Stack):
			return nil, invalid("this is not the name of a stack, such as web")
		case !control.ValidStationEngine(m.SourceEngine) || !control.ValidStationEngine(m.TargetEngine):
			return nil, invalid("the engine is not valid: give system or rootless:<user>")
		case (m.SourceEngine == control.EngineSystem) != (m.TargetEngine == control.EngineSystem):
			return nil, invalid("a stack of the system engine goes only into a system engine, one of a rootless engine only into a rootless engine")
		case taken[[2]string{m.TargetEngine, m.Stack}]:
			return nil, invalid("two selected stacks of one name would go into one engine")
		}
		taken[[2]string{m.TargetEngine, m.Stack}] = true
		out = append(out, control.ControlMoveStackView{ControlMoveStack: m})
	}
	return out, nil
}

// moveSide is one host of a preview with what it answered.
type moveSide struct {
	p       pairings.Pairing
	host    control.ControlMoveHost
	answers stationquery.MoveAnswers
	// err is why the host gave no answer.
	err error
}

// moveSide finds the coupled host called name. One with the role read is a side that cannot take part.
func (s *Station) moveSide(name string, named func(id string)) (*moveSide, error) {
	p, err := s.Hosts.Coupled(name)
	var refused *control.Error
	if err != nil && !(errors.As(err, &refused) && refused.Code == control.CodeCoupledReadOnly) {
		return nil, err
	}
	named(p.ID)
	side := &moveSide{p: p, host: control.ControlMoveHost{Host: stationquery.Name(p)}}
	side.host.Reason, side.host.NeedsVersion = movepreview.Eligible(p.Role, "")
	return side, nil
}

func (m *moveSide) ask(s *Station, calls []control.StationMovePreviewArgs, usage bool) {
	if m.host.Reason != "" {
		return
	}
	got, err := s.Hosts.MovePreview(m.p, calls, usage)
	if err != nil {
		m.err, m.host.Reason = err, control.MoveHostUnreachable
		var e *stationquery.ProposalError
		if errors.As(err, &e) {
			m.host.Detail = string(e.Reason)
		}
		return
	}
	m.answers, m.host.Version = got, got.Version
	m.host.Reason, m.host.NeedsVersion = movepreview.Eligible(m.p.Role, got.Version)
	if got.Old {
		m.host.Reason, m.host.NeedsVersion = control.MoveHostTooOld, control.StationMovePreviewSince
	}
}

// fill puts what the source answered into the stacks, which are in the order of its questions.
func (m *moveSide) fill(stacks []control.ControlMoveStackView) {
	if m.host.Reason != "" {
		return
	}
	for i := range min(len(stacks), len(m.answers.Answers)) {
		if got := m.answers.Answers[i]; got != nil {
			stacks[i].Data = got.Stack
			continue
		}
		switch m.answers.Codes[i] {
		case control.CodeNoSuchStack:
			stacks[i].Problem = control.MoveStackUnknown
		case control.CodeNotFound:
			stacks[i].Problem = control.MoveStackNoEngine
		default:
			stacks[i].Problem = control.MoveStackFailed
		}
	}
}

// target is what the target answered to its questions calls.
func (m *moveSide) target(calls []control.StationMovePreviewArgs) movepreview.Target {
	out := movepreview.Target{Usage: m.answers.Usage, Stacks: m.answers.Stacks, Engines: map[string]*control.StationMoveHost{}}
	for i := range min(len(calls), len(m.answers.Answers)) {
		switch got := m.answers.Answers[i]; {
		case got != nil:
			out.Engines[calls[i].Engine] = got.Host
		case m.answers.Codes[i] == control.CodeNotFound:
			out.Engines[calls[i].Engine] = nil
		}
	}
	return out
}
