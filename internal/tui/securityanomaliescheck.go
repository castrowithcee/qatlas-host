package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// programCheckLines say when the program files were compared last and how it ended. What makes that result
// untrustworthy stands on a card.
func (m *Model) programCheckLines(width int) []string {
	c, t := m.sec.an.res.ProgramCheck, m.text
	if c == nil || c.Unreadable {
		return nil
	}
	switch c.Outcome {
	case "started":
		return m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textCheckStarted, m.checkStamp(c)), width)
	case "complete":
		return m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textCheckComplete, m.checkStamp(c), c.Compared), width)
	}
	return nil
}

// checkStamp is when the comparison ended, or started while it has not.
func (m *Model) checkStamp(c *control.HostProgramCheck) string {
	at := c.Finished
	if at.IsZero() {
		at = c.Started
	}
	return at.In(m.loc).Format("2006-01-02 15:04")
}

// checkReason is why the comparison did not finish, in words where the catalog knows the reason.
func (m *Model) checkReason(reason string) string {
	if id := textCheckReason + kittui.TextID(reason); m.knowsText(id) {
		return m.text.Lookup(id)
	}
	return reason
}

func (m *Model) knowsText(id kittui.TextID) bool {
	_, ok := m.text.Find(id)
	return ok
}
