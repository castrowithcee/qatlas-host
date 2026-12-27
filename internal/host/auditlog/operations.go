package auditlog

// The actions an entry can record, grouped by the area that takes them. An entry names the action, never an
// argument, a value, or a secret.
const (
	// OperationLogRead is a read of the action log.
	OperationLogRead = "log.read"

	// The control socket: a request that names no known operation, is malformed, too large or too slow
	// is logged as OperationControlRequest; a peer turned away as OperationControlRefuse.
	OperationControlRequest = "control.request"
	OperationControlRefuse  = "control.refuse"
	OperationControlStatus  = "control.status"
	// OperationControlPair is the pairing of a control station: its permanent key took the place of its invitation,
	// or the root helper failed. A pairing without a valid invitation or with a key that is not accepted is
	// OperationControlRefuse. Both name the station, never the key.
	OperationControlPair = "control.pair"
	// OperationControlRekey is the swap of the key of a control station for a new one it sent, or a failed run of
	// the root helper for it. A swap the host does not allow is OperationControlRefuse. Both name the station,
	// never a key. On the control station it is the request to swap its key and, for each host that took the new
	// key, an entry with the id of the station there.
	OperationControlRekey = "control.rekey"
	// OperationControlRedeem is the redemption of a token on the control station: the result and the id of the
	// station, never the token or a key.
	OperationControlRedeem = "control.redeem"
	// OperationControlGroup is a change of the groups of the hosts of a control station: hosts put into a group or out
	// of it, or a group renamed. The entry names no host and no group.
	OperationControlGroup = "control.group"
	// OperationControlRoute is a change of the ways a control station takes to a host. The entry names no host and no way.
	OperationControlRoute = "control.route"
	// OperationControlDevice is a step that brings a new device to the hosts of a control station: its text made, the device
	// proposed or only looked up, the list of hosts taken or only shown. The entry names no device, no host and no key.
	OperationControlDevice = "control.device"
	// OperationControlProfile is a profile a control station proposed to coupled hosts, or only looked up which of them take
	// one. The entry names no host and nothing of the profile.
	OperationControlProfile = "control.profile"
	// OperationControlBackupKeys is the display of the backup keys a control station keeps of its hosts. The entry
	// names no host, no target and no key.
	OperationControlBackupKeys = "control.backup-keys"
	// OperationControlPropose, OperationControlWithdraw and OperationControlProposals are what this host, as a control
	// station, asked a coupled host about its proposals there: one submitted, one withdrawn, the list read. The entry
	// names the id of the station on that host, never the proposal, its content or the host.
	OperationControlPropose   = "control.propose"
	OperationControlWithdraw  = "control.withdraw"
	OperationControlProposals = "control.proposals"
	// OperationControlPermissions, OperationControlOrder and OperationControlOrderStatus are what this host, as a
	// control station, asks and orders a coupled host to run without an approval.
	OperationControlPermissions = "control.permissions"
	OperationControlOrder       = "control.order"
	OperationControlOrderStatus = "control.order-status"
	// The steps of a handover of a stack this host, as a control station, leads between two coupled hosts. The entry names
	// the id of the station on the source, on the target when the source is not coupled, never the stack, a host, the key
	// or the receipt.
	OperationControlHandoverStart    = "control.handover.start"
	OperationControlHandoverContinue = "control.handover.continue"
	OperationControlHandoverShow     = "control.handover.show"
	OperationControlHandoverPreview  = "control.handover.preview"
	OperationControlHandoverCancel   = "control.handover.cancel"
	// The moves of several stacks between two coupled hosts, which the host service leads as handovers.
	OperationControlMoveStart    = "control.move.start"
	OperationControlMoveShow     = "control.move.show"
	OperationControlMoveContinue = "control.move.continue"
	OperationControlMoveCancel   = "control.move.cancel"

	// OperationHostChange is a change of the host that root made with a registered action. Its entry names
	// the human behind sudo as the client and the action in Host, never an argument.
	OperationHostChange = "host.change"

	// OperationHostLocal is a change that a local function of the class root made without the journal of host
	// changes, such as adding a webhook. Its entry names the function in LocalAction, never an argument.
	OperationHostLocal = "host.local"

	// The proposals of changes of the host: a submission, a withdrawal, a read of the list or of one proposal,
	// and root's approval, rejection and report of the result. The entry names the action, never the proposal,
	// its content or a reason.
	OperationProposalSubmit   = "proposal.submit"
	OperationProposalWithdraw = "proposal.withdraw"
	OperationProposalRead     = "proposal.read"
	OperationProposalApprove  = "proposal.approve"
	OperationProposalReject   = "proposal.reject"
	OperationProposalResult   = "proposal.result"
	// OperationProposalOwnSubmit and OperationProposalOwnWithdraw are a proposal that qhost made by itself and one it took
	// back. No request leads to them.
	OperationProposalOwnSubmit   = "proposal.own-submit"
	OperationProposalOwnWithdraw = "proposal.own-withdraw"
	// OperationUsageRead is a read of the current load of the host.
	OperationUsageRead = "usage.read"
	// OperationProposalCommands is a change of the switch for proposals of free commands.
	OperationProposalCommands = "proposal.commands"
	// OperationUsageHistorySettings is a change of the settings of the usage history.
	OperationUsageHistorySettings = "usage.history.settings"
	// OperationResourceAlertsSettings is a change of the thresholds, hold times and forecast of the watch for
	// scarce resources.
	OperationResourceAlertsSettings = "resource.alerts.settings"
	// OperationNotifyRead is a read of the notification channels of the host, OperationNotifyChange a change of
	// one and OperationNotifyTest a test message over one.
	OperationNotifyRead   = "notify.read"
	OperationNotifyChange = "notify.change"
	OperationNotifyTest   = "notify.test"
	// OperationVaultRead is a read of the status of the vault of the host service, OperationVaultUnlock an
	// opening of it by a person and OperationVaultChange its setup or a change of its keys or of its way.
	OperationVaultRead   = "vault.read"
	OperationVaultUnlock = "vault.unlock"
	OperationVaultChange = "vault.change"
	// OperationStorageRead is a read of the overview of the stored data; OperationStorageCleanup is root's
	// cleanup of expired data.
	OperationStorageRead    = "storage.read"
	OperationStorageCleanup = "storage.cleanup"
	// OperationAlertsRead is the read of the kills for lack of memory the host service saw, for the Overview.
	OperationAlertsRead = "alerts.read"
	// OperationSecurityRead is the read of the anomalies of the security watch; OperationSecurityChange marks an
	// origin or a finding as known or clears a suspicion of a break-in.
	OperationSecurityRead   = "security.read"
	OperationSecurityChange = "security.change"
	// OperationBackupRead is the read of the result and the snapshots of the regular backup.
	OperationBackupRead = "backup.read"
	// OperationUpdatesRead is the read of the number of open updates.
	OperationUpdatesRead = "updates.read"
	// OperationBackupKeysRead is the question of a control station for the backup keys encrypted to it.
	OperationBackupKeysRead = "backup.keys-read"
	// OperationStationOrder is an order of a control station handed to the station runner, with the code of a refusal.
	// What the order did is an entry of OperationHostChange once it ended. OperationStationOrderStatus is the question how
	// one stands and OperationStationPermissions the one what the station may run without an approval.
	OperationStationOrder       = "station.order"
	OperationStationOrderStatus = "station.order-status"
	OperationStationPermissions = "station.permissions"
	// OperationProfileRead is the read of how the host differs from its assigned profiles.
	OperationProfileRead = "profile.read"
	// OperationProfileSourceRead is a read of the profile source or of one of its files, OperationProfileSourceChange
	// its setting or removal or the look at the host key of its server, and OperationProfileSourceFetch a fetch a
	// person asked for. No entry names the address or a file.
	OperationProfileSourceRead   = "profile.source.read"
	OperationProfileSourceChange = "profile.source.change"
	OperationProfileSourceFetch  = "profile.source.fetch"

	// OperationHelperAuthEvents and OperationHelperSSHKeys are one run of the root helper for the task of that
	// name. The entry holds the result and its error code, never the arguments or the answer.
	OperationHelperAuthEvents = "helper.auth-events"
	OperationHelperSSHKeys    = "helper.ssh-keys"
	// OperationHelperFail2banBans is one run of the root helper that reads the bans of fail2ban.
	OperationHelperFail2banBans = "helper.fail2ban-bans"
	// OperationHelperStationSweep is the removal of an expired invitation of a control station by the root helper,
	// one entry for each station, or one without a station for a failed run.
	OperationHelperStationSweep = "helper.station-sweep"
)

