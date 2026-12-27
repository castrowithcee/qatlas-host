---
title: Add a device
order: 25
keywords: [add device, new device, second device, laptop, list of hosts, waiting for admission, admit, propose, key, fingerprint, token]
screens: ["title:title.ctldevice", "title:title.ctldevicename", "title:title.ctldeviceshown", "title:title.ctldevicetext", "title:title.ctldevicerole", "title:title.ctldeviceask", "title:title.ctldevicelist", "title:title.ctldeviceimport", "title:title.ctldevicetake"]
---
# Add a device

A second control station, on a server or on your own computer, does not need a token from every host. One that is coupled already passes on its hosts and groups and asks each host to let the new one in. Each device keeps a key of its own, no private key leaves it, and each host decides itself.

{ctldevice} leads through three steps on the two control stations. The texts you carry between them hold no secret. Compare the names and keys they show all the same: a text from someone else brings in their device.

1. **On the new device**, "is new: make its text" asks for a name, under which the hosts list this control station, and shows a text with the name and the public keys. {copy} copies it, where the terminal allows that; you can also select it.
2. **On the coupled control station**, "is coupled: propose a new device" takes that text and shows the name and the key. Choose the role: read only looks, propose also sends proposals. Then you see how the device stands on each host, and only after you confirm each host gets a proposal, once. The list for the new device appears.
3. **On the new device**, "is new: take the list of hosts" takes that list, shows what it changes and adds the hosts. A host that is coupled already is never changed.

On each host an administrator compares the key and applies the proposal under Overview > Proposals. Until then the host stands in the list as **waiting for admission**, with the state the list named last, and its view shows the next step. The next query after the approval gets in. This device cannot see whether an open proposal was rejected: for the present state repeat steps 2 and 3. Step 2 never sends a proposal twice.

A host that gave the coupled control station only the role read, or that has an earlier version of Qatlas Host, takes the new device only with a token of its own: make the invitation there and pair the new device with it under Host > Control stations.

Permissions and kept backup keys do not go along. A host that keeps its backup keys with control stations encrypts them for the new device anew. To take a device away again, remove its control station on each host under Host > Control stations. The other devices stay.

On a host the steps run as `sudo qhost control device`, so sudo asks for your password.

Details: `qhost control device --help`.
