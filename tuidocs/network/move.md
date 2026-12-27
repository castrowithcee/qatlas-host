---
title: Moving the hub to another host
order: 18
keywords: [network, vpn, wireguard, hub, move, package, password, import, dns name, remove, private key, devices, members, migrate]
screens: ["title:title.vpnmoveexport", "title:title.vpnmoveimport"]
---
# Moving the hub to another host

The hub moves to another host without touching a single member or device: they find it by its DNS name and keep their configuration. The moving package carries what makes the new hub the same hub: the private key, the network, the port, the DNS name and every host and device with its internet setting.

**On the old hub**, {vpnmove} (move hub) opens the form. It asks for a new file, such as `/home/you/hub-move.pkg`, and a password of at least 12 characters, twice, without echo. Each wrong entry is refused at its field. The question shows the commands, and only `y` runs them with sudo. Qatlas Host reads the private key as root and encrypts the package with your password (PBKDF2 with SHA-256, then AES-256-GCM). The file is new, belongs to you and has mode 0600; Qatlas Host never writes over a file. Nothing changes on this host, and the hub keeps running.

The package holds the private key of the hub, so whoever has the file and the password can run the hub. Keep them apart and delete the file once the move is done. The password and the package appear in no text, log or journal. An agent cannot propose the move.

**On the new host**, which has no hub or membership, {vpnimport} (import hub package) asks for the file and the password. The package is opened first, so a wrong password or a damaged file is refused at its field, and the question names what the package holds. Behind it Qatlas Host sets this host up as the hub as setup does, with the old key and members as peers (and installs `wireguard-tools` first in the same question where it is missing). The journal and `sudo qhost host undo` take the import back.

**Then the DNS name.** Qatlas Host sets no DNS record: point the name to the new host at your DNS provider. The panel **Moving the hub to another host** shows the steps. {vpndns} (check DNS name) looks the name up and says whether it points to this host, elsewhere (with the addresses) or nowhere. It runs once after an import and on this key, and compares with the addresses of the host it runs on; behind address translation (NAT) turn on the public address first, as the hint says.

**Last, remove the old hub.** Once the name points to the new host, run {delete} (remove hub) on the old hub, which deletes its key. Removed earlier, hosts and devices lose their hub.

The same on the command line: `sudo qhost vpn hub export|import|dns|remove`; see `qhost help vpn-hub`.
