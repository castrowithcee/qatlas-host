---
title: Permissions
order: 14
keywords: [permissions, permission, profiles, profile, control station, own server, allow, approval, groups, access, fingerprint, direct runs, grant, stacks, rootless]
screens: [host/stations/permissions, "title:title.stationperm", "title:title.stationall"]
---
# Permissions

Permissions shows what one control station may run on this host without an approval. Open it with {enter} on a station under Host > Control stations. Everything that is not on stays a proposal that an admin here approves.

- The list shows every group with its state and its last day. The sentence below says what the marked group allows.
- services restarts services, except those the access to this host or its protection depends on, such as SSH, a VPN or the firewall.
- updates installs updates and refreshes the package list. It never restarts the host, and turning automatic updates on or off stays a proposal, unless a profile sets them up.
- recipes installs and sets up software from a fixed list of Qatlas Host, such as tmux, restic or the reverse proxies Traefik and Caddy. It never takes a secret, never opens a port and never overwrites a file that was changed by hand. Updates and recipes install software that runs with root rights.
- profiles lets the station assign a profile to a layer and match the host to it without an approval: automatic updates, the recipes of the fixed list, also when recipes is off, and the area deploy where its service is set up. Admins, SSH, the firewall and every other recipe always wait for an approval here.
- stacks restarts the stacks of the system engine, restarts their containers, checks and updates them within their update rule, also later ones. Stacks of rootless instances are not part of it: an admin with sudo allows them on that instance.
- Below the groups stand the single grants of the station on stacks, of every deploy service that answers, and {delete} withdraws them. Each rootless instance has a row "all stacks of rootless:<user>": {enter} allows every action on every stack of that instance, also later ones, after the fingerprint and an optional last day. A service that does not answer is named, and its grants and runs are not shown. A single action on one stack is granted on the stack detail.
- {enter} turns a group on. It asks for the fingerprint of the station key and, if you like, a last day. {delete} turns a group off. Both ask before sudo runs the exact command.
- Access is listed but cannot be turned on: admins, users, SSH keys and settings, the firewall, the VPN, secrets and control stations always need an approval.
- A station with the role read only looks, so nothing can be turned on.

Read the fingerprint on the control station itself, as station_key in the output of `qhost control allowed`. Do not take it from this host: whoever takes over the host service could have swapped the key stored here. This host compares what you enter with the key it holds and changes nothing if they differ. A permission holds for this one key and ends when the key is swapped or the station is removed.

Run without an approval lists the latest actions this station ran directly, on the host and on stacks, with time and outcome. A proposal you approved yourself is not among them.

The invitation offers Own server for a server you own: it turns every group on for the station that redeems the token.

Details: `qhost control permission --help`.
