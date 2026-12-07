package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// kindDone says what an applied proposal of a settings kind came to.
func (m *Model) kindDone(res kindApplied, done func(text string, details ...string)) []tea.Cmd {
	t := m.text
	if res.eff.kind == control.ProposalKindGrant {
		return m.grantDone(res, done)
	}
	if res.eff.kind == control.ProposalKindStackHold {
		done(t.Lookup(textDonePropHold, res.eff.stackHold.Action, res.eff.stackHold.Stack))
		return []tea.Cmd{m.reloadNow()}
	}
	if res.eff.kind == control.ProposalKindStackAction {
		done(t.Lookup(textDonePropAction, res.eff.stackAction.Action, res.eff.stackAction.Stack))
		return []tea.Cmd{m.reloadNow()}
	}
	if res.eff.kind == control.ProposalKindStackPromote {
		done(t.Lookup(textDonePropPromote, res.eff.stackKind.promote.Source, res.eff.stack))
		return []tea.Cmd{m.reloadNow()}
	}
	if res.eff.kind == control.ProposalKindStackDatadir {
		done(t.Lookup(textDonePropDatadir, res.eff.stack))
		return []tea.Cmd{m.reloadNow()}
	}
	if isServiceCmdKind(res.eff.kind) {
		return m.serviceCmdDone(res, done)
	}
	if res.eff.kind == control.ProposalKindSourceMove {
		done(t.Lookup(textDonePropMove, res.eff.move.Stack))
		return []tea.Cmd{m.reloadNow()}
	}
	if res.eff.kind == control.ProposalKindUpdateVersion {
		return m.updateDone(res, done)
	}
	if res.eff.kind == control.ProposalKindRollback {
		return []tea.Cmd{m.returnDone(res.rollback, done)}
	}
	if res.eff.src != nil {
		return m.sourceChangesDone(res, done)
	}
	if isChannelKind(res.eff.kind) {
		done(t.Lookup(textDonePropChannel, res.channel.Name))
		return []tea.Cmd{m.reloadNow()}
	}
	if res.eff.kind == control.ProposalKindWindow {
		m.set.window, m.set.schedPart = part{}, part{}
		done(t.Lookup(textDoneWindow))
		return []tea.Cmd{m.reloadNow()}
	}
	if !res.settings.Changed {
		done(t.Lookup(textDonePropSettingsSame, res.settings.Stack))
		return nil
	}
	done(t.Lookup(textDonePropSettings, res.settings.Stack), t.Lookup(textDetailHead, short(res.settings.Commit)))
	return []tea.Cmd{m.reloadNow()}
}
