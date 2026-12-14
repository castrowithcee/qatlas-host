package hostservice

import (
	"context"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestSecurityWatchCountsABanOnceWhileItIsActiveAndAgainAfterABreak(t *testing.T) {
	r, ctx := newSecRig(), context.Background()
	w := r.watch(t, t.TempDir())
	var res control.SoftwareBansResult
	w.hooks.Bans = func(context.Context) (control.SoftwareBansResult, error) { return res, nil }
	ok := []control.SoftwareBanTool{{Tool: "fail2ban", State: control.BanStateOK}}
	one := []control.SoftwareBan{{Tool: "fail2ban", Jail: "sshd", Address: "192.0.2.1"}}
	start := r.now
	look := func(tools []control.SoftwareBanTool, bans []control.SoftwareBan, truncated bool) {
		res = control.SoftwareBansResult{Tools: tools, Bans: bans, Truncated: truncated}
		r.now = r.now.Add(time.Minute)
		w.look(ctx)
	}
	look(ok, one, false)
	look(ok, one, false)
	// An incomplete list and an unreadable tool end no ban.
	look(ok, nil, true)
	look([]control.SoftwareBanTool{{Tool: "fail2ban", State: control.BanStateNotRunning}}, nil, false)
	look(ok, one, false)
	if got, err := w.store.BansBetween(ctx, start, r.now); err != nil || len(got) != 1 {
		t.Fatalf("bans %+v, err %v", got, err)
	}
	look(ok, nil, false)
	look(ok, one, false)
	if got, err := w.store.BansBetween(ctx, start, r.now); err != nil || len(got) != 2 {
		t.Fatalf("bans %+v, err %v", got, err)
	}
}
