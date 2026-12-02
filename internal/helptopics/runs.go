package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(90, helptopics.Topic{Name: "runs", Short: "Runs of a stack: the results, the fixed Git tag after a successful run and rollback, and the tag-rejected finding", Text: runsTopic})
}

const runsTopic = `A run deploys a stack at one commit: manually, on a new commit, by the maintenance window, by a webhook, or as the rollback of a failed update. qhost stack runs lists the recorded runs and qhost stack log <run> prints the log of one.

Results: succeeded, failed, rolled-back, rollback-failed and not-ready (shown as started, not ready). A run ends not-ready when the containers run after the start but the HTTP check of the stack (check.http, see qhost help stack-settings) did not get the expected answer within its timeout. A failed container check rolls back at once; a red HTTP check alone does not: the commit stays deployed, the version is not locked, no tag or fingerprint is set, and the run does not count as proven for qhost stack promote. A run that ended not-ready after an update starts the observation time (update.observe) like a succeeded one, and a chain of major steps stops there. qhost stack update, qhost stack rollback, qhost stack promote and qhost source move exit with 4 when the run ended not-ready, with 1 when it did not succeed otherwise.

Rollback of a commit that changes several stacks: each stack has its own run. A failed run takes back only the changes to the folder of its stack, with a revert commit; the other stacks of the commit keep running on their new state, without downtime and without a data restore. A stack that is new in the commit is stopped, not removed (its folder and data stay), and the commit is not tried again. Data is restored only from the backup of the failed run itself.

Tag:
- After a run that succeeded, and after a rollback that succeeded, qhost sets the fixed Git tag qhost/<host>/<stack>/<run> on the commit the stack now runs at (after a rollback, the revert commit) and pushes it with the deploy key. <host> is the short host name made safe for Git references and <run> is the run ID, so the newest tag of a host and stack sorts last. A fresh clone shows the latest state of each host and stack with git tag -l 'qhost/*'.
- A tag is never moved or forced, and a failed or not-ready run sets none. In a stack folder without a remote the tag is set locally and nothing is pushed.
- After a pushed tag, qhost deletes the stack's older tags of this host, locally and in the remote, beyond the retention of the stack's backup rules (keep, maximum age in days), or beyond the latest 50 without backup rules. The newest tag always stays. Tags of other hosts and stacks and tags not set by qhost are never touched. With a local stack folder only local tags are deleted.
- qhost stack runs shows the tag of each run; backups name the tag of their commit besides the commit.
- Image fingerprints: after a run that succeeded and after a rollback that succeeded, qhost reads the image, the repository digest and the image ID of each running service from Docker. qhost status shows them as stack.<stack>.image.<service>.ref, .repo_digest and .image_id; qhost stack runs shows the repository digest of each service in the column images. A value Docker could not give, for example the repository digest of an image that was built or loaded locally, shows as missing and never fails a run. qhost only records and shows them.
- If the remote refuses the tag or the deletion of an old tag (the deploy key must be allowed to delete tags), the stack gets the finding tag-rejected in qhost status, and the old tag stays. The run stays as it was and starts no rollback. The finding goes away with the next run whose tags go through. See qhost help repository.
- The tag is an anchor in the repository only. A rollback or repair always returns to the state the service stored for the stack, never to a tag, and a tag never makes a commit the deployed one, also not on a rebuilt host.`
