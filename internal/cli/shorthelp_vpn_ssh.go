package cli

// vpnSSHShortHelp is the short form of the commands under 'vpn ssh'.
var vpnSSHShortHelp = map[string]string{
	"vpn ssh": `SSH stays open to everyone unless you close it. With your own VPN you can let only the VPN reach it.

- close lets only the network of your VPN in on the SSH port and is taken back after a deadline unless a login through the VPN confirms it.
- open lets everyone in again, at any time.
- Nothing changes on a host until you run one of them.

Example:
  sudo qhost vpn ssh close`,

	"vpn ssh close": `close lets only the network of your VPN reach SSH, and takes the rule for everyone away.

- If the VPN stops working afterwards, nobody can log in over the network: only the console of your provider gets you back in.
- It is taken back after 10 minutes (--revert-after sets another time) unless you confirm it: open a new SSH login through the VPN and run 'sudo qhost host confirm <journal-id>' there.
- Needs the hub or a member of your VPN and ufw or firewalld as the firewall; the network comes from /etc/qhost/vpn.json.
- Without --confirm it shows what it does and nothing changes (exit code 2).

Example:
  sudo qhost vpn ssh close --confirm`,

	"vpn ssh open": `open lets everyone reach SSH again.

- It adds the firewall rule for everyone and deletes the rule that only let the VPN in. It has no deadline and needs no confirmation.
- --network names the network of that rule when the VPN is gone.
- Without --confirm it shows what it does and nothing changes (exit code 2).

Example:
  sudo qhost vpn ssh open --confirm`,
}
