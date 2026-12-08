---
title: Pairing
order: 15
keywords: [pairing, token, invite, control station, couple, expires, single-use key, host key]
screens: ["title:title.stationinvite", "title:title.stationpair", "title:title.stationtoken"]
---
# Pairing

Pairing joins two hosts without typing any key. The host to be led makes a token. The control station pastes it once. Afterwards the token is worthless.

On the host to be led, {new} opens the invitation:

- Station id: the name the station gets here. Empty makes one.
- Valid for: such as 30m or 1h, at most 24h. The default is 1h.
- Address: what the station connects to. Empty takes the first global address of this host.

{save} leads to the question with the exact `sudo qhost control invite` command. After {yes} the token appears once. Copy it whole before closing, it does not appear again. The role is always read: the station may only ask questions.

On the control station, {pair} opens a hidden field. Paste the token there. The question shows the address, port, host key and end time before `sudo qhost control redeem` runs. Afterwards the result shows what was paired.

In the background:

- The token holds the address, the SSH port, the type and fingerprint of the host key, the id, the role, the end time and a single-use private key.
- The host adds only the public half of that key to the key file of the account qhost-control, with the end time, which SSH enforces, and a command that can do nothing but register one permanent key.
- The control station connects with it and accepts only a host with exactly the key fingerprint of the token. If it differs, it stops before it sends anything.
- It then sends the public half of its own permanent key. The host replaces the single-use line by the line of the station. The token no longer works.
- The token is kept nowhere and appears in no log. A token that was lost or has ended is replaced by a new one. The Changes tab takes an invitation back.

Details: `qhost control invite --help`, `qhost control redeem --help`.
