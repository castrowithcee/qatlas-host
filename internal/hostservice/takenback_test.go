package hostservice

import (
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

const testOriginalID = "20300102T020304.000000Z-aabbcc"

func recordTakeBack(t *testing.T, result string) []byte {
	t.Helper()
	var peer atomic.Uint32
	sender := &fakeSender{}
	e := startNotify(t, &peer, sender)
	if err := e.do(control.NotifyAddCommand, inventedWebhook("ops"), nil); err != nil {
		t.Fatal(err)
	}
	args := control.HostRecordArgs{Action: "demo.set", Result: result, JournalID: testJournalID, UndoOf: testOriginalID,
		Deadline: true, TakenBack: "Set alpha to new.\nsecond line"}
	if err := e.do(control.HostRecordCommand, args, nil); err != nil {
		t.Fatal(err)
	}
	// The webhook gets the event at once, without waiting for a collection window.
	testwait.Until(t, 5*time.Second, "the message", func() bool { return len(sender.messages()) == 1 })
	m := sender.messages()[0].msg
	if m.Event != notifier.EventChangeTakenBack {
		t.Fatalf("event %q", m.Event)
	}
	return m.JSON
}

func TestTakeBackAfterTheDeadlineIsReportedAtOnce(t *testing.T) {
	var b struct {
		Action, Sentence, Cause string
		JournalID               string `json:"journal_id"`
	}
	raw := recordTakeBack(t, control.HostResultApplied)
	if err := json.Unmarshal(raw, &b); err != nil || b.Action != "demo.set" || b.Sentence != "Set alpha to new. second line" ||
		b.JournalID != testOriginalID || b.Cause != "" {
		t.Fatalf("%s, %v", raw, err)
	}
}

func TestFailedTakeBackIsReportedAtOnceWithItsCause(t *testing.T) {
	var b struct{ Cause string }
	for _, result := range []string{control.HostResultFailed, control.HostResultRestored} {
		raw := recordTakeBack(t, result)
		if err := json.Unmarshal(raw, &b); err != nil || b.Cause != notifier.CauseRevertFailed {
			t.Fatalf("%s: %s, %v", result, raw, err)
		}
	}
}

func TestADeadlineEntryNeedsTheChangeItTakesBack(t *testing.T) {
	e := start(t, 0)
	args := control.HostRecordArgs{Action: "demo.set", Result: control.HostResultApplied, JournalID: testJournalID, Deadline: true}
	wantCode(t, e.do(control.HostRecordCommand, args, nil), control.CodeBadRequest)
}
