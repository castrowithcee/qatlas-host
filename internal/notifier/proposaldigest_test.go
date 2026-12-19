package notifier_test

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// Proposals of one sender for one stack stay separate in the collection, none settles another or an event beside it,
// and the message counts them.
func TestProposalsOfOneSenderAreCountedInOneMessage(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat"), notifier.Channel{Name: "quiet", Type: notifier.TypeSlack, Events: []string{notifier.EventFailed}},
		notifier.Channel{Name: "hook", Type: notifier.TypeWebhook, Events: []string{notifier.EventProposalSubmitted}})
	expires := digestStart.Add(14 * 24 * time.Hour)
	same := func() notifier.Event {
		return notifier.NewProposalEvent(notifier.AreaDeploy, "stack-settings", "alice", "", "web", expires)
	}
	r.collect(same())
	r.clock.Advance(time.Minute)
	r.collect(same())
	r.collect(notifier.Event{Type: notifier.EventContainerFailed, Stack: "web", Kind: "exited", Container: "web-app-1"})
	r.collect(notifier.Event{Type: notifier.EventRecovered, Stack: "web", Kind: "exited", Container: "web-app-1"})
	r.collect(notifier.NewProposalEvent(notifier.AreaHost, "host-change", "alice", "ctl-1", "", expires))
	// Never at once, whatever the channel: the webhook gets one message for each, the others wait.
	if got := r.awaitMessages("hook", 3); strings.Contains(got[0].Text, "3 new") {
		t.Fatalf("webhook = %+v", got[0])
	}
	if got := r.send.messages("chat"); len(got) != 0 {
		t.Fatalf("sent before the collection time: %+v", got)
	}
	r.clock.Advance(4 * time.Minute)
	m := r.awaitMessages("chat", 1)[0]
	if strings.Count(m.Text, "new proposal stack-settings from user alice") != 2 || !strings.Contains(m.Text, "new proposal host-change from control station ctl-1") ||
		!strings.Contains(m.Text, "3 new proposals. Decide in Overview > Proposals.") || !strings.Contains(m.Text, "Left out: 2 events") {
		t.Fatalf("digest = %q\n%s", m.Subject, m.Text)
	}
	if got := r.send.messages("quiet"); len(got) != 0 {
		t.Fatalf("a channel without the event got %+v", got)
	}
}
