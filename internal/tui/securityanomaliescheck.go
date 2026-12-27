package tui

import (
	"slices"
	"time"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// programCheckLines say when the program files were compared last, how it ended and whether that result can be trusted.
func (m *Model) programCheckLines(width int) []string {
	c, t := m.sec.an.res.ProgramCheck, m.text
	if c == nil {
		return nil
	}
	warn := func(text string) []string { return m.wrapped(detailMargin, kittui.StyleWarn, text, width) }
	switch {
	case c.Unreadable:
		return warn(t.Lookup(textCheckUnreadable))
	case c.Outcome == "":
		return warn(t.Lookup(textCheckNever))
	}
	at := c.Finished
	if at.IsZero() {
		at = c.Started
	}
	stamp := at.In(m.loc).Format("2006-01-02 15:04")
	reason := c.Reason
	if _, ok := t.Find(textCheckReason + kittui.TextID(c.Reason)); ok {
		reason = t.Lookup(textCheckReason + kittui.TextID(c.Reason))
	}
	reason = kittui.Escape(reason)
	var lines []string
	switch c.Outcome {
	case "started":
		lines = m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textCheckStarted, stamp), width)
	case "complete":
		lines = m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textCheckComplete, stamp, c.Compared), width)
	case "incomplete":
		lines = warn(t.Lookup(textCheckIncomplete, stamp, reason))
	default:
		lines = warn(t.Lookup(textCheckFailed, stamp, reason))
	}
	if c.Stale {
		lines = slices.Concat(lines, warn(t.Lookup(textCheckStale, int(time.Duration(c.AgeSeconds)*time.Second/time.Hour))))
	}
	return lines
}
