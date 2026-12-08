package hostservice

import (
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// maxTakenBackSentence bounds the sentence of a change in the message; the root helper sends a sentence of its
// own journal, so this only keeps a message short.
const maxTakenBackSentence = 300

// reportTakeBack tells the channels of the host at once that the root helper took a change back after its
// deadline, or failed to. The root helper has no network, so it reports through the entry it records anyway.
func (s *server) reportTakeBack(a control.HostRecordArgs) {
	if s.notify == nil {
		return
	}
	sentence := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, a.TakenBack)
	if r := []rune(sentence); len(r) > maxTakenBackSentence {
		sentence = string(r[:maxTakenBackSentence]) + "..."
	}
	ev := notifier.Event{Type: notifier.EventChangeTakenBack, Action: a.Action, Sentence: sentence, JournalID: a.UndoOf, Time: s.now().UTC()}
	if a.Result != control.HostResultApplied {
		ev.Cause = notifier.CauseRevertFailed
	}
	s.notify.submit(ev)
}
