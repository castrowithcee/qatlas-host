package cli

// actionSubmitHelp is the part of the help of 'proposal submit' about the kinds that propose one command.
const actionSubmitHelp = "The kind stack-backup takes {\"stack\": \"name\"} and asks for a backup of the stack as 'qhost stack backup create' makes it. " +
	"The kinds notify-test and host-notify-test take {\"name\": \"channel\"} and ask for one test message through a channel that exists, of a deploy service or, " +
	"for host-notify-test, of the host (host service, no --engine). The kind window-reset takes {} and asks to remove the own window of the deploy service, " +
	"and is refused while it has none. The kinds storage-clean and host-storage-clean take {} and ask the deploy service or, for host-storage-clean, " +
	"the host service (no --engine) to delete the data that is older than the retention of its stores, as 'qhost storage clean' does for that one service. " +
	"The kind hook-service-refresh takes {} (host service, no --engine) and asks to restart the webhook receiver with the unit of the running program, " +
	"and is refused while the receiver is not set up. " +
	"The kinds notify-remove and host-notify-remove take {\"name\": \"channel\"} and ask to remove a channel that exists, of a deploy service or, for host-notify-remove, " +
	"of the host (host service, no --engine). The kind grant-remove takes {\"id\": \"g-...\"} and asks to remove a grant that exists. " +
	"The kind credential-delete takes {\"name\": \"credential\"} and asks to delete a stored credential of a deploy service. " +
	"The kind hook-remove takes {\"id\": \"h-...\"} and asks to remove a webhook that exists (host service, no --engine). "

// actionApproveHelp is the part of the help of 'proposal approve' about the kinds that propose one command.
const actionApproveHelp = "A proposal of the kind stack-backup shows the stack and its number of backups, says that the stack is down while the backup runs and that " +
	"backups beyond the retention limits are deleted afterwards, and runs 'qhost stack backup create'. A proposal of the kind notify-test or host-notify-test shows the channel, " +
	"its type and its target without any secret part, says that one message leaves the host, and runs 'qhost notify test'. A proposal of the kind window-reset shows the own " +
	"window, says that the engine follows the host window afterwards, and runs 'qhost window reset --engine'. A proposal of the kind storage-clean or host-storage-clean shows the stores of that one service with their retention, says that expired " +
	"logs and history entries are deleted for good and that backups, run history, channels and settings are not touched, and runs the cleanup of that service only. " +
	"A proposal of the kind hook-service-refresh shows the receiver, says that it is restarted and briefly not reachable and that its unit file is rewritten when it " +
	"differs from the one of this program, and runs 'qhost hook-service refresh'. A proposal of the kind notify-remove, host-notify-remove, " +
	"grant-remove, credential-delete or hook-remove shows what is removed without any secret and a line WARNING that says what is missing afterwards, and runs 'qhost notify remove', " +
	"'qhost grant remove', 'qhost credential delete' or 'qhost hook remove --yes'. Each is refused when what it names is gone or " +
	"changes nothing now, and when the proposal or its effect differs from what was shown. The result has the field proposal and the fields of the command."
