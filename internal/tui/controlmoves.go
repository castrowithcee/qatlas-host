package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The moves of stacks between coupled hosts, asked of the host service, whose service goes on with them by itself.

func (h *HostChannel) ControlMovePreview(ctx context.Context, a control.ControlMovePreviewArgs) (res control.ControlMovePreview, err error) {
	err = client.Do(ctx, h.endpoint, control.ControlMovePreviewTimeout, control.ControlMovePreviewCommand, a, &res)
	return res, err
}

func (h *HostChannel) ControlMoveStart(ctx context.Context, a control.ControlMovePreviewArgs) (res control.ControlMove, err error) {
	err = client.Do(ctx, h.endpoint, control.ControlMoveTimeout, control.ControlMoveStartCommand, a, &res)
	return res, err
}

func (h *HostChannel) ControlMoveList(ctx context.Context) (res control.ControlMoveList, err error) {
	err = client.Do(ctx, h.endpoint, control.ControlMoveTimeout, control.ControlMoveListCommand, struct{}{}, &res)
	return res, err
}

func (h *HostChannel) ControlMoveShow(ctx context.Context, id string) (control.ControlMove, error) {
	return h.moveCommand(ctx, control.ControlMoveShowCommand, id)
}

func (h *HostChannel) ControlMoveContinue(ctx context.Context, id string) (control.ControlMove, error) {
	return h.moveCommand(ctx, control.ControlMoveContinueCommand, id)
}

func (h *HostChannel) ControlMoveCancel(ctx context.Context, id string) (control.ControlMove, error) {
	return h.moveCommand(ctx, control.ControlMoveCancelCommand, id)
}

func (h *HostChannel) moveCommand(ctx context.Context, command, id string) (res control.ControlMove, err error) {
	err = client.Do(ctx, h.endpoint, control.ControlMoveTimeout, command, control.ControlMoveArgs{ID: id}, &res)
	return res, err
}

// controlStepMsg carries what an answer changes in the view and the command that follows it.
type controlStepMsg struct{ apply func() tea.Cmd }

func (msg controlStepMsg) step(*Model) tea.Cmd { return msg.apply() }

func (s controlShell) Then(apply func() tea.Cmd) tea.Msg { return controlStepMsg{apply} }

func (s controlShell) After(d time.Duration, apply func() tea.Cmd) tea.Cmd {
	return s.m.after(d, func(time.Time) tea.Msg { return controlStepMsg{apply} })
}
