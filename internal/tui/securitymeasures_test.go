package tui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// demoMeasures is demoFindings whose suspicion has its proposals, and a gap where no tool blocks.
func demoMeasures(t *testing.T) *fakeAnomalies {
	t.Helper()
	h := demoFindings(t)
	base := h.list[0]
	h.list = nil
	for i, c := range []control.ProposalHostChange{
		{Action: hostchange.ActionUserLock, Args: []string{"deploy"}},
		{Action: hostchange.ActionSessionEnd, Args: []string{"deploy", "42", "2030-01-02T03:04:05Z"}},
	} {
		p := base
		p.ID = "h-010" + string(rune('0'+i))
		p.Fingerprint, p.Origin, p.Suspicion, p.SubmitterName = "fp-"+p.ID, control.ProposalOriginQhost, 1, control.ProposalQhostName
		p.Expires, p.Reason = at(30, i, 0), "Suspicion of a break-in: deploy logged in from 203.0.113.9."
		h.list, h.content[p.ID] = append(h.list, p), c
		h.res.Suspicions[0].Proposals = append(h.res.Suspicions[0].Proposals,
			control.HostCountermeasure{ID: p.ID, Action: c.Action, Args: c.Args, State: control.ProposalOpen})
	}
	h.res.Suspicions[0].Gaps = []control.HostCountermeasureGap{{Action: hostchange.ActionAddressBlock, Reason: control.GapNoBlockingTool}}
	return h
}

// measuresModel is the page with the commands of the root hook answered by result, by the ID of the proposal.
func measuresModel(t *testing.T, lang i18n.Lang, result map[string]string) (*Model, *fakeRoot) {
	t.Helper()
	m, root := anomaliesModel(t, lang, 1000, demoMeasures(t))
	root.reports = func(argv []string) string {
		for id, r := range result {
			if slices.Contains(argv, id) {
				raw, _ := json.Marshal(hostReport{Result: r, Error: "refused: not here", Warning: "it is so already"})
				return string(raw)
			}
		}
		raw, _ := json.Marshal(hostReport{Result: hostchange.ResultApplied, JournalID: "j-1"})
		return string(raw)
	}
	return m, root
}

func TestSuspicionRunsItsProposalsTogetherAndARefusalDoesNotKeepTheSessionOpen(t *testing.T) {
	m, root := measuresModel(t, i18n.English, map[string]string{"h-0100": hostchange.ResultRefused})
	send(m, "home")
	contains(t, m, "run all proposals", "Lock the account deploy", "End the session of deploy", "install fail2ban", "Not proposed: block the address")
	send(m, "y")
	if m.modal == nil || len(commandsRun(root)) != 0 {
		t.Fatalf("nothing may run before the confirmation:\n%s", m.render())
	}
	contains(t, m, "Qatlas Host itself")
	send(m, "y")
	if got := commandsRun(root); len(got) != 2 || !strings.Contains(got[0], "h-0100") || !strings.Contains(got[1], "h-0101") {
		t.Fatalf("ran %v", got)
	}
	contains(t, m, "Refused, nothing changed", "not here", "1 done, 1 failed")
}

func TestSuspicionRunsOneProposalAndSaysWhenNothingWasLeftToChange(t *testing.T) {
	m, _ := measuresModel(t, i18n.English, map[string]string{"h-0101": hostchange.ResultUnchanged})
	send(m, "home", "down", "down", "down")
	contains(t, m, "run this one")
	send(m, "y")
	if m.modal == nil {
		t.Fatalf("no question:\n%s", m.render())
	}
	send(m, "y")
	contains(t, m, "Nothing left to change", "it is so already")
}

// The suspicion with its proposals, their question, the list of all proposals and the view of one.
func TestGoldenSecurityMeasures(t *testing.T) {
	steps := map[string][]string{"suspicion": nil, "question": {"y"},
		"inbox": {"go:inbox"}, "view": {"go:inbox", "enter"}}
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			for step, keys := range steps {
				t.Run(step+"."+name+"."+size, func(t *testing.T) {
					m := newTestModel(t, lang, demoBackend(), dim[0], dim[1])
					m.euid = func() int { return 1000 }
					m.root = (&fakeRoot{}).hook()
					m.hostProps = demoMeasures(t)
					send(m, "tab:security/anomalies", "home")
					send(m, keys...)
					m.msgs.Drop()
					screen := m.render()
					checkScreen(t, screen, dim[0], dim[1])
					checkGolden(t, "security.measures."+step+"."+name+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}
