package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(23, helptopics.Topic{Name: "profiles", Short: "Host profiles: the file format with its version, the check, the template, the one-time password, and profiles from Git", Text: profilesShort, Full: profilesTopic})
}

const profilesShort = `A profile is a YAML file that says what a host should look like. It starts with the version of its format, and older versions stay readable.

- qhost profile template prints a commented template to fill in, in English or German (--language de).
- qhost profile list names the profiles that come with qhost: the base secure-base and the roles web-host-traefik and web-host-caddy. qhost profile show <name> prints one as a file to change. The first setup offers them too, once an administrator exists.
- qhost profile check <file> says per entry whether it fits, differs from this host or does not fit the format. Updates, recipes and purpose areas are compared with the host, with sudo also the administrator, SSH and the firewall. No network, nothing changes.
- qhost profile assign <base|role|deviation> [file] and qhost profile unassign <layer> give a layer its profile or take it away, with sudo. qhost profile show prints the wanted state of the host per building block with the layer it comes from.
- qhost profile compare shows where the host differs from it, with the change that fixes each difference. sudo qhost profile apply runs those changes after --confirm.
- qhost profile source takes profiles from a Git repository, with a remote over SSH or as a folder on this host. A new state shows up as a deviation and is taken only by a person.
- qhost control propose profile <layer> sends a profile from a control station to coupled hosts as a proposal, one for each host.
- A plain password is allowed only in a one-time setup file (check --setup). It is never stored and never printed.
- sudo qhost setup --file <file> applies a setup file in the first setup after one confirmation and lists what stays open.

Examples:
- qhost profile template > host.yaml
- qhost profile list
- qhost profile show secure-base > base.yaml
- qhost profile check host.yaml
- sudo qhost profile assign role host.yaml
- qhost profile show
- qhost profile compare
- qhost profile source status
- sudo qhost setup --file setup.yaml

The complete text is in the manual: man qhost.`

