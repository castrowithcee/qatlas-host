package hostservice

import (
	"context"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// startReporting starts a host service whose channels are a webhook that selected proposal-submitted, one that selected
// something else and one that selected nothing, and whose proposals come from a user of the host and a control station.
func startReporting(t *testing.T) (env, *atomic.Uint32, *fakeSender) {
	t.Helper()
	sender := &fakeSender{}
	var peer atomic.Uint32
	e := startCfg(t, func(net.Conn) (uint32, error) { return peer.Load(), nil }, func(_ string, c *Config) {
		c.notifySender = sender
		socket, _ := fakeHelper(t, result(t, struct{}{}))
		c.helperSocket = socket
		c.inviteTicker = func(time.Duration) (<-chan time.Time, func()) { return nil, func() {} }
		writeStationKeys(t, c.stationHomes[control.StationRolePropose], "office")
	})
	for _, a := range []control.NotifyAddArgs{inventedWebhook("hook", notifier.EventProposalSubmitted), inventedWebhook("quiet", notifier.EventFailed), inventedWebhook("plain")} {
		if err := e.do(control.NotifyAddCommand, a, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := setSwitch(t, e, &peer, 0, true); err != nil {
		t.Fatal(err)
	}
	return e, &peer, sender
}

// proposalMessages waits for n messages of the event and returns them.
func proposalMessages(sender *fakeSender, n int) []kitnotify.Message {
	var got []kitnotify.Message
	for deadline := testwait.Deadline(10 * time.Second); len(got) < n && time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		got = nil
		for _, m := range sender.messages() {
			if m.msg.Event == notifier.EventProposalSubmitted {
				got = append(got, m.msg)
			}
		}
	}
	return got
}

// A proposal of a user of the host and one of a control station each make one message on the channel that selected
// the event, none on another, and the message holds nothing of the content or the reason.
func TestNewHostProposalsAreReportedToTheChannelThatSelectedThem(t *testing.T) {
	e, peer, sender := startReporting(t)
	peer.Store(4100)
	cmd := validCommands()
	if err := e.do(control.ProposalSubmitCommand, commandSubmit(t, cmd), nil); err != nil {
		t.Fatal(err)
	}
	// A refused proposal is no news.
	wantCode(t, e.do(control.ProposalSubmitCommand, commandSubmit(t, map[string]any{"nonsense": 1}), nil), control.CodeInvalid)
	peer.Store(proposeUID)
	if err := ask(context.Background(), e.endpoint, "office", control.StationProposeCommand, lock, &control.StationProposal{}); err != nil {
		t.Fatal(err)
	}
	got := proposalMessages(sender, 2)
	time.Sleep(50 * time.Millisecond)
	if len(got) != 2 || len(sender.messages()) != 2 {
		t.Fatalf("messages = %d of %d, want the two proposals on one channel", len(got), len(sender.messages()))
	}
	for _, m := range got {
		all := m.Subject + m.Text + string(m.JSON)
		for _, leak := range append(cmd.Commands, cmd.Reason, "example-reader", "has left") {
			if strings.Contains(all, leak) {
				t.Errorf("the message holds %q: %s", leak, all)
			}
		}
	}
	if !strings.Contains(got[0].Text, "user example-admin") || !strings.Contains(got[1].Text, "control station office") || !strings.Contains(got[1].Text, "Overview > Proposals") {
		t.Fatalf("messages = %q / %q", got[0].Text, got[1].Text)
	}
}
