package service

import (
	"github.com/castrowithcee/qatlas-host/internal/containermetrics"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// limitNear queues the warning about a container near a limit. It only queues, so it never holds the sampler.
func (n *notifyService) limitNear(w containermetrics.Notice) {
	s := w.Near.Suggestion
	n.submit(notifier.Event{Type: notifier.EventResourceLimitNear, Stack: printable(w.Container.Stack), Container: printable(w.Container.Container),
		Resource: string(w.Near.Resource), Time: w.Near.Last,
		Limit: &notifier.LimitInfo{Peak: w.Near.Peak, Limit: w.Near.Limit, Percent: w.Near.Percent, Refused: w.Near.Hits,
			Suggested: s.Value, Compose: s.Compose(), Preliminary: s.Preliminary, Last: w.Near.Last.UTC().Format("2006-01-02 15:04")}})
}
