package hostservice

import (
	"context"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/persistence"
	"github.com/castrowithcee/qatlas-host/internal/host/securitystore"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// persistRig is a watch over traces a test sets, after its first look.
type persistRig struct {
	*secRig
	w   *securityWatch
	dir string
	rep persistence.Report
}

func newPersistRig(t *testing.T, first ...persistence.Trace) *persistRig {
	t.Helper()
	p := &persistRig{secRig: newSecRig(), dir: t.TempDir(), rep: persistence.Report{Traces: first}}
	p.restart(t)
	p.look()
	p.expect(t)
	return p
}

func (p *persistRig) restart(t *testing.T) {
	t.Helper()
	p.w = p.watch(t, p.dir)
	p.w.hooks.Persistence = func(context.Context) (persistence.Report, error) { return p.rep, nil }
}

func (p *persistRig) look() {
	p.now = p.now.Add(persistenceInterval)
	p.w.look(context.Background())
}

func (p *persistRig) findings(t *testing.T) []securitystore.TraceFinding {
	t.Helper()
	list, err := p.w.store.OpenTraceFindings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return list
}

var (
	evilUnit    = persistence.Trace{Kind: persistence.KindUnit, Path: "/etc/systemd/system/evil.service", User: "root", Digest: "c"}
	rootAccount = persistence.Trace{Kind: persistence.KindRootAccount, Path: "/etc/passwd", User: "toor"}
)

func TestPersistenceFindingsAreReportedOnce(t *testing.T) {
	old := persistence.Trace{Kind: persistence.KindUnit, Path: "/etc/systemd/system/old.service", User: "root", Digest: "a"}
	explained := persistence.Trace{Kind: persistence.KindCron, Path: "/etc/cron.d/own", User: "root", Digest: "b", Change: "id"}
	p := newPersistRig(t, old, explained)

	// The explanation going away later is no news.
	explained.Change = ""
	p.rep.Traces = []persistence.Trace{old, explained, evilUnit, rootAccount}
	p.look()
	p.expect(t, notifier.EventAutostartAdded, notifier.EventRootAccessAdded)
	p.look()
	p.restart(t)
	p.look()
	p.expect(t)
}

func TestPersistenceFindingsStayUntilAccepted(t *testing.T) {
	p := newPersistRig(t)
	p.rep.Traces = []persistence.Trace{evilUnit, rootAccount}
	p.look()
	p.sent = nil
	gone := func(want ...bool) {
		t.Helper()
		var got []bool
		for _, f := range p.findings(t) {
			got = append(got, f.Gone)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("gone = %v, want %v", got, want)
		}
	}
	// Busy changes nothing; the unit below an unreadable folder stays, the account is gone.
	p.rep = persistence.Report{Busy: true}
	p.look()
	gone(false, false)
	p.rep = persistence.Report{Unreadable: []string{"/etc/systemd/system"}}
	p.look()
	gone(true, false)
	p.rep = persistence.Report{}
	p.look()
	gone(true, true)
	// Back unchanged is the same finding.
	p.rep.Traces = []persistence.Trace{evilUnit}
	p.look()
	p.expect(t)
	if err := p.w.store.AcceptTrace(context.Background(), p.findings(t)[1].ID, p.now); err != nil {
		t.Fatal(err)
	}
	gone(true)
}

func TestPersistenceChangeIsUrgentWhileABreakInIsSuspected(t *testing.T) {
	p := newPersistRig(t, evilUnit)
	if _, err := p.w.store.AddSuspicion(context.Background(), securitystore.Suspicion{Time: p.now, User: "demo", Address: attacker, Failures: 10}); err != nil {
		t.Fatal(err)
	}
	changed := evilUnit
	changed.Digest = "d"
	p.rep.Traces = []persistence.Trace{changed}
	p.look()
	if len(p.sent) != 1 || !p.sent[0].Urgent || p.sent[0].Detail != changed.Path {
		t.Fatalf("sent %+v", p.sent)
	}
}
