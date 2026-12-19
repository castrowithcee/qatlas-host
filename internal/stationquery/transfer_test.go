package stationquery

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// carried is a transfer between two hosts whose source has the archive.
type carried struct {
	HandoverTransfer
	t        *testing.T
	a, b     *pairclienttest.HandoverHost
	archive  []byte
	waits    []time.Duration
	received []int64
}

func newCarried(t *testing.T) *carried {
	t.Helper()
	keys := newKeys(t)
	c := &carried{t: t, a: pairclienttest.StartHandoverHost(t, keys.Current.PublicKey(), control.EngineSystem), b: pairclienttest.StartHandoverHost(t, keys.Current.PublicKey(), control.EngineSystem),
		archive: make([]byte, 3*control.HandoverPieceBytes+1)}
	_, _ = rand.Read(c.archive)
	a, b := c.a.Pairing("office"), c.b.Pairing("office")
	open, err := Handover(t.Context(), b, keys, control.StationHandoverOpenCommand, control.StationHandoverOpenArgs{Stack: pairclienttest.HandoverStack, Engine: control.EngineSystem, SourceName: "old"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Handover(t.Context(), a, keys, control.StationHandoverExportCommand, control.StationHandoverExportArgs{ID: open.ID, Stack: pairclienttest.HandoverStack,
		Engine: control.EngineSystem, Recipient: open.Recipient, TargetName: "new"}); err != nil {
		t.Fatal(err)
	}
	c.a.Export(open.ID, c.archive)
	c.HandoverTransfer = HandoverTransfer{ID: open.ID, Source: HandoverEnd{a, control.EngineSystem}, Target: HandoverEnd{b, control.EngineSystem},
		Keys: func() (pairings.Keys, error) { return keys, nil },
		Progress: func(received, _ int64, waiting bool) {
			if !waiting {
				c.received = append(c.received, received)
			}
		},
		wait: func(ctx context.Context, d time.Duration) error { c.waits = append(c.waits, d); return ctx.Err() }}
	return c
}

func (c *carried) arrived() {
	c.t.Helper()
	found, _ := filepath.Glob(filepath.Join(c.b.Manager.StateDir, "*", c.ID, "*"))
	for _, f := range found {
		if raw, _ := os.ReadFile(f); string(raw) == string(c.archive) {
			return
		}
	}
	c.t.Fatalf("the target has another archive than the source: %v", found)
}

func (c *carried) wantFailure(err error, side string, reason Reason, code string) {
	c.t.Helper()
	var e *TransferError
	if !errors.As(err, &e) || e.Side != side || e.Err.Reason != reason || e.Err.Code != code {
		c.t.Fatalf("error %v, want %s on the %s (%s)", err, reason, side, code)
	}
}

// nth changes the nth answer to question.
func nth(question string, n int, change func(answer []byte) []byte) func(string, []byte) []byte {
	seen := 0
	return func(q string, answer []byte) []byte {
		if q == question {
			if seen++; seen == n {
				return change(answer)
			}
		}
		return answer
	}
}

func lost([]byte) []byte { return pairclienttest.BrokenAnswer }

func TestATransferGoesOnWhereItBrokeOff(t *testing.T) {
	c := newCarried(t)
	c.a.Change(nth(control.StationHandoverReadCommand, 2, lost))
	c.b.Change(nth(control.StationHandoverWriteCommand, 3, lost))
	if err := c.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	c.arrived()
	if len(c.waits) != 2 || c.received[len(c.received)-1] != int64(len(c.archive)) {
		t.Errorf("waits %v, received %v", c.waits, c.received)
	}
	reads := 0
	for _, q := range c.a.Asked() {
		if q == control.StationHandoverReadCommand {
			reads++
		}
	}
	// Four pieces, one of which was read twice; the piece whose answer was lost on the target is there already.
	if reads != 5 {
		t.Errorf("%d pieces were read", reads)
	}
	// The whole archive is there, so nothing is sent again.
	if err := c.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestATransferGivesUpAfterManyTriesWithoutProgress(t *testing.T) {
	c := newCarried(t)
	c.a.Down.Store(true)
	c.wantFailure(c.Run(t.Context()), control.HandoverSource, ReasonNoConnection, "")
	if len(c.waits) != maxTransferTries || c.waits[0] != time.Second || c.waits[len(c.waits)-1] != time.Minute {
		t.Errorf("waits %v", c.waits)
	}
}

func TestATransferEndsWithItsContextAtOnce(t *testing.T) {
	c := newCarried(t)
	ctx, cancel := context.WithCancel(t.Context())
	c.b.Change(func(q string, answer []byte) []byte {
		if q == control.StationHandoverWriteCommand {
			cancel()
			return nil // the host stays silent
		}
		return answer
	})
	if err := c.Run(ctx); !errors.Is(err, context.Canceled) || len(c.waits) != 0 {
		t.Fatalf("%v after %v", err, c.waits)
	}
}

func TestATransferStopsWhenAHostNamesAnotherArchive(t *testing.T) {
	other := strings.Repeat("0a", 32)
	swap := func(answer []byte) []byte {
		var resp control.Response
		_ = json.Unmarshal(answer, &resp)
		var fields map[string]any
		_ = json.Unmarshal(resp.Result, &fields)
		fields["sha256"] = other
		raw, _ := json.Marshal(fields)
		return []byte(okAnswer(string(raw)))
	}
	c := newCarried(t)
	c.a.Change(nth(control.StationHandoverReadCommand, 2, swap))
	c.wantFailure(c.Run(t.Context()), control.HandoverSource, ReasonChanged, "")
	c = newCarried(t)
	c.b.Change(nth(control.StationHandoverWriteCommand, 2, swap))
	c.wantFailure(c.Run(t.Context()), control.HandoverTarget, ReasonChanged, "")
}

// flip changes the data of a piece and nothing else.
func flip(answer []byte) []byte {
	var resp control.Response
	_ = json.Unmarshal(answer, &resp)
	var p control.StationHandoverPiece
	_ = json.Unmarshal(resp.Result, &p)
	p.Data[0] ^= 1
	raw, _ := json.Marshal(p)
	return []byte(okAnswer(string(raw)))
}

func TestAnArchiveWithAnotherChecksumIsSentAgainOnce(t *testing.T) {
	c := newCarried(t)
	c.a.Change(nth(control.StationHandoverReadCommand, 1, flip))
	if err := c.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	c.arrived()

	c = newCarried(t)
	c.a.Change(func(q string, answer []byte) []byte {
		if q == control.StationHandoverReadCommand {
			return flip(answer)
		}
		return answer
	})
	c.wantFailure(c.Run(t.Context()), control.HandoverTarget, ReasonRefused, control.CodeHandoverChecksum)
	if len(c.waits) != 1 {
		t.Errorf("waits %v", c.waits)
	}
}

func TestATransferNeedsTheRightStatesOnBothHosts(t *testing.T) {
	c := newCarried(t)
	args := control.StationHandoverArgs{ID: c.ID, Engine: control.EngineSystem}
	keys, _ := c.Keys()
	if _, err := Handover(t.Context(), c.Source.Pairing, keys, control.StationHandoverEndCommand, args); err != nil {
		t.Fatal(err)
	}
	c.wantFailure(c.Run(t.Context()), control.HandoverSource, ReasonRefused, control.CodeHandoverState)
	if _, err := Handover(t.Context(), c.Target.Pairing, keys, control.StationHandoverEndCommand, args); err != nil {
		t.Fatal(err)
	}
	c.wantFailure(c.Run(t.Context()), control.HandoverTarget, ReasonRefused, control.CodeHandoverState)
	c.b.Older.Store(true)
	c.wantFailure(c.Run(t.Context()), control.HandoverTarget, ReasonUnsupported, "")
	if len(c.waits) != 0 {
		t.Errorf("waits %v for what does not pass", c.waits)
	}
}

func TestAnAnswerAboutAnotherHandoverIsNone(t *testing.T) {
	keys := newKeys(t)
	args := control.StationHandoverArgs{ID: "m-" + strings.Repeat("0a", 16), Engine: control.EngineSystem}
	_, p := proposeFixture(t, []byte(okAnswer(`{"id":"m-`+strings.Repeat("0b", 16)+`","state":"open","recipient":"age1`+strings.Repeat("q", 58)+`","expires":"2030-01-01T00:00:00Z"}`)), keys.Current)
	_, err := Handover(t.Context(), p, keys, control.StationHandoverStatusCommand, args)
	wantReason(t, err, ReasonInvalidAnswer)
	_, err = Handover(t.Context(), p, keys, control.StationHandoverEndCommand, args)
	wantReason(t, err, ReasonUnclear)
}
