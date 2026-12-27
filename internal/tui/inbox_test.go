package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

const inboxAlice = "rootless:alice"

// inboxBackend keeps window proposals of two deploy services, which give the same IDs; a rejection changes the
// state at the service it reaches.
type inboxBackend struct {
	*fakeBackend
	list []control.ProposalInfo
	// decisions are the calls that decide, with the engine they reached.
	decisions []string
	// silent are the engines whose service gives no answer.
	silent []control.EngineNotChecked
	// changed makes the next read of every proposal answer another fingerprint.
	changed bool
}

func newInboxBackend() *inboxBackend {
	b := &inboxBackend{fakeBackend: twoEnginesBackend()}
	info := func(engine, id string, day int) control.ProposalInfo {
		s := at(day, 12, 0)
		return control.ProposalInfo{ID: id, Engine: engine, Kind: control.ProposalKindWindow, State: control.ProposalOpen,
			Fingerprint: "fp-" + engine + id, SubmitterName: "ana", Submitted: s, Expires: s.Add(control.ProposalLifetime)}
	}
	b.list = []control.ProposalInfo{info(control.EngineSystem, "p-0001", 30), info(inboxAlice, "p-0001", 29)}
	return b
}

func (b *inboxBackend) ProposalList(context.Context) (control.ProposalListResult, error) {
	return control.ProposalListResult{Proposals: slices.Clone(b.list), NotChecked: b.silent}, nil
}

func (b *inboxBackend) ProposalShow(ctx context.Context, id string) (control.ProposalShowResult, error) {
	for _, p := range b.list {
		if p.ID == id && p.Engine == EngineOf(ctx) {
			if b.changed {
				p.Fingerprint += "-new"
			}
			return control.ProposalShowResult{ProposalInfo: p, Content: []byte(`{"start":"04:00"}`)}, nil
		}
	}
	return control.ProposalShowResult{}, control.NewError(control.CodeNotFound, "no such proposal")
}

func (b *inboxBackend) ProposalReject(ctx context.Context, args control.ProposalRejectArgs) (control.ProposalInfo, error) {
	b.decisions = append(b.decisions, "reject "+args.ID+" @"+EngineOf(ctx))
	for i, p := range b.list {
		if p.ID == args.ID && p.Engine == EngineOf(ctx) {
			b.list[i].State = control.ProposalRejected
		}
	}
	return control.ProposalInfo{ID: args.ID}, nil
}

func (b *inboxBackend) ProposalApprove(ctx context.Context, args control.ProposalApproveArgs) (control.ProposalInfo, error) {
	b.decisions = append(b.decisions, "approve "+args.ID+" "+args.Fingerprint+" @"+EngineOf(ctx))
	return control.ProposalInfo{ID: args.ID}, nil
}

func (b *inboxBackend) ProposalResult(ctx context.Context, args control.ProposalResultArgs) (control.ProposalInfo, error) {
	for i, p := range b.list {
		if p.ID == args.ID && p.Engine == EngineOf(ctx) && args.Applied {
			b.list[i].State = control.ProposalApplied
		}
	}
	return control.ProposalInfo{ID: args.ID}, nil
}

// inboxModel is a model run as root on b with the host proposals h, on Overview > Proposals.
func inboxModel(t *testing.T, b *inboxBackend, h HostProposals) *Model {
	t.Helper()
	return inboxModelIn(t, i18n.English, b, h, 140, 40)
}

func inboxModelIn(t *testing.T, lang i18n.Lang, b *inboxBackend, h HostProposals, width, height int) *Model {
	t.Helper()
	old := defaultEuid
	defaultEuid = func() int { return 0 }
	t.Cleanup(func() { defaultEuid = old })
	m := newTestModel(t, lang, b, width, height)
	m.hostProps, m.folders = h, foldersBackend().host
	send(m, "go:inbox")
	return m
}

