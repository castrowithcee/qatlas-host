package tui

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/approval"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// kindEffect is the content of a proposal of the kind stack-settings, window or notify-channel and, for an open one, how it
// differs from what applies now. The content is data: it is shown and sent to the service, never run.
type kindEffect struct {
	kind    string
	stack   string
	content control.ProposalStackSettings
	window  control.WindowSetArgs
	// host is set for a window proposal of the system deploy service, which changes the host window; one from a
	// rootless instance changes the own window of that instance.
	host    bool
	channel control.ProposalNotifyChannel
	move    control.ProposalSourceMove
	// grant is the content of a grant proposal; expires is the date the person set for it, empty to keep the one
	// asked for, and backup and check are what is known of the stack.
	grant control.ProposalGrant
	// update is the content of an update-version proposal; above is set when its version is above the ceiling of
	// the stack, notes are the release notes up to it, and changed is the text that says why its binding no longer holds.
	update   control.ProposalUpdateVersion
	above    bool
	notes    control.ChangelogInfo
	hasNotes bool
	changed  kittui.TextID
	// src is the content and effect of a source-changes proposal.
	src           *sourceEffect
	expires       string
	backup, check setUp
	// proposed lists every value of the content in full.
	proposed []approval.Change
	// worked is set once the difference to what applies now was worked out.
	worked  bool
	had     bool
	changes []approval.Change
	// hold is what would turn a write of the settings away now, nil when nothing is in the way.
	hold *control.StackSettingsHold
	// stackHold is the content of a stack-hold proposal, pause the pause of a failed rollback the stack has now, and
	// moved says the state the proposal is bound to changed since it was submitted: the mark of a stack-hold,
	// the way back of a rollback.
	stackHold control.ProposalStackHold
	pause     *control.PauseInfo
	moved     bool
	// stackAction is the content of a stack-action proposal.
	stackAction control.ProposalStackAction
	// stackKind is the content and preview of a stack-promote or stack-datadir proposal.
	stackKind stackKindEffect
	// noStack is set when the stack of the proposal does not exist.
	noStack bool
	// taken is set when a channel of the name of the proposal exists, which refuses the approval.
	taken bool
	// rollback is the content of a rollback proposal and plan the way back the service checked for it, with the data
	// kept. dataBackup is the backup restoring would put back, noRestore says there is none.
	rollback   control.ProposalRollback
	plan       control.ReturnCheckResult
	dataBackup string
	noRestore  bool
	// act is what a stack-backup, notify-test, window-reset or hook-service-refresh proposal finds now.
	act serviceCmdEffect
	// sig is what the person is shown of the difference; two reads with the same sig show the same.
	sig string
}

// stackNameRe is the shape of a stack name the service accepts; a name of another shape is not looked up.
var stackNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// hostWindowEngine says a window proposal submitted to the engine concerns the host window, as in the CLI,
// where `proposal approve` without --engine sets it: the system service or a host with one engine.
func hostWindowEngine(engine string) bool { return engine == "" || engine == control.EngineSystem }

// isChannelKind says the kind adds a notification channel: of a deploy service or of the host service.
func isChannelKind(kind string) bool {
	return kind == control.ProposalKindNotifyChannel || kind == control.ProposalKindHostNotifyChannel
}

// isKindProposal says the kind is one that is shown with its effect and applied through the write the forms and
// the CLI use.
func isKindProposal(kind string) bool {
	return kind == control.ProposalKindStackSettings || kind == control.ProposalKindWindow ||
		isChannelKind(kind) || kind == control.ProposalKindGrant ||
		kind == control.ProposalKindSourceMove || kind == control.ProposalKindStackHold || kind == control.ProposalKindStackAction || kind == control.ProposalKindStackPromote || kind == control.ProposalKindStackDatadir ||
		kind == control.ProposalKindUpdateVersion || kind == control.ProposalKindRollback || kind == control.ProposalKindSourceChanges || isServiceCmdKind(kind)
}

