---
title: Addresses
order: 10
keywords: [network, addresses, interfaces, ip, ipv4, ipv6, routes, public address, domain, dns, a record, aaaa, certificate, expiry, tls, nat]
screens: ["network/addresses", "title:title.netshowdomain"]
---
# Addresses

The page Addresses shows what this host looks like on the network and whether its domains are set up for it. It only reads and checks. Qatlas Host changes no network setting and sets no DNS record. Reading needs no root, and the page reads again with {reload}.

## What it shows

- **Interfaces and addresses**: each interface of the host with its IPv4 and IPv6 addresses. The virtual ends of containers are left out.
- **Routes**: where the host sends traffic, with the gateway for everything else.
- **Public address**: the address the outside world sees. It is only asked for when you turn that on, see below.
- **Domains**: the domains of your routes (Software > Routes) and those you entered by hand. For each one the list shows whether its DNS record points to this host and until when its certificate is valid.

## How a domain is checked

Qatlas Host looks up the A and AAAA records of the domain through the DNS of this host. The record **points here** when one of its addresses is an address of an interface of this host or the public address. It says **points elsewhere** when there are records but none of this host, **no record** when the domain has none and **lookup failed** when the DNS did not answer.

For the certificate, Qatlas Host opens a TLS connection to port 443 of this host, asks for the domain and reads the certificate that is served. It does not trust it, so an expired certificate or one made for another name shows up as that instead of failing: **valid until** a date, **expired on** a date, **for another name** or **none served**. Nothing is sent beyond the handshake. Both checks run at every reading and ask your own resolver and your own proxy.

A domain that is not as it should be is named in the Overview: a record that points elsewhere or is missing, a certificate that expired, ends within 14 days, is made for another name, or is not served for a domain that points here.

## Domains by hand

{new} adds a domain that is no route, for example one that a proxy outside Qatlas Host serves. It is written to `/etc/qhost/network.json` after a question with sudo. {delete} removes the marked domain again, and only a domain entered by hand can be removed: a route stays checked as long as it exists. The journal can undo both.

## The public address

The lookup is off until you turn it on with {edit}, because it is a request to a service outside this host. With it on, each reading asks one service, `https://api.ipify.org` unless you chose another on the command line, which answers the address it sees. That service therefore learns the address of this host and that a program there asked. The question names the service before you confirm. {edit} turns it off again. Behind a router with NAT the public address is what makes the DNS check right, since the interfaces only hold private addresses.

The same on the command line: `qhost network show`, `network domain add|remove` and `network public on|off`; see `qhost help network-show`.

{menu} and a name go to another area and {quit} leaves.
