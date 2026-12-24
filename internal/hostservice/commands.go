package hostservice

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/logview"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
	"github.com/castrowithcee/qatlas-host/internal/station"
)

// call is one request as a handler sees it. A handler that records a change of the host sets change, changeUID
// and changeCode; the entry then names that change and that user instead of the peer, and carries changeCode as
// its error code when it is set.
type call struct {
	// uid is the peer of the request.
	uid  uint32
	args json.RawMessage

	change     *auditlog.Host
	changeUID  uint32
	changeCode string
	// station names the control station an entry belongs to, when a handler knows its id; for a request of a control
	// station it is that of the forced command.
	station string
	// forStation is set for a request of a control station: the answer is reduced to what it may see.
	forStation bool
	// local names the local function of the class root that a host.local request reports.
	local string

	// stream is set by a handler that started a stream.
	stream *usageStream
}

type callKey struct{}

// withCall returns ctx carrying c, so a handler of the registry can reach the request it serves.
func withCall(ctx context.Context, c *call) context.Context {
	return context.WithValue(ctx, callKey{}, c)
}

// handler adapts h to a registry handler; the request comes from the context dispatch built.
func handler(h func(*call) (any, error)) control.Handler {
	return func(ctx context.Context, _ json.RawMessage) (any, error) {
		c, _ := ctx.Value(callKey{}).(*call)
		if c == nil {
			return nil, errors.New("no request in the context")
		}
		return h(c)
	}
}

// commandSpec is one command of the registry table.
type commandSpec struct {
	name, action string
	class        control.Class
	handle       func(*call) (any, error)
}

// registry returns the commands of the host service, each with its class and scope host, and the log action
// each one's requests are recorded under.
func (s *server) registry(store *proposals.Store) (*control.Registry, map[string]string, error) {
	reg := control.NewRegistry()
	actions := map[string]string{}
	add := func(name, action string, class control.Class, h control.Handler) error {
		actions[name] = action
		return reg.Register(name, control.Command{Class: class, Scope: control.ScopeHost, Handle: h})
	}
	for _, c := range slices.Concat(s.commandSpecs(storage{s: s, props: store}), s.profileSourceSpecs(), s.stackOrderSpecs(), s.moveSpecs(), s.deviceSpecs(), s.profileProposeSpecs()) {
		if err := add(c.name, c.action, c.class, handler(c.handle)); err != nil {
			return nil, nil, err
		}
	}
	// The CPU measurement waits briefly, so it follows the context of the request.
	if err := cmp.Or(
		add(control.HostUsageCommand, auditlog.OperationUsageRead, control.ClassRead, s.readUsage),
		add(control.ProfileCompareCommand, auditlog.OperationProfileRead, control.ClassRead, s.profileCompare),
		add(control.HostUsageHistoryCommand, auditlog.OperationUsageRead, control.ClassRead, s.usageHistory),
		add(control.ControlRedeemCommand, auditlog.OperationControlRedeem, control.ClassChange, handler(s.controlRedeem)), s.securityCommands(add)); err != nil {
		return nil, nil, err
	}
	if err := proposalCommands(add, store, s.commandSwitch.Enabled, s.stationApproval); err != nil {
		return nil, nil, err
	}
	return reg, actions, nil
}