// loadKind reads the content of a proposal of a settings kind into msg and, while the proposal is open, the
// settings or window that apply now. It only reads, and needs no root.
func loadKind(ctx context.Context, b Backend, msg *proposalMsg) {
	eff := &kindEffect{kind: msg.res.Kind}
	raw, ok := kindContent(ctx, msg.res, eff)
	if !ok {
		msg.bad = true
		return
	}
	finishKind(ctx, b, msg, eff, raw)
}

// finishKind lists every value of the content and, while the proposal is open, works out what applies now.
func finishKind(ctx context.Context, b Backend, msg *proposalMsg, eff *kindEffect, raw []byte) {
	var err error
	if eff.proposed, err = approval.Diff(nil, raw); err != nil {
		msg.bad = true
		return
	}
	msg.kind = eff
	if msg.res.State != control.ProposalOpen {
		return
	}
	msg.effectErr = kindEffectOf(ctx, b, eff)
	eff.settle(msg.effectErr)
}

// settle marks the effect as worked out and fixes what the person is shown of it, unless reading it failed or a
// channel of the name exists.
func (eff *kindEffect) settle(readErr error) {
	if readErr != nil || eff.taken || eff.moved {
		return
	}
	sig, _ := json.Marshal(struct {
		Kind     string
		Stack    string
		Had      bool
		Changes  []approval.Change
		Rollback string
	}{eff.kind, eff.stack, eff.had, eff.changes, eff.rollbackSig()})
	eff.worked, eff.sig = true, string(sig)
}

// kindContent reads the content of the proposal res into eff and returns it as JSON; ok is false for content this
// version does not show.
func kindContent(ctx context.Context, res control.ProposalShowResult, eff *kindEffect) (raw []byte, ok bool) {
	if parse, found := kindParsers[res.Kind]; found {
		return parse(eff, res.Content)
	}
	switch res.Kind {
	case control.ProposalKindStackSettings:
		var c control.ProposalStackSettings
		if json.Unmarshal(res.Content, &c) != nil || !stackNameRe.MatchString(c.Stack) {
			return nil, false
		}
		eff.stack, eff.content = c.Stack, c
		raw, _ = json.Marshal(c.Settings)
	case control.ProposalKindNotifyChannel, control.ProposalKindHostNotifyChannel:
		if json.Unmarshal(res.Content, &eff.channel) != nil || !channelNameRe.MatchString(eff.channel.Name) {
			return nil, false
		}
		raw, _ = json.Marshal(eff.channel)
	default:
		if json.Unmarshal(res.Content, &eff.window) != nil {
			return nil, false
		}
		eff.host = hostWindowEngine(EngineOf(ctx))
		raw, _ = json.Marshal(eff.window)
	}
	return raw, true
}

// kindParsers read the content of the kinds that need no context into eff and return it as JSON; ok is false for
// content this version does not show.
var kindParsers = map[string]func(eff *kindEffect, content json.RawMessage) ([]byte, bool){
	control.ProposalKindGrant:            grantKindContent,
	control.ProposalKindStackHold:        (*kindEffect).loadHold,
	control.ProposalKindStackAction:      (*kindEffect).loadAction,
	control.ProposalKindStackPromote:     (*kindEffect).loadPromote,
	control.ProposalKindStackDatadir:     (*kindEffect).loadDatadir,
	control.ProposalKindSourceMove:       moveKindContent,
	control.ProposalKindUpdateVersion:    updateKindContent,
	control.ProposalKindRollback:         parseRollback,
	control.ProposalKindStackBackup:      serviceCmdKindContent,
	control.ProposalKindNotifyTest:       serviceCmdKindContent,
	control.ProposalKindHostNotifyTest:   serviceCmdKindContent,
	control.ProposalKindWindowReset:      serviceCmdKindContent,
	control.ProposalKindStorageClean:     serviceCmdKindContent,
	control.ProposalKindHostStorageClean: serviceCmdKindContent,
	control.ProposalKindHookRefresh:      serviceCmdKindContent,
	control.ProposalKindNotifyRemove:     removeKindContent,
	control.ProposalKindHostNotifyRemove: removeKindContent,
	control.ProposalKindGrantRemove:      removeKindContent,
	control.ProposalKindCredentialDelete: removeKindContent,
	control.ProposalKindHookRemove:       removeKindContent,
}

