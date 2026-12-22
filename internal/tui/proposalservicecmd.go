package tui

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/approval"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The kinds stack-backup, notify-test, host-notify-test, window-reset, storage-clean, host-storage-clean,
// hook-service-refresh, notify-remove, host-notify-remove, grant-remove, credential-delete and hook-remove each propose one command that otherwise
// takes sudo. They are approved through `sudo qhost proposal approve` like a move: the question shows what the
// command does now, and the command reads the proposal and the effect again before it acts.

// isServiceCmdKind says the kind proposes one command of a service.
func isServiceCmdKind(kind string) bool {
	return kind == control.ProposalKindStackBackup || kind == control.ProposalKindNotifyTest ||
		kind == control.ProposalKindHostNotifyTest || kind == control.ProposalKindWindowReset || isCleanKind(kind) || isRemoveKind(kind)
}

// isHostChannelKind says the host service keeps the proposal and it is shown with the channels of the host.
func isHostChannelKind(kind string) bool {
	return kind == control.ProposalKindHostNotifyChannel || kind == control.ProposalKindHostNotifyTest ||
		kind == control.ProposalKindHostStorageClean || kind == control.ProposalKindHookRefresh || kind == control.ProposalKindHostNotifyRemove || kind == control.ProposalKindHookRemove
}

// serviceCmdEffect is what an action kind finds now: the backups of the stack, the channel to test or the own window.
type serviceCmdEffect struct {
	name    string
	backups int
	channel control.NotifyChannelInfo
	window  control.WindowResult
	hook    HookServiceInfo
	rm      removeEffect
}

// errServiceCmdGone says what the proposal names does not exist any more or has nothing to change.
var errServiceCmdGone = errors.New("what the proposal names is gone")

// serviceCmdKindContent reads the content of an action proposal into eff and returns it as JSON; ok is false for
// content this version does not show: another shape or a name the service would not accept.
func serviceCmdKindContent(eff *kindEffect, content json.RawMessage) ([]byte, bool) {
	switch eff.kind {
	case control.ProposalKindStackBackup:
		var c control.ProposalStackBackup
		if json.Unmarshal(content, &c) != nil || !stackNameRe.MatchString(c.Stack) {
			return nil, false
		}
		eff.stack = c.Stack
		raw, _ := json.Marshal(c)
		return raw, true
	case control.ProposalKindWindowReset, control.ProposalKindStorageClean, control.ProposalKindHostStorageClean, control.ProposalKindHookRefresh:
		if strings.TrimSpace(string(content)) != "{}" {
			return nil, false
		}
		return []byte("{}"), true
	}
	var c control.ProposalNotifyTest
	if json.Unmarshal(content, &c) != nil || !channelNameRe.MatchString(c.Name) {
		return nil, false
	}
	eff.act.name = c.Name
	raw, _ := json.Marshal(c)
	return raw, true
}

// serviceCmdKindEffect reads what the command would act on now. What the proposal names being gone, or the own window
// being none, stops the approval. The values read go into changes, so the signature of the effect follows them.
// It only reads.
func serviceCmdKindEffect(ctx context.Context, b Backend, eff *kindEffect) error {
	if isRemoveKind(eff.kind) {
		return removeKindEffect(ctx, b, eff)
	}
	switch eff.kind {
	case control.ProposalKindStackBackup:
		list, err := b.Backups(ctx, eff.stack)
		if err != nil {
			var remote *control.Error
			eff.noStack = errors.As(err, &remote) && remote.Code == control.CodeNoSuchStack
			return err
		}
		eff.act.backups = len(list.Backups)
		eff.changes = []approval.Change{{Path: "backups", After: strconv.Itoa(eff.act.backups)}}
	case control.ProposalKindWindowReset:
		w, err := b.Window(ctx)
		if err != nil {
			return err
		}
		if w.Origin != control.WindowOriginOwn {
			eff.changed = textPropActNoOwnWindow
			return errServiceCmdGone
		}
		eff.act.window = w
		eff.changes = []approval.Change{{Path: "window", After: windowText(w)}}
	case control.ProposalKindStorageClean, control.ProposalKindHostStorageClean:
		// It acts on what the retention says at the moment it runs, which no read now can fix, so the effect has no value.
	case control.ProposalKindHookRefresh:
		return hookRefreshKindEffect(ctx, b, eff)
	default:
		list, err := b.Notifications(ctx)
		if err != nil {
			return err
		}
		for _, ch := range list.Channels {
			if ch.Name == eff.act.name {
				eff.act.channel = ch
				raw, _ := json.Marshal(ch)
				eff.changes = []approval.Change{{Path: "channel", After: string(raw)}}
				return nil
			}
		}
		eff.changed = textPropActNoChannel
		return errServiceCmdGone
	}
	return nil
}

// windowText is the days, start, duration and zone of a window on one line.
func windowText(w control.WindowResult) string {
	return strings.Join(w.Days, ",") + " " + w.Start + " / " + w.Duration + " / " + w.Zone
}

