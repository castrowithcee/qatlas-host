package cli

// vpnShortHelp is the short form of the commands under 'vpn'.
var vpnShortHelp = map[string]string{
	"vpn": `The VPN connects your own hosts and devices through your own WireGuard network. One host is its hub, your other hosts join it as members.

- hub setup, show and remove make this host the hub, show it with its state, or take it away again. hub export, import and dns move the hub to another host without touching its members and devices.
- members invite, accept, list and remove let hosts in on the hub; join and answer run on the new host.
- devices add and remove give your phone or laptop a configuration for its WireGuard app, on the hub.
- detect shows the VPNs on this host; take-over makes a WireGuard that is there the hub or a member.
- Nothing changes on a host until you set the hub up, join with an invitation or take a WireGuard over.

Example:
  qhost vpn hub show`,

	"vpn hub": `The hub is the host that the members of your WireGuard network connect to, reachable by a DNS name so that a move of the hub does not touch the devices.

- setup installs WireGuard if it is missing, makes the key of the hub, opens the port in the firewall and starts the interface qhost0.
- show reads the state without root. remove takes the hub away.
- export, import and dns move the hub to another host: the members and devices connect again without a change.
- ufw or firewalld must be on as the firewall. qhost sets no DNS record: the name must point to this host.

Example:
  sudo qhost vpn hub setup vpn.example.org`,

	"vpn hub setup": `setup makes this host the hub of your own WireGuard network, reachable as the DNS name you give.

- It installs the recipe wireguard first when WireGuard is missing. Each step shows its sentence and commands; without --confirm nothing changes (exit code 2).
- The network defaults to 10.99.0.0/24 and must not overlap a route of this host. The port defaults to 51820/udp.
- The private key of the hub is made here, kept only in /etc/wireguard/qhost0.conf (root only) and never shown.
- Admins: it turns on IPv4 forwarding in /etc/sysctl.d, adds one ufw route rule inside the network, or the policy qhost-vpn where firewalld leads the firewall, opens the port with the reason WireGuard, starts wg-quick@qhost0 and writes /etc/qhost/vpn.json.
- 'sudo qhost host undo' takes the setup back. Run it with sudo.

Example:
  sudo qhost vpn hub setup vpn.example.org --network 10.99.0.0/24 --port 51820`,

	"vpn hub show": `show says whether this host is the hub and whether it runs.

- It shows the DNS name, network, address of the hub, port and interface, and whether the interface exists and the unit wg-quick@qhost0 is active.
- It needs no sudo for an administrator of the group qhost and shows no key.

Example:
  qhost vpn hub show --output json`,

	"vpn hub remove": `remove takes the hub away from this host.

- It stops the interface, deletes the forwarding rule of the firewall, closes the port and deletes the configuration with the private key and the state file. A rule you removed by hand is skipped, and a port that was open before a takeover stays open.
- Forwarding stays on and WireGuard stays installed. Members can no longer connect, unless the hub was moved first with export and import and the DNS name points to the new host; a new hub makes a new key.
- It cannot be undone. Without --confirm it shows the plan and exits with code 2. Run it with sudo.

Example:
  sudo qhost vpn hub remove`,

	"vpn hub export": `export writes an encrypted moving package of the hub to a new file, on the old hub.

- The package holds the private key of the hub, its DNS name, network, port and every host and device with its internet setting. Only the password you choose opens it (at least 12 characters, asked twice at the terminal, never an argument).
- The file is new, belongs to you and has mode 0600. Nothing changes on this host: the hub keeps running until you remove it.
- Whoever has the file and the password can run your hub: keep them apart and delete the file after the move. An agent cannot run it.
- Admins: the action vpn.hub-export reads the key as root; PBKDF2-HMAC-SHA256 with 600000 iterations, then AES-256-GCM. Without --confirm it shows the plan and exits with code 2. Run it with sudo.

Example:
  sudo qhost vpn hub export ./hub-move.pkg`,

	"vpn hub import": `import makes this host the hub from a moving package, so that no member and no device changes.

- It asks for the password, opens the package, shows what it holds and sets this host up like 'hub setup' does, but with the key and members of the old hub. Without --confirm nothing changes (exit code 2).
- It refuses a host that is a hub or a member already. WireGuard is installed first when it is missing.
- Afterwards it says whether the DNS name points to this host. Point the DNS name here, check it with 'qhost vpn hub dns', then run 'sudo qhost vpn hub remove' on the old hub, which deletes its key.
- 'sudo qhost host undo' takes the import back. An agent cannot run it. Run it with sudo.

Example:
  sudo qhost vpn hub import ./hub-move.pkg`,

	"vpn hub dns": `dns says whether the DNS name of the hub points to this host.

- It compares the addresses of the name with those of this host's interfaces, and with its public address only if you turned that lookup on ('sudo qhost network public on').
- It says: points here, still points elsewhere (with the addresses), or not known (no record, or the lookup failed). It sets no record and needs no sudo.

Example:
  qhost vpn hub dns`,

	"vpn members": `members lets your own hosts into the network of the hub, in three steps.

- On the hub, invite <name> makes a single-use invitation, valid for 24 hours.
- On the new host, 'qhost vpn join <invitation>' makes the key of that host and shows an answer.
- On the hub, accept <answer> lets the host in. list shows members and invitations, remove takes one away.

Example:
  sudo qhost vpn members invite web-1`,

	"vpn members invite": `invite makes a single-use invitation for a new host, valid for 24 hours.

- It gives the host the next free address and records the invitation with the public key of the hub in /etc/qhost/vpn.json.
- The field invitation of the output is the text to paste on the new host. It holds the address, the public key and the DNS name with the port of the hub, no private key.
- 'sudo qhost host undo' takes it back. Run it with sudo.

Example:
  sudo qhost vpn members invite web-1`,

	"vpn members accept": `accept lets a new host in with the answer that 'qhost vpn join' showed there.

- It adds the host as a peer to /etc/wireguard/qhost0.conf and to the running interface with wg set, and records it as a member.
- An answer to an invitation that expired, was used or was removed is refused. The hub must run.
- 'sudo qhost host undo' takes it back. Run it with sudo.

Example:
  sudo qhost vpn members accept qhost-vpn-answer-v1:...`,

	"vpn members list": `list shows the members of the hub and the open invitations.

- For each member, a host or a device: name, address, public key, when it joined and its last contact. The last contact needs sudo; without it the field says needs-root.
- For each invitation: name, address and when it expires. No private key is shown.

Example:
  sudo qhost vpn members list`,

	"vpn members remove": `remove takes a member out of the network, or takes back an open invitation.

- A member is taken off the running interface and out of the configuration and the state file; it no longer reaches the hub or the other members.
- The configuration on the removed host stays there. 'sudo qhost host undo' adds the member again. Run it with sudo.

Example:
  sudo qhost vpn members remove web-1`,

	"vpn devices": `devices lets your own devices, such as a phone or a laptop, into the network of the hub.

- add makes the key of the device and shows its configuration once as a QR code, or takes the public key that the app of the device made.
- remove takes a device out again. 'qhost vpn members list' shows the devices with the kind device.

Example:
  sudo qhost vpn devices add phone-anna`,

	"vpn devices add": `add lets a device into your WireGuard network and shows the configuration for its WireGuard app.

- By default qhost makes the key of the device and shows the configuration once, as a QR code and as text; --file also writes it to a new file that belongs to you. qhost keeps no copy: delete the file once the device has it.
- With --key the app of the device made its key; qhost adds only the public key and shows the configuration without a private key.
- Only the traffic for the network goes through the hub. --internet --dns <ip> sends all traffic through the hub, which then forwards the internet traffic of such devices and translates their addresses (NAT); the device asks the DNS server you name.
- Admins: it adds the peer to /etc/wireguard/qhost0.conf, reloads wg-quick@qhost0 and records the device in /etc/qhost/vpn.json. The first device with --internet adds a ufw route rule from qhost0 to the outside, an iptables MASQUERADE rule and its PostUp and PreDown lines, or with firewalld two rules in the policy qhost-vpn; removing the last one takes them away. 'sudo qhost host undo' takes it back. Run it with sudo.

Example:
  sudo qhost vpn devices add phone-anna --file ./phone-anna.conf`,

	"vpn devices remove": `remove takes a device out of your WireGuard network.

- The device is taken off the running interface and out of the configuration and the state file; it no longer reaches the hub.
- The configuration on the device stays there. 'sudo qhost host undo' adds the device again. Run it with sudo.

Example:
  sudo qhost vpn devices remove phone-anna`,

	"vpn join": `join makes this host a member of the hub with the invitation from the hub.

- It installs the recipe wireguard first when WireGuard is missing. Each step shows its sentence and commands; without --confirm nothing changes (exit code 2).
- The private key of this host is made here, kept only in /etc/wireguard/qhost0.conf (root only) and never leaves this host.
- It starts wg-quick@qhost0 with the hub as its peer and shows the answer to paste on the hub. An expired invitation is refused.
- 'sudo qhost host undo' takes the join back. Run it with sudo.

Example:
  sudo qhost vpn join qhost-vpn-invitation-v1:...`,

	"vpn answer": `answer shows the answer of this host to its invitation again, to paste on the hub.

- It also shows the hub, the address and the public key of this host. It needs no sudo and shows no private key.

Example:
  qhost vpn answer`,

	"vpn detect": `detect shows the VPNs on this host, whoever set them up.

- Each WireGuard interface and each configuration in /etc/wireguard with its role (hub, member or other), address, port, public key and peers with their allowed addresses, endpoint and last contact.
- Whether qhost can take it over, with the command, or why not. NetBird, Tailscale and Headscale are shown when they are there.
- It changes nothing and never shows a private key. The configurations and peers need sudo; without it you see the interfaces and their addresses.

Example:
  sudo qhost vpn detect`,

	"vpn take-over": `take-over makes a WireGuard that is there the hub of your own network or a member of its hub.

- It fits when it is a hub on the first address of a private IPv4 network with peers of single addresses, or a member with the hub at a DNS name as its only peer. 'qhost vpn detect' says whether it does.
- A hub needs --dns-name. Key, address, port and peers stay; the configuration moves to /etc/wireguard/qhost0.conf and wg-quick@qhost0 starts, so the VPN is down for a moment.
- A hub gets forwarding, the firewall rule and the open port like setup, and its peers become members. A port that is open already stays as it is, also when the hub is removed.
- Peers that the running interface has but its file does not hold are refused: save them first with wg-quick save <interface>.
- Without --confirm it shows the plan and exits with code 2. 'sudo qhost host undo' puts the old name and unit back. Run it with sudo.

Example:
  sudo qhost vpn take-over wg0 --dns-name vpn.example.org`,
}