// grantKindContent reads the content of a grant proposal.
func grantKindContent(eff *kindEffect, content json.RawMessage) (raw []byte, ok bool) {
	if eff.grant, ok = parseGrant(content); !ok {
		return nil, false
	}
	eff.stack = eff.grant.Stack
	raw, _ = json.Marshal(eff.grant)
	return raw, true
}

// moveKindContent reads the content of a source-move proposal.
func moveKindContent(eff *kindEffect, content json.RawMessage) ([]byte, bool) {
	if !loadMoveContent(content, eff) {
		return nil, false
	}
	raw, _ := json.Marshal(eff.move)
	return raw, true
}

// kindEffectOf reads what applies now for the kind of eff.
func kindEffectOf(ctx context.Context, b Backend, eff *kindEffect) error {
	switch eff.kind {
	case control.ProposalKindStackSettings:
		return settingsKindEffect(ctx, b, eff)
	case control.ProposalKindGrant:
		return grantKindEffect(ctx, b, eff)
	case control.ProposalKindUpdateVersion:
		return updateKindEffect(ctx, b, eff)
	case control.ProposalKindNotifyChannel, control.ProposalKindHostNotifyChannel:
		return notifyKindEffect(ctx, b, eff)
	case control.ProposalKindStackHold:
		return holdKindEffect(ctx, b, eff)
	case control.ProposalKindStackAction:
		return actionKindEffect(ctx, b, eff)
	case control.ProposalKindStackPromote:
		return promoteKindEffect(ctx, b, eff)
	case control.ProposalKindStackDatadir:
		return datadirKindEffect(ctx, b, eff)
	case control.ProposalKindStackBackup, control.ProposalKindNotifyTest, control.ProposalKindHostNotifyTest, control.ProposalKindWindowReset,
		control.ProposalKindStorageClean, control.ProposalKindHostStorageClean, control.ProposalKindHookRefresh,
		control.ProposalKindNotifyRemove, control.ProposalKindHostNotifyRemove, control.ProposalKindGrantRemove, control.ProposalKindCredentialDelete,
		control.ProposalKindHookRemove:
		return serviceCmdKindEffect(ctx, b, eff)
	case control.ProposalKindSourceMove:
		// The preview of the move needs the host side: the approval works it out again and binds it to the proposal.
		return nil
	case control.ProposalKindRollback:
		return rollbackKindEffect(ctx, b, eff)
	}
	return windowKindEffect(ctx, b, eff)
}

// notifyKindEffect looks for a channel of the name of the proposal. It only reads.
func notifyKindEffect(ctx context.Context, b Backend, eff *kindEffect) error {
	list, err := b.Notifications(ctx)
	for _, ch := range list.Channels {
		eff.taken = eff.taken || ch.Name == eff.channel.Name
	}
	return err
}

func settingsKindEffect(ctx context.Context, b Backend, eff *kindEffect) error {
	cur, err := b.StackSettings(ctx, eff.stack)
	if err != nil {
		var remote *control.Error
		eff.noStack = errors.As(err, &remote) && remote.Code == control.CodeNoSuchStack
		return err
	}
	eff.hold = cur.Hold
	var before []byte
	if cur.Settings != nil {
		eff.had = true
		before, _ = json.Marshal(cur.Settings)
	}
	merged, err := eff.content.Merge(cur.Settings)
	if err != nil {
		return err
	}
	after, _ := json.Marshal(merged)
	eff.changes, err = approval.Diff(before, after)
	return err
}

