package formatnum

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// store is one stored state with a format number: the package and source file that own it, the file it lives
// in below a state folder, and the field (or first line) that carries the number.
type store struct {
	Package string
	Source  string
	File    string
	Field   string
	// New is true for a store that got its number with the format-number work, false for one that had it.
	// The runlog, the proposals, the journal and the service log existed without a number: a file without one
	// is format 1 there, and only a higher or unreadable number is refused.
	New bool
	// Num is the format number the code holds for the store and the older numbers it reads.
	Num number
}

// number is what the inventory states about the numbers of one store; the test reads the same from the code.
type number struct {
	// Const names the constant that holds the current number, in the package of the source file.
	Const   string
	Current int
	// Older are the numbers below Current that the code reads or converts, and Tests names for each of them
	// a test in the package that reads a file with that number.
	Older []int
	Tests map[int]string
	// Via names a function in the package that converts the previous number from an earlier file of the
	// store, for a store whose previous number was never a file of its own name.
	Via string
}

// stores is the inventory. Every store here has its own test that a higher and a missing number are refused
// with this package's error and leave the file byte-identical, except the four that existed without a number.
var stores = []store{
	{"notifier", "notifier/store.go", "notify.json", "schema", false, number{Const: "settingsSchema", Current: 10, Older: []int{1, 2, 3, 4, 5, 6, 7, 8, 9}, Tests: map[int]string{9: "TestInstanceChannelOfFormat9GetsStoppedOutsideOnUpdate", 8: "TestInstanceFileOfThePreviousReleaseKeepsItsEvents", 7: "TestChannelOfAnEarlierFormatStaysReadable", 1: "TestSettingsInFormat1GiveFailedChannelsTheReadinessEvents", 2: "TestSettingsInFormat2GiveUpdateAvailableChannelsCheckFailed", 3: "TestSettingsInFormat3HaveContainerLogsOffAndFormat4RoundTrips", 4: "TestSettingsInFormat4LoadWithoutImmediateEvents", 5: "TestSettingsInFormat5GiveContainerFailedChannelsResourceLimitNear", 6: "TestSettingsInFormat6GiveContainerFailedChannelsRecurringFailure"}}},
	{"notifier", "notifier/hoststore.go", "notify-channels.json (host service)", "schema", true, number{Const: "hostSettingsSchema", Current: 20, Older: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19}, Tests: map[int]string{19: "TestHostChannelOfFormat19GetsBreakInReactionWithTheSuspicions", 18: "TestHostChannelOfFormat18GetsSystemFilesChangedOnUpdate", 17: "TestHostChannelOfFormat17GetsProgramChangedOnUpdate", 16: "TestHostChannelOfFormat16GetsPersistenceEventsOnUpdate", 15: "TestHostChannelOfFormat15GetsBreakInSuspicionOnUpdate", 14: "TestHostChannelOfFormat14GetsStoppedOutsideOnUpdate", 13: "TestHostChannelOfFormat13GetsStationActionOnUpdate", 12: "TestHostFileOfThePreviousReleaseKeepsItsEvents", 11: "TestHostChannelOfFormat11StaysReadableWithoutALook", 1: "TestHostChannelWithAllEventsGetsRebootRequiredOnUpdate", 2: "TestHostChannelFormat2GetsChangeTakenBack", 3: "TestHostChannelOfFormat3GetsTheAlertEventsOnUpdate", 4: "TestHostChannelOfFormat4GetsTheSecurityEventsOnUpdate", 5: "TestHostChannelOfFormat5GetsTheBackupEventsOnUpdate", 6: "TestHostChannelOfFormat6GetsTheResourceEventsOnUpdate", 7: "TestHostChannelOfFormat7GetsTheSecurityAlertsAndReportWeekly", 8: "TestHostChannelOfFormat8GetsBackupCheckFailedOnUpdate", 9: "TestHostChannelOfFormat9GetsResourceLimitNearOnUpdate", 10: "TestHostChannelOfFormat10GetsRecurringFailureOnUpdate"}}},
	{"hostservice", "hostservice/rebootwatch.go", "reboot-notified (host service)", "schema", true, number{Const: "rebootSeenSchema", Current: 1}},
	{"hostservice", "hostservice/profilesource_store.go", "profile-source.json", "schema", true, number{Const: "profileSourceSchema", Current: 1}},
	{"profile", "host/profile/origin.go", "/etc/qhost/profile/<layer>.origin.json", "schema", true, number{Const: "originSchema", Current: 2, Older: []int{1}, Tests: map[int]string{1: "TestOriginOfTheProfileSourceStaysFormat1"}}},
	{"hostservice", "hostservice/resource_settings.go", "resource-alerts.json", "schema", true, number{Const: "resourceSettingsSchema", Current: 1}},
	{"hostservice", "hostservice/resource_watch.go", "resource-alerts-state.json", "schema", true, number{Const: "resourceStateSchema", Current: 1}},
	{"hostservice", "hostservice/alertwatch.go", "host-alerts.json (host service)", "schema", true, number{Const: "alertSchema", Current: 1}},
	{"hostservice", "hostservice/backupwatch.go", "backup-notified.json (host service)", "schema", true, number{Const: "backupSeenSchema", Current: 1}},
	{"hostservice", "hostservice/backupcheckwatch.go", "backup-check-notified.json (host service)", "schema", true, number{Const: "backupSeenSchema", Current: 1}},
	{"notifier", "notifier/follow.go", "notify-follow.json", "schema", true, number{Const: "followSchema", Current: 1}},
	{"notifier", "notifier/followallow.go", "notify-follow-allow.json (host service)", "schema", true, number{Const: "followAllowSchema", Current: 1}},
	{"notifier", "notifier/hostimport.go", "notify-import.json (host service, handed over by the update)", "schema", true, number{Const: "hostImportSchema", Current: 1}},
	{"notifier", "notifier/store.go", "notify-updates.json", "schema", false, number{Const: "fileSchema", Current: 2, Older: []int{1}, Tests: map[int]string{1: "TestSeenInFormat1IsReadAndKeptUntilTheNextMark"}}},
	{"service", "service/sources.go", "sources.json", "version", false, number{Const: "sourcesVersion", Current: 2, Older: []int{1}, Via: "migrateLegacy", Tests: map[int]string{1: "TestEarlierBindingStillBecomesTheFirstSource"}}},
	{"service", "service/sources.go", "stacks-repo.json (earlier format, read for the transition)", "version", false, number{Const: "legacyVersion", Current: 1}},
	{"service", "service/stacklimits.go", "stack-limits.json", "version", true, number{Const: "stackLimitsVersion", Current: 1}},
	{"backup", "backup/store.go", "<stack>/<id>/meta.json", "schema", false, number{Const: "metaSchema", Current: 2, Older: []int{1}, Tests: map[int]string{1: "TestReadMetaReadsSchema1WithoutIdentityAndSchema2"}}},
	{"window", "window/scheduler.go", "window.json", "schema", false, number{Const: "fileSchema", Current: 2, Older: []int{1}, Tests: map[int]string{1: "TestWindowFileInFormat1IsReadAndKept"}}},
	{"window", "window/hostfile.go", "/etc/qhost-deploy/window.json", "schema", true, number{Const: "hostSchema", Current: 1}},
	{"displayname", "displayname/displayname.go", "/etc/qhost-deploy/display-name.json", "schema", true, number{Const: "schema", Current: 1}},
	{"areas", "areas/areas.go", "/etc/qhost/areas.json", "schema", true, number{Const: "fileSchema", Current: 1}},
	{"breakin", "host/breakin/setting.go", "/etc/qhost/break-in-reaction.json", "format", true, number{Const: "settingFormat", Current: 1}},
	{"breakinrun", "host/breakinrun/runs.go", "/var/lib/qhost-host/break-in-reactions/runs.json", "format", true, number{Const: "runsFormat", Current: 1}},
	{"breakinrun", "host/breakinrun/known.go", "/run/qhost/known-origins.json (host service)", "format", true, number{Const: "knownFormat", Current: 1}},
	{"schedule", "schedule/file.go", "/etc/qhost/schedule.json", "schema", true, number{Const: "fileSchema", Current: 1}},
	{"stationrecords", "stationrecords/records.go", "station-orders/<number>.json", "schema", true, number{Const: "recordSchema", Current: 2, Older: []int{1}, Tests: map[int]string{1: "TestOnlyTheRecordOfAProfileIsFormat2"}}},
	{"stationrecords", "stationrecords/records.go", "station-orders/removed-until.json", "schema", true, number{Const: "markSchema", Current: 1}},
	{"stationperms", "stationperms/couplings.go", "/etc/qhost-deploy/station-couplings.json", "schema", true, number{Const: "couplingSchema", Current: 1}},
	{"stationperms", "stationperms/stationperms.go", "/etc/qhost/station-permissions.json", "schema", true, number{Const: "fileSchema", Current: 1}},
	{"backup", "backup/hostswitch.go", "/etc/qhost-deploy/backup.json", "schema", true, number{Const: "hostSchema", Current: 1}},
	{"engine", "engine/engine.go", "deploy/state.json", "schema", false, number{Const: "stateSchema", Current: 6, Older: []int{1, 2, 3, 4, 5}, Tests: map[int]string{1: "TestStateInFormat1IsReadAndKept", 2: "TestStateInFormat2IsReadAndKept", 3: "TestStateInFormat3IsReadAndKept", 4: "TestStateInFormat4IsReadAndKept", 5: "TestStateInFormat5IsReadAndKept"}}},
	{"engine", "engine/runlog.go", "deploy/runs/<run>.log (first line)", "schema", true, number{Const: "runLogSchema", Current: 1}},
	{"hookservice", "hookservice/config.go", "/etc/qhost-hook/config.json", "version", false, number{Const: "ConfigVersion", Current: 2, Older: []int{1}, Tests: map[int]string{1: "TestUpdateConfigLiftsFormatOneToCurrentAndKeepsHooksWithoutTime"}}},
	{"changelog", "changelog/cache.go", "<owner>_<repo>.json", "version", false, number{Const: "cacheVersion", Current: 3, Older: []int{2}, Tests: map[int]string{2: "TestVersion2CacheCountsAsEmptyAndIsReplaced"}}},
	{"stacks", "stacks/rules.go", ".qatlas/qhost/<stack>.yaml", "version", false, number{Const: "settingsVersion", Current: 2, Older: []int{1}, Tests: map[int]string{1: "TestFormat1TimeoutBecomesReadyWithin"}}},
	{"stacks", "stacks/rules.go", ".qatlas/qhost/<stack>.yaml (format 1, read and upgraded)", "version", false, number{Const: "settingsVersionV1", Current: 1}},
	{"proposals", "proposals/store.go", "proposals/<id>.json", "schema", true, number{Const: "recordSchema", Current: 6, Older: []int{1, 2, 3, 4, 5}, Tests: map[int]string{1: "TestProposalsOfFormats1And2AreStillRead", 2: "TestProposalsOfFormats1And2AreStillRead", 3: "TestOnlyARecordWithAnOutcomeIsFormat4", 4: "TestOnlyTheRestOfAProfileIsFormat5", 5: "TestOnlyAProposalOfQhostIsFormat6"}}},
	{"proposals", "proposals/switch.go", "proposal-commands.json", "schema", true, number{Const: "commandSwitchSchema", Current: 1}},
	{"service", "service/stationaccess.go", "station-access.json", "schema", true, number{Const: "stationAccessSchema", Current: 1}},
	{"handover", "handover/store.go", "handover/<id>/record.json", "format", true, number{Const: "recordFormat", Current: 1}},
	{"grants", "grants/grants.go", "grants.json", "schema", true, number{Const: "fileSchema", Current: 2, Older: []int{1}, Tests: map[int]string{1: "TestGrantsOfUsersInFormat1StayReadableAndGetTheNewNumber"}}},
	{"oldaccounts", "host/oldaccounts/numbers.go", "restore-accounts/<snapshot>.json", "format", true, number{Const: "numbersFormat", Current: 1}},
	{"guided", "hostrestore/guided/progress.go", "restore-host/progress.json", "format", true, number{Const: "progressFormat", Current: 1}},
	{"hostchange", "host/hostchange/journal.go", "journal/<id>.json", "schema", true, number{Const: "journalSchema", Current: 1}},
	{"service", "service/logstore.go", "service-log/<id>.jsonl (first line)", "schema", true, number{Const: "logSchema", Current: 1}},
	{"auditlog", "host/auditlog/log.go", "<state>/audit/<day>.jsonl (every line)", "format", true, number{Const: "EntryFormat", Current: 1}},
	{"deploylog", "deploylog/deploylog.go", "<state>/audit/<day>.jsonl (every line)", "format", true, number{Const: "EntryFormat", Current: 1}},
	{"stacksize", "stacksize/store.go", "sizes.json", "schema", true, number{Const: "fileSchema", Current: 1}},
	{"usagehistory", "host/usagehistory/store.go", "metrics.db (SQLite: application_id, then the migration history)", "schema_migrations", true, number{Const: "schemaVersion", Current: 2, Older: []int{1}, Via: "Open", Tests: map[int]string{1: "TestSchema1FileMigratesAndKeepsOldValues"}}},
	{"runtimedb", "runtimedb/store.go", "runtime.db (SQLite: application_id, then the migration history)", "schema_migrations", true, number{Const: "schemaVersion", Current: 5, Older: []int{1, 2, 3, 4}, Via: "Open", Tests: map[int]string{1: "TestDatabaseOfTheFirstFormatIsMigrated", 2: "TestDatabaseOfTheSecondFormatIsMigrated", 3: "TestDatabaseOfTheThirdFormatIsMigrated", 4: "TestDatabaseOfTheFourthFormatIsMigrated"}}},
	{"securitystore", "host/securitystore/store.go", "security.db (SQLite: the migration history)", "schema_migrations", true, number{Const: "schemaVersion", Current: 7, Older: []int{1, 2, 3, 4, 5, 6}, Via: "Open", Tests: map[int]string{1: "TestDatabaseOfTheFirstFormatIsMigrated", 2: "TestDatabaseOfTheSecondFormatIsMigrated", 3: "TestDatabaseOfTheThirdFormatIsMigrated", 4: "TestDatabaseOfTheFourthFormatIsMigrated", 5: "TestDatabaseOfTheFifthFormatIsMigrated", 6: "TestDatabaseOfTheSixthFormatIsMigrated"}}},
	{"usagehistory", "host/usagehistory/settings.go", "usage-history.json", "schema", true, number{Const: "settingsSchema", Current: 1}},
	{"containermetrics", "containermetrics/settings.go", "container-metrics.json", "schema", true, number{Const: "settingsSchema", Current: 1}},
	{"appnet", "appnet/appnet.go", "networks/<source>/<stack>.yml (a compose file; the number is its top-level field)", "x-qhost-format", true, number{Const: "fileFormat", Current: 2, Older: []int{1}, Tests: map[int]string{1: "TestFileOfFormat1IsReadKeptAndWrittenAgainForOneService"}}},
	{"pairings", "pairings/store.go", "control-pairings.json", "schema", true, number{Const: "fileSchema", Current: 5, Older: []int{1, 2, 3, 4}, Tests: map[int]string{4: "TestPairingsOfFormat4StandAndAreWrittenWithAChangeOnly", 1: "TestPairingsOfFormat1AreReadAndNotWrittenWithoutASwap", 2: "TestPairingsOfFormat2AreReadAndTakeAGroupInTheCurrentFormat", 3: "TestPairingsOfFormat3StayDirectAndAreWrittenWithAChangeOnly"}}},
	{"pairings", "pairings/key.go", "control-key.json", "schema", true, number{Const: "keySchema", Current: 2, Older: []int{1}, Tests: map[int]string{1: "TestPairingsOfFormat1AreReadAndNotWrittenWithoutASwap"}}},
	{"pairings", "pairings/escrowkey.go", "control-escrow-key.json", "schema", true, number{Const: "escrowKeySchema", Current: 1}},
	{"pairings", "pairings/backupkeys.go", "control-backup-keys.json", "schema", true, number{Const: "backupKeysSchema", Current: 1}},
	{"pairings", "pairings/moves.go", "control-moves.json", "schema", true, number{Const: "movesSchema", Current: 1}},
	{"ownstation", "ownstation/documents.go", "~/.qatlas/qhost/control/document (encrypted)", "schema", true, number{Const: "documentSchema", Current: 1}},
	{"backuptarget", "host/backuptarget/keptkeys.go", "/etc/qhost/backup-keys.json", "format", true, number{Const: "KeptKeysFormat", Current: 1}},
	{"service", "service/dumps.go", "dumps/result.json", "format", true, number{Const: "dumpResultFormat", Current: 1}},
	{"service", "service/stackremove_record.go", "removals/<stack>.json", "format", true, number{Const: "removalFormat", Current: 1}},
	{"backuprun", "host/backuprun/dumps.go", "/var/lib/qhost-backup/dumps (host service)", "format", true, number{Const: "DumpsFormat", Current: 1}},
	{"backuprun", "host/backuprun/engines.go", "engines.json of the last backup and of the running one", "format", true, number{Const: "EnginesFormat", Current: 1}},
	{"filecheck", "host/filecheck/result.go", "/var/lib/qhost-aide/result.json (host service)", "format", true, number{Const: "resultFormat", Current: 1}},
	{"filecheck", "host/filecheck/state.go", "/var/lib/qhost-aide/open.json", "format", true, number{Const: "openFormat", Current: 1}},
	{"filecheck", "host/filecheck/state.go", "/var/lib/qhost-aide/known.json.gz", "format", true, number{Const: "knownFormat", Current: 1}},
	{"programcheck", "host/programcheck/result.go", "/var/lib/qhost-program-check/result.json (host service)", "format", true, number{Const: "resultFormat", Current: 1}},
	{"stackarchive", "stackarchive/read.go", "<file>.tar.age (manifest.json, its first entry)", "format", true, number{Const: "manifestFormat", Current: 1}},
	{"eventdrop", "eventdrop/eventdrop.go", "/var/spool/qhost-events/<instance>/<time>-<id>.json", "schema", true, number{Const: "fileSchema", Current: 6, Older: []int{1, 2, 3, 4, 5}, Tests: map[int]string{5: "TestAStoppedOutsideEventKeepsItsContainersAndAFileOfFormat5IsRead", 1: "TestAnEventOfFormat1IsRead", 2: "TestAnEventOfFormat2IsRead", 3: "TestAnEventOfFormat3IsRead", 4: "TestAProposalEventKeepsItsFormsAndAFileOfFormat4IsRead"}}},
}

