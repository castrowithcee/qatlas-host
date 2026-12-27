package tui

import (
	"encoding/json"
	"sort"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
)

// orderBatch puts the proposals and their reads into the order they are best applied, those without one as they stand in
// the list.
func orderBatch(items []*batchItem, reads []batchRead) {
	sort.Stable(batchOrder{items, reads})
}

type batchOrder struct {
	items []*batchItem
	reads []batchRead
}

func (o batchOrder) Len() int { return len(o.items) }

func (o batchOrder) Less(i, j int) bool { return o.place(i) < o.place(j) }

func (o batchOrder) Swap(i, j int) {
	o.items[i], o.items[j] = o.items[j], o.items[i]
	o.reads[i], o.reads[j] = o.reads[j], o.reads[i]
}

func (o batchOrder) place(i int) int {
	var c control.ProposalHostChange
	if r := o.reads[i]; r.err != nil || r.res.Kind != control.ProposalKindHostChange || json.Unmarshal(r.res.Content, &c) != nil {
		return 0
	}
	return hostproposal.ApplyOrder(c.Action)
}