func inboxOrder(m *Model) []string {
	var out []string
	for _, id := range m.inbox.list.Shown() {
		r := m.inbox.rows[id]
		out = append(out, r.ref.engine+"/"+r.ref.id)
	}
	return out
}

func TestInboxMergesEveryServiceAndGoesOnAfterADecision(t *testing.T) {
	b := newInboxBackend()
	m := inboxModel(t, b, demoHostProposals(t))
	// Open first, the one that expires earlier on top; the closed ones of the host follow.
	want := []string{inboxAlice + "/p-0001", "/" + propCreate, "system/p-0001", "/" + propDocker, "/" + propFolder, "/" + propLock}
	if got := inboxOrder(m); !slices.Equal(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
	contains(t, m, "Proposals (4)", "Deployment (rootless:alice)", "Deployment (system)", "Host")

	send(m, "enter", "x", "ctrl+s", "y")
	if want := []string{"reject p-0001 @" + inboxAlice}; !slices.Equal(b.decisions, want) {
		t.Fatalf("decisions %v, want %v", b.decisions, want)
	}
	// The next open one is that of the host, shown in its sheet.
	if m.modal == nil || !strings.Contains(flat(m.render()), "Proposal "+propCreate+" from ada") {
		t.Fatalf("the next proposal did not open:\n%s", m.render())
	}
}

func TestInboxRefusesAProposalThatChangedAfterTheJump(t *testing.T) {
	b := newInboxBackend()
	m := inboxModel(t, b, &fakeHostProposals{})
	send(m, "enter", "x", "ctrl+s", "y")
	if !m.pv.open || m.pv.src != control.EngineSystem || m.pv.info.Fingerprint != "fp-systemp-0001" {
		t.Fatalf("the next proposal did not open: %+v", m.pv.info)
	}
	b.changed = true
	send(m, "y", "y")
	contains(t, m, "changed since it was shown, so nothing was applied")
	if len(b.proposalApproves) != 0 || len(b.hostWindows)+len(b.windows) != 0 {
		t.Fatalf("approved %v although it changed", b.proposalApproves)
	}
}

func TestInboxClosesAfterTheLastProposal(t *testing.T) {
	b := newInboxBackend()
	b.list = b.list[:1]
	m := inboxModel(t, b, &fakeHostProposals{})
	send(m, "enter", "x", "ctrl+s", "y")
	if m.pv.open || m.modal != nil {
		t.Fatalf("something is still open:\n%s", m.render())
	}
	contains(t, m, "No open proposal is left.")
}

func TestInboxNamesAServiceThatDoesNotAnswerAndShowsTheRest(t *testing.T) {
	b := newInboxBackend()
	b.status.NotChecked = []control.EngineNotChecked{{Engine: "rootless:bob", Reason: "its deploy service is not running"}}
	h := demoHostProposals(t)
	h.err = client.ErrNotRunning
	m := inboxModel(t, b, h)
	contains(t, m, "The deploy service rootless:bob does not answer", "Host service:", "Deployment (system)")
}

func TestInboxFiltersByAreaAndSender(t *testing.T) {
	m := inboxModel(t, newInboxBackend(), demoHostProposals(t))
	send(m, "f")
	if m.set.form == nil || m.set.form.kind != formPropFilter {
		t.Fatalf("no filter form:\n%s", m.render())
	}
	m.submitInboxFilter(map[kittui.FieldID]kittui.FormValue{"area": {Choice: filterHost}, "sender": {Choice: senderPrefix + "ben"}})
	if got, want := inboxOrder(m), []string{"/" + propDocker, "/" + propLock}; !slices.Equal(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
	contains(t, m, "Filter: Host · ben")
}

// decidedProposals is the host service once the decision about propDocker ran over sudo and left it in state.
type decidedProposals struct {
	*fakeHostProposals
	root  *fakeRoot
	state string
}

func (d decidedProposals) ProposalList(ctx context.Context) (control.ProposalListResult, error) {
	res, err := d.fakeHostProposals.ProposalList(ctx)
	for i, p := range res.Proposals {
		if p.ID == propDocker && len(d.root.execs) > 0 {
			res.Proposals[i].State = d.state
		}
	}
	return res, err
}

func TestProposalsOfAnAreaGoOnAfterADecision(t *testing.T) {
	t.Run("deployment", func(t *testing.T) {
		b := newInboxBackend()
		m := inboxModel(t, b, &fakeHostProposals{})
		send(m, "go:proposals", "enter", "x", "ctrl+s", "y")
		if len(b.decisions) != 1 || !m.pv.open || "reject p-0001 @"+m.pv.src == b.decisions[0] || m.pv.info.State != control.ProposalOpen {
			t.Fatalf("the next proposal did not open:\n%s", m.render())
		}
		send(m, "x", "ctrl+s", "y")
		if m.pv.open {
			t.Fatalf("the view stays after the last one:\n%s", m.render())
		}
		contains(t, m, "No open proposal is left.")
	})
	t.Run("host", func(t *testing.T) {
		h := demoHostProposals(t)
		h.list = h.list[:2]
		m, f := systemModel(t, i18n.English, wideWidth, 40)
		toProposalsPage(t, m, h)
		m.hostProps = decidedProposals{h, f, control.ProposalRejected}
		markProposal(t, m, propDocker)
		send(m, "x", "y")
		if len(f.execs) != 1 {
			t.Fatalf("execs %v", f.execs)
		}
		if m.modal == nil || !strings.Contains(flat(m.render()), "from ada") {
			t.Fatalf("the next proposal did not open:\n%s", m.render())
		}
	})
}

func TestTheOverviewAndTheStartNoticeLeadToTheInbox(t *testing.T) {
	m := proposalModel(t, i18n.English, proposalBackend(), true, 100, 30)
	contains(t, m, "Overview > Proposals")
	send(m, "go:overview")
	i := slices.IndexFunc(m.ov.items, func(it ovItem) bool { return it.key == "card:proposals" })
	if i < 0 {
		t.Fatal("no card of the proposals")
	}
	m.ov.pick(i)
	m.setZone(kittui.ZoneRows)
	send(m, "enter")
	if m.area != areaInbox || m.page() != "overview/proposals" {
		t.Fatalf("the card leads to %s (%s)", m.area, m.page())
	}
	send(m, "esc")
	if m.area != areaOverview {
		t.Fatalf("esc leads to %s", m.area)
	}
}

func TestInboxGoesOnAfterAnApprovalOfTheHost(t *testing.T) {
	h := demoHostProposals(t)
	h.list = h.list[:2]
	f := &fakeRoot{report: appliedReport(hostchange.ActionUserSetDocker)}
	b := newInboxBackend()
	b.list = nil
	m := inboxModel(t, b, decidedProposals{h, f, control.ProposalApplied})
	m.euid, m.human, m.root = func() int { return 1000 }, func() int { return 1000 }, f.hook()
	if !m.inbox.list.Select("h:" + propDocker) {
		t.Fatalf("no row of %s: %v", propDocker, inboxOrder(m))
	}
	send(m, "y", "y")
	if len(f.execs) != 1 {
		t.Fatalf("execs %v\n%s", f.execs, m.render())
	}
	// The answer of the change is shown first; the next proposal follows when it is closed.
	contains(t, m, "Done: Apply proposal "+propDocker)
	send(m, "enter")
	if m.modal == nil || !strings.Contains(flat(m.render()), "Proposal "+propCreate+" from ada") {
		t.Fatalf("the next proposal did not open:\n%s", m.render())
	}
}

func TestInboxGoesOnAfterAnApprovalOfADeployService(t *testing.T) {
	b := newInboxBackend()
	m := inboxModel(t, b, &fakeHostProposals{})
	send(m, "enter", "y", "y")
	if want := []string{"approve p-0001 fp-" + inboxAlice + "p-0001 @" + inboxAlice}; !slices.Equal(b.decisions, want) {
		t.Fatalf("decisions %v, want %v\n%s", b.decisions, want, m.render())
	}
	if !m.pv.open || m.pv.src != control.EngineSystem || m.pv.info.State != control.ProposalOpen {
		t.Fatalf("the next proposal did not open:\n%s", m.render())
	}
}

// With Deployment hidden no other page shows the proposals of a deploy service: they stay here, to be decided.
func TestInboxKeepsTheProposalsOfAHiddenDeployment(t *testing.T) {
	b := newInboxBackend()
	m := inboxModel(t, b, &fakeHostProposals{})
	m.deploy, m.choice = &fakeDeploy{hidden: true}, AreaInfo{On: false, Chosen: true}
	m.prop.noted = false
	m.msgs.Drop()
	m.noteProposals()
	if !strings.Contains(toldNotice(m), "2 open proposals") {
		t.Fatalf("notice %q", toldNotice(m))
	}
	send(m, "go:overview", "go:inbox")
	contains(t, m, "Proposals (2)")
	send(m, "f", "enter")
	contains(t, m, "Deployment")
	send(m, "esc", "esc", "enter", "x", "ctrl+s", "y")
	if want := []string{"reject p-0001 @" + inboxAlice}; !slices.Equal(b.decisions, want) {
		t.Fatalf("decisions %v, want %v\n%s", b.decisions, want, m.render())
	}
	if !m.pv.open || m.pv.src != control.EngineSystem {
		t.Fatalf("the next proposal did not open:\n%s", m.render())
	}
}

func TestGoldenInbox(t *testing.T) {
	for _, silent := range []bool{false, true} {
		prefix := "proposals.inbox"
		if silent {
			prefix += ".silent"
		}
		for name, lang := range goldenLangs {
			for size, dim := range goldenFormSizes {
				t.Run(prefix+"."+name+"."+size, func(t *testing.T) {
					b := newInboxBackend()
					if silent {
						b.list = b.list[:1]
						b.silent = []control.EngineNotChecked{{Engine: inboxAlice, Reason: "no answer"}}
					}
					m := inboxModelIn(t, lang, b, demoHostProposals(t), dim[0], dim[1])
					// The start notice was made before the host service was wired in; it has its own goldens.
					m.msgs.Drop()
					screen := m.render()
					checkScreen(t, screen, dim[0], dim[1])
					checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}

// The lists of the services arrive one after the other: the cursor nobody moved ends on the first row in any order.
func TestInboxStartsOnTheFirstRow(t *testing.T) {
	for _, hostFirst := range []bool{true, false} {
		m := inboxModel(t, newInboxBackend(), demoHostProposals(t))
		host, deploy := m.sys.prop.items, m.snap.proposals.Proposals
		m.inbox.top, m.inbox.settled = "", false
		m.sys.prop.items, m.sys.prop.read, m.prop.list, m.prop.loaded = nil, false, nil, false
		m.fillInbox()
		fills := []func(){
			func() { m.sys.prop.items, m.sys.prop.read = host, true; m.fillInbox() },
			func() { m.snap.proposals.Proposals = deploy; m.fillProposals() },
		}
		if !hostFirst {
			slices.Reverse(fills)
		}
		for _, fill := range fills {
			fill()
		}
		if got, _ := m.inbox.list.Selected(); got != m.inbox.list.Shown()[0] {
			t.Fatalf("host first %v: the cursor is on %s, the first row is %s", hostFirst, got, m.inbox.list.Shown()[0])
		}
		m.inbox.list.Select(m.inbox.list.Shown()[1])
		want, _ := m.inbox.list.Selected()
		m.fillInbox()
		if got, _ := m.inbox.list.Selected(); got != want {
			t.Fatalf("a later read moved the cursor from %s to %s", want, got)
		}
	}
}