// windowKindEffect compares with the window in force; a part the proposal leaves out keeps its value.
func windowKindEffect(ctx context.Context, b Backend, eff *kindEffect) error {
	read := b.Window
	if eff.host {
		read = b.HostWindow
	}
	cur, err := read(ctx)
	if err != nil {
		return err
	}
	type shape struct {
		Days     string `json:"days"`
		Start    string `json:"start"`
		Duration string `json:"duration"`
		Zone     string `json:"zone"`
	}
	before := shape{strings.Join(cur.Days, ","), cur.Start, cur.Duration, cur.Zone}
	after, w := before, eff.window
	if w.Days != nil {
		after.Days = strings.Join(w.Days, ",")
	}
	if w.Start != "" {
		after.Start = w.Start
	}
	if w.Duration != "" {
		after.Duration = w.Duration
	}
	if w.Zone != "" {
		after.Zone = w.Zone
	}
	bj, _ := json.Marshal(before)
	aj, _ := json.Marshal(after)
	eff.changes, err = approval.Diff(bj, aj)
	return err
}

func isBackupCommand(path string) bool {
	return path == "backup.command" || strings.HasPrefix(path, "backup.command[")
}

// kindContentLines is what the proposal holds, every value in full and wrapped, never cut. A backup command is
// marked and drawn as a warning, because it runs on the host later.
func (m *Model) kindContentLines(eff *kindEffect, width int) []string {
	t := m.text
	if eff.kind == control.ProposalKindGrant {
		return m.grantContentLines(eff, width)
	}
	if eff.kind == control.ProposalKindStackHold {
		return m.holdContentLines(eff, width)
	}
	if eff.kind == control.ProposalKindStackAction {
		return m.actionContentLines(eff, width)
	}
	if eff.kind == control.ProposalKindStackPromote {
		return m.promoteContentLines(eff, width)
	}
	if eff.kind == control.ProposalKindStackDatadir {
		return m.datadirContentLines(eff, width)
	}
	if isServiceCmdKind(eff.kind) {
		return m.serviceCmdContentLines(eff, width)
	}
	if eff.kind == control.ProposalKindSourceMove {
		return m.moveContentLines(eff, width)
	}
	if eff.kind == control.ProposalKindUpdateVersion {
		return m.updateContentLines(eff, width)
	}
	if eff.kind == control.ProposalKindRollback {
		return m.rollbackContentLines(eff, width)
	}
	if eff.src != nil {
		return m.sourceContentLines(eff, width)
	}
	var lines []string
	if eff.kind == control.ProposalKindStackSettings {
		lines = m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropStack, eff.stack), width)
	}
	command := false
	for _, ch := range eff.proposed {
		style, mark := kittui.StyleText, ""
		if isBackupCommand(ch.Path) {
			style, mark, command = kittui.StyleWarn, "!! ", true
		}
		lines = append(lines, m.wrapped(detailIndent, style, mark+ch.Path+": "+ch.After, width)...)
	}
	if command {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textPropBackupCommand), width)...)
	}
	return lines
}

// kindApplied is the answer of a proposal of a settings kind that was applied.
type kindApplied struct {
	eff      *kindEffect
	settings control.StackSettingsSetResult
	window   control.WindowResult
	channel  control.NotifyChannelInfo
	grant    grantResult
	update   updateResult
	rollback control.ReturnRunResult
	source   sourceResult
}

