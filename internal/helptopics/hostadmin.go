package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(170, helptopics.Topic{Name: "host-admin", Short: "Read and change the users, groups and folder permissions of the host", Text: hostAdminShort, Full: hostAdminTopic})
}

const hostAdminTopic = `The host commands read the local users, groups and folder permissions and change them through registered actions. Reading changes nothing and runs without sudo for root and for the administrators of the group qhost, everyone else gets one line and exit code 1. Changing needs root.

Reading:
  qhost host users
  qhost host user <name>
  qhost host groups
  qhost host group <name>
  qhost host updates
  qhost host folder <path>
  sudo qhost host file <path>
  qhost host auth-events [--since <duration or time>]
  qhost host ssh-keys
  qhost host services
  qhost host service <unit> [--lines <n>]

host updates lists the packages with a newer version, security updates first, and the packages the system holds back with the reason. It also shows how old the package list is and whether a restart is needed. It only reads, and on a system without a supported package manager it says so.

A user or group is a system user or group when its ID lies outside 1000 to 60000, so root and nobody count as system accounts. A user is an admin in the admin group (sudo on Debian and Ubuntu, wheel on RHEL, Rocky Linux and AlmaLinux), a docker user in the group docker, and enabled in the group qhost. A group lists the users whose primary group it is as members.

Whether an account is locked or expired and which SSH keys it has are only readable as root. Otherwise they are unknown: absent in JSON and 'unknown' in the other formats. Keys are shown as type, comment and SHA256 fingerprint, never as the key itself.

host file reads as root and changes nothing: a folder is listed with name, kind (file, folder, link or other), size, owner, group, permissions and modification time of each entry, a link with its target as text. A file shows the same and its content; a file over 1 MiB or with binary content (a NUL byte or no valid UTF-8) shows only that, with too_large or binary set and an empty content. A link is never followed, neither on the way nor as the path itself.

A folder or file shows owner, group and the level of owner, group and others: nothing, read, or read and write. For a directory read and write both need the right to enter it; write without read counts as nothing. It also shows whether ACLs are set, the special bits setuid, setgid and sticky, and whether the path is protected: /, /etc, /usr, /boot, /proc, /sys and everything below the last five. Links and .. are resolved before that check.

auth-events and ssh-keys read what only root can read, without sudo: the host service asks the root helper, a locked-down process that systemd starts as root for each request through the socket /run/qhost-helper.sock (only root and the user qhost may connect). auth-events lists the finished SSH login attempts since a time (default 24h, at most 31 days) with time, user, address, key fingerprint, success and whether the login was for root, never a log line. ssh-keys lists the user and fingerprint of each key in the authorized_keys files of the local users, never the key. Each run is an entry in the action log (qhost audit) with the task and the result, never the answer. The helper is set up by sudo qhost update migrate, which every update runs; sudo qhost doctor checks its units.

Changing:
  sudo qhost host apply <action> [args...] --confirm
  sudo qhost host undo <journal-id> --confirm
  sudo qhost host journal

apply and undo ask no question. Without --confirm they show the sentence and the exact commands on standard error, change nothing, read no secret input, and exit with code 2; a secret input is shown as a placeholder. With --confirm they run. sudo qhost host apply --proposal <id> applies a proposal of the host instead of an action typed by hand, with the same journal, check, restore, protection rules and report; it is described in qhost help proposals. A change first records the previous state in the journal, then runs its commands, checks the result and, when a later command or the check fails, restores the previous state. A first command that fails changed nothing and is not taken back. The report shows the sentence, the exact commands, the check and the result applied, failed or restored, and a failed or restored change ends with exit code 1. A protection rule refuses a change before anything runs, shows the reason with the result refused and ends with exit code 1; it leaves no journal entry. Put -- before the action when an argument starts with a dash.

The journal lives in /var/lib/qhost-host/journal (folder 0700, files 0600, readable by root only), holds the latest 50 changes and, for each, what an undo would do. Secrets, passwords and key texts are read from standard input only, never from an argument, and appear nowhere in the report, the journal or the action log. Each change is reported to the host service, so qhost audit lists it with the action, the journal entry and the person behind sudo (SUDO_UID). When the host service is not running the change still stands, and the report warns that the audit entry is missing.

Actions (a secret input is marked with stdin):
  user.create <name> [admin] [docker] [group=<name>]...  (stdin: JSON {"password": "...", "keys": ["..."]}, keys optional)
  user.create-service <name> [home] [docker] [group=<name>]...
  user.set-password <name> [must-change]  (stdin: the new password)
  user.set-admin <name> on|off [without-qhost]
  user.set-docker <name> on|off
  user.enable <name>
  user.lock <name> [permanent], user.unlock <name>
  user.delete <name> [with-home] [permanent]
  user.end-processes <name> [kill]
  user.add-groups <name> <group>..., user.remove-groups <name> <group>...
  user.add-key <name>  (stdin: one public key line)
  user.remove-key <name> <SHA256 fingerprint>
  group.create <name>, group.delete <name> [permanent], group.rename <old> <new>
  group.set-members <group> +<user>|-<user>...
  folder.set-permissions <path> <owner> <group> <user-level> <group-level> <other-level> [recursive] [system-path]  (levels: nothing, read, read-write)
  folder.set-acl <path> <edit>... [recursive] [system-path]  (edit: <access|default>:<user|group>:<name>=<rwx|remove>, such as access:user:demo-user=r-x)
  file.write <path> [system-path]  (stdin: the content, text up to 1 MiB)
  file.create-folder <path> [system-path]
  file.replace <target> <source> [permanent] [system-path]
  file.rename <source> <target> [system-path]
  file.copy <source> <target> [permanent] [system-path]
  file.remove <path> [permanent] [system-path]
  control.remove <station-id>  (run by qhost control remove)
  service.start <unit>, service.stop <unit>, service.restart <unit>, service.enable <unit>, service.disable <unit>  (the full unit name, such as nginx.service)
  host.reboot  (restarts the host; run by the Restart button of the Updates page)
  packages.refresh, packages.upgrade, packages.upgrade-security <package>...  (software updates: refresh the package list, install all updates, install the named security updates)
  recipe.install <recipe> [key=value]..., recipe.configure <recipe> [key=value]..., recipe.take-over <recipe> [key=value]..., recipe.remove <recipe>  (software recipes: run by qhost software, see qhost help software-recipes; a secret setting is never a key=value)
  state.set-aside <file> <file>.aside-<UTC time stamp>  (only stored state files of the deploy service and the webhook receiver; run by qhost doctor --fix)

Services: host services lists every service of the host, failed ones first, then running, then stopped, with whether it starts at boot; host service shows one with the time of its last state change and its last log lines. The journal needs root or the group adm or systemd-journal; without it log_available is false and the same command with sudo reads the lines. The service actions take the full unit name and refuse a name of another type, a template and anything that starts with a dash. start and stop refuse a service that is in that state already, enable and disable one whose unit file state is not disabled or enabled, such as static or masked. start, stop, enable and disable are undone by the opposite action, a restart cannot be undone. The services of qhost itself (qhost, qhost-deploy, qhost-deploy@<user> and qhost-hook) are listed but never changed by these actions. A proposal may name service.start and service.restart; stopping, enabling and disabling a service are decided by a person.

Folder ACLs: folder.set-acl adds, changes or removes entries of the ACL of a folder, the one that applies to the folder (access) and the default that new files and folders inside get (default), for up to 16 edits at once and, with recursive, for everything below it (a default applies to folders only). It works on the extended attributes of the file system, so no extra package is needed; a link is never followed, and a folder with more than 5000 entries, one on another mount or on a file system without ACLs is refused. A named entry is limited by the mask, which is the group level of the folder: an added or changed entry widens the mask when it needs to, and the mask is never narrowed. Undo puts the recorded ACLs and permissions of every entry back exactly, also when there were none. folder.set-permissions keeps ACLs: on an entry with named ACL entries the group level goes to the owning group and the mask is widened to still cover every named entry, so none of them loses a right; undo puts the ACLs back exactly. A proposal may name folder.set-acl.

Package updates: packages.refresh downloads the current package list and installs nothing. packages.upgrade installs every update the package manager can install on its own; updates it keeps back stay as they are. packages.upgrade-security installs the named packages only, and only those that are security updates to install now (as the Updates page lists them); a name that is not one is refused, and no new package is installed. All three run without questions (a changed configuration file is kept), show the output of the package manager while they run and wait up to 10 minutes for another package manager run instead of failing, which the package manager reports. Only apt (Debian, Ubuntu) is supported so far; another host gets a refusal. Installed updates cannot be undone, and the output goes to standard error. A proposal may name all three.

Restart: host.reboot takes no argument and schedules the restart one minute ahead with shutdown -r +1, which warns the people who are logged in. The minute is deliberate: the journal entry and the action log entry are written after the command, and a restart that came first would lose them. As root, shutdown -c cancels it within that minute. Every service and every stack stops while the host restarts and starts again at boot. The change cannot be undone, and it cannot be proposed.

File actions: the path is absolute and clean. file.write writes an existing file in place, so its inode, owner, group, permissions and hard links stay, and creates a missing file in an existing folder with the owner and group of that folder; the content is never an argument and appears nowhere but in the journal. file.create-folder creates one folder in an existing folder the same way. No link is followed, on the way or at the end: a link in the path is refused. Nothing is written in a .git folder, in .qatlas/qhost of a stack folder or in /var/lib/qhost-host, which holds the journal of the host changes and is the way back; /proc and /sys are never written, and any other system path needs system-path. Content over 1 MiB or binary content is refused, and so is a file that already holds either; file.replace is the way for those. Undo puts the previous content, owner and permissions back, or removes what the change created, only as long as the file is unchanged since; a folder is removed only while empty. file.replace writes the content of the host file <source>, of any size and kind, over the existing file <target> in place, so that inode, owner, group, permissions and hard links stay; the source stays as it is and no link is followed. Both must be different regular files; a link, also in the path, is refused. A system path as source or target needs system-path, and nothing is written in a locked place. Up to 10 MiB of previous content the journal keeps it, and undo puts it back in place while the file is unchanged since; a larger target is refused unless permanent is given: then the change is final, the journal keeps nothing, and there is no undo. file.rename moves within one file system and mount, and the target must not exist; its undo moves it back while the target is still the renamed entry, the same inode created at the same time (the birth time, where the file system reports it, else the change time of its metadata, so a later change of owner, mode or link count refuses the undo), and the source is free. file.copy and file.remove work on a file or a folder with everything below it. A copy keeps links as links, takes owner and group from the target folder and the mode of the source without setuid, setgid and sticky bit, appears only when complete, and refuses devices, FIFOs and sockets. The plan names the number of entries and the size. Up to 5000 entries and 10 MiB the undo of a copy removes it while it is unchanged, each entry with the same inode, content and creation time, and the undo of a remove builds the tree again while the path is free, with content, links, owner, group, mode and time; hard links come back as separate files and the access and default ACLs come back as recorded, other extended attributes do not. Larger trees are refused unless permanent is given: then the change is final, the journal keeps nothing, and there is no undo; more than 100000 entries are refused in any case. A folder that holds .git, .qatlas/qhost or the journal folder is not removed or renamed, and one that holds .git or .qatlas/qhost is not copied, copying out of one is allowed. A system folder such as /etc or /usr is never removed, renamed or taken as a target. The file actions cannot be proposed.

Control stations: control.remove drops the lines of one control station from the key file of the account qhost-control by writing a new file next to it and renaming it over the old one, with owner, group and permissions of the old file; other lines of the file, also ones written by hand, stay byte for byte, and no link is followed. The station's SSH key is not accepted from then on, and the host service stops answering a session that is open. An unknown id changes nothing. The journal keeps the previous file, so that undo brings the station back while the file is unchanged since. It cannot be proposed.

Protection rules: nobody takes administrator rights or access to qhost from themselves, locks or deletes their own account, and the last administrator stays; the admin group and qhost are neither renamed nor deleted; a user with running processes (user.end-processes ends them first) and a group that is the primary group of a user are not deleted; a system path is changed only with system-path and never together with everything below it. Lock is the normal way to stop someone: it blocks every login, also by SSH key, while running sessions stay open. Deleting a user keeps the home by default and can be undone, which creates the account again with the same UID, groups and password; with-home deletes the home and mail spool and cannot be undone. Lock, delete and group.delete refuse an account or group that an undo could not bring back exactly: a home or field that is unusual, a UID or GID that another account or group shares, the own group of the user as the primary group of another user, a group with a password, administrators or members that are no local user. The refusal names permanent in the report (field override); as root, permanent skips these checks, the change is final, the journal keeps no state, and there is no undo. It never lifts the protection rules or running processes, and a proposal cannot carry it. The terminal interface asks a second time after such a refusal and then runs the change with permanent.

User processes: user.end-processes ends every process of a regular user so that the user can be deleted, which is refused while one runs. It asks logind to end the sessions (loginctl terminate-user), sends SIGTERM to each remaining process, waits up to 10 seconds, and only with kill sends SIGKILL to those left and waits up to 5 more. Signals go through a pidfd after the owner is checked again, so a reused PID is never hit. It fails when a process of the user still runs at the end, and then nothing is deleted. The confirmation of the terminal interface lists PID and command. The change is final: the journal keeps only who and what, there is no undo, and a proposal cannot carry it. Refused: your own account, a system or service account, the last administrator, and a user with a deploy instance, with linger or with a running rootless container engine, whose processes carry containers and data: remove the deploy instance of that user first. Lock stops logins but leaves sessions and processes running.`
