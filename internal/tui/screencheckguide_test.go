package tui

import (
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
)

// guideOpen leads a person without root to the page of the restore, whose root answers every command from report and
// keeps nothing, and to the page of a step.
func guideOpen(report string, id guided.ID, keys ...string) func(*testing.T, *Model) {
	return func(t *testing.T, m *Model) {
		personHost(m)
		m.root = (&fakeRoot{reports: staticGuide(report)}).hook()
		m.loc, m.now = time.UTC, func() time.Time { return regularNow }
		st := testBackupTargets(t)
		m.bk.src = func() (backuptarget.State, error) { return st, nil }
		send(m, "tab:backups/whole", "down", "enter")
		if id != "" {
			openStep(m, id)
		}
		send(m, keys...)
	}
}

func guideResult(id, kind, status, reason string, chosen bool) guided.Result {
	return guided.Result{Result: hostrestore.Result{ID: id, Kind: kind, Name: id, Status: status, Reason: reason}, Chosen: chosen}
}

// guideMiddle is a restore in its middle: steps done, one that failed, one left out and one that waits.
func guideMiddle() string {
	return guideReport(guided.StepView{ID: guided.StepCompare, State: guided.Done}, guided.StepView{ID: guided.StepOldOff, State: guided.Done},
		guided.StepView{ID: guided.StepPackages, State: guided.Done, Counts: guided.Counts{Applied: 1, Present: 1, Skipped: 1, Missed: 1}, Results: []guided.Result{
			guideResult("source:demo.list", hostrestore.KindSource, hostchange.RestoreApplied, "", true),
			guideResult("package:restic", hostrestore.KindPackage, hostchange.RestorePresent, "this server has it already", false),
			guideResult("package:demo-tool", hostrestore.KindPackage, hostchange.RestoreSkipped, "no package source of this server offers it", true)}},
		guided.StepView{ID: guided.StepRecipes, State: guided.Failed, Error: "the package lists did not load"},
		guided.StepView{ID: guided.StepAccounts, State: guided.Skipped},
		guided.StepView{ID: guided.StepFirewall, State: guided.Waiting, Entry: "20260304T120000.000000Z-000001", RevertAt: regularNow.Add(8 * time.Minute),
			Counts: guided.Counts{Applied: 1}, Results: []guided.Result{guideResult("443/tcp", hostchange.RestoreGroupOpening, hostchange.RestoreApplied, "", true)}})
}

// guideCases are the page of the restore with each of its steps and its questions.
func guideCases() []screenCase {
	page := string(areaBackups) + "/" + string(bkWhole) + "/"
	middle, fresh := guideMiddle(), guideReport()
	var cases []screenCase
	for _, s := range guided.Steps {
		cases = append(cases, screenCase{id: page + string(s.ID), open: guideOpen(middle, s.ID)})
	}
	return append(cases,
		screenCase{id: "title:" + string(textTitleGdDiscard), window: true, open: guideOpen(middle, "", "d")},
		screenCase{id: "title:" + string(textTitleGdRun), window: true, open: guideOpen(fresh, guided.StepSSH, "enter")},
		screenCase{id: "title:" + string(textTitleGdVault), window: true, open: guideOpen(fresh, guided.StepQhost, "enter")},
		screenCase{id: "title:" + string(textTitleGdOldOff), window: true, open: guideOpen(fresh, guided.StepOldOff, "enter")},
		screenCase{id: "title:" + string(textTitleGdStart), window: true, open: guideOpen(guideUnstarted(), guided.StepSnapshot, "enter", "enter")})
}

// withRestoreOffer shows the offers of the restore on the screens that carry them: the overview with its line and the
// first setup with its step.
func withRestoreOffer(cases []screenCase) []screenCase {
	st := securedBasics()
	st.RestoreOffer, st.AreasOpen = true, false
	for i, c := range cases {
		switch c.id {
		case string(areaOverview):
			cases[i].open = func(_ *testing.T, m *Model) { m.offerRestore(pendingRestore) }
		case string(areaSecurity) + "/" + string(secSetup):
			cases[i].open = setupOpen(1001, &fakeSetup{st: st}, func(*testing.T, *Model) {})
		}
	}
	return cases
}
