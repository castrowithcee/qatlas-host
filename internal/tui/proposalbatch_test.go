package tui

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// batchHost is the invented proposals of the host with a change of the SSH port, which waits for a confirmation, and
// a free command.
func batchHost(t *testing.T) *fakeHostProposals {
	t.Helper()
	h := demoHostProposals(t)
	// The port change expires first, so it stands first; the free command follows it.
	port := h.list[0]
	port.ID, port.Fingerprint, port.Expires = "h-0005", "fp-h-0005", at(30, 1, 0)
	free := h.list[0]
	free.ID, free.Fingerprint, free.Kind, free.Expires = "h-0006", "fp-h-0006", control.ProposalKindCommand, at(30, 2, 0)
	h.list = append(h.list, port, free)
	h.content["h-0005"] = control.ProposalHostChange{Action: hostchange.ActionSSHPort, Args: []string{"23456"}}
	h.free = map[string]control.ProposalCommand{"h-0006": {Commands: []string{"id"}}}
	return h
}

// batchModel is Overview > Proposals run as root with the commands of the root hook answered by fail.
func batchModel(t *testing.T, b *inboxBackend, h HostProposals, fail func(argv []string) bool) (*Model, *fakeRoot) {
	t.Helper()
	m := inboxModel(t, b, h)
	root := &fakeRoot{root: true}
	root.reports = func(argv []string) string {
		if fail != nil && fail(argv) {
			root.runErr, root.stderr = errors.New("exit status 1"), "qhost: conflict: it did not work\n"
			return ""
		}
		root.runErr, root.stderr = nil, ""
		if slices.Contains(argv, "apply") {
			raw, _ := json.Marshal(hostReport{Result: hostchange.ResultApplied, JournalID: "j-1"})
			return string(raw)
		}
		return `{"id":"p-0001"}`
	}
	m.root = root.hook()
	return m, root
}

// commandsRun are the commands run, without the name of the program.
func commandsRun(root *fakeRoot) []string {
	var out []string
	for _, c := range root.bgs {
		out = append(out, strings.Join(c.Args[1:], " "))
	}
	return out
}

// tickRows ticks the rows at the positions of the list, which starts with the marked first one.
func tickRows(m *Model, at ...int) {
	send(m, "home")
	pos := 0
	for _, i := range at {
		for ; pos < i; pos++ {
			send(m, "down")
		}
		send(m, "space")
	}
}

func refs(items ...string) []string { return items }

const (
	batchAlice  = "proposal approve p-0001 --fingerprint fp-rootless:alicep-0001 --confirm --output json --engine rootless:alice"
	batchSystem = "proposal approve p-0001 --fingerprint fp-systemp-0001 --confirm --output json"
)

func TestBatchApprovesEachAtItsServiceWithTheTickedFingerprint(t *testing.T) {
	b := newInboxBackend()
	m, root := batchModel(t, b, demoHostProposals(t), nil)
	// alice, the new user (needs a password), system, docker: the order of the list.
	tickRows(m, 0, 1, 2, 3)
	contains(t, m, "4 selected · open a proposal to see its full effect")
	send(m, "y")
	contains(t, m, "Approve 3 proposals", "needs your input", "Reason of the submitter: Cleo needs")
	if len(root.bgs) != 0 {
		t.Fatalf("ran %v before the answer", commandsRun(root))
	}
	send(m, "y")
	want := refs(batchAlice, batchSystem,
		"host apply --proposal "+propDocker+" --fingerprint fp-"+propDocker+" --confirm --output json")
	if got := commandsRun(root); !slices.Equal(got, want) {
		t.Fatalf("ran %v, want %v", got, want)
	}
	contains(t, m, "3 done, 0 failed, 1 left out, 0 not attempted", "not included")
	if m.pv.open || m.decision != nil {
		t.Fatal("a proposal opened after deciding several")
	}
}

func TestBatchStopsAtTheFirstFailure(t *testing.T) {
	b := newInboxBackend()
	m, root := batchModel(t, b, demoHostProposals(t), func(argv []string) bool {
		return slices.Contains(argv, "--fingerprint") && slices.Contains(argv, "fp-systemp-0001")
	})
	tickRows(m, 0, 2, 3)
	send(m, "y", "y")
	if got := commandsRun(root); !slices.Equal(got, refs(batchAlice, batchSystem)) {
		t.Fatalf("ran %v", got)
	}
	contains(t, m, "1 done, 1 failed, 0 left out, 1 not attempted", "failed:", "it did not work", "not attempted:")
}

func TestBatchSkipsAProposalChangedSinceItWasTicked(t *testing.T) {
	b := newInboxBackend()
	m, root := batchModel(t, b, demoHostProposals(t), nil)
	tickRows(m, 0, 2)
	b.list[1].Fingerprint = "fp-new" // the one of alice
	send(m, "R")
	if got := m.ticks["inbox"][propRef{engine: inboxAlice, id: "p-0001"}]; got != "fp-rootless:alicep-0001" {
		t.Fatalf("a reload replaced the fingerprint: %q", got)
	}
	send(m, "y")
	contains(t, m, "changed since you selected it", "Approve 1 proposal?")
	send(m, "y")
	if got := commandsRun(root); !slices.Equal(got, refs(batchSystem)) {
		t.Fatalf("ran %v", got)
	}
}

func TestBatchNeverApprovesAFreeCommandAndStopsAfterADeadline(t *testing.T) {
	m, root := batchModel(t, newInboxBackend(), batchHost(t), nil)
	// The port change and the free command stand first.
	tickRows(m, 0, 1, 2)
	send(m, "y", "y")
	got := commandsRun(root)
	if len(got) != 1 || !strings.HasPrefix(got[0], "host apply --proposal h-0005 ") {
		t.Fatalf("ran %v, want only the port change", got)
	}
	contains(t, m, "host confirm j-1 within 10m", "free command", "1 not attempted")
}

