package proposals

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// normalizeNamed accepts a name and an optional stack, like a kind that names a stack.
func normalizeNamed(_ context.Context, kind string, content json.RawMessage) (any, *control.Error) {
	var c struct {
		Name  string `json:"name"`
		Stack string `json:"stack,omitempty"`
	}
	if kind != kindExample || DecodeStrict(content, &c) != nil || c.Name == "" {
		return nil, Invalid("not valid")
	}
	return c, nil
}

func notifyingHarness(t *testing.T, f func(Submission)) *harness {
	t.Helper()
	h := newHarness(t)
	h.p = New(filepath.Dir(h.dir), filepath.Join(filepath.Dir(filepath.Dir(h.dir)), "passwd"), func() time.Time { return h.now },
		slog.New(slog.DiscardHandler), normalizeNamed, OnSubmitted(f))
	return h
}

// Only a proposal the store kept is reported, from a user and from a control station alike, with the stack its content
// names and nothing of the reason.
func TestOnlyAStoredProposalIsReported(t *testing.T) {
	var got []Submission
	h := notifyingHarness(t, func(s Submission) { got = append(got, s) })
	if _, err := h.submit(admin, kindExample, okContent); err != nil {
		t.Fatal(err)
	}
	if _, err := h.p.SubmitAs(context.Background(), office, control.ProposalSubmitArgs{Kind: kindExample, Reason: "private reason",
		Content: json.RawMessage(`{"name":"example-two","stack":"web"}`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.submit(admin, "unknown-kind", okContent); err == nil {
		t.Fatal("an unknown kind was stored")
	}
	if _, err := h.submit(admin, kindExample, `{"nonsense":true}`); err == nil {
		t.Fatal("invalid content was stored")
	}
	if len(got) != 2 {
		t.Fatalf("reports = %+v", got)
	}
	if got[0].Station != "" || got[0].Kind != kindExample || got[0].Stack != "" || got[0].Sender == "" || !got[0].Expires.Equal(h.now.Add(control.ProposalLifetime)) {
		t.Fatalf("user = %+v", got[0])
	}
	if got[1].Station != "office" || got[1].Stack != "web" {
		t.Fatalf("station = %+v", got[1])
	}
}

func TestAFailingReportDoesNotFailTheSubmission(t *testing.T) {
	h := notifyingHarness(t, func(Submission) { panic("the channels are gone") })
	info, err := h.submit(admin, kindExample, okContent)
	if err != nil {
		t.Fatalf("submit = %v", err)
	}
	if _, err := os.Stat(filepath.Join(h.p.dir, info.ID+".json")); err != nil {
		t.Fatalf("the proposal was not stored: %v", err)
	}
}