// serviceCmdContentLines is what the proposal holds, in full.
func (m *Model) serviceCmdContentLines(eff *kindEffect, width int) []string {
	t := m.text
	if isRemoveKind(eff.kind) {
		return m.removeContentLines(eff, width)
	}
	switch eff.kind {
	case control.ProposalKindStackBackup:
		return m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropStack, eff.stack), width)
	case control.ProposalKindWindowReset:
		return m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropActNoContent), width)
	case control.ProposalKindStorageClean, control.ProposalKindHostStorageClean, control.ProposalKindHookRefresh:
		return m.wrapped(detailIndent, kittui.StyleText, t.Lookup(cleanTexts[eff.kind].content), width)
	}
	return m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropActChannel, eff.act.name), width)
}

// serviceCmdEffectLines says in plain words what approving does and, where it removes something, that it does.
func (m *Model) serviceCmdEffectLines(eff *kindEffect, width int) []string {
	t, a := m.text, eff.act
	if isRemoveKind(eff.kind) {
		return m.removeEffectLines(eff, width)
	}
	switch eff.kind {
	case control.ProposalKindStackBackup:
		lines := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropActBackup, eff.stack), width)
		return append(lines, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textPropActBackupKeep, a.backups), width)...)
	case control.ProposalKindWindowReset:
		return m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropActWindow, windowText(a.window)), width)
	case control.ProposalKindStorageClean, control.ProposalKindHostStorageClean, control.ProposalKindHookRefresh:
		return m.cleanEffectLines(eff, width)
	}
	return m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropActTest, a.channel.Name, a.channel.Type, m.channelTarget(a.channel)), width)
}

// channelTarget says where a channel sends to, from the settings that are no secret: the address of a webhook or
// of Slack and the token of a bot never show.
func (m *Model) channelTarget(ch control.NotifyChannelInfo) string {
	t := m.text
	switch ch.Type {
	case control.NotifySMTP:
		return t.Lookup(textPropActTargetMail, strings.Join(ch.To, ", "), ch.Host)
	case control.NotifyTelegram:
		return t.Lookup(textPropActTargetChat, ch.ChatID)
	}
	return t.Lookup(textPropActTargetHidden)
}

// serviceCmdKindWord is the word of an action kind in the list.
func (m *Model) serviceCmdKindWord(kind string) (string, bool) {
	id, ok := map[string]kittui.TextID{control.ProposalKindStackBackup: textPropKindBackup,
		control.ProposalKindNotifyTest: textPropKindTest, control.ProposalKindHostNotifyTest: textPropKindHostTest,
		control.ProposalKindWindowReset: textPropKindReset}[kind]
	if c, found := cleanTexts[kind]; found {
		return m.text.Lookup(c.word), true
	}
	if r, found := removeTexts[kind]; found {
		return m.text.Lookup(r.word), true
	}
	return m.text.Lookup(id), ok
}

// askServiceCmdSudo asks to approve the proposal; y runs sudo qhost proposal approve with the fingerprint shown.
func (m *Model) askServiceCmdSudo(eff *kindEffect, shown *proposalCtx) {
	t, id := m.text, kittui.Escape(proposalShort(shown.id))
	question := t.Lookup(textAskPropReset, id)
	if c, ok := cleanTexts[eff.kind]; ok {
		question = t.Lookup(c.ask, id)
	}
	if r, ok := removeTexts[eff.kind]; ok {
		question = t.Lookup(r.ask, id, kittui.Escape(eff.act.name))
	}
	switch eff.kind {
	case control.ProposalKindStackBackup:
		question = t.Lookup(textAskPropBackup, id, kittui.Escape(eff.stack))
	case control.ProposalKindNotifyTest, control.ProposalKindHostNotifyTest:
		question = t.Lookup(textAskPropTest, id, kittui.Escape(eff.act.name))
	}
	m.askKindSudo(eff, shown, m.askedWithReason(m.openReason(shown.id), question), textWhatPropAction, nil)
}

// approveHostChannel starts the approval of a proposal of the host service that is shown with its channels: a
// channel to add asks for its secret parts first, a test asks for the command.
func (m *Model) approveHostChannel(eff *kindEffect, shown *proposalCtx) tea.Cmd {
	m.decide(propRef{host: true, id: shown.id})
	if isServiceCmdKind(eff.kind) {
		m.askServiceCmdSudo(eff, shown)
		return nil
	}
	return m.openForm(m.proposalSecretsForm(eff, shown))
}

// serviceCmdDone says what an applied action proposal came to.
func (m *Model) serviceCmdDone(res kindApplied, done func(text string, details ...string)) []tea.Cmd {
	t, eff := m.text, res.eff
	if r, ok := removeTexts[eff.kind]; ok {
		done(t.Lookup(r.done, eff.act.name))
		return []tea.Cmd{m.reloadNow()}
	}
	switch eff.kind {
	case control.ProposalKindStackBackup:
		done(t.Lookup(textDonePropBackup, eff.stack))
	case control.ProposalKindWindowReset:
		m.set.window = part{}
		done(t.Lookup(textDonePropReset))
	case control.ProposalKindStorageClean, control.ProposalKindHostStorageClean, control.ProposalKindHookRefresh:
		done(t.Lookup(cleanTexts[eff.kind].done))
	default:
		done(t.Lookup(textDonePropTest, eff.act.name))
	}
	return []tea.Cmd{m.reloadNow()}
}

// decodeServiceCmdApplied reads what `proposal approve` prints for an action proposal.
func decodeServiceCmdApplied(r sudoRun) bool {
	var v struct {
		Proposal string `json:"proposal"`
	}
	return r.decode(&v) && v.Proposal != ""
}