// commandSpecs are the commands of the registry whose handler needs no context of its own.
func (s *server) commandSpecs(st storage) []commandSpec {
	return []commandSpec{
		{control.StatusCommand, auditlog.OperationControlStatus, control.ClassRead, s.status},
		{control.HostLogListCommand, auditlog.OperationLogRead, control.ClassRead, s.logList},
		{control.HostLogVerifyCommand, auditlog.OperationLogRead, control.ClassRead, s.logVerify},
		// The sudo call that made the change is the proof, so only root may report one.
		{control.HostRecordCommand, auditlog.OperationHostChange, control.ClassChange, s.hostRecord},
		{control.HostLocalCommand, auditlog.OperationHostLocal, control.ClassChange, hostLocal},
		{control.HostCommandsSetCommand, auditlog.OperationProposalCommands, control.ClassChange, s.commandsSet},
		{control.HostCommandsStatusCommand, auditlog.OperationProposalRead, control.ClassRead, s.commandsStatus},
		{control.HostUsageHistorySetCommand, auditlog.OperationUsageHistorySettings, control.ClassChange, s.historySet},
		{control.HostUsageHistorySettingsCommand, auditlog.OperationUsageRead, control.ClassRead, s.historySettings},
		{control.HostResourceAlertsSetCommand, auditlog.OperationResourceAlertsSettings, control.ClassChange, s.resourceSet},
		{control.HostResourceAlertsSettingsCommand, auditlog.OperationUsageRead, control.ClassRead, s.resourceSettingsRead},
		{control.HostResourceAlertsCommand, auditlog.OperationUsageRead, control.ClassRead, s.resourceActive},
		{control.HostUsageStreamCommand, auditlog.OperationUsageRead, control.ClassRead, s.startUsageStream},
		{control.StateCheckCommand, auditlog.OperationControlStatus, control.ClassRead, s.stateCheck},
		{control.NotifyListCommand, auditlog.OperationNotifyRead, control.ClassRead, s.notifyList},
		{control.NotifyAddCommand, auditlog.OperationNotifyChange, control.ClassChange, s.notifyAdd},
		{control.NotifySetCommand, auditlog.OperationNotifyChange, control.ClassChange, s.notifySet},
		{control.NotifyRemoveCommand, auditlog.OperationNotifyChange, control.ClassChange, s.notifyRemove},
		{control.NotifyTestCommand, auditlog.OperationNotifyTest, control.ClassChange, s.notifyTest},
		{control.NotifyFollowAllowedCommand, auditlog.OperationNotifyRead, control.ClassRead, s.notifyFollowAllowed},
		{control.NotifyFollowAllowCommand, auditlog.OperationNotifyChange, control.ClassChange, s.notifyFollowAllow},
		{control.VaultStatusCommand, auditlog.OperationVaultRead, control.ClassRead, s.vaultStatus},
		{control.VaultSetupCommand, auditlog.OperationVaultChange, control.ClassChange, s.vaultSetup},
		{control.VaultUnlockCommand, auditlog.OperationVaultUnlock, control.ClassChange, s.vaultUnlock},
		{control.VaultModeCommand, auditlog.OperationVaultChange, control.ClassChange, s.vaultMode},
		{control.VaultPassphraseCommand, auditlog.OperationVaultChange, control.ClassChange, s.vaultPassphrase},
		{control.VaultRecoveryCommand, auditlog.OperationVaultChange, control.ClassChange, s.vaultRecovery},
		{control.SoftwareSecretsSetCommand, auditlog.OperationVaultChange, control.ClassChange, s.softwareSecretsSet},
		{control.SoftwareSecretsDeleteCommand, auditlog.OperationVaultChange, control.ClassChange, s.softwareSecretsDelete},
		{control.StationListCommand, auditlog.OperationControlStatus, control.ClassRead, s.stationList},
		{control.HostsCommand, auditlog.OperationControlStatus, control.ClassRead, s.controlHosts},
		{control.ControlRekeyCommand, auditlog.OperationControlRekey, control.ClassChange, s.controlRekey},
		{control.ControlBackupKeysCommand, auditlog.OperationControlBackupKeys, control.ClassChange, s.controlBackupKeys},
		{control.ControlGroupSetCommand, auditlog.OperationControlGroup, control.ClassChange, s.controlGroupSet},
		{control.ControlGroupRenameCommand, auditlog.OperationControlGroup, control.ClassChange, s.controlGroupRename},
		{control.ControlRouteSetCommand, auditlog.OperationControlRoute, control.ClassChange, s.controlRouteSet},
		{control.ControlRouteClearCommand, auditlog.OperationControlRoute, control.ClassChange, s.controlRouteClear},
		{control.ControlProposeCommand, auditlog.OperationControlPropose, control.ClassPropose, s.controlPropose},
		{control.ControlWithdrawCommand, auditlog.OperationControlWithdraw, control.ClassPropose, s.controlWithdraw},
		{control.ControlProposalsCommand, auditlog.OperationControlProposals, control.ClassRead, s.controlProposals},
		{control.ControlPermissionsCommand, auditlog.OperationControlPermissions, control.ClassRead, s.controlPermissions},
		{control.ControlStationKeyCommand, auditlog.OperationControlPermissions, control.ClassRead, s.controlStationKey},
		{control.ControlOrderCommand, auditlog.OperationControlOrder, control.ClassChange, s.controlOrder},
		{control.ControlOrderStatusCommand, auditlog.OperationControlOrderStatus, control.ClassRead, s.controlOrderStatus}, {control.ControlOrdersCommand, auditlog.OperationControlOrderStatus, control.ClassRead, s.controlOrders},
		{control.ControlMovePreviewCommand, auditlog.OperationControlHandoverPreview, control.ClassRead, s.controlMovePreview}, {control.ControlHandoverStartCommand, auditlog.OperationControlHandoverStart, control.ClassPropose, s.controlHandoverStart},
		{control.ControlHandoverContinueCommand, auditlog.OperationControlHandoverContinue, control.ClassPropose, s.controlHandover((*station.Station).ContinueHandover)},
		{control.ControlHandoverShowCommand, auditlog.OperationControlHandoverShow, control.ClassRead, s.controlHandover((*station.Station).ShowHandover)},
		{control.ControlHandoverCancelCommand, auditlog.OperationControlHandoverCancel, control.ClassPropose, s.controlHandover((*station.Station).CancelHandover)},
		{control.StorageCommand, auditlog.OperationStorageRead, control.ClassRead, st.overview},
		{control.StorageCleanupCommand, auditlog.OperationStorageCleanup, control.ClassChange, st.cleanup},
		{control.HostAuthEventsCommand, auditlog.OperationHelperAuthEvents, control.ClassRead, s.authEvents},
		{control.HostAlertsCommand, auditlog.OperationAlertsRead, control.ClassRead, s.alertsRead}, {control.HostBackupCommand, auditlog.OperationBackupRead, control.ClassRead, s.backupRead},
		{control.HostUpdatesCommand, auditlog.OperationUpdatesRead, control.ClassRead, s.updatesRead},
		{control.HostSoftwareBansCommand, auditlog.OperationHelperFail2banBans, control.ClassRead, s.softwareBans},
		{control.HostSSHKeysCommand, auditlog.OperationHelperSSHKeys, control.ClassRead, s.sshKeys},
	}
}

