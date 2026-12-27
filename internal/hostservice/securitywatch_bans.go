package hostservice

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/securitystore"
)

// lookBans stores the bans that are active now, so the report can count those that began in its period: a ban of
// fail2ban lasts ten minutes by default and is gone before any report. It makes no heavy task, the tools are read
// as for the report.
func (w *securityWatch) lookBans(ctx context.Context) {
	if w.hooks.Bans == nil {
		return
	}
	res, err := w.hooks.Bans(ctx)
	w.warn("bans", "the bans cannot be read for the history of the report", err)
	readable := map[string]bool{}
	w.banTools = map[string]string{}
	for _, t := range res.Tools {
		readable[t.Tool], w.banTools[t.Tool] = t.State == control.BanStateOK, t.State
	}
	active := make([]securitystore.Ban, 0, len(res.Bans))
	for _, b := range res.Bans {
		active = append(active, securitystore.Ban{Tool: b.Tool, Jail: b.Jail, Address: b.Address})
	}
	// A tool that was not read, or a list that is not complete, must not end a ban: it would count again at the
	// next complete look.
	keep := func(b securitystore.Ban) bool { return res.Truncated || res.Skipped > 0 || !readable[b.Tool] }
	w.warn("store", "the security store cannot be written", w.store.SeeBans(ctx, w.now(), active, keep))
}
