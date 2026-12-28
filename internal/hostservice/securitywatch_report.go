package hostservice

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/host/securitystore"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// report stores an anomaly and then sends its event: a restart between the two steps loses a report rather than
// sending it twice. A suspicion is stored already, in its own table.
func (w *securityWatch) report(ctx context.Context, a securitystore.Anomaly) {
	if a.Kind != securitystore.KindBreakInSuspicion {
		var err error
		a, err = w.store.Add(ctx, a)
		w.warn("store", "the security store cannot be written", err)
	}
	ev := notifier.Event{Type: a.Kind, User: a.User, Address: a.Address, Detail: a.Detail, Count: a.Count, Time: a.Time,
		Subject: notifier.Subject{Area: "security", Name: a.Kind + " " + a.Address + a.User + a.Detail}}
	if a.Kind == securitystore.KindBreakInSuspicion {
		// The message says that the proposals are ready, so they are made before it goes out.
		w.answer(ctx)
		ev.Proposals, ev.NoBlockingTool = w.readyAnswers(a.ID)
		ev.Reacting = a.ID != 0 && w.reacts()
	}
	if w.submit != nil {
		w.submit(ev)
	}
	if ev.Reacting {
		// After the report, so that it goes out at once whatever becomes of the reaction.
		w.react(ctx, a.ID)
	}
}
