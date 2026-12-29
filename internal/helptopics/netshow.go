package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(87, helptopics.Topic{Name: "network-show", Short: "Interfaces, addresses, public address and domains of the host: shown and checked, never changed", Text: netShowShort, Full: netShowTopic})
}

const netShowShort = `qhost shows the network of this host and checks its domains. It never changes the network configuration and sets no DNS record.

- qhost network show lists the interfaces with IPv4 and IPv6 addresses, the routes, the public address and, for each domain, whether its DNS record points to this host and when its certificate expires.
- The domains are those of your routes plus the ones you add with sudo qhost network domain add.
- The public address is asked from an outside service only after you run sudo qhost network public on. That tells the service the address of this host.
- In the terminal interface the main point Network has the page Addresses with the same, and the Overview names a domain that is not as it should be.

Example:
- qhost network show

The complete text is in the manual: man qhost.`

const netShowTopic = `qhost network show reads the interfaces with their addresses, the routes and the domains, and checks each domain. It needs no root for an administrator of the group qhost and changes nothing: not the network configuration, not a DNS record.

What it reads on this host: the interfaces and their addresses (virtual ends of containers are left out), /proc/net/route and /proc/net/ipv6_route for the routes, the list of routes of the reverse proxy in the stacks repository for the domains of the routes, and /etc/qhost/network.json for the domains you added by hand and the setting of the public address.

What it asks outside, for each domain: the A and AAAA records through the DNS resolver of this host, and a TLS connection to port 443 of this host (127.0.0.1) asking for the domain, to read the certificate that is served. The certificate is read, not trusted: an expired certificate or one made for another name shows up as that. Nothing is sent beyond the handshake. The domain counts as pointing to this host when one of its records is an address of an interface of this host, or the public address.

The public address is asked from an outside service only when you run 'sudo qhost network public on'. Each read of the network then makes one HTTPS request to the service, https://api.ipify.org unless you chose another with --service; the service sees the address of this host, which is how it can answer it, and that a program there asked. Without it, nothing leaves this host for the public address, and a host behind NAT has no public address to compare the DNS records with. 'sudo qhost network public off' stops the requests. A person decides it: the action network.public is not proposable.

qhost network domain add <domain> and remove <domain> keep the list of domains you check by hand, in /etc/qhost/network.json (root:qhost, 0640), for a domain that is no route, for example one that a proxy outside qhost serves. They are the actions network.domain-add and network.domain-remove of qhost host apply; 'sudo qhost host undo' takes them back.

Deviations are listed as notes: a DNS record that points elsewhere, no record, a failed lookup, a certificate that expired, expires within 14 days, is made for another name, or is not served on a domain that points here. In the terminal interface the Overview names them too. --output json gives the fields interfaces, routes, domains, notes, public_lookup, public_service and public_address.`
