package hostservice

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// movingService is a host service that leads a move of two stacks from a to b, with what it keeps in state.
type movingService struct {
	env
	t           *testing.T
	state, area string
	a, b        *pairclienttest.HandoverHost
	id          string
}

func newMovingService(t *testing.T) *movingService {
	t.Helper()
	m := &movingService{t: t, state: t.TempDir(), area: areaFile(t, true)}
	files := pairings.Folder(m.state)
	key, err := pairings.LoadOrCreateKey(files)
	if err != nil {
		t.Fatal(err)
	}
	m.a, m.b = pairclienttest.StartHandoverHost(t, key.PublicKey(), control.EngineSystem), pairclienttest.StartHandoverHost(t, key.PublicKey(), control.EngineSystem)
	m.a.AddStack("blog")
	for id, h := range map[string]*pairclienttest.HandoverHost{"giver": m.a, "taker": m.b} {
		if err := pairings.Open(files).Add(h.Pairing(id)); err != nil {
			t.Fatal(err)
		}
	}
	m.start()
	return m
}

func (m *movingService) start() {
	m.t.Helper()
	m.env = startCfg(m.t, func(net.Conn) (uint32, error) { return 4100, nil }, func(_ string, c *Config) {
		c.StateDir, c.areaFile = m.state, m.area
		c.hostsTicker = func(time.Duration) (<-chan time.Time, func()) { return make(chan time.Time), func() {} }
		c.moveTimer = func(time.Duration) <-chan time.Time { return time.After(20 * time.Millisecond) }
	})
	m.stateDir = m.state
}

func (m *movingService) ask(command string, args any) control.ControlMove {
	m.t.Helper()
	var got control.ControlMove
	if err := m.do(command, args, &got); err != nil {
		m.t.Fatalf("%s: %v", command, err)
	}
	return got
}

// until waits for the step of the stack i and asks nothing but show.
func (m *movingService) until(i int, step string) control.ControlMoveProgress {
	m.t.Helper()
	var now control.ControlMove
	testwait.Until(m.t, time.Minute, "the step "+step, func() bool {
		now = m.ask(control.ControlMoveShowCommand, control.ControlMoveArgs{ID: m.id})
		if now.Stacks[i].Step == step {
			return true
		}
		if now.Stacks[i].Step == control.MoveStepBack {
			m.a.Manager.Sweep(context.Background()) // starts the stack
		}
		time.Sleep(20 * time.Millisecond)
		return false
	})
	return now.Stacks[i]
}

func TestTheHostServiceLeadsAMoveInTheBackgroundAlsoAfterARestart(t *testing.T) {
	m := newMovingService(t)
	name := func(h *pairclienttest.HandoverHost) string { return net.JoinHostPort(h.Address, itoa(h.Port)) }
	began := m.ask(control.ControlMoveStartCommand, control.ControlMovePreviewArgs{Source: name(m.a), Target: name(m.b),
		Stacks: []control.ControlMoveStack{{Stack: pairclienttest.HandoverStack}, {Stack: "blog"}}})
	if m.id = began.ID; !began.Background || began.State != control.MoveRunning {
		t.Errorf("%+v", began)
	}
	at := m.until(0, control.MoveStepApproveExport)
	m.stop()
	m.a.Export(at.Handover, []byte("an invented archive"))
	m.start()
	if again := m.until(0, control.MoveStepApproveImport); again.Handover != at.Handover || len(m.a.Handovers(pairclienttest.HandoverStack)) != 1 {
		t.Fatalf("after the restart: %+v, before %s", again, at.Handover)
	}
	m.b.Decide(at.Handover, control.ProposalRejected)
	if at = m.until(0, control.MoveStepOver); at.Result != control.MoveResultStays || at.Reason != control.MoveReasonRejected {
		t.Fatalf("%+v", at)
	}
	m.until(1, control.MoveStepApproveExport)
	m.ask(control.ControlMoveCancelCommand, control.ControlMoveArgs{ID: m.id})
	if at = m.until(1, control.MoveStepOver); at.Reason != control.MoveReasonCancelled {
		t.Fatalf("%+v", at)
	}
	m.wantKeptAndLogged()
}

func (m *movingService) wantKeptAndLogged() {
	m.t.Helper()
	var list control.ControlMoveList
	if err := m.do(control.ControlMoveListCommand, nil, &list); err != nil || len(list.Moves) != 1 || list.Moves[0].State != control.MoveOver {
		m.t.Fatalf("%+v, %v", list, err)
	}
	seen := map[string]bool{}
	for _, r := range m.entries(m.t) {
		seen[r.Entry.Action+" "+r.Entry.Station] = r.Entry.Result == auditlog.ResultSuccess
	}
	if !seen[auditlog.OperationControlMoveStart+" giver"] || !seen[auditlog.OperationControlMoveCancel+" giver"] {
		m.t.Errorf("the log names %v", seen)
	}
}
