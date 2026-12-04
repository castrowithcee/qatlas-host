package service

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

func holdHarness(t *testing.T, st control.StackStatus) *proposalHarness {
	h := newProposalHarness(t)
	h.hooks.stackKnown = func(name string) bool { return name == "web" }
	h.hooks.stackStatus = func(name string) (control.StackStatus, bool) { return st, name == "web" }
	return h
}

func TestStackHoldProposalIsStoredWithTheStateOfTheMark(t *testing.T) {
	since := time.Date(2030, 1, 9, 8, 0, 0, 0, time.UTC)
	paused := control.StackStatus{Name: "web", OperatorPause: &control.HoldInfo{Since: since},
		Paused: &control.PauseInfo{Since: since, Run: "run-1", Reason: "rollback failed"}}
	for action, st := range map[string]control.StackStatus{
		control.HoldActionPause:   {Name: "web"},
		control.HoldActionUnpause: paused,
		control.HoldActionPin:     {Name: "web"},
		control.HoldActionUnpin:   {Name: "web", Pinned: &control.HoldInfo{Since: since}},
		control.HoldActionResume:  paused,
	} {
		t.Run(action, func(t *testing.T) {
			h := holdHarness(t, st)
			info, err := h.submit(admin, control.ProposalKindStackHold, `{"stack":"web","action":"`+action+`","reason":"why"}`)
			if err != nil {
				t.Fatal(err)
			}
			got, err := h.show(info.ID)
			if err != nil {
				t.Fatal(err)
			}
			var c control.ProposalStackHold
			if err := json.Unmarshal(got.Content, &c); err != nil {
				t.Fatal(err)
			}
			if c.Stack != "web" || c.Action != action || c.Reason != "why" || c.Base != control.HoldBase(action, st) || c.Base == "" {
				t.Fatalf("content = %s", got.Content)
			}
		})
	}
}

func TestStackHoldProposalRefusals(t *testing.T) {
	since := &control.HoldInfo{Since: time.Date(2030, 1, 9, 8, 0, 0, 0, time.UTC)}
	h := holdHarness(t, control.StackStatus{Name: "web", OperatorPause: since, Pinned: since})
	for name, tc := range map[string]struct{ content, code string }{
		"pause when paused":      {`{"stack":"web","action":"pause"}`, control.CodeInvalid},
		"pin when pinned":        {`{"stack":"web","action":"pin"}`, control.CodeInvalid},
		"resume when not paused": {`{"stack":"web","action":"resume"}`, control.CodeInvalid},
		"unknown stack":          {`{"stack":"other","action":"unpause"}`, control.CodeNoSuchStack},
		"bad stack name":         {`{"stack":"../web","action":"unpause"}`, control.CodeInvalid},
		"no stack":               {`{"action":"unpause"}`, control.CodeInvalid},
		"unknown action":         {`{"stack":"web","action":"stop"}`, control.CodeInvalid},
		"no action":              {`{"stack":"web"}`, control.CodeInvalid},
		"unknown field":          {`{"stack":"web","action":"unpause","command":"true"}`, control.CodeInvalid},
		"base from submitter":    {`{"stack":"web","action":"unpause","base":"off"}`, control.CodeInvalid},
		"control in reason":      {"{\"stack\":\"web\",\"action\":\"unpause\",\"reason\":\"a\\u001bb\"}", control.CodeInvalid},
		"long reason":            {`{"stack":"web","action":"unpause","reason":"` + strings.Repeat("x", control.ProposalMaxReasonChars+1) + `"}`, control.CodeInvalid},
		"trailing data":          {`{"stack":"web","action":"unpause"} {}`, control.CodeInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := h.submit(admin, control.ProposalKindStackHold, tc.content)
			if codeOf(t, err) != tc.code {
				t.Fatalf("err = %v", err)
			}
		})
	}
	if _, err := h.submit(admin, control.ProposalKindStackHold, `{"stack":"web","action":"unpin"}`); err != nil {
		t.Fatal(err)
	}
}

// An older program has no normalizer for the kind and still lists and shows a stored proposal of it; it only
// cannot approve it, which the command line refuses by kind.
func TestStackHoldProposalIsReadByAProgramThatDoesNotKnowTheKind(t *testing.T) {
	h := holdHarness(t, control.StackStatus{Name: "web"})
	info, err := h.submit(admin, control.ProposalKindStackHold, `{"stack":"web","action":"pause"}`)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(h.dir)
	old := proposals.New(dir, filepath.Join(filepath.Dir(dir), "passwd"), func() time.Time { return h.now }, h.hooks.log,
		func(_ context.Context, kind string, _ json.RawMessage) (any, *control.Error) {
			return nil, invalid("unknown proposal kind %q", kind)
		})
	v, err := old.List(context.Background(), nil)
	res := v.(control.ProposalListResult)
	if err != nil || len(res.Proposals) != 1 || res.Proposals[0].Kind != control.ProposalKindStackHold ||
		res.Proposals[0].Fingerprint != info.Fingerprint || len(res.Unreadable) != 0 {
		t.Fatalf("list = %+v, %v", res, err)
	}
	raw, _ := json.Marshal(control.ProposalIDArgs{ID: info.ID})
	if _, err := old.Show(context.Background(), raw); err != nil {
		t.Fatal(err)
	}
}
