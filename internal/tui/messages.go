package tui

import (
	"fmt"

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

// failAs and warnAs are fail and warn about the cause id, such as an action on one thing or one read. msgs.Settle
// takes the message back once a later success shows that the cause is gone.
func (m *Model) failAs(id, text string) {
	m.msgs.Report(m.now(), id, kittui.MessageError, m.text.Lookup(kittui.TextError, text))
}

func (m *Model) warnAs(id, text string) {
	m.msgs.Report(m.now(), id, kittui.MessageWarning, m.text.Lookup(kittui.TextWarning, text))
}

// cause names the change and its object for the message about its failure.
func (msg settingMsg) cause() string { return fmt.Sprintf("setting:%v:%s", msg.op, msg.name) }

// finishSetting ends the running change and takes back what a failure of it before reported, unless it failed again.
func (m *Model) finishSetting(msg settingMsg) {
	m.set.finish()
	err := msg.err
	if d, ok := msg.res.(proposalDone); ok {
		err = d.err
	}
	if err == nil {
		m.msgs.Settle(msg.cause())
	}
}

// proposalUnread reports the failed read of a host proposal and says whether it failed.
func (m *Model) proposalUnread(msg hostProposalMsg) bool {
	if msg.err != nil {
		m.failAs("proposal.read:"+msg.id, m.hostProposalError(msg.err, textHostPropFailed))
		return true
	}
	m.msgs.Settle("proposal.read:" + msg.id)
	return false
}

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