const profilesTopic = `A profile is a YAML file that says what a host should look like. It is built from fixed building blocks only, so it can never run anything. This version reads format version 1; the first line of every file is format: 1. A file with no version, an unknown one or a newer one is refused as a whole with a message, and a later version of qhost keeps reading every earlier version.

Building blocks of format 1 (each is an entry of the file):
- admin: the user (user), the public SSH keys (keys, at least one) and, only in a one-time setup file, the password (password). The password serves sudo only; the login uses the key.
- ssh: harden (key login only, no root login) and port, a number from 1 to 65535 or random for a random port from a sensible range.
- firewall: ports, each with port, proto (tcp or udp) and a reason that says why it is open. An empty list (ports: []) means the firewall is on and nothing more is open. A file with an empty list is refused by an older qhost.
- updates: automatic, whether security updates are installed automatically.
- recipes: a list of recipe names, as qhost software list shows them. check and the first setup refuse a name this version of qhost does not know and name it.
- areas: a list of purpose areas to show; deploy is the only one today.
qhost checks the format of all of them, compares each with the host and plans the change:
- admin means at least this: the named user, administrator rights and every named key. Other administrators and keys are left alone and are no difference, and no step removes anything. Reading it needs sudo, so the host service shows needs-root. A missing user is created (user.create) with the keys and an initial password, which you enter when the step runs, hidden, and which must be changed at the first login; missing rights are given (user.set-admin) and each missing key added (user.add-key). An account that is a system account or has no usable password is only shown. These steps are run by a person: a proposal that creates an administrator or changes administrator rights is refused.
- ssh hardens and moves the port, in this order and after admin, and never makes SSH less secure. Reading it needs sudo. harden: true on a host that is not hardened is changed with ssh.harden, but only once there is an administrator with a password and an SSH key; the change refuses a person without a key of their own, so after creating the first administrator log in as that user and run profile apply there. harden: false on a hardened host is only shown. A number as the port means exactly this port. random is met as soon as SSH no longer listens on 22; else the change suggests a port between 10000 and 32767 that is always the same on a host, so the port you see is the one you confirm. Where ufw or firewalld leads the firewall and keeps the new port shut, firewall.open opens it first, unless that firewall restricts who reaches SSH today. ssh.port then lets SSH listen on both ports and is taken back after 10 minutes (--revert-after) unless you confirm it from a new login on the new port; until then no other change of the profile runs. After the confirmation ssh.port-finish, from such a login, drops the old port; the old port stays open in the firewall until you close it. A host that these actions refuse, such as one where another file sets the port, is only shown with the reason.
- firewall means exactly these ports. Reading it needs sudo. It is compared where qhost leads ufw or firewalld (its default zone), for tcp and udp apart, and with ufw for IPv4 and IPv6. A firewall that is off is turned on (firewall.enable), which is taken back after 10 minutes unless a new login confirms it; the ports follow with the next run. A closed port is opened (firewall.open), an open one without a reason gets that of the profile (firewall.reason-set), and an existing reason stays. Where Docker publishes ports past the firewall, the firewall for containers is turned on (firewall.containers). Every open port that the profile does not name is closed in a step of its own (firewall.close), and the confirmation names its reason and what listens on it.
  Never closed are the ports SSH listens on or moves to and the port of the hub of the VPN of qhost: a profile that does not name them still fits, and the comparison notes them. The old port of SSH is closed only once SSH left it. If the port of SSH or the VPN cannot be read, the block is not-read and has no step. Only shown are ranges, application profiles, services and other rules that open more than one port, rules for some senders, which count as closed for everyone, other zones of firewalld, and a firewall of somebody else. A port that Docker publishes and the firewall keeps closed is noted.
- updates changes with updates.auto-setup: security updates only, no restart, at the place Updates of the host of the schedule. qhost has no action that turns automatic updates off, so automatic: false on a host that has them on is only shown.
- recipes means at least these: a missing recipe is installed (recipe.install) and a tool that is there without qhost is taken over (recipe.take-over). Other recipes on the host are left alone and are no difference. A recipe that needs a setting or a secret has no step; set it up under Software > Recipes. A container recipe also sets the deploy service up where it is missing, which the confirmation names. Taking over a tool is always confirmed by a person and is never a proposal of an agent.
- areas means at least these: a named purpose area that is off is switched on (area.on), and no area is ever switched off. On a host without a deploy service the step sets it up first, which needs Docker; without Docker the difference has no step, and the recipe docker comes first. Undo puts the choice back and keeps the deploy service and all data.
A one-time setup file is applied by the first setup: sudo qhost setup --file <file>, or p on its page with the text pasted, checks the file against the host, shows per entry what fits and every change with its commands, runs what fits after one confirmation (recipes are installed, taken over where the tool is there already, or kept where qhost leads them) and lists the rest with where to do it in qhost (see qhost setup --help).

Checking:
- qhost profile check [file] reads the file or standard input (up to 64 KiB) and prints entry, status and message. The status is fits, differs (valid, but the host is not as the entry wants, with what differs), needs-root (only root can read it; run the check with sudo), not-read (the state of the host could not be read) or does-not-fit. An unknown entry or field, a field given twice, anchors, and several YAML documents do not fit. Exit code 1 if an entry does not fit, 0 when the host only differs.
- The check reads the text and, for updates, recipes and areas, and with sudo for admin, ssh and firewall, the state of the host. It uses no network and changes nothing. A message names the field, never a value from the file.
- --setup reads the file as a one-time setup file, the only kind that may hold the password of the admin in plain text. The password is checked for its form only, never stored and never printed. Without --setup a password does not fit. Do not keep or share a file with a password.

Layers:
- A profile is a flat set of building blocks and knows no layer. A layer exists by assigning a profile to it: base is what every host needs (such as the admin, SSH hardening, the firewall and automatic updates), role is the purpose of the host (such as a web host with Docker and a reverse proxy), and deviation is what only this host has differently or additionally. Each layer has at most one profile.
- sudo qhost profile assign <layer> [file] checks the file (or standard input) as a stored profile, so a password does not fit, and writes it as the profile of the layer in /etc/qhost/profile, replacing the one the layer has. A file that does not fit is refused and nothing is written. sudo qhost profile unassign <layer> removes it. Both show the sentence and the commands first and change nothing without --confirm (exit code 2), run as the host change profile.assign and profile.unassign (qhost help host-admin) with journal and undo, and the Profiles page of Settings in the interface does the same. An agent may propose unassign but never assign.
- A control station of the role propose can propose a profile for a layer (kind station-profile, qhost help proposals). A person approves it on this host with sudo qhost host apply --proposal <id>, which assigns it and matches the host in one run, without the changes left out. The record /etc/qhost/profile/<layer>.origin.json then names the control station, and qhost profile show shows it as source_station. What an order for a profile leaves waiting is such a proposal too; its approval only runs the waiting changes.
- The files are base.yaml, role.yaml and deviation.yaml in /etc/qhost/profile, owned like the other configuration of the host service and readable by the administrators in the group qhost. A host without an assigned profile has no wanted state, and nothing changes for it.
- Merging works per building block: a higher layer (deviation above role above base) that holds a block replaces it as a whole, nothing of the lower block stays, not even a list entry. So every block comes from exactly one layer. qhost profile show and the Profiles page list each block with its layer and wanted value; --output json gives value as the structure itself.
- How a list reads, for the comparison with the host: the ports of the firewall mean exactly these ports, everything else is closed. A list of recipes or of purpose areas means at least these, and qhost never removes a recipe or switches an area off because a profile does not name it.
- An assigned profile changes nothing on the host by itself. qhost compares it with the host and changes something only after a confirmation.

Comparing and applying:
- qhost profile compare reads the host and prints per building block of the wanted state its layer, a status, what differs and the steps that fix it. The statuses are fits, differs, needs-root (only root can read it; run the command with sudo) and not-read (reading failed). A block that fits can add notes, such as an open port that is never closed. Each step is an action of the host changes with its arguments. It changes nothing.
- The host service makes the same comparison without root every 15 minutes and after each change of the host. While something differs, the Overview names it, and the Profiles page of Settings compares anew when it opens. Without an assigned profile the host is not read and nothing is shown.
- A difference without a step is only shown: qhost has no action for it, or someone else leads that setup, such as the firewall of a control panel. qhost then leaves it alone.
- sudo qhost profile apply [block] runs the steps, all or those of one building block. It shows every sentence and command first and changes nothing without --confirm (exit code 2). Each step is its own change with journal and undo (qhost help host-admin); the first that does not stand ends the run. On the Profiles page, e asks for the next difference and runs it the same way, and v compares with sudo where a building block needs root to be read.
- Applying a profile removes no administrator, key, recipe or purpose area. It closes ports, each in a step of its own. Nothing is closed without a confirmation, also not after an update of qhost. Hardening SSH switches the login with a password and the login as root off.
- An agent may compare and propose a step, except taking over a tool, which only a person confirms: the steps in the JSON output name the action and its arguments, the public keys it takes (keys), whether a person enters a password (password) and what is known of a port that is closed (port) (qhost help proposals). A person decides about it like about every proposal.

Profile source:
- One Git repository per host can be the source of profiles, for an admin with many hosts. sudo qhost profile source set <ssh-url or folder> sets it, sudo qhost profile source remove ends it. A host without one is not affected in any way.
- A repository with a remote is reached over SSH. The host service makes a deploy key (Ed25519) for it and keeps the private part with its other credentials, in the vault once there is one; it lies in a file of its own only while git runs. qhost profile source key prints the public part: enter it on the Git platform as a deploy key with read access. The host key of the server is never taken unchecked: set shows its fingerprint and stores it only after you confirm it, and a server that shows another one later is refused until you confirm that one with --fingerprint. The copy the service keeps is in /var/lib/qhost/profile-source.
- A folder on this host is read where it lies, with or without a working copy, as the user qhost. Only what is committed on its checked-out branch counts. qhost never changes the folder, its owner or its permissions; if the service may not read it, the message names the folder and the command that allows it.
- The host service reads the source a moment after its start, then once an hour, and on sudo qhost profile source fetch. It never pushes, commits or runs anything of it. When a read fails, such as for a locked vault or a server that does not answer, the last good state stays and status names the error with its time.
- Every .yaml or .yml file can be a profile, at most 100 files of 64 KiB, with a path of letters, digits and ._+@-. Links and other names are left out and counted. qhost profile source status shows the commit, when it was read, and for each file whether it fits as a stored profile, so without a password.
- qhost profile source show <file> prints a file at that commit, and with --layer its difference to the profile of the layer. A file that does not fit is not printed.
- sudo qhost profile source take <layer> <file> shows the difference, the commit and the commands. With --commit <that commit> --confirm it gives the layer exactly that file, as the host change profile.take with journal and undo; if the state changed in between, it stops. It records the file and the commit in /etc/qhost/profile/<layer>.origin.json. Assigning another file or unassigning removes that record, and undo puts it back with the profile. An agent may never propose it.
- A new state never has an effect by itself. status shows each layer taken from the source as unchanged, new-state-available (the file differs from the profile of the layer), removed-in-source (the layer keeps its profile) or unknown.

Shipped profiles:
- qhost brings a base and roles in the binary. secure-base: hardened SSH (the port stays 22), the firewall on with nothing more open, automatic updates and the recipe fail2ban. web-host-traefik and web-host-caddy: the recipes docker, the proxy and fail2ban, and the ports 22, 80 and 443 with a reason each. A role replaces a block of the base as a whole, so it names fail2ban and the SSH port again.
- None of them holds an administrator, a key or a password. They carry no admin on purpose, so the first setup asks for one first.
- qhost profile list lists them, qhost profile show <name> prints one as a commented file (--language de for German), which you can save, change and assign. Choosing them in the first setup changes nothing before the overview is confirmed.

Sending a profile to other hosts:
- A control station proposes a profile to the hosts it is coupled to with qhost control propose profile <layer>, where the pairing has the role propose. The profile is one that qhost brings (--shipped <name>), a file of the profile source of the host the control station runs on (--source-file <path>) or a file or standard input (--file <path or ->). Your own control station, as on a PC or a Mac, has no profile source.
- The hosts are named with --host, repeated for more, or with --group. Without --confirm the command shows the profile, asks each host whether it takes one and sends nothing (exit code 2). With --confirm each of them gets a proposal of its own, once.
- It is checked before it leaves the computer: one that does not fit the format, or holds a password or a control character, goes to no host. Whether a host has a recipe that the profile names is decided by that host.
- Each host has its own result: submitted with the id of the proposal, refused with the reason, read-only (the pairing has the role read), too-old (that release takes no profile), format-too-new, not-reached, or unclear when no clear answer came back. One that fails holds up no other, and nothing is sent again by itself. Look with qhost control proposals after unclear.
- qhost control proposals --host <name> shows how it stands: open, rejected with the reason, or approved with the outcome aligned, partly-aligned with the number of differences that stay open, or no-result while the host told no numbers.
- The other host learns the layer, the text with its comments and the reason you give, never the path or the origin of the profile, and nothing about other hosts. An agent cannot send a profile.

Template:
- qhost profile template prints the commented template, in English or with --language de in German. It holds placeholders only; fill them in, delete what you do not want, and check the file.
`
