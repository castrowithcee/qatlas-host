package hostservice

import (
	"crypto/rand"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// startBetween is the service of a station coupled as giver to the host a and as taker to the host b.
func startBetween(t *testing.T) (e env, a, b *pairclienttest.HandoverHost) {
	t.Helper()
	area := areaFile(t, true)
	e = startCfg(t, func(net.Conn) (uint32, error) { return 4100, nil }, func(stateDir string, c *Config) {
		if err := os.MkdirAll(stateDir, 0o700); err != nil {
			t.Fatal(err)
		}
		files := pairings.Folder(stateDir)
		key, err := pairings.LoadOrCreateKey(files)
		if err != nil {
			t.Fatal(err)
		}
		a, b = pairclienttest.StartHandoverHost(t, key.PublicKey(), control.EngineSystem), pairclienttest.StartHandoverHost(t, key.PublicKey(), control.EngineSystem)
		for id, h := range map[string]*pairclienttest.HandoverHost{"giver": a, "taker": b} {
			if err := pairings.Open(files).Add(h.Pairing(id)); err != nil {
				t.Fatal(err)
			}
		}
		c.areaFile = area
		c.hostsTicker = func(time.Duration) (<-chan time.Time, func()) { return make(chan time.Time), func() {} }
	})
	return e, a, b
}

func TestTheHostServiceLeadsAHandoverAndTransfersInTheBackground(t *testing.T) {
	e, a, b := startBetween(t)
	name := func(h *pairclienttest.HandoverHost) string { return net.JoinHostPort(h.Address, itoa(h.Port)) }
	ask := func(command string, args any) control.ControlHandover {
		t.Helper()
		var st control.ControlHandover
		if err := e.do(command, args, &st); err != nil {
			t.Fatalf("%s: %v", command, err)
		}
		return st
	}
	st := ask(control.ControlHandoverStartCommand, control.ControlHandoverStartArgs{Stack: pairclienttest.HandoverStack, Source: name(a), Target: name(b)})
	archive := make([]byte, control.HandoverPieceBytes+1)
	_, _ = rand.Read(archive)
	a.Export(st.ID, archive)
	args := control.ControlHandoverArgs{ID: st.ID, Source: name(a), Target: name(b)}
	if st = ask(control.ControlHandoverContinueCommand, args); !st.Transferring {
		t.Fatalf("%+v", st)
	}
	testwait.Until(t, time.Minute, "the end of the transfer", func() bool {
		return ask(control.ControlHandoverShowCommand, args).Next == control.HandoverNextProposeImport
	})
	if st = ask(control.ControlHandoverCancelCommand, args); st.Target.State != control.HandoverEnded {
		t.Fatalf("%+v", st)
	}
	seen := map[string]bool{}
	for _, r := range e.entries(t) {
		if strings.HasPrefix(r.Entry.Action, "control.handover.") {
			seen[r.Entry.Action] = true
			if r.Entry.Station != "giver" || r.Entry.Result != auditlog.ResultSuccess {
				t.Errorf("entry %+v", r.Entry)
			}
		}
	}
	if len(seen) != 4 {
		t.Errorf("the log names %v", seen)
	}
	noSecretInLog(t, e, a.Receipt(), st.Fingerprint, name(a))
	if err := e.do(control.ControlHandoverShowCommand, map[string]string{"id": st.ID, "receipt": "x"}, nil); err == nil {
		t.Error("an unknown argument passed")
	}
}