// approveKind asks for the approval of the open proposal with the difference shown. Nothing is changed until the
// person says yes.
func (m *Model) approveKind() tea.Cmd {
	v := &m.pv
	eff := v.kind
	shown := &proposalCtx{id: v.id, fingerprint: v.info.Fingerprint, effect: eff.sig, gen: v.gen, engine: v.engine}
	t := m.text
	if eff.kind == control.ProposalKindGrant {
		m.askGrantSudo(eff, shown)
		return nil
	}
	if eff.kind == control.ProposalKindStackHold {
		m.approveHold(eff, shown)
		return nil
	}
	if m.approveStackKind(eff, shown) {
		return nil
	}
	if eff.kind == control.ProposalKindUpdateVersion {
		m.askUpdateSudo(eff, shown)
		return nil
	}
	if eff.kind == control.ProposalKindRollback {
		m.askRollbackData(eff, shown)
		return nil
	}
	if eff.src != nil {
		m.askSourceChangesSudo(eff, shown)
		return nil
	}
	if isChannelKind(eff.kind) {
		return m.openForm(m.proposalSecretsForm(eff, shown))
	}
	if eff.kind == control.ProposalKindSourceMove {
		m.askMoveSudo(eff, shown)
		return nil
	}
	question, consequence := t.Lookup(textAskProposalSettings, kittui.Escape(proposalShort(v.id)), eff.stack), textWhatProposalSettings
	if eff.kind == control.ProposalKindWindow {
		question, consequence = t.Lookup(textAskProposalWindow, kittui.Escape(proposalShort(v.id))), textWhatProposalWindow
	}
	question = m.askedWithReason(v.info.Reason, question)
	if m.euid() != 0 {
		sudoWhat := textWhatProposalSettingsSudo
		if eff.kind == control.ProposalKindWindow {
			sudoWhat = textWhatProposalWindowSudo
		}
		m.askKindSudo(eff, shown, question, sudoWhat, nil)
		return nil
	}
	body := func(width int) []string { return m.kindEffectLines(eff, width) }
	m.askSheet(textTitleProposalApprove, question, t.Lookup(consequence), body,
		[]kittui.Answer{{Action: actYes, Label: textAnswerYes}, {Action: actNo, Label: textAnswerCancel}},
		func() tea.Cmd {
			ctx := m.engineCtx(shown.engine)
			return m.writeCall(opProposalApply, shown.id, func(b Backend) (any, error) {
				return approveKindAndApply(ctx, b, shown, eff)
			})
		})
	return nil
}

// approveKindAndApply is the last step of approving, in one background operation: the proposal and the settings
// or window in force are read again and compared with what was shown; the service takes the approval for the
// shown fingerprint, which locks the proposal; then the content shown is written through the call the forms and
// the CLI use, and its result is kept on the proposal. A difference or a refusal before the write changes nothing.
func approveKindAndApply(ctx context.Context, b Backend, p *proposalCtx, eff *kindEffect) (any, error) {
	now := loadProposal(ctx, b, nil, p.gen, p.id, true, nil)
	if now.err != nil {
		return nil, now.err
	}
	if proposalChanged(now, p) {
		return proposalRefused{now}, nil
	}
	if _, err := b.ProposalApprove(ctx, control.ProposalApproveArgs{ID: p.id, Fingerprint: p.fingerprint}); err != nil {
		return proposalDone{err: err}, nil
	}
	applied := kindApplied{eff: eff}
	var err error
	switch {
	case eff.kind == control.ProposalKindStackSettings:
		applied.settings, err = applySettingsProposal(ctx, b, eff.content)
	case eff.kind == control.ProposalKindStackHold:
		err = applyHold(ctx, b, eff.stackHold)
	case eff.kind == control.ProposalKindStackAction:
		err = applyAction(ctx, b, eff.stackAction)
	case hostWindowEngine(p.engine):
		applied.window, err = b.HostWindowSet(ctx, eff.window)
	default:
		applied.window, err = b.WindowSet(ctx, eff.window)
	}
	result := control.ProposalResultArgs{ID: p.id, Fingerprint: p.fingerprint, Applied: err == nil, Retry: control.TurnedAwayForNow(err)}
	var res any = applied
	if err != nil {
		result.Message, res = failureMessage(err), nil
	}
	_, resultErr := b.ProposalResult(ctx, result)
	return proposalDone{res: res, err: err, resultErr: resultErr}, nil
}
