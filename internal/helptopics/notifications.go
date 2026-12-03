package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(130, helptopics.Topic{Name: "notifications", Short: "Notification channels: events, types and secrets", Text: notificationsTopic})
}

const notificationsTopic = `A notification channel receives the events it selected. Channels belong to a deploy service, not to a stack: the one of the system engine and the instance of each rootless engine keep their own, and the commands take --engine as qhost credential does (see qhost help credentials). Commands (list runs without sudo for an administrator in the group qhost, the rest needs sudo; the service must run):
- qhost notify list: the channels with type, events and settings, never their secrets
- qhost notify add <name> --type webhook|slack|telegram|smtp [--events <list>] [settings]: add a channel
- qhost notify remove <name> [--yes]: remove a channel and its stored secrets after a question (--yes answers it; without a terminal it is required)
- qhost notify test <name>: send one test message once, without retries; a failure carries the error class of the delivery (auth, permission, not-found, rate-limited, unreachable, timeout, tls, config-invalid, invalid-request or runtime) in its message and exit code

Events (--events takes a comma list; without it a new channel receives all; a stored channel keeps the events it selected, except that a channel stored by an earlier release that selected failed also receives not-ready and ready, and one that selected update-available also receives check-failed):
- succeeded: a run deployed a commit
- failed: a run failed and no rollback was made
- rolled-back: a run failed and the stack was rolled back to the previous state; with cause timeout, the run exceeded its time limit (update.run_limit); with cause observation, the stack failed in the observation time after an update, with cause not-ready it was still not ready at its end, and qhost rolled that update back; names each container that was not ready before the rollback (at most 8, then "and N more") with its service, state, exit code, whether Docker killed it for lack of memory and its restarts, and points to the run log (qhost stack log) for the full container log. Only values qhost read from Docker and the service name are sent, never text a container printed
- rollback-failed: a run failed and the rollback failed too; the stack is stopped and paused; names the containers like rolled-back
- not-ready: a run started the stack but its HTTP check did not get the expected answer, or the monitor found that a started stack no longer passes it (qhost help containers); nothing was rolled back or restarted (see qhost help runs). A run that ended not-ready sends no succeeded. With cause backup-missing, the stack was not ready at the end of the observation time but the backup of the update is missing, so nothing was changed
- ready: a stack that was not ready passes its HTTP check again, with the time since which it was not
- container-failed: the failure monitor found a container of an own stack failed (see qhost help containers); one message per failure with stack, kind, container and the time since which it failed; with cause oom, the container was killed for lack of memory shortly before
- recovered: that failure ended; names the same container and how long it lasted, and whether qhost restarted it
- recovery-failed: three repair attempts did not end the failure (see qhost help containers); sent once, names stack, kind, container, the time since which it failed and the number of attempts; with cause backup-missing, the stack failed in the observation time but the backup of the update is missing, so the update was not rolled back and nothing was changed
- update-available: a newer image version was found for a stack in manual mode, once per version
- check-failed: a stack with the update trigger window whose registry check failed in the maintenance window (qhost help maintenance-window) and still failed when the repeats within the window ended, in manual and in automatic mode; one message per stack with the stored error text of each variable whose check failed. Every window in which the check fails sends it again

Channel types and settings:
- webhook: posts JSON (event, stack, run, commit, error, items; for rolled-back and rollback-failed also findings, a list of the containers that were not ready before the rollback with service, state, health (only with a healthcheck), exit_code, oom_killed and restarts, and findings_more with the number of containers left out; for container-failed, recovered and recovery-failed also kind, container and since; recovered and recovery-failed also at; recovered also restarted, recovery-failed also attempts; cause is timeout for failed, rolled-back and rollback-failed after a run that exceeded its time limit, observation for rolled-back and rollback-failed after a failure in the observation time, not-ready for them after a stack still not ready at its end, oom for container-failed after a kill for lack of memory, backup-missing with error for recovery-failed and not-ready) to an https URL (plain http only to the local machine), signed with a key. The headers X-Qhost-Event, X-Qhost-Timestamp and X-Qhost-Signature carry the event, the Unix time and the signature over the timestamp and the body.
- slack: posts text to an incoming-webhook URL.
- telegram: sends text to a chat; needs --chat-id, and --base-url for a Bot API server of your own.
- smtp: sends an e-mail; needs --host, --from and --to (comma list or repeated); --port (default 587 with starttls, 465 with tls), --security starttls (default) or tls, and --user for a login. The connection is always encrypted.

Secrets: the webhook URL and its signing key, the Slack URL, the Telegram bot token and the SMTP password. They are never an argument or a flag value. At a terminal they are asked for without echo; piped on standard input they are lines in that order (webhook: URL, then key; smtp: the password only with --user). The service stores them as credentials, shows them nowhere and removes them from its log output.

Delivery runs in the background after the event; a failing channel is retried a few times and never delays or fails a run. A delivery that still fails is noted in the log of its run (qhost stack log <run>) and in the service log.`
