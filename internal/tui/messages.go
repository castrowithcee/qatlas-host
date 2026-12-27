package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The problems a repeated read finds until their cause is gone, see tuiparts.Messages.Hold.
const (
	holdService    = "service"
	holdStacks     = "stacks"
	holdRuns       = "runs"
	holdContainers = "containers"
)

// say tells the person what happened; text carries the word of its kind. fail, warn, done and info are its forms.
func (m *Model) say(kind kittui.MessageKind, text string) { m.msgs.Tell(m.now(), kind, text) }

func (m *Model) fail(text string) {
	m.say(kittui.MessageError, m.text.Lookup(kittui.TextError, text))
}

func (m *Model) warn(text string) {
	m.say(kittui.MessageWarning, m.text.Lookup(kittui.TextWarning, text))
}

func (m *Model) done(text string) { m.say(kittui.MessageResult, text) }

func (m *Model) info(text string) { m.say(kittui.MessageStatus, text) }

// join is say for a message that comes together with another one, which stays above it.
func (m *Model) join(kind kittui.MessageKind, text string) { m.msgs.Join(m.now(), kind, text) }

// hold is say for a problem of a repeated read, told once until m.msgs.Settle.
func (m *Model) hold(id string, kind kittui.MessageKind, text string) {
	m.msgs.Hold(m.now(), id, kind, text)
}

// holdUnshown is hold for rows that a list refused.
func (m *Model) holdUnshown(id string, err error) {
	m.hold(id, kittui.MessageError, m.text.Lookup(kittui.TextError, m.text.Lookup(textErrUnshownStacks, err.Error())))
}
