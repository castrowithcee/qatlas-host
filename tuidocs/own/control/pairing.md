---
title: Pair with a host
order: 30
keywords: [pair, token, invitation, couple, host key, replace key, lost key, role]
screens: ["title:title.stationpair", "title:title.hostchange", "title:title.hostresult"]
---
# Pair with a host

An administrator of the host makes an invitation there under Host > Control stations. It is one line that starts with qhost-pair- and works once, for a short time.

{new} opens the form for it. Paste the line. It stays hidden and is never stored. The fields for qrelay are only needed when this computer does not reach the host directly.

Before anything is sent, a question shows the address and the host key the token names. Only a host with exactly this key is accepted. Then the control station sends the public half of its own key, and the host lets it in with the role of the invitation: read only looks, propose also sends proposals.

Every change of this control station asks first in the same way and shows its result.

## Replace the key

{stationrekey} makes a new key for this control station and moves every paired host to it, without a new invitation. A host that cannot be reached keeps the old key and is moved at its next contact.

If the key may be in other hands, replacing it does not help, because whoever holds the old key could replace it too. Remove this control station on every host under Host > Control stations and pair again with a new invitation.
