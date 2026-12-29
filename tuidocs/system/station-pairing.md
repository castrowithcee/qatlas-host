---
title: Pairing
order: 15
keywords: [pairing, token, invite, backup keys, keep, control station, couple, expires, single-use key, host key, replace key, rekey, key swap]
screens: ["title:title.stationinvite", "title:title.stationpair", "title:title.stationtoken"]
---
# Pairing

Pairing joins two hosts without typing any key. The host to be led makes a token. The control station pastes it once. Afterwards the token is worthless.

On the host to be led, {new} opens the invitation:

- Station id: the name the station gets here. Empty makes one.
- Role: read, the default, lets the station see status, load, alerts, last backup, open updates and the stacks, and change nothing. Propose lets it see the same and also propose changes: install updates, a recipe or a service restart, and a restart, update or deploy of a stack. Only an admin on this host can run them, in the Proposals lists.
- Approval: Approve every change, the default, or Own server with the role propose, which turns every permission on. The question lists them and names the consequence.
- Valid for: such as 30m or 1h, at most 24h. The default is 1h.
- Address: what the station connects to. Empty takes the first global address of this host.
- Keep the backup keys: yes, the default, lets the station keep a copy of the key of every backup target of this host, encrypted so that only the station can read it. If this host is lost, the station shows the keys and the backups can be read again. It never gets access to the targets themselves. No keeps none. The question names the choice. Pairings made before this version keep no backup keys: remove the station under Host > Control stations and invite it again.

{save} leads to the question with the exact `sudo qhost control invite` command. After {yes} the token appears once. Copy it whole before closing, it does not appear again.

On the control station, {pair} opens a hidden field. Paste the token there. The question shows the address, port, host key and end time before `sudo qhost control redeem` runs. Below the token, Person, Machine and Service in qrelay are optional: they name the host in qrelay when this host does not reach it directly, and Only over qrelay leaves out the address of the token (see Way to the host in Control). Afterwards the result shows what was paired and whether this host keeps the backup keys of the other one.

In the background:

- The token holds the address, the SSH port, the type and fingerprint of the host key, the id, the role, the end time and a single-use private key.
- The host adds only the public half of that key to the key file of the account of the role, `qhost-control` for read or `qhost-control-propose` for propose, with the end time, which SSH enforces, and a command that can do nothing but register one permanent key.
- The control station connects with it and accepts only a host with exactly the key fingerprint of the token. If it differs, it stops before it sends anything.
- It then sends the public half of its own permanent key and a second public key that only the backup keys are encrypted to. This second key is made on first use and stays when the SSH key is replaced. The host replaces the single-use line by the line of the station. The token no longer works.
- The token is kept nowhere and appears in no log. A token that was lost or has ended is replaced by a new one. The Changes page takes an invitation back.

## Replacing the key

On the control station, {rekeystation} replaces the key of this host without pairing again. The question names what happens and shows the exact command, `sudo qhost control rekey --confirm --output json`. After {yes} the result lists the hosts that took the new key and, for every host that did not, the cause and the next step.

In the background:

- This host makes a new key and saves it first, keeping the old one. Then it logs in to each coupled host with the old key over the usual connection and checks the host key against the pairing. If it differs, nothing is sent.
- It sends only the public half of the new key. The host replaces the old key with the new one in the line of this station and changes nothing else. This host logs in with the new key to confirm it.
- A host that is not reached, refuses or gives no clear answer stays open and keeps accepting the old key. Control shows it in the column Key swap. It is moved at its next contact while the purpose area control is on, or by the next replacement. An old key is deleted once no host holds it.
- Both sides record each swap with the id of the station, never a key.

If the key is lost or may be in other hands, replacing it does not help: whoever holds the old key could replace it too. On each host remove this control station under Host > Control stations and pair again with a new token.

Details: `qhost control invite --help`, `qhost control redeem --help`, `qhost control rekey --help`.
