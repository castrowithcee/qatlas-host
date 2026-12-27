package control

// The events of a run that started the stack without seeing it ready, and of the stack becoming ready.
const (
	NotifyEventNotReady = "not-ready"
	NotifyEventReady    = "ready"
	// NotifyEventCheckFailed is a stack whose registry check failed until the end of the maintenance window.
	NotifyEventCheckFailed = "check-failed"
	// NotifyEventPatchAvailable is a patch of a fixed tag the registry has and no update takes.
	NotifyEventPatchAvailable = "patch-available"
	// NotifyEventResourceLimitNear is a container that stayed near a limit of memory, processes or CPU.
	NotifyEventResourceLimitNear = "resource-limit-near"
	// NotifyEventRecurringFailure is a container that fails again and again at the same time of day.
	NotifyEventRecurringFailure = "recurring-failure"
	// NotifyEventRebootRequired is the host asking for a restart that finishes its updates.
	NotifyEventRebootRequired = "reboot-required"
	// NotifyEventChangeTakenBack is a change of the host that was taken back after its deadline.
	NotifyEventChangeTakenBack = "change-taken-back"
	// The events of a process the kernel ended for lack of memory and of a system service that failed or is fine again.
	NotifyEventOOMKilled        = "oom-killed"
	NotifyEventServiceFailed    = "service-failed"
	NotifyEventServiceRecovered = "service-recovered"
	// The events of the security watch: a login from a new address, a login as root, failed logins from one address,
	// a new administrator, a new SSH key and a new open port.
	NotifyEventLoginNewOrigin = "login-new-origin"
	NotifyEventLoginRoot      = "login-root"
	NotifyEventLoginFailures  = "login-failures"
	NotifyEventAdminAdded     = "admin-added"
	NotifyEventSSHKeyAdded    = "ssh-key-added"
	NotifyEventPortOpened     = "port-opened"
	// NotifyEventBreakInSuspicion is a successful login that followed many failed ones or a ban, sent at once.
	NotifyEventBreakInSuspicion = "break-in-suspicion"
	// NotifyEventAutostartAdded is a new unit or cron job that nothing explains, NotifyEventRootAccessAdded a new
	// account with UID 0 or library every program loads, sent at once.
	NotifyEventAutostartAdded  = "autostart-added"
	NotifyEventRootAccessAdded = "root-access-added"
	// NotifyEventProgramChanged are program files that differ from what their packages brought, sent at once.
	NotifyEventProgramChanged = "program-changed"
	// NotifyEventSystemFilesChanged are system files that neither an update nor qhost changed, sent at once.
	NotifyEventSystemFilesChanged = "system-files-changed"
	// NotifyEventBreakInReaction is what qhost did by itself about a suspicion of a break-in, sent at once.
	NotifyEventBreakInReaction = "break-in-reaction"
	// The events of a run of the regular backup that did not end well, sent at once, and of one that did, collected.
	NotifyEventBackupFailed = "backup-failed"
	NotifyEventBackupDone   = "backup-done"
	// NotifyEventBackupCheckFailed is a run of the weekly check of the backups that found a fault, sent at once.
	NotifyEventBackupCheckFailed = "backup-check-failed"
	// The events of a resource of the host that runs low or critically low, and of its situation ending.
	NotifyEventResourceWarning  = "resource-warning"
	NotifyEventResourceCritical = "resource-critical"
	NotifyEventResourceResolved = "resource-resolved"
	// The events of the security assessment of the host service: a new critical finding, at once, and a new
	// important finding or note, collected.
	NotifyEventSecurityAlert   = "security-alert"
	NotifyEventSecurityFinding = "security-finding"
	// NotifyEventProposalSubmitted is a new proposal of an agent or a control station. A channel receives it only
	// when it selects it: selecting no events does not include it.
	NotifyEventProposalSubmitted = "proposal-submitted"
	// NotifyEventStationAction is an action a control station ran on the host without an approval, collected.
	NotifyEventStationAction = "station-action"
)

// The values of the report setting of a channel of the host.
const (
	NotifyReportOff    = "off"
	NotifyReportDaily  = "daily"
	NotifyReportWeekly = "weekly"
)
