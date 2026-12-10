package cli

// netShowShortHelp is the short form of the commands under 'network'.
var netShowShortHelp = map[string]string{
	"network": `network shows the interfaces, addresses and domains of this host and checks the domains. It never changes the network configuration and sets no DNS record.

- show lists the interfaces with their IPv4 and IPv6 addresses, the routes, the public address and, for each domain, whether its DNS record points to this host and when its certificate expires.
- domain add and remove keep the list of domains you check by hand; the domains of your routes are always included.
- public turns the lookup of the public address on or off. It is off until you turn it on.

Example:
  qhost network show`,

	"network show": `show prints what the host looks like on the network and whether each domain is set up for it.

- Interfaces with addresses and the routes are read from the host without root. The domains are those of your routes and those you added by hand.
- For each domain it looks up the A and AAAA records through the DNS of this host and says if one is an address of this host. It connects to port 443 of this host asking for the domain and reads the certificate that is served, without trusting it, to tell when it expires or that it is for another name.
- The public address is asked from an outside service only if you turned that on. Deviations are listed as notes.
- Admins: --output json gives the fields interfaces, routes, domains, notes, public_lookup, public_service and public_address.

Example:
  qhost network show --output json`,

	"network domain": `domain keeps the list of domains that show checks by hand, besides the domains of the routes.

- It is written to /etc/qhost/network.json. A domain is only looked up and asked for its certificate; nothing about it is changed.

Example:
  sudo qhost network domain add blog.example.org`,

	"network domain add": `add adds a domain to the list that is checked by hand.

- Use it for a domain that is not a route of qhost, for example one a proxy outside qhost serves. The name is lower-cased; an address or a wildcard is refused.
- Without --confirm it shows the sentence and exits with code 2. 'sudo qhost host undo' takes it back. Run it with sudo.

Example:
  sudo qhost network domain add blog.example.org --confirm`,

	"network domain remove": `remove takes a domain off the list that is checked by hand.

- A domain of a route stays checked as long as the route exists. Run it with sudo; without --confirm it shows the sentence and exits with code 2.

Example:
  sudo qhost network domain remove blog.example.org --confirm`,

	"network public": `public turns the lookup of the public address on or off.

- It is off by default: with it on, each read of the network asks an outside service for the address it sees, which tells that service the address of this host. The default service is https://api.ipify.org (plain text, no account); --service chooses another https address.
- With it off, nothing leaves the host and the DNS check compares the records with the addresses of the interfaces only. Behind NAT the public address matters for that.
- Run it with sudo; without --confirm it shows the sentence and exits with code 2.

Example:
  sudo qhost network public on --confirm`,
}
