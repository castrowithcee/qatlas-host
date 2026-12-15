package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(176, helptopics.Topic{Name: "security-assessment", Short: "The security assessment: findings by urgency, accepted findings, the score, and what needs root", Text: securityShort, Full: securityTopic})
}

const securityShort = `The security assessment checks the host and lists what needs attention, most urgent first. It only reads.

- qhost security assess shows the findings, the accepted findings, the score and the open findings per urgency; --output json gives the same for programs.
- Each finding is critical, important or a note, has a stable ID, a sentence on why it matters and, where qhost can fix it, the action for sudo qhost host apply. The assessment never runs it.
- security.accept <id> <reason> accepts a finding on purpose, security.unaccept <id> takes it back; both need root and can be undone.
- The score (100 for no open finding) comes from the open findings, critical ones weigh most, and is never shown without the list.
- Checks that need root say needs-root without it; sudo qhost security assess checks everything.

Example:
  sudo qhost security assess

The complete text is in the manual: man qhost.`

const securityTopic = `The security assessment looks at the host and tells you what to fix first. It reads only and changes nothing; a fix is an action that you apply yourself.

Reading:
  qhost security assess [--output json]
  sudo qhost security assess

The checks are: SSH (login with a password, login as root, as sshd -T reports what the server really uses), the firewall (a firewall is on and, for ufw, blocks all incoming traffic that is not opened), ports that the firewall lets through without a reason, container ports that Docker opens around the firewall, security updates and a restart that installed updates need, automatic updates, a tool that bans attackers (fail2ban or CrowdSec running; if neither runs, the finding bans.none proposes recipe.install fail2ban, and while one runs the check names how many addresses are banned now, as the host service reads them, never with root of its own), the growth of the bans of these tools (bans.fixed: qhost set the tool up with a version that banned a returning address no longer than others, fixed by saving its settings again; bans.many and bans.database: 2000 or more addresses banned at once, or a database above 256 MB), users with administrator rights, and sudo rules that let a user or group run any command as root without a password.

Each finding has an ID that stays the same for the same fact (such as ssh.password, port-reason:tcp/8080 or admin:demo-user), an urgency, a subject, a sentence on why it matters and, where qhost can fix it, a fix: an action of the host changes with its arguments, such as ssh.harden, packages.upgrade-security with the names of the packages, updates.auto-setup, recipe.install fail2ban or host.reboot. A port without a reason offers firewall.reason-set <port> <protocol> and wants the reason as one more argument; where qhost leads ufw the reason is the comment of the rule that firewall.open sets, so there is no fix. The fix is a proposal: apply it with sudo qhost host apply, or let an agent propose it. Findings without a fix, such as an administrator, an open port that is meant to be open or sudo without a password, are decisions of a person.

The host service repeats the check every 15 minutes without root and sends a new critical finding at once through the notification channels of the host. It also sends a weekly or daily security report, as each channel chooses (qhost help notifications).

Urgencies: critical findings are open doors, such as a login with a password, no firewall or a firewall that lets everything in. Important findings are known holes or missing protection, such as security updates waiting, no automatic updates, no tool that bans attackers, a container port around the firewall, sudo without a password and a needed restart. Notes ask for a look, such as an administrator or a port without a reason.

The score is 100 minus 25 for each open critical finding, 8 for each important one and 2 for each note, and never below 0. It is a summary and is always shown with the list. A check that cannot run adds nothing to it, so a score without root can be higher than the one with root.

Accepting: a finding that is meant, for example an administrator who must be one, can be accepted with a reason. It is then listed as accepted, with the reason and the time, and does not count. An acceptance that no finding matches any more is listed as unmatched, for example because the cause is gone or its check could not run.
  security.accept <finding-id> <reason>  (accepts the finding; a new reason replaces the old one)
  security.unaccept <finding-id>  (counts the finding again)
Both are actions of 'qhost host apply', run as root, with a journal entry and an undo that writes the file back as it was. They change only /etc/qhost/security.json (format 1, {"format": 1, "accepted": [{"id": "...", "reason": "...", "time": "..."}]}, owned by root and the group qhost, mode 0640 for a new file). The reason follows the rules of the reason of firewall.open: one line of printable text, at most 120 characters, not starting with a dash, and no secret, because members of the group qhost can read it. A missing file means that nothing is accepted; a file of another format or a damaged one is never overwritten. The folder /etc/qhost must exist. A proposal may name both actions; only a person applies them.

Root: the host service and plain administrators cannot read the rules of the firewall, the settings of the SSH server or the rules of sudo. Without root each such check says needs-root instead of reporting a finding or none, and the output says to run sudo qhost security assess. The report says whether root checked it and the time of the check, and qhost security assess keeps nothing on disk; only the host service keeps the findings and the score of its own checks, for the alerts and the report. A check whose subject is not on the host, such as a package manager qhost does not know or no SSH server, says not-set-up; a check that cannot read what it needs says unavailable.

Limits: only the firewall of the host is assessed, not one at the provider. For a firewall that qhost does not lead the default policy is not read, and the port checks show what it lets through.`
