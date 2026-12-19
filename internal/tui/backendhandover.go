package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// HandoverBackend is what the list of the handovers needs of a Backend: the handovers of the deploy services, newest
// first, each with its engine. It needs no root. A Backend without it shows none.
type HandoverBackend interface {
	HandoverList(ctx context.Context) (control.HandoverListResult, error)
}

func (b *ChannelBackend) HandoverList(ctx context.Context) (res control.HandoverListResult, err error) {
	err = b.call(ctx, control.HandoverListCommand, control.HandoverListArgs{}, &res)
	return res, err
}
