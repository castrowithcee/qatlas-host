package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/handover"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// handoverCommands are the commands for the handovers of a control station of the role propose.
func (s *stationService) handoverCommands() map[string]stationCommand {
	out := map[string]stationCommand{}
	for _, question := range control.StationHandoverQuestions() {
		c := proposing(s.handleHandover(question))
		if question == control.StationHandoverOpenCommand || question == control.StationHandoverExportCommand {
			c = inStack(c, stackField)
		}
		out[question] = stationCommand{[]string{control.StationRolePropose}, c}
	}
	return out
}

// handleHandover answers question for the control station of the request.
func (s *stationService) handleHandover(question string) control.Handler {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		call, ok := control.DecodeStationHandover(question, raw)
		if !ok {
			return nil, control.NewError(control.CodeBadRequest, "the arguments are not valid")
		}
		if !call.Valid() {
			return nil, control.ErrHandover(control.CodeInvalid)
		}
		sub := proposals.SubmitterOf(ctx)
		by := handover.Owner{UID: sub.UID, Station: sub.Station}
		switch a := call.(type) {
		case control.StationHandoverOpenArgs:
			return s.handovers.Open(by, a)
		case control.StationHandoverExportArgs:
			return s.handovers.Export(ctx, by, a)
		case control.StationHandoverReadArgs:
			return s.handovers.Read(by, a)
		case control.StationHandoverPiece:
			return s.handovers.Write(by, a)
		case control.StationHandoverRemoveArgs:
			ctx, cancel := context.WithTimeout(ctx, handoverLook)
			defer cancel()
			return s.handovers.Remove(ctx, by, a)
		}
		_, id := call.Target()
		switch question {
		case control.StationHandoverImportCommand:
			return s.handovers.Import(ctx, by, id)
		case control.StationHandoverEndCommand:
			return s.handovers.End(by, id)
		}
		return s.handovers.Status(by, id)
	}
}

// laterPiece reports whether raw is a request for a piece of an archive after the first. The action log has no entry of
// those that are answered, since an archive has thousands.
func laterPiece(raw []byte, command string) bool {
	if !control.StationHandoverTransfer(command) {
		return false
	}
	var req struct {
		Args struct {
			Offset int64 `json:"offset"`
		} `json:"args"`
	}
	return json.Unmarshal(raw, &req) == nil && req.Args.Offset > 0
}

// handoverLook bounds the look at the containers of a stack for a control station.
const handoverLook = 20 * time.Second

// registerHandoverCommands registers the commands about handovers for the administrators of the host.
func registerHandoverCommands(r *control.Registry, m *handover.Manager) error {
	return errors.Join(
		r.Register(control.HandoverListCommand, reading(func(_ context.Context, raw json.RawMessage) (any, error) {
			var a control.HandoverListArgs
			if err := decodeArgs(raw, &a); err != nil {
				return nil, err
			}
			res, err := m.List(a.ID)
			if err != nil {
				return nil, err
			}
			return res, fitAnswer(res, "the handovers are too many for one answer; name one")
		})),
		r.Register(control.HandoverOpenCommand, rootHandover(func(_ context.Context, a control.HandoverArgs) (any, error) { return m.Key(a) })),
		r.Register(control.HandoverBeginCommand, rootHandover(func(ctx context.Context, a control.HandoverArgs) (any, error) { return m.Begin(ctx, a) })),
		r.Register(control.HandoverDoneCommand, rootHandover(func(ctx context.Context, a control.HandoverDoneArgs) (any, error) { return m.Done(ctx, a) })))
}

// rootHandover is the command of root for the work on a handover, which names its stack for the action log.
func rootHandover[A any](do func(ctx context.Context, a A) (any, error)) control.Command {
	return inStack(changing(func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a A
		if err := decodeArgs(raw, &a); err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(ctx, control.HandoverDoneTimeout)
		defer cancel()
		return do(ctx, a)
	}), stackField)
}

// handoverStacks is what the handovers know of the stacks of the service.
type handoverStacks struct {
	eng *sourceSet
	// containers are the containers of an own stack; it is set before the service serves.
	containers func(ctx context.Context, stack string) ([]docker.Container, error)
}

func (h *handoverStacks) Known(stack string) bool { return h.eng.hasStack(stack) }

func (h *handoverStacks) Running(ctx context.Context, stack string) (bool, error) {
	all, err := h.containers(ctx, stack)
	return slices.ContainsFunc(all, isUp), err
}

func (h *handoverStacks) StoppedAt(stack string) (time.Time, error) {
	st, _, err := h.eng.Stack(stack)
	if err != nil || st.Stopped == nil {
		return time.Time{}, err
	}
	return st.Stopped.Since, nil
}

func (h *handoverStacks) Stop(ctx context.Context, stack string) error {
	return h.eng.StackAction(ctx, stack, engine.ActionStop)
}

func (h *handoverStacks) Start(ctx context.Context, stack string) error {
	ctx, cancel := context.WithTimeout(ctx, control.StackActionTimeout)
	defer cancel()
	return h.eng.StackAction(ctx, stack, engine.ActionStart)
}

// handoverProposals are the proposals of the handovers in the store of the service.
type handoverProposals struct{ *proposals.Store }

func (h handoverProposals) Submit(ctx context.Context, by handover.Owner, kind string, content any) (string, error) {
	raw, err := json.Marshal(content)
	if err != nil {
		return "", err
	}
	sub := proposals.Submitter{UID: by.UID, Station: by.Station}
	own, err := h.ListOwn(sub)
	if err != nil {
		return "", err
	}
	// A crash may have left the proposal without its handover.
	for _, o := range own {
		if o.Kind == kind && o.State == control.ProposalOpen && bytes.Equal(o.Content, raw) {
			return o.ID, nil
		}
	}
	o, err := h.SubmitAs(ctx, sub, control.ProposalSubmitArgs{Kind: kind, Content: raw})
	return o.ID, err
}
