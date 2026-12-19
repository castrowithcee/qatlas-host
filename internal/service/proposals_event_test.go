package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// submitEvents registers the commands like the service does, hands every event of a new proposal to the returned
// list and submits through the command.
func submitEvents(t *testing.T, panicking bool) (submit func(uid uint32, args control.ProposalSubmitArgs) error, events *[]notifier.Event) {
	t.Helper()
	dir := t.TempDir()
	passwd := filepath.Join(dir, "passwd")
	if err := os.WriteFile(passwd, []byte(inventedUsers), 0o600); err != nil {
		t.Fatal(err)
	}
	var got []notifier.Event
	h := &proposalHooks{stackKnown: func(n string) bool { return n == "web" },
		stackStatus: func(n string) (control.StackStatus, bool) { return control.StackStatus{Name: n}, n == "web" },
		submitted: func(ev notifier.Event) bool {
			if panicking {
				panic("the notice failed")
			}
			got = append(got, ev)
			return true
		}}
	h.log = slog.New(slog.DiscardHandler)
	h.ownWindow = func() (bool, error) { return true, nil }
	r := control.NewRegistry()
	now := func() time.Time { return time.Date(2030, 1, 10, 12, 0, 0, 0, time.UTC) }
	if err := registerProposalCommands(r, filepath.Join(dir, "state"), passwd, now, h); err != nil {
		t.Fatal(err)
	}
	cmd, _ := r.Lookup(control.ProposalSubmitCommand)
	return func(uid uint32, args control.ProposalSubmitArgs) error {
		raw, _ := json.Marshal(args)
		_, err := cmd.Handle(control.WithPeer(context.Background(), uid), raw)
		return err
	}, &got
}

func TestNewProposalIsReportedWithoutItsReasonOrContent(t *testing.T) {
	submit, events := submitEvents(t, false)
	const reason = "reason-text-of-the-agent"
	for range 2 {
		if err := submit(admin, control.ProposalSubmitArgs{Kind: control.ProposalKindStackHold,
			Content: json.RawMessage(`{"stack":"web","action":"pause","reason":"` + reason + `"}`), Reason: reason}); err != nil {
			t.Fatal(err)
		}
	}
	if len(*events) != 2 {
		t.Fatalf("events = %d, want one for each stored proposal", len(*events))
	}
	ev := (*events)[0]
	m := notifier.Message(ev)
	all := m.Subject + m.Text + string(m.JSON)
	if ev.Type != notifier.EventProposalSubmitted || ev.Stack != "web" || ev.Proposal.Area != notifier.AreaDeploy || ev.Proposal.Kind != control.ProposalKindStackHold ||
		ev.Proposal.Sender != "example-admin" || strings.Contains(all, reason) || strings.Contains(all, "pause") {
		t.Fatalf("event = %+v, message = %s", ev, all)
	}
	// A proposal that is refused is no news.
	n := len(*events)
	if err := submit(admin, control.ProposalSubmitArgs{Kind: control.ProposalKindStackHold, Content: json.RawMessage(`{"stack":"nope","action":"pause"}`)}); err == nil {
		t.Fatal("an unknown stack was stored")
	}
	if err := submit(admin, control.ProposalSubmitArgs{Kind: "no-such-kind", Content: json.RawMessage(`{}`)}); err == nil {
		t.Fatal("an unknown kind was stored")
	}
	if len(*events) != n {
		t.Fatalf("a refused proposal was reported: %d events", len(*events))
	}
}

func TestFailingNoticeNeverFailsTheSubmission(t *testing.T) {
	submit, _ := submitEvents(t, true)
	if err := submit(admin, control.ProposalSubmitArgs{Kind: control.ProposalKindWindowReset, Content: json.RawMessage(`{}`)}); err != nil {
		t.Fatalf("submit = %v", err)
	}
}
