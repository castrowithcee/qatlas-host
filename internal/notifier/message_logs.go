package notifier

import (
	"slices"
	"unicode/utf16"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"
)

// textMargin is kept free below the limit of the kit, because the kit redacts the text before it cuts it and
// a replacement can be longer than the value.
const textMargin = 100

// MessageWithLogs is Message for a channel that turned log lines on. The text of every channel kind is cut by
// the kit at MaxText from the end, which would take the run log hint first. So the log lines are shortened
// here, from the top, container by container, until the text fits; the findings and the hint stay whole. The
// JSON body of a webhook keeps all lines.
func MessageWithLogs(ev Event) kitnotify.Message {
	ev.SendLogs = true
	full := WithHostLine(Message(ev), ev)
	m := full
	ev.Findings = slices.Clone(ev.Findings)
	for i := range ev.Findings {
		ev.Findings[i].Lines = slices.Clone(ev.Findings[i].Lines)
	}
	for textUnits(m) > kitnotify.MaxText-textMargin && dropOldest(ev.Findings) {
		m = WithHostLine(Message(ev), ev)
	}
	m.JSON = full.JSON
	return m
}

// dropOldest removes the oldest line of the container that shows the most and tells whether there was one.
func dropOldest(fs []Finding) bool {
	best := -1
	for i, f := range fs {
		if len(f.Lines) > 0 && (best < 0 || len(f.Lines) > len(fs[best].Lines)) {
			best = i
		}
	}
	if best < 0 {
		return false
	}
	fs[best].Lines = fs[best].Lines[1:]
	fs[best].Omitted++
	return true
}

// textUnits counts what a chat service counts of subject and text: UTF-16 code units.
func textUnits(m kitnotify.Message) int {
	n := 0
	for _, r := range m.Subject + "\n" + m.Text {
		n += utf16.RuneLen(r)
	}
	return n
}