// knownOperations is every action Validate accepts, so a new one is added here.
var knownOperations = map[string]bool{
	OperationLogRead: true, OperationControlRequest: true, OperationControlRefuse: true, OperationControlStatus: true,
	OperationHostChange: true, OperationHostLocal: true, OperationProposalSubmit: true, OperationProposalWithdraw: true, OperationProposalRead: true,
	OperationProposalApprove: true, OperationProposalReject: true, OperationProposalResult: true, OperationProposalOwnSubmit: true, OperationProposalOwnWithdraw: true, OperationProposalCommands: true, OperationUsageRead: true,
	OperationUsageHistorySettings: true, OperationResourceAlertsSettings: true, OperationNotifyRead: true, OperationNotifyChange: true, OperationNotifyTest: true,
	OperationVaultRead: true, OperationVaultUnlock: true, OperationVaultChange: true,
	OperationStorageRead: true, OperationStorageCleanup: true, OperationAlertsRead: true,
	OperationSecurityRead: true, OperationSecurityChange: true, OperationBackupRead: true, OperationUpdatesRead: true, OperationBackupKeysRead: true, OperationProfileRead: true,
	OperationStationOrder: true, OperationStationOrderStatus: true, OperationStationPermissions: true,
	OperationHelperAuthEvents: true, OperationHelperSSHKeys: true, OperationHelperFail2banBans: true, OperationHelperStationSweep: true, OperationControlPair: true,
	OperationControlRedeem: true, OperationControlRekey: true, OperationControlGroup: true, OperationControlRoute: true, OperationControlDevice: true, OperationControlProfile: true, OperationControlBackupKeys: true,
	OperationProfileSourceRead: true, OperationProfileSourceChange: true, OperationProfileSourceFetch: true,
	OperationControlPropose: true, OperationControlWithdraw: true, OperationControlProposals: true,
	OperationControlPermissions: true, OperationControlOrder: true, OperationControlOrderStatus: true,
	OperationControlHandoverStart: true, OperationControlHandoverContinue: true, OperationControlHandoverShow: true, OperationControlHandoverCancel: true, OperationControlHandoverPreview: true,
	OperationControlMoveStart: true, OperationControlMoveShow: true, OperationControlMoveContinue: true, OperationControlMoveCancel: true,
}

// stationSide are the actions this host takes as a control station: their entries name its id on another host, so
// they are no access of a station of that id here.
var stationSide = map[string]bool{
	OperationControlRedeem: true, OperationControlPropose: true, OperationControlWithdraw: true, OperationControlProposals: true,
	OperationControlPermissions: true, OperationControlOrder: true, OperationControlOrderStatus: true,
	OperationControlHandoverStart: true, OperationControlHandoverContinue: true, OperationControlHandoverShow: true, OperationControlHandoverCancel: true, OperationControlHandoverPreview: true,
	OperationControlMoveStart: true, OperationControlMoveShow: true, OperationControlMoveContinue: true, OperationControlMoveCancel: true,
}

// KnownOperation reports whether action is one of the Operation constants.
func KnownOperation(action string) bool { return knownOperations[action] }