func badRequest() *control.Error {
	return control.NewError(control.CodeBadRequest, "the arguments are not valid for this command")
}

func (s *server) status(*call) (any, error) {
	return StatusResult{Version: s.version, StartedAt: s.started, DisplayName: s.displayName()}, nil
}

// logList returns the parsed fields of entries only, never a raw line, and at most control.HostLogMaxLimit of
// them, which stays far below the size limit of an answer.
func (s *server) logList(c *call) (any, error) {
	var a control.HostLogListArgs
	if len(c.args) > 0 {
		if err := json.Unmarshal(c.args, &a); err != nil {
			return nil, badRequest()
		}
	}
	f, err := logview.ParseFilter(a)
	if err != nil {
		return nil, err
	}
	q := auditlog.Query{From: f.From, To: f.To, Action: f.Action, Result: f.Result, Limit: f.Limit, After: f.After}
	page, err := auditlog.Read(s.logDir, q)
	if err != nil {
		if errors.Is(err, auditlog.ErrBadCursor) {
			return nil, badRequest()
		}
		return nil, fmt.Errorf("read the action log: %w", err)
	}
	out := control.HostLogListResult{Entries: make([]control.HostLogEntry, len(page.Records)), Next: page.Next}
	for i, r := range page.Records {
		e := r.Entry
		out.Entries[i] = control.HostLogEntry{
			Seq: r.Seq, Time: r.Time, ClientUID: e.ClientUID, Action: e.Action,
			Result: e.Result, ErrorCode: e.ErrorCode, DurationMS: e.DurationMS, Local: e.LocalAction, Station: e.Station,
			Caller: control.Caller{SudoUID: e.SudoUID, Terminal: e.Terminal, Agent: e.Agent},
		}
		if h := e.Host; h != nil {
			out.Entries[i].Change = &control.HostLogChange{ActionID: h.ActionID, JournalID: h.JournalID, UndoOf: h.UndoOf, ProposalID: h.ProposalID}
		}
	}
	return out, nil
}

// logVerify checks the hash chain of every day file.
func (s *server) logVerify(*call) (any, error) {
	report, err := auditlog.Verify(s.logDir)
	if err != nil {
		return nil, fmt.Errorf("verify the action log: %w", err)
	}
	return logview.VerifyResult(report), nil
}

// The error codes the entry of a change of the host that did not stand carries.
const (
	codeChangeFailed   = "change-failed"
	codeChangeRestored = "change-restored"
)

// hostRecord turns a host.record request into the entry it leaves: the human behind sudo as its client, the
// change, and the error code of a change that did not stand. Everything it takes is a fixed word or an
// identifier checked against its form.
func (s *server) hostRecord(c *call) (any, error) {
	var a control.HostRecordArgs
	if err := json.Unmarshal(c.args, &a); err != nil {
		return nil, badRequest()
	}
	change := auditlog.Host{ActionID: a.Action, JournalID: a.JournalID, UndoOf: a.UndoOf, ProposalID: a.ProposalID}
	if change.Validate() != nil || a.Deadline && a.UndoOf == "" {
		return nil, badRequest()
	}
	var code string
	switch a.Result {
	case control.HostResultApplied:
	case control.HostResultFailed:
		code = codeChangeFailed
	case control.HostResultRestored:
		code = codeChangeRestored
	default:
		return nil, badRequest()
	}
	// The request is served either way; the entry of a change that did not stand carries the code.
	c.change, c.changeUID, c.changeCode = &change, a.SudoUID, code
	s.drift.changed()
	if a.Deadline {
		s.reportTakeBack(a)
	}
	return struct{}{}, nil
}

// hostLocal turns a host.local request into the entry of a local function of the class root. Only a function
// of the fixed list is taken, so the entry holds a word of ours and no text of the client.
func hostLocal(c *call) (any, error) {
	var a control.HostLocalArgs
	if err := json.Unmarshal(c.args, &a); err != nil || !control.ValidLocalAction(a.Action) {
		return nil, badRequest()
	}
	switch a.Result {
	case control.HostResultApplied:
	case control.HostResultFailed:
		c.changeCode = codeChangeFailed
	default:
		return nil, badRequest()
	}
	c.local = a.Action
	return struct{}{}, nil
}
