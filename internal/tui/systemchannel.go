package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// A proposal of the kind host-notify-channel lives in the host service and is shown on Host > Proposals like the
// other proposals of the host, but it is applied like a channel of a deploy service: the person enters the secret
// parts, and the channel goes to the host service, never to a deploy service.

// readHostChannel reads the proposal id with its content and effect through the host service.
func (m *Model) readHostChannel(id string, gen int, approve bool) tea.Cmd {
	ctx, b, root := WithHost(m.ctx), m.backend, m.euid() == 0
	return func() tea.Msg {
		read := loadProposal(ctx, b, nil, gen, id, root, nil)
		return hostProposalMsg{gen: gen, id: id, approve: approve, channel: &read}
	}
}

// applyHostChannel opens the view of the proposal or, for an approval, the entry of the secret parts.
func (m *Model) applyHostChannel(msg hostProposalMsg) tea.Cmd {
	r, t := *msg.channel, m.text
	switch {
	case r.err != nil:
		m.failAs("proposal.read:"+msg.id, m.hostProposalError(r.err, textHostPropFailed))
		return nil
	case r.bad || r.kind == nil:
		m.failAs("proposal.read:"+msg.id, t.Lookup(textPropContentBad))
		return nil
	}
	m.msgs.Settle("proposal.read:" + msg.id)
	eff, info := r.kind, r.res.ProposalInfo
	shown := &proposalCtx{id: info.ID, fingerprint: info.Fingerprint, effect: eff.sig, gen: msg.gen, engine: engineHost}
	approvable := info.State == control.ProposalOpen && eff.worked
	if msg.approve {
		if !approvable {
			m.info(t.Lookup(textPropNotOpen))
			return nil
		}
		return m.approveHostChannel(eff, shown)
	}
	question := m.askedWithReason(info.Reason, t.Lookup(textHostPropQuestion, proposalShort(info.ID), m.proposalSubmitter(info, false)))
	body := func(width int) []string { return m.hostChannelLines(info, eff, width) }
	var yes func() tea.Cmd
	consequence := t.Lookup(textHostPropNotApprovable)
	if approvable {
		consequence = t.Lookup(textHostChannelWhat)
		if isServiceCmdKind(eff.kind) {
			consequence = t.Lookup(textWhatPropAction)
		}
		yes = func() tea.Cmd { return m.approveHostChannel(eff, shown) }
	}
	m.askSheet(textTitleHostProposal, question, consequence, body,
		[]kittui.Answer{{Action: actYes, Label: textKeyApprove}, {Action: actNo, Label: textAnswerClose}}, yes)
	return nil
}

// hostChannelLines are the view of the proposal: who proposed it, every field of the channel and, while it is open,
// what adding it does.
func (m *Model) hostChannelLines(info control.ProposalInfo, eff *kindEffect, width int) []string {
	t := m.text
	lines := m.proposalHeader(info, "", width)
	lines = append(lines, "", m.heading(textPropHeadContent, width))
	lines = append(lines, m.kindContentLines(eff, width)...)
	if info.State != control.ProposalOpen {
		return lines
	}
	lines = append(lines, "", m.heading(textPropHeadEffect, width))
	if eff.changed != "" {
		return append(lines, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(eff.changed), width)...)
	}
	if eff.taken {
		return append(lines, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textPropChannelTaken, eff.channel.Name), width)...)
	}
	return append(lines, m.kindEffectLines(eff, width)...)
}