func TestBatchRefusesAFreeCommandWhereItRuns(t *testing.T) {
	m, root := batchModel(t, newInboxBackend(), batchHost(t), nil)
	// A selection built directly, with the command marked ready as if the question had let it through.
	ref := propRef{host: true, id: "h-0006"}
	m.batch = &propBatch{gen: 1, page: "inbox", items: []*batchItem{{inboxRow: inboxRow{ref: ref,
		info: control.ProposalInfo{ID: ref.id}}, fingerprint: "fp-h-0006", verdict: batchReady}}}
	drain(m, m.batchStep(m.batch))
	if len(root.bgs) != 0 {
		t.Fatalf("ran %v", commandsRun(root))
	}
}

func TestBatchRejectsAllWithOneReason(t *testing.T) {
	b := newInboxBackend()
	m, root := batchModel(t, b, batchHost(t), nil)
	tickRows(m, 0, 1, 2)
	send(m, "x")
	send(m, "l", "a", "t", "e", "r")
	send(m, "ctrl+s")
	contains(t, m, "Reject 3 proposals?")
	send(m, "y")
	want := refs("proposal reject h-0005 --reason later --output json", "proposal reject h-0006 --reason later --output json",
		"proposal reject p-0001 --reason later --output json --engine rootless:alice")
	if got := commandsRun(root); !slices.Equal(got, want) {
		t.Fatalf("ran %v, want %v", got, want)
	}
}

func TestBatchDropsTicksOfClosedProposalsAndTicksNone(t *testing.T) {
	b := newInboxBackend()
	m := inboxModel(t, b, demoHostProposals(t))
	tickRows(m, 0, 4) // the fifth row is closed
	if m.tickedCount() != 1 {
		t.Fatalf("%d ticked, want 1", m.tickedCount())
	}
	b.list[1].State = control.ProposalRejected
	send(m, "R")
	if m.tickedCount() != 0 {
		t.Fatalf("%d ticked after it closed", m.tickedCount())
	}
}

// The other two pages tick and decide the same way.
func TestBatchOnDeploymentAndHostPages(t *testing.T) {
	b := newInboxBackend()
	m, root := batchModel(t, b, demoHostProposals(t), nil)
	send(m, "go:proposals", "space", "y", "y")
	if got := commandsRun(root); len(got) != 1 {
		t.Fatalf("ran %v", got)
	}
	m, root = batchModel(t, newInboxBackend(), demoHostProposals(t), nil)
	send(m, "go:system")
	toProposalsPage(t, m, demoHostProposals(t))
	send(m, "space", "x", "ctrl+s", "y")
	if got := commandsRun(root); len(got) != 1 || !strings.HasPrefix(got[0], "proposal reject h-0001") {
		t.Fatalf("ran %v", got)
	}
}

// The list with ticks and its hint line, and the question with a proposal that is not included.
func TestGoldenBatch(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			for _, asked := range []bool{false, true} {
				prefix := "proposals.ticked"
				if asked {
					prefix = "proposals.batch"
				}
				t.Run(prefix+"."+name+"."+size, func(t *testing.T) {
					m := inboxModelIn(t, lang, newInboxBackend(), demoHostProposals(t), dim[0], dim[1])
					m.msgs.Drop()
					tickRows(m, 0, 1, 2)
					if asked {
						send(m, "y")
					}
					screen := m.render()
					checkScreen(t, screen, dim[0], dim[1])
					checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}

// The countermeasures of a suspicion run so that the login ends last, whatever the order of the list, and one that has
// nothing left to change does not stop the others.
func TestBatchEndsTheSessionLastAndGoesOnWhenNothingIsLeftToChange(t *testing.T) {
	h := demoHostProposals(t)
	demo := h.list[0]
	h.list = nil
	for i, c := range []control.ProposalHostChange{
		{Action: hostchange.ActionSessionEnd, Args: []string{"demo", "42", "2030-01-02T03:04:05Z"}},
		{Action: hostchange.ActionAddressBlock, Args: []string{"192.0.2.50", "24h"}},
		{Action: hostchange.ActionUserLock, Args: []string{"demo"}},
		{Action: hostchange.ActionUserRemoveKey, Args: []string{"demo", "SHA256:" + strings.Repeat("A", 43)}},
	} {
		p := demo
		p.ID = "h-010" + string(rune('0'+i))
		p.Fingerprint, p.Origin, p.SubmitterName, p.Expires = "fp-"+p.ID, control.ProposalOriginQhost, control.ProposalQhostName, at(30, i, 0)
		h.list, h.content[p.ID] = append(h.list, p), c
	}
	m, root := batchModel(t, &inboxBackend{fakeBackend: twoEnginesBackend()}, h, nil)
	reports := root.reports
	root.reports = func(argv []string) string {
		if slices.Contains(argv, "h-0102") {
			raw, _ := json.Marshal(hostReport{Result: hostchange.ResultUnchanged})
			return string(raw)
		}
		return reports(argv)
	}
	tickRows(m, 0, 1, 2, 3)
	send(m, "y", "y")
	var ran []string
	for _, c := range commandsRun(root) {
		ran = append(ran, strings.Fields(c)[3])
	}
	if want := refs("h-0102", "h-0103", "h-0101", "h-0100"); !slices.Equal(ran, want) {
		t.Fatalf("ran %v, want %v", ran, want)
	}
	contains(t, m, "4 done, 0 failed")
}
