package hostservice

import (
	"context"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/host/securitystore"
)

// breakInWindow is how far before a successful login failures and bans of its address count against it; as many
// failures as a burst has make it suspicious.
const breakInWindow = 24 * time.Hour

// suspect judges a successful login of an address that is not marked as known. It returns whether the login is
// suspicious and, when that opened a suspicion, what to report.
func (w *securityWatch) suspect(ctx context.Context, e roothelper.AuthEvent) (*securitystore.Anomaly, bool) {
	from := e.Time.Add(-breakInWindow)
	failures, err := w.store.Failures(ctx, e.From, from, e.Time)
	w.warn("store", "the security store cannot be read", err)
	// A ban is seen up to one look after it began.
	banned, err := w.store.BannedBy(ctx, e.From, from, e.Time.Add(securityInterval))
	w.warn("store", "the security store cannot be read", err)
	if failures < failThreshold && banned == "" {
		return nil, false
	}
	x := securitystore.Suspicion{Time: e.Time, User: e.User, Address: e.From, Failures: failures, BannedBy: banned,
		Session: e.Session, SessionStart: e.SessionStart}
	added, err := w.store.AddSuspicion(ctx, x)
	w.warn("store", "the security store cannot be written", err)
	if !added && err == nil {
		return nil, true
	}
	return &securitystore.Anomaly{Time: e.Time, Kind: securitystore.KindBreakInSuspicion, User: e.User, Address: e.From,
		Detail: x.Reason(), Count: failures}, true
}

// learnFailures records the failed logins of the window before now on a host that did not keep them yet. It reports
// whether the helper answered; a second read of the same events adds nothing.
func (w *securityWatch) learnFailures(ctx context.Context) bool {
	cur := authCursor{w.now().Add(-breakInWindow).Unix(), 0}
	for range authRounds {
		res, err := w.hooks.Auth(ctx, time.Unix(cur.sec, 0))
		w.warn("auth", "the logins cannot be read through the root helper", err)
		if err != nil {
			return false
		}
		next := eachNew(res.Events, cur, func(e roothelper.AuthEvent, seq int64) {
			if key, ok := originKey(e.From); ok && !e.Success {
				w.warn("store", "the security store cannot be written", w.store.AddFailure(ctx, key, e.Time, seq))
			}
		})
		if !res.Truncated || next == cur {
			break
		}
		cur = next
	}
	return true
}
