package controlview

import (
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// profileHead are the lines above the list of the hosts and of the profiles.
func (m *View) profileHead(width int) []string {
	t, u := m.Text(), m.mv
	if u.page == pageProfileHosts {
		out := m.moveTitle(t.Lookup(textProfHostsTitle), width)
		out = m.say(out, detailMargin, kittui.StyleHint, t.Lookup(textProfHostsNote), width)
		if u.list != nil && len(u.list.Ticked()) > 0 {
			out = m.say(out, detailMargin, kittui.StyleWarn, t.Lookup(textMoveTicked, len(u.list.Ticked())), width)
		}
		return append(out, "")
	}
	out := m.moveTitle(t.Lookup(textProfPickTitle, len(u.prof.hosts)), width)
	out = m.say(out, detailMargin, kittui.StyleHint, t.Lookup(textProfPickNote), width)
	switch {
	case u.loading:
		out = m.say(out, detailMargin, kittui.StyleHint, t.Lookup(textProfRepoReading), width)
	case u.prof.repoErr != nil:
		out = m.say(out, detailMargin, kittui.StyleWarn, t.Lookup(textProfRepoFailed, m.controlError(u.prof.repoErr)), width)
	}
	return append(out, "")
}

// profilePreviewLines are what each host says about the profile and the profile word for word.
func (m *View) profilePreviewLines(width int) []string {
	t, u := m.Text(), m.mv
	p := u.prof
	out := m.moveTitle(t.Lookup(textProfPreviewTitle, kittui.Escape(p.row.name)), width)
	facts := []field{{t.Lookup(textFieldProfLayer), m.layerWord(p.layer), kittui.StyleText}}
	if p.reason != "" {
		facts = append(facts, field{t.Lookup(textProfReason), p.reason, kittui.StyleText})
	}
	out = append(out, m.panelFields(facts, width)...)
	var refused profileProblem
	switch {
	case errors.As(u.err, &refused):
		out = m.say(append(out, ""), detailMargin, kittui.StyleFail, t.Lookup(textProfRefused, kittui.Escape(refused.Error())), width)
		return m.say(out, detailMargin, kittui.StyleWarn, t.Lookup(textCtlNextStep, t.Lookup(textProfRefusedNext)), width)
	case u.err != nil:
		out = m.profileFailure(append(out, ""), width)
	}
	if p.text == "" {
		if u.err == nil {
			out = m.say(append(out, ""), detailMargin, kittui.StyleHint, t.Lookup(textProfReading), width)
		}
		return out
	}
	out = m.section(out, textHeadProfHosts, width)
	if u.loading {
		out = m.say(out, detailIndent, kittui.StyleHint, t.Lookup(textProfAsking), width)
	} else {
		out = m.profileHostLines(out, width)
	}
	if !u.loading && len(p.answers) > 0 && len(p.ready()) == 0 {
		out = m.say(out, detailIndent, kittui.StyleWarn, t.Lookup(textProfNobody), width)
	}
	if !u.loading && len(p.direct()) > 0 {
		out = m.say(out, detailIndent, kittui.StyleWarn, t.Lookup(textProfDirectMeans), width)
	}
	out = m.section(out, textHeadProfText, width)
	return append(m.say(out, detailIndent, kittui.StyleText, strings.TrimRight(strings.ReplaceAll(p.text, "\t", "    "), "\r\n"), width), "")
}

func (m *View) profileFailure(out []string, width int) []string {
	why, next := m.ctlFailure(m.mv.err)
	out = m.say(out, detailMargin, kittui.StyleFail, why, width)
	return m.say(out, detailMargin, kittui.StyleWarn, m.Text().Lookup(textCtlNextStep, next), width)
}

// profileResultLines are what became of the profile on each host.
func (m *View) profileResultLines(width int) []string {
	t, u := m.Text(), m.mv
	p := u.prof
	out := m.moveTitle(t.Lookup(textProfResultTitle, kittui.Escape(p.row.name)), width)
	switch {
	case u.loading:
		return m.say(out, detailMargin, kittui.StyleHint, t.Lookup(textProfSending, len(p.ready())), width)
	case u.err != nil:
		var command profileCommandFailed
		if errors.As(u.err, &command) {
			out = m.say(out, detailMargin, kittui.StyleFail, command.Error(), width)
		} else {
			out = m.profileFailure(out, width)
		}
		if !nothingSent(u.err) {
			out = m.say(out, detailMargin, kittui.StyleWarn, t.Lookup(textProfMayHave), width)
		}
		return out
	}
	out = m.say(out, detailMargin, kittui.StyleText, p.sum(t), width)
	out = m.profileHostLines(append(out, ""), width)
	if p.count(control.ProfileHostSubmitted) > 0 {
		out = m.say(append(out, ""), detailMargin, kittui.StyleHint, t.Lookup(textProfDoneNote), width)
	}
	if p.resendable() {
		out = m.say(out, detailMargin, kittui.StyleHint, t.Lookup(textProfAgain), width)
	}
	return out
}

// nothingSent says the control station refused or was not reached, so that no host has the profile.
func nothingSent(err error) bool {
	var remote *control.Error
	return errors.As(err, &remote) || errors.Is(err, client.ErrNotRunning) || errors.Is(err, client.ErrNoAccess)
}

// profileHostLines are the hosts with their state and, where a host has no proposal, why and what to do.
func (m *View) profileHostLines(out []string, width int) []string {
	for _, h := range m.mv.prof.answers {
		word, tone, why, next := m.profileHostWords(h)
		out = m.say(out, detailIndent, tone, kittui.Escape(h.Name)+": "+word, width)
		if why != "" {
			out = m.say(out, detailIndent+2, kittui.StyleText, why, width)
		}
		if next != "" {
			out = m.say(out, detailIndent+2, kittui.StyleHint, m.Text().Lookup(textCtlNextStep, next), width)
		}
	}
	return out
}

func (m *View) profileHostWords(h control.ProfileHost) (word string, tone kittui.TextStyle, why, next string) {
	t := m.Text()
	if h.Way == control.ProfileWayDirect && h.State != control.ProfileHostReady && orderedState(h.State) {
		return m.profileRanWords(h)
	}
	switch h.State {
	case control.ProfileHostReady:
		if h.Way == control.ProfileWayDirect {
			return t.Lookup(textProfReadyDirect), kittui.StyleWarn, "", ""
		}
		return t.Lookup(textProfReady), kittui.StyleOK, "", ""
	case control.ProfileHostSubmitted:
		// Message says why a host shown as direct got the proposal.
		return t.Lookup(textProfSubmitted, kittui.Escape(h.ID)), kittui.StyleOK, kittui.Escape(h.Message), ""
	case control.ProfileHostTooOld:
		return t.Lookup(textMoveCellTooOld, kittui.Escape(h.NeedsVersion)), kittui.StyleWarn, t.Lookup(textProfTooOld, kittui.Escape(h.NeedsVersion)), t.Lookup(textProfTooOldNext)
	case control.ProfileHostFormat:
		return t.Lookup(textProfFormat), kittui.StyleWarn, t.Lookup(textProfFormatWhy, h.HostFormat), t.Lookup(textProfTooOldNext)
	}
	word, tone = t.Lookup(textProfNotReached), kittui.StyleFail
	switch h.State {
	case control.ProfileHostReadOnly:
		word, tone = t.Lookup(textMoveCellReadRole), kittui.StyleWarn
	case control.ProfileHostRefused:
		word = t.Lookup(textProfHostRefused)
	case control.ProfileHostUnclear:
		word, tone = t.Lookup(textProfUnclear), kittui.StyleWarn
	}
	why, next = m.ctlFailure(control.NewError(h.Code, h.Message))
	return word, tone, why, next
}

// profileState is the state of a proposal of a profile that was approved: what its run left open on the host.
func (m *View) profileState(p control.CoupledProposal) (word string, tone kittui.TextStyle) {
	t := m.Text()
	switch outcome, open := control.ProfileOutcome(p.State, p.Profile); outcome {
	case control.ProfileOutcomeAligned:
		return t.Lookup(textProfAligned), kittui.StyleOK
	case control.ProfileOutcomePartly:
		return t.Lookup(textProfPartly, open), kittui.StyleWarn
	case control.ProfileOutcomeNone:
		return t.Lookup(textProfNoResult), kittui.StyleWarn
	}
	return m.ctlState(p.State)
}

// profilePages are the pages of a profile to send.
func (u *moveUI) profilePages() bool {
	return u != nil && slices.Contains([]movePage{pageProfileHosts, pageProfilePick, pageProfilePreview, pageProfileResult}, u.page)
}

// profilePageHints are the buttons of the shown page of a profile.
func (m *View) profilePageHints() []kittui.Hint {
	next := func(label kittui.TextID) kittui.Hint {
		return kittui.Hint{Action: actEnter, Label: label, Priority: 1, Button: kittui.ButtonPrimary}
	}
	switch {
	case m.mv.page == pageProfileHosts:
		return []kittui.Hint{{Action: tuiparts.ActToggle, Label: textKeyMoveTick, Priority: 1}, next(textKeyProfNext)}
	case m.mv.page == pageProfilePick:
		return []kittui.Hint{next(textKeyProfChoose)}
	case m.canSendProfile():
		return []kittui.Hint{next(textKeyProfile)}
	}
	return nil
}

// profileAction runs enter on a page of a profile where it is not for a row of the list.
func (m *View) profileAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	u := m.mv
	switch {
	case id != actEnter:
	case u.page == pageProfileHosts && u.list != nil && !u.list.Searching():
		return m.chooseProfile(), true
	case u.page == pageProfilePreview:
		return m.askProfileSend(), true
	}
	return nil, false
}
