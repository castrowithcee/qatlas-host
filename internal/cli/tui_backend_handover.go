package cli

import (
	"context"
	"sort"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

var _ tui.HandoverBackend = (*engineBackend)(nil)

// HandoverList merges the handovers of every deploy service, each marked with its engine, newest first.
func (b *engineBackend) HandoverList(ctx context.Context) (control.HandoverListResult, error) {
	g, err := gather[control.HandoverListResult](ctx, b, control.HandoverListCommand, control.HandoverListArgs{}, overviewLimit)
	if err != nil {
		return control.HandoverListResult{}, err
	}
	var res control.HandoverListResult
	for _, r := range g.ok {
		for _, h := range r.value.Handovers {
			h.Engine = r.target.id()
			res.Handovers = append(res.Handovers, h)
		}
	}
	sort.SliceStable(res.Handovers, func(i, j int) bool { return res.Handovers[i].Created.After(res.Handovers[j].Created) })
	return res, nil
}
