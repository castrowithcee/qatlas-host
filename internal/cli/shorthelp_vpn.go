package cli

// vpnShortHelp is the short form of the commands under 'vpn'.
var vpnShortHelp = map[string]string{
	"vpn": `The VPN connects your own hosts and devices through your own WireGuard network. Today this host can be its hub.

- hub setup, show and remove make this host the hub, show it with its state, or take it away again.
- Nothing changes on a host until you set the hub up.

Example:
  qhost vpn hub show`,

	"vpn hub": `The hub is the host that the members of your WireGuard network connect to, reachable by a DNS name so that a move of the hub does not touch the devices.

- setup installs WireGuard if it is missing, makes the key of the hub, opens the port in ufw and starts the interface qhost0.
- show reads the state without root. remove takes the hub away.
- Only ufw is supported as the firewall. qhost sets no DNS record: the name must point to this host.

Example:
  sudo qhost vpn hub setup vpn.example.org`,

	"vpn hub setup": `setup makes this host the hub of your own WireGuard network, reachable as the DNS name you give.

- It installs the recipe wireguard first when WireGuard is missing. Each step shows its sentence and commands; without --confirm nothing changes (exit code 2).
- The network defaults to 10.99.0.0/24 and must not overlap a route of this host. The port defaults to 51820/udp.
- The private key of the hub is made here, kept only in /etc/wireguard/qhost0.conf (root only) and never shown.
- Admins: it turns on IPv4 forwarding in /etc/sysctl.d, adds one ufw route rule inside the network, opens the port with the reason WireGuard, starts wg-quick@qhost0 and writes /etc/qhost/vpn.json.
- 'sudo qhost host undo' takes the setup back. Run it with sudo.

Example:
  sudo qhost vpn hub setup vpn.example.org --network 10.99.0.0/24 --port 51820`,

	"vpn hub show": `show says whether this host is the hub and whether it runs.

- It shows the DNS name, network, address of the hub, port and interface, and whether the interface exists and the unit wg-quick@qhost0 is active.
- It needs no sudo for an administrator of the group qhost and shows no key.

Example:
  qhost vpn hub show --output json`,

	"vpn hub remove": `remove takes the hub away from this host.

- It stops the interface, deletes the ufw forwarding rule, closes the port and deletes the configuration with the private key and the state file. A rule you removed by hand is skipped.
- Forwarding stays on and WireGuard stays installed. Members can no longer connect; a new hub makes a new key.
- It cannot be undone. Without --confirm it shows the plan and exits with code 2. Run it with sudo.

Example:
  sudo qhost vpn hub remove`,
}
