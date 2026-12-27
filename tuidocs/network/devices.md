---
title: Devices of your VPN
order: 20
keywords: [network, vpn, wireguard, device, phone, qr code, key, public key, internet, dns, nat, configuration]
screens: ["title:title.vpndevice", "title:title.vpndeviceshown", "title:title.vpndevicefile"]
---
# Devices of your VPN

A device is your own phone, tablet or laptop. It joins the network through the WireGuard app of the device and reaches the hosts of the network through the hub. It is a member of the hub: the panel **Members** lists it as a device, with its network (only the VPN, or with the internet) and its last contact, and {vpnmemberremove} (remove member) removes it like any member.

{vpndevice} (add device) opens the form. It asks for a name such as `phone-anna`, the way of the key and the network of the device. Each wrong entry is refused at its field.

- **Key.** By default Qatlas Host makes the key pair of the device. Behind the question, as root, `wg genkey` makes the private key, and Qatlas Host adds the public key to the hub as a peer. The result is a screen that shows the configuration of the device once, as a QR code to scan with the WireGuard app and as text to import. Qatlas Host forgets the private key when you close the screen: it is in no file, journal, log or state of Qatlas Host, and the screen says so. {yes} (save as file) asks for a path and writes the configuration to a new file that only you can read; Qatlas Host never writes over an existing file or a link, and a wrong path brings you back to the configuration. Delete the file once the device has the configuration. If the configuration is lost, remove the device and add it again. Or choose that the app made the key and paste its public key (44 characters that end in `=`): the screen then shows the configuration without a private key, for you to fill into the tunnel of the app.
- **Network.** By default the device sends only the traffic for the VPN network through the hub. With the internet it sends all its traffic through the hub, and you give the IP address of the DNS server the device asks. The question then says that this host forwards the internet traffic of the device and translates its addresses (NAT), so it appears on the internet with the address of this host. With ufw the first such device adds a route rule and NAT lines to `/etc/wireguard/qhost0.conf`, with firewalld two rules to the policy `qhost-vpn`; the last one removed takes them away.

Every change can be taken back with the journal (Host, Changes) or `sudo qhost host undo`, except that the private key of a device is never part of the journal. The same on the command line: `qhost vpn devices add|remove`; see `qhost help vpn-hub`.
