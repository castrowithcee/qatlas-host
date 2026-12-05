package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

const (
	// releaseEvery is the least time between two checks of a session; releaseTimeout bounds one check.
	releaseEvery   = 24 * time.Hour
	releaseTimeout = 5 * time.Second
	// developmentVersion is what a build without a release version reports; it is never checked.
	developmentVersion = "dev"
	// fieldRelease is the General field of the check.
	fieldRelease = "release_check"
)

// releaseState is what the header knows about releases. last lives in memory only, so every session checks once.
type releaseState struct {
	version string
	// off is the environment switch; it wins over the preference.
	off bool
	// latest is the newer stable release found, empty while there is none.
	latest  string
	last    time.Time
	running bool
}

// releaseMsg is the answer of a background check; releaseTickMsg wakes the session for the next one.
type (
	releaseMsg struct {
		status SelfUpdateStatus
		err    error
	}
	releaseTickMsg struct{}
)

// releaseWanted tells whether a check may run: it needs a check function, a release build, the preference and no
// switch of the environment.
func (m *Model) releaseWanted() bool {
	r := &m.rel
	return m.selfCheck != nil && r.version != "" && r.version != developmentVersion && !r.off && m.prefs.ReleaseCheck
}

// releaseCmd starts a check in the background when one is wanted and the last is 24 hours old or there was none.
// The check runs in a command with a time limit, so the interface never waits for the network.
func (m *Model) releaseCmd() tea.Cmd {
	r := &m.rel
	if !m.releaseWanted() || r.running || (!r.last.IsZero() && m.now().Sub(r.last) < releaseEvery) {
		return nil
	}
	r.running, r.last = true, m.now()
	ctx, check := m.ctx, m.selfCheck
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, releaseTimeout)
		defer cancel()
		st, err := check(ctx)
		return releaseMsg{st, err}
	}
}

// releaseTick wakes the session after the limit; releaseCmd decides again whether to check.
func (m *Model) releaseTick() tea.Cmd {
	return m.after(releaseEvery, func(time.Time) tea.Msg { return releaseTickMsg{} })
}

// step keeps a newer release; an error leaves everything as it was, and the interface says nothing.
func (r releaseMsg) step(m *Model) tea.Cmd {
	m.rel.running = false
	if r.err == nil && r.status.Available {
		m.rel.latest = r.status.Latest
	}
	return nil
}

// step checks again if a day has passed and arms the next tick.
func (releaseTickMsg) step(m *Model) tea.Cmd { return tea.Batch(m.releaseCmd(), m.releaseTick()) }

// releaseMarks are the running version, always, and the newer release beside it once one was found.
func (m *Model) releaseMarks() []kittui.StatusMark {
	r := m.rel
	if r.version == "" {
		return nil
	}
	marks := []kittui.StatusMark{{Text: r.version, Short: []string{strings.TrimPrefix(r.version, "v")}, Rank: kittui.MarkAlways}}
	if r.latest != "" && m.releaseWanted() {
		marks = append(marks, kittui.StatusMark{Kind: kittui.StatusOK, Text: m.text.Lookup(textReleaseAvailable, r.latest),
			Short: []string{r.latest}, Rank: kittui.MarkBeforeBack, Action: actSelfUpdate})
	}
	return marks
}

// releaseField is the General switch of the check.
func (m *Model) releaseField() kittui.FormField {
	on := mouseChoiceOff
	if m.prefs.ReleaseCheck {
		on = mouseChoiceOn
	}
	return kittui.FormField{ID: fieldRelease, Kind: kittui.FieldChoice, Label: textFieldRelease, Hint: textHintRelease,
		Choices: []kittui.Choice{choice(mouseChoiceOn, kittui.TextValueOn), choice(mouseChoiceOff, kittui.TextValueOff)},
		Value:   kittui.FormValue{Choice: kittui.ChoiceID(on)}}
}
