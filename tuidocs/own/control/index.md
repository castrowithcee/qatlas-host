---
title: Your own control station
order: 10
keywords: [control station, own computer, central, server, ssh, passphrase, recovery key, vault, unlock, lock, forgotten]
screens: [start, "title:title.stationsetup", "title:title.stationunlock", "title:title.stationreset", "title:title.stationpassphrase", "title:title.stationrecovery"]
---
# Your own control station

A control station shows your hosts in one list and sends them proposals. There are two places for it.

**One central control station on a server** is the best choice for most people. qhost runs there all the time, and you open it from every device over SSH: log in to the server and start qhost. Every device shows the same hosts, each host is paired only once, and nothing is lost with a laptop.

**A control station of your own on this computer** suits you when you have no such server or use only this one computer. Know what follows from it:

- It is separate from every other control station. A second device needs its own one, and each host lets each of them in separately. {ctldevice} brings the hosts to it.
- It asks your hosts only while qhost is open and unlocked. Nothing runs in the background, so nobody watches the hosts while it is closed.
- It runs as your user, without root. It never changes this computer.
- Its keys, its hosts and the backup keys it keeps lie in a vault in your home folder. Without the passphrase and without the recovery key nobody opens it, not even you.
- If this computer is lost, remove the control station on every host under Host > Control stations.

## Set up and unlock

"Set up a control station for this user" asks for a new passphrase twice. Then the recovery key appears, only this once. Keep it apart from this computer, such as in a password manager.

At every later start qhost asks for the passphrase. {lock} locks the control station again: its keys and all it read from the hosts leave the memory, and no host is asked any more. The same key asks for the passphrase again. Quitting locks it as well.

{passphrase} changes the passphrase while it is unlocked. If you forgot it, "Reset a forgotten passphrase" sets a new one with the recovery key.
