package station

import (
	"cmp"
	"errors"
	"strings"
	"sync"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/hostwatch"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// handover is one handover as its arguments name it: the ids of both hosts, their pairings and nothing else. The hosts
// keep its state.
type handover struct {
	s              *Station
	args           control.ControlHandoverArgs
	source, target pairings.Pairing
}

// handover checks a and finds the two hosts. named gets the id this station has on the source or, when that host is not
// coupled, on the target.
func (s *Station) handover(a control.ControlHandoverArgs, named func(id string)) (*handover, error) {
	a.SourceEngine = cmp.Or(a.SourceEngine, control.EngineSystem)
	a.TargetEngine = cmp.Or(a.TargetEngine, a.SourceEngine)
	for _, engine := range []string{a.SourceEngine, a.TargetEngine} {
		if !control.ValidStationEngine(engine) {
			return nil, control.NewError(control.CodeInvalid, "the engine is not valid: give system or rootless:<user>")
		}
	}
	if (a.SourceEngine == control.EngineSystem) != (a.TargetEngine == control.EngineSystem) {
		return nil, control.NewError(control.CodeInvalid, "a stack of the system engine goes only into a system engine, one of a rootless engine only into a rootless engine")
	}
	target, targetErr := s.coupled(a.Target, named)
	source, err := s.coupled(a.Source, named)
	if err == nil {
		err = targetErr
	}
	if err != nil {
		return nil, err
	}
	if source.HostKeyFingerprint == target.HostKeyFingerprint {
		return nil, control.NewError(control.CodeInvalid, "the two hosts are the same one; a handover needs two")
	}
	return &handover{s: s, args: a, source: source, target: target}, nil
}

// known is handover for one that began already.
func (s *Station) known(a control.ControlHandoverArgs, named func(id string)) (*handover, error) {
	if !control.ValidHandoverID(a.ID) {
		return nil, control.NewError(control.CodeInvalid, "this is not the id of a handover: it starts with m-")
	}
	return s.handover(a, named)
}

func (h *handover) ask(side, question string, call control.StationHandoverCall) (control.StationHandover, error) {
	p := h.target
	if side == control.HandoverSource {
		p = h.source
	}
	got, err := h.s.Hosts.Handover(p, question, call)
	if err == nil && !control.ValidHandoverSide(side, got.State) {
		err = control.NewError(control.CodeInvalid, stationquery.Name(p)+" is not the "+side+" of this handover; check which host gives the stack away")
	}
	return got, err
}

func (h *handover) call(side string) control.StationHandoverArgs {
	if side == control.HandoverSource {
		return control.StationHandoverArgs{ID: h.args.ID, Engine: h.args.SourceEngine}
	}
	return control.StationHandoverArgs{ID: h.args.ID, Engine: h.args.TargetEngine}
}

// wording is err of a question to side as this station says it, always a *control.Error for one of the other host.
func (h *handover) wording(side string, err error, what string) error {
	if side == control.HandoverSource {
		return hostwatch.HandoverError(h.source, err, what)
	}
	return hostwatch.HandoverError(h.target, err, what)
}

// refusedWith is the code with which the host refused, empty when err is something else.
func refusedWith(err error) string {
	var e *stationquery.ProposalError
	if errors.As(err, &e) && e.Reason == stationquery.ReasonRefused {
		return e.Code
	}
	return ""
}

func unclear(err error) bool {
	var e *stationquery.ProposalError
	return errors.As(err, &e) && e.Reason == stationquery.ReasonUnclear
}

// view is what both hosts answered at one time.
type view struct {
	control.ControlHandover
	// receipt is the one of the target. It goes to the source and nowhere else.
	receipt string
	// proof is the end proof of the target. It goes to the source and nowhere else.
	proof string
}

// look asks both hosts at the same time how the handover stands.
func (h *handover) look() (view, error) {
	sides := []string{control.HandoverSource, control.HandoverTarget}
	got, errs := make([]control.StationHandover, 2), make([]error, 2)
	var wg sync.WaitGroup
	for i, side := range sides {
		wg.Go(func() { got[i], errs[i] = h.ask(side, control.StationHandoverStatusCommand, h.call(side)) })
	}
	wg.Wait()
	for _, err := range errs {
		var own *control.Error
		if errors.As(err, &own) {
			return view{}, own // a mistake of this station or its user, which no host can mend
		}
	}
	v := view{receipt: got[1].Receipt, proof: got[1].EndProof}
	v.ID = h.args.ID
	v.Source, v.Target = h.side(control.HandoverSource, got[0], errs[0]), h.side(control.HandoverTarget, got[1], errs[1])
	if v.Source.State == control.HandoverUnknownToHost && v.Target.State == control.HandoverUnknownToHost {
		return view{}, control.NewError(control.CodeNotFound, "neither host knows this handover, or their deploy services do not answer")
	}
	v.facts(got[0], got[1])
	v.Next, v.On = next(v.Source.State, v.Target.State)
	v.Reason = handoverReason(v.ControlHandover)
	if v.Next != control.HandoverNextDone && differ(got[0], got[1]) {
		v.Next, v.On, v.Reason = control.HandoverNextCancel, "", "the two hosts name different keys or archives for this handover"
	}
	return v, nil
}

func (h *handover) side(side string, got control.StationHandover, err error) control.ControlHandoverSide {
	out := control.ControlHandoverSide{Host: stationquery.Name(h.source), Engine: h.args.SourceEngine, State: got.State}
	if side == control.HandoverTarget {
		out.Host, out.Engine = stationquery.Name(h.target), h.args.TargetEngine
	}
	if refusedWith(err) == control.CodeNotFound {
		out.State = control.HandoverUnknownToHost
	} else if err != nil {
		out.State = ""
		out.Code, out.Message = codeOf(h.wording(side, err, "the question"))
	}
	return out
}

func codeOf(err error) (code, message string) {
	var e *control.Error
	if errors.As(err, &e) {
		return e.Code, e.Message
	}
	return control.CodeInternal, "the control station could not do it"
}

// facts fills in what the sides tell about the key and the archive.
func (v *view) facts(source, target control.StationHandover) {
	if key := cmp.Or(target.Recipient, source.Recipient); key != "" {
		v.Fingerprint = control.HandoverFingerprint(key)
	}
	v.Size, v.SHA256, v.Received = cmp.Or(source.Size, target.Size), cmp.Or(source.SHA256, target.SHA256), target.Received
	for _, at := range []control.StationHandover{source, target} {
		if !at.Expires.IsZero() && (v.Expires == nil || at.Expires.Before(*v.Expires)) {
			v.Expires = &at.Expires
		}
	}
}

// differ reports whether the hosts name different keys or archives.
func differ(a, b control.StationHandover) bool {
	return a.Recipient != "" && b.Recipient != "" && a.Recipient != b.Recipient || a.SHA256 != "" && b.SHA256 != "" && a.SHA256 != b.SHA256
}

// peerName is how one host gets to know the other one.
func peerName(p pairings.Pairing) string {
	if name := stationquery.Name(p); control.ValidHandoverName(name) {
		return name
	}
	return "another host of this control station"
}

// What a question that begins a handover is called in an error.
const (
	openingWhat = "the question for a new handover"
	exportWhat  = "the proposal of the export"
)

// open has the target begin a handover of stack, whose id h names from then on. Nothing happens on the source.
func (h *handover) open(stack string) (control.StationHandover, error) {
	got, err := h.ask(control.HandoverTarget, control.StationHandoverOpenCommand,
		control.StationHandoverOpenArgs{Stack: stack, Engine: h.args.TargetEngine, SourceName: peerName(h.source)})
	if err == nil {
		h.args.ID = got.ID
	}
	return got, err
}

// export proposes the export of stack to the source, for the key recipient of the target. It can be repeated: for the id
// of h the source never has more than one proposal.
func (h *handover) export(stack, recipient string) error {
	call := control.StationHandoverExportArgs{ID: h.args.ID, Stack: stack, Engine: h.args.SourceEngine, Recipient: recipient, TargetName: peerName(h.target)}
	_, err := h.ask(control.HandoverSource, control.StationHandoverExportCommand, call)
	if unclear(err) { // the same question again answers how it stands
		_, err = h.ask(control.HandoverSource, control.StationHandoverExportCommand, call)
	}
	return err
}

// StartHandover begins the handover of a stack and proposes the export to its host. Nothing changes on either host until an
// administrator of the source approves. An answer that names the id comes even when it is not clear whether the source
// took the proposal.
func (s *Station) StartHandover(a control.ControlHandoverStartArgs, named func(id string)) (control.ControlHandover, error) {
	none := control.ControlHandover{}
	if !control.ValidStationStackName(a.Stack) {
		return none, control.NewError(control.CodeInvalid, "this is not the name of a stack, such as web")
	}
	h, err := s.handover(control.ControlHandoverArgs{Source: a.Source, SourceEngine: a.SourceEngine, Target: a.Target, TargetEngine: a.TargetEngine}, named)
	if err != nil {
		return none, err
	}
	open, err := h.open(a.Stack)
	if err != nil {
		return none, h.wording(control.HandoverTarget, err, openingWhat)
	}
	err = h.export(a.Stack, open.Recipient)
	if err != nil && !unclear(err) {
		// The source has nothing, so the target forgets its part. Else it expires there without an effect.
		_, _ = h.ask(control.HandoverTarget, control.StationHandoverEndCommand, h.call(control.HandoverTarget))
		return none, h.wording(control.HandoverSource, err, exportWhat)
	}
	v, lookErr := h.look()
	if lookErr != nil {
		v.ControlHandover = control.ControlHandover{ID: open.ID, Next: control.HandoverNextRetry, Source: h.side(control.HandoverSource, control.StationHandover{}, err),
			Target: h.side(control.HandoverTarget, open, nil)}
	}
	v.fail(h.wording(control.HandoverSource, err, exportWhat))
	h.log("start", err)
	return v.ControlHandover, nil
}

// fail notes err as what went wrong with the last step, nothing for nil.
func (v *view) fail(err error) {
	if err != nil {
		v.Code, v.Message = codeOf(err)
	}
}

// log keeps the id and what was done in the log of the station, never a key or a receipt.
func (h *handover) log(what string, err error) {
	if err != nil {
		h.s.Hosts.Log.Warn("stack handover", "id", h.args.ID, "step", what, "error", err.Error())
		return
	}
	h.s.Hosts.Log.Info("stack handover", "id", h.args.ID, "step", what)
}

// key names h among the transfers.
func (h *handover) key() string {
	a := h.args
	return strings.Join([]string{a.ID, hostwatch.Key(h.source), a.SourceEngine, hostwatch.Key(h.target), a.TargetEngine}, "|")
}
