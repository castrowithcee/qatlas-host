package tui

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/localipc"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
)

// deployDown is why a deploy service that is set up does not answer; zero while it answers or does not exist.
type deployDown int

const (
	downNone deployDown = iota
	// downNotRunning means nothing listens on the channel of the service.
	downNotRunning
	// downRefused means the channel refused this connection.
	downRefused
)

// markUnreachable decides whether a failed refresh means that the service of the system engine is set up but does
// not answer. Every other failure stays an error of the message line.
func (m *Model) markUnreachable(err error) bool {
	down := downNone
	if m.deploy != nil && m.deploy.Installed() {
		switch {
		case errors.Is(err, localipc.ErrRefused):
			down = downRefused
		case errors.Is(err, client.ErrNotRunning):
			down = downNotRunning
		}
	}
	if down == downNone {
		m.outage = outage{}
		return false
	}
	m.down = down
	return true
}

// outage is why the areas show a deploy service that is set up and does not answer: down is the cause.
type outage struct {
	down deployDown
}

// clearOutage ends the states of a missing and of an unreachable service; the next failed refresh may set one again.
func (m *Model) clearOutage() {
	m.notSetUp, m.outage = false, outage{}
}

// refreshed takes a refresh and returns what follows it: the changes while their page shows, and a
// read that was asked for meanwhile.
func (m *Model) refreshed(msg refreshMsg) tea.Cmd {
	m.readChoice()
	before := m.hostItems()
	m.apply(msg)
	m.noteHostEnds(before)
	after := tea.Batch(m.armWindowEdge(), m.changesRefreshed(), m.heldRefreshed())
	if m.stale {
		m.stale = false
		return tea.Batch(after, m.reload())
	}
	return after
}

// downBody says why the service does not answer and what to do about it.
func (m *Model) downBody() string {
	cause := textDownNotRunning
	if m.down == downRefused {
		cause = textDownRefused
	}
	return m.text.Lookup(cause) + "\n" + m.text.Lookup(textDownDoctor)
}

// setupHints is the footer key of G: it sets the service up, or opens the findings of the doctor on one that is set
// up and does not answer.
func (m *Model) setupHints() []kittui.Hint {
	label := textKeySetupDeploy
	if m.down != downNone {
		label = textKeyDeployFindings
	}
	return []kittui.Hint{{Action: actSetupDeploy, Label: label, Priority: 3}}
}