// exceptions are source files that write below a state folder or to the host but hold no document of this
// program's own format.
var exceptions = []struct{ Source, Reason string }{
	{"host/filecheck/database.go", "the databases of AIDE in the format of AIDE, which names its fields itself; the writing in one step for the stores of state.go and result.go"},
	{"host/filecheck/round.go", "moves the database that AIDE wrote into its place; the stores are in state.go and result.go"},
	{"appnet/labels.go", "the compose file that joins the services with labels to the proxy; every rollout writes it anew and qhost never reads it back"},
	{"notifier/look.go", "the logo of an email channel, a copy of an image file that is checked again on every read"},
	{"backup/archive.go", "the data files of a backup and its command file; meta.json, which is numbered, names them"},
	{"backup/purge.go", "deletes the backups of a removed stack and writes nothing"},
	{"host/backuptarget/archive_export.go", "a tar or zip archive the tool writes, put once under a new name the admin chooses; qhost never reads it back as state"},
	{"host/backuptarget/archive_unpack.go", "the entries of a tar or zip archive, unpacked as they are into a private folder for a restore"},
	{"host/hostchange/backup_restore_docker.go", "/etc/docker/daemon.json, the file of Docker in Docker's own format"},
	{"host/hostchange/backup_restore_items.go", "files of the old server as its snapshot holds them, such as package sources and their keys"},
	{"host/hostchange/backup_restore_qhost_step.go", "files of the configuration of another host as its snapshot holds them, in a private folder until their readers accept them"},
	{"host/hostchange/backup_restore_services_files.go", "files of /etc as they were here before a restore replaced them, byte for byte"},
	{"host/hostchange/backup_restore_services_system.go", "/etc/hosts, a file of the system in its own format"},
	{"host/hostchange/stack_import_into.go", "the files of an imported stack and an ignore file in git's format, in a hidden folder of its source until the deploy service takes them"},
	{"host/hostchange/stack_import_rootless.go", "the files of an imported stack for a rootless engine, as stack_import_step.go and stack_import_into.go put them"},
	{"host/toolrelease/job.go", "the program and the manpages of a tool, as its verified release holds them; qhost never reads them back as state"},
	{"host/hostchange/stack_import_step.go", "the files of an imported stack as its archive holds them, and the dumps the deploy service loads"},
	{"stackimport/definitions.go", "the definition files of an archive in a private folder that is deleted once the preview is read"},
	{"stackarchive/owners.go", "nothing: it reads the owners and ACLs for the archive that write.go writes"},
	{"stackarchive/write.go", "the archive of a stack: it reads folders through nofollow and writes into a file its caller opened; read.go holds the number of the manifest"},
	{"dbdump/store.go", "the dump files of the databases, in the formats of their tools, and the result file, whose number service/dumps.go puts into the bytes it hands over"},
	{"dbdump/drop.go", "deletes the dumps of a removed stack and writes nothing"},
	{"backupforeign/foreign.go", "none: it opens folders through nofollow to read the configuration of other backup tools and writes nothing"},
	{"backupforeign/systemd.go", "none: it opens folders through nofollow to read the timers of other backup tools and writes nothing"},
	{"cli/agent_guide.go", "the guide for agents, a SKILL.md in the open skill format that qhost never reads back"},
	{"cli/folders_revoke.go", "the systemd drop-in of the stack folders, whose format is systemd's"},
	{"cli/vault_dropin.go", "a systemd drop-in that hands the machine key to the host service, whose format is systemd's"},
	{"cli/vault_key.go", "the machine key of the vault, a key in the format of the kit that systemd hands over"},
	{"cli/manpage_refresh.go", "the installed manpages, in roff format"},
	{"host/vpnhub/deviceconfig.go", "the WireGuard configuration of a device, in the format of wg-quick, written once to a new file the admin names; qhost never reads it back"},
	{"cli/selfmigrate_reverted.go", "an empty mark beside the log of the transitions, which holds no content"},
	{"cli/selfmigrate_stackgit.go", "puts back the git configuration of a stack folder as it was, a file in git's format"},
	{"cli/hostproposal.go", "opens the terminal device to ask a question; it stores nothing"},
	{"cli/source_move_run.go", "puts back the .gitignore of a moved folder as it was, a file in git's format"},
	{"compose/pullversions.go", "a temporary env file with the image versions of a pull for Docker Compose, removed after it"},
	{"host/persistence/read.go", "none: it opens folders through nofollow to read units and cron jobs and writes nothing"},
	{"host/roothelper/revert.go", "the service and timer units of the orders that take a change back, in systemd format; they hold only a journal id"},
	{"controlsetup/controlsetup.go", "the empty key file of the control station account, in OpenSSH format, and a rule for systemd; the stations in the file are never written here"},
	{"credentials/credentials.go", "deploy keys in OpenSSH format and raw secret values, which are no document"},
	{"deploysetup/deploysetup.go", "unit files and rules for systemd, sudo and polkit; the hook configuration it writes is numbered"},
	{"deploysetup/channelstale.go", "removes the socket and lock of the service channel that an earlier release left; writes no store"},
	{"doctor/credentials.go", "a private copy of a stored credential value in place of a file with a second name, which is no document"},
	{"gitrepo/commit.go", "files of a stack's repository, in their own formats"},
	{"gitrepo/ignore.go", "the .gitignore of a stack's repository, git's format"},
	{"gitrepo/init.go", "git metadata in the working copy, git's format"},
	{"gitrepo/preview.go", "git metadata in the working copy, git's format"},
	{"gitrepo/remote.go", "git metadata in the working copy, git's format"},
	{"gitrepo/unfit.go", "opens changed files of the working copy for reading only"},
	{"hookservice/service.go", "empty marker files, which hold no content"},
	{"hostrestore/guided/marker.go", "an empty marker file, which holds no content"},
	{"hostservice/instanceevents.go", "removes the event files of the deploy instances after reading them and writes none"},
	{"hostservice/profilesource_read.go", "the deploy key of the profile source in OpenSSH format, in a file only while git runs, and the copy of the repository, git's format"},
	{"hostdescription/write.go", "host.json, the description of the host for the regular backup; it holds the number hostdescription.Format, and qhost never reads it back"},
	{"hostdescription/history.go", "private copies of the history databases, deleted once their load is read"},
	{"hostdescription/software.go", "none: it opens the configuration of a rootless engine through nofollow to read its storage folder and writes nothing"},
	{"hostkey/hostkey.go", "known_hosts in OpenSSH format"},
	{"hostkey/replace.go", "known_hosts and its backup copy, both in OpenSSH format"},
	{"releasegate/main.go", "the step outputs of a GitHub Actions job, in the format of GitHub Actions"},
	{"selinux/module.go", "a temporary copy of the SELinux policy module in CIL for semodule, removed after it"},
	{"service/dockerconfig.go", "the Docker client configuration, Docker's format"},
	{"service/dumps_restore.go", "none: it opens the folder a restore left a dump in through nofollow to read the dump and writes nothing"},
	{"service/stackimport_commit.go", "the settings file of an imported stack as its archive holds it, whose version field stacks checks"},
	{"service/stackremove_files.go", "deletes the folder and the settings file of a removed stack and writes nothing"},
	{"clitext/consent.go", "opens /dev/tty to see whether a person can answer and to drop what was typed before the question; it stores nothing"},
	{"controlcli/terminal.go", "opens /dev/tty to see whether the process has a terminal of its own and writes nothing"},
	{"pairclient/pairclienttest/handover.go", "the archive a stand-in for a host makes in tests, in the folder of the handover"},
	{"pairclient/pairclienttest/relay.go", "the calls of the stand-in for qrelay in tests, read by the same test"},
	{"ownstation/lock.go", "the lock file of the own control station, which holds no content"},
	{"pairings/storage.go", "puts the documents of the package into the files of the host service; store.go, key.go, escrowkey.go and backupkeys.go hold their numbers"},
	{"stationkeys/stationkeys.go", "only reads the key file of the control stations, in OpenSSH format; opening its folder is all it does"},
	{"stacks/secretswrite.go", "secrets.env, an env file read by Docker Compose"},
	{"userfile/userfile.go", "a file a person saves for themselves, whose content its caller knows, such as the profile of a host"},
	{"userinstall/update.go", "the program, manpages and documents of a release archive, and the login profile of a person without the PATH line of the installer"},
	{"uninstall/firewall.go", "removes qhost's block from after.rules and after6.rules of ufw, files in the format of ufw"},
	{"software/routes/traefik.go", "the route files of Traefik and Caddy in their own formats, and the list of routes in the stacks repository, whose version field Decode in routes.go checks"},
}

