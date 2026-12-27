---
title: Profiles
order: 8
keywords: [profiles, profile, layer, base, role, deviation, assign, remove, wanted state, building block, profile source, git, repository, deploy key, host key, fingerprint, commit, new state, compare, export, difference, apply, sudo, administrator, ssh, firewall, port]
screens: ["platform/profiles", "title:title.profileassign", "title:title.profileremove", "title:title.profilesource", "title:title.profilesourceremove", "title:title.profiletake", "title:title.driftpassword", "title:title.profileexport", "title:title.profileexportadmin", "title:title.profilesave"]
---
# Profiles

A profile says what a host should look like. It belongs to one of three layers, and the layer says where a part of the wanted state comes from: base is what every host needs, role is the purpose of the host, and deviation is what only this host has differently or additionally. This tab shows the profile source, then the three layers with whether each has a profile, and below them the wanted state per building block with the layer it comes from.

- {new} asks for a layer and the path of a profile file, checks the file, then asks with the exact command before it assigns the profile. A layer has one profile, so assigning replaces the one it has.
- {delete} asks for a layer that has a profile and, after the question with the command, removes it. The journal on Host > Changes can undo it.
- {edit} brings the host to its profiles where it differs: it asks with the exact command for the next change that fixes a difference, runs it and compares again. A new administrator first needs an initial password: enter it twice. It serves sudo and must be changed at the first login.
- {profilecompare} compares as root with `sudo qhost profile compare`, so that the administrator, SSH and the firewall are read too. It changes nothing. It shows only while a building block needs root to be read.
- {profilesource} sets the profile source or replaces it, see below.
- {fetch} reads the profile source now instead of at the next hour.
- {profiletake} shows what a file of the profile source would change in the profile of a layer and, after your confirmation, gives the layer exactly that file.
- {profileexport} reads this host with `sudo qhost profile export` and shows it as a profile without secrets, with the comments that name what it does not carry. It changes nothing on the host. With several administrators, and none of them the caller, it asks which one the profile names. {yes} saves it to a file you choose, which belongs to you with mode 0600; an existing file is replaced only after a question, and a link never. To keep it, commit the file in a repository of your own and set that as the profile source.
- {profilesourceremove} ends the profile source after a question with the command.
- {reload} reads the profiles again and compares them with the host.
- {yes} confirms a question and {no} cancels. A change needs root, so a further question follows when you are not root.

A higher layer that holds a building block replaces it as a whole: nothing of the lower layer's block stays, not even a list entry. So each block comes from exactly one layer. The ports of the firewall mean exactly these ports, everything else is closed. A list of recipes means at least these recipes: Qatlas Host never removes a recipe because a profile does not name it.
A file with a password, or one that does not fit the format, is refused and nothing is written. A profile on the host that cannot be read is shown as a problem; replace or remove it.
An assigned profile changes nothing on the host by itself. Below each building block the page says whether the host matches, where it differs, or why it was not compared. A difference without a change is only shown: Qatlas Host has no action for it, or someone else leads that setup. The host service compares every 15 minutes without root, and the Overview names a difference. What only root can read is compared with {profilecompare}. After each change that comparison is dropped, so compare again for the next difference.
Matching never makes SSH less secure and removes no administrator or key. It hardens SSH only when there is an administrator with a password and an SSH key. Hardened SSH, a new SSH port and a firewall that is turned on are taken back after 10 minutes unless you confirm them from a new login, for the port through that port. Until then the page asks for no other change.
The firewall is compared where Qatlas Host leads ufw or firewalld. Matching turns it on, opens the ports of the profile, gives an open port its missing reason and closes every other port, one question for each. The question names the port, its reason in the firewall, what listens on it and whether Docker publishes it for a container. The ports of SSH and of the VPN of Qatlas Host are never closed: the page names them below the result. Rules that open more than one port, rules for some senders and a firewall of somebody else are only shown.

## Profile source

A profile source is one Git repository that profiles are taken from, for an administrator who looks after many hosts. It is either a folder on this host or a repository on a Git server, reached over SSH. Every YAML file in it can be a profile. Without a source nothing changes: the page says so and works as before.

The host service reads the repository once an hour and on {fetch}. It only reads and never pushes, commits or runs anything of it. The page shows the source, the commit of the last state with the time it was read, the number of files, and when the last attempt failed the error with its time. The last good state stays then. For a Git server it also shows the public key to enter on the Git platform as a deploy key with read access only, and the host key of the server that you confirmed.

- {profilesource} asks for an SSH address such as user@host:path or the absolute path of a repository on this host. For a folder, the user `qhost` must be able to read it, and only what is committed on its checked-out branch counts. For a Git server, a first question reads the host key of the server with `sudo qhost profile source probe`. The next question shows the fingerprint, and yes confirms exactly that key, so compare it with the Git platform first. A host key that differs from the one you confirmed before is never confirmed by yes: a sheet names both fingerprints and you type the new one in. Setting, ending and fetching need root, so each shows the exact command with sudo.
- A layer whose profile a control station proposed shows the id of that station.
- Each layer whose profile came from the source shows the file, the commit and its state: unchanged, a new state is available (highlighted), removed in the repository, or unknown with the reason.
- A new state changes nothing by itself. {profiletake} asks for a layer and a file, then shows the difference to the profile of the layer with the commit. {yes} gives the layer exactly that file at that commit with the change profile.take, and a state that came in between is refused. The journal on Host > Changes undoes it, with the record of the file and commit.
- Text from the repository is shown as it is, with control characters made visible.

Details: `qhost help profiles`, `qhost profile show`, `qhost profile compare`, `qhost profile source status`.