var fileWriters = map[string]map[string]bool{
	"os":         {"WriteFile": true, "Create": true, "CreateTemp": true, "OpenFile": true, "Rename": true},
	"configfile": {"NewStore": true, "WriteNewPrivateFile": true},
	// Its writes are methods of the folder Open returns, so Open stands for them.
	"nofollow": {"Open": true},
}

// kitWriters maps the import path of a kit package that writes files to the function that opens its store.
var kitWriters = map[string]string{
	"github.com/castrowithcee/qatlas-kit/auditlog": "New",
	"github.com/castrowithcee/qatlas-kit/sqlite":   "Open",
}

var writeFlags = []string{"O_WRONLY", "O_RDWR", "O_CREATE", "O_APPEND", "O_TRUNC"}

// writerFiles returns the source files below internal/ whose code writes a file or opens a configfile store.
func writerFiles(t *testing.T) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel("..", path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			switch rel {
			case "service/servicetest", "registry/registrytest", "channeltest", "formatnum/formatnumtest":
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		found := false
		kitOpen := map[string]string{} // local package name to the function that opens its store
		for _, imp := range f.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			if open, ok := kitWriters[path]; ok {
				name := filepath.Base(path)
				if imp.Name != nil {
					name = imp.Name.Name
				}
				kitOpen[name] = open
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if ok && kitOpen[pkg.Name] == sel.Sel.Name {
				found = true
				return true
			}
			if !ok || !fileWriters[pkg.Name][sel.Sel.Name] {
				return true
			}
			if pkg.Name == "os" && sel.Sel.Name == "OpenFile" && !(len(call.Args) > 1 && mentions(call.Args[1], writeFlags)) {
				return true
			}
			found = true
			return true
		})
		if found {
			out = append(out, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mentions(e ast.Expr, names []string) bool {
	hit := false
	ast.Inspect(e, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Ident:
			hit = hit || slices.Contains(names, x.Name)
		case *ast.SelectorExpr:
			hit = hit || slices.Contains(names, x.Sel.Name)
		}
		return true
	})
	return hit
}

// TestEveryWriterIsListed fails when a package below internal/ writes files and its source file is in neither
// the inventory of numbered stores nor the exceptions. A new store gets a number and an entry, or an exception
// with its reason.
func TestEveryWriterIsListed(t *testing.T) {
	known := map[string]bool{}
	for _, s := range stores {
		known[s.Source] = true
	}
	for _, e := range exceptions {
		if known[e.Source] {
			t.Errorf("%s is both a store and an exception", e.Source)
		}
		if strings.TrimSpace(e.Reason) == "" {
			t.Errorf("exception %s has no reason", e.Source)
		}
		known[e.Source] = true
	}
	for _, src := range writerFiles(t) {
		if !known[src] {
			t.Errorf("internal/%s writes files but is neither in the inventory of numbered stores nor in the exceptions", src)
		}
	}
}

// TestInventoryIsCurrent keeps the lists honest: every source exists and a store names its number field.
func TestInventoryIsCurrent(t *testing.T) {
	for _, s := range stores {
		data, err := os.ReadFile(filepath.Join("..", s.Source))
		if err != nil {
			t.Errorf("%s: %v", s.Source, err)
			continue
		}
		if !strings.HasPrefix(s.Source, s.Package+"/") && !strings.Contains(s.Source, "/"+s.Package+"/") {
			t.Errorf("%s is not in package %s", s.Source, s.Package)
		}
		if !strings.Contains(string(data), `"`+s.Field) {
			t.Errorf("%s does not mention the field %q of %s", s.Source, s.Field, s.File)
		}
	}
	for _, e := range exceptions {
		if _, err := os.Stat(filepath.Join("..", e.Source)); err != nil {
			t.Errorf("exception %s: %v", e.Source, err)
		}
	}
}
