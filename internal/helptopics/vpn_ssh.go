package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(87, helptopics.Topic{Name: "vpn-ssh", Short: "Close SSH to the outside so that only your VPN reaches it, with a deadline, and open it again", Text: vpnSSHShort, Full: vpnSSHTopic})
}

const vpnSSHShort = `SSH is open to everyone by default and stays so. With your own VPN you can close it to the outside, so that only the VPN reaches it. This is never required.

- sudo qhost vpn ssh close lets only the network of your VPN in on the SSH port in ufw or firewalld and takes the rule for everyone away. Nothing changes on a host until you run it.
- If the VPN stops working afterwards, nobody can log in over the network any more. Only the console of your provider, such as the web console of the hosting company, gets you back in.
- The change is taken back after 10 minutes unless you confirm it. To confirm, open a new SSH login through the VPN and run sudo qhost host confirm <journal-id> there. A login from outside the VPN cannot confirm.
- sudo qhost vpn ssh open lets everyone in again, at any time, without a deadline.

Example:
- sudo qhost vpn ssh close
- sudo qhost host confirm <journal-id>

The complete text is in the manual: man qhost.`

const vpnSSHTopic = `Closing SSH to the outside is allowed and never required. SSH stays open to everyone on every host until an admin closes it, also on hosts that are the hub or a member of your VPN.

qhost vpn ssh close [--revert-after <time>] is the action ssh.close-external of qhost host apply. It works only on a host that is the hub or a member of your own WireGuard network (qhost help vpn-hub), while the VPN interface qhost0 exists, and only where ufw or firewalld leads the firewall: with another firewall qhost refuses and changes nothing. The network comes from /etc/qhost/vpn.json; it is never taken from the command line. The port is the one sshd reports with sshd -T, and qhost refuses when SSH listens on more than one port.

What it does as root with ufw: it adds one ufw rule that lets the network of the VPN in on the SSH port, with the comment "SSH from the VPN only", and then deletes the ufw rule that lets everyone in on that port. The rule for the VPN comes first, so there is always a rule that lets a login in. It then writes the list of open ports in /etc/qhost-deploy/firewall-ports.json again, without the SSH port. Logins that are open stay open. A firewall of your provider, for example in its web panel, is outside the host and stays as it is.

With firewalld, qhost changes the default zone, whose rules hold for qhost0, in the running firewall and in the permanent configuration: it adds a rich rule that lets the network of the VPN in on the SSH port and then removes the SSH port, also out of a range, and the service ssh. firewalld has no comment per rule, so the reason "SSH from the VPN only" is saved in /etc/qhost/port-reasons.json. qhost refuses, and names the place, when SSH can also come in another way: another rich rule or service, a zone with an interface or source of its own, a policy into the host or a direct rule. The zone docker of Docker does not count.

The deadline: the change is taken back after 10 minutes, or after the time --revert-after sets (1 minute to 24 hours), unless you confirm it. Taking it back puts the rule for everyone and its reason back and deletes the rule for the VPN. To confirm, open a new SSH login through the VPN, which began after the change, and run sudo qhost host confirm <journal-id> there; the journal id is in the output of the close and in sudo qhost host journal. qhost looks at the address the login came from, and a login from outside the network of the VPN is refused. This shows that you can still log in once SSH is closed to the outside.

What can go wrong: if the VPN stops working after you confirmed, for example because the hub is down, the interface is stopped or its keys are gone, nobody can log in over the network, and only the console of your provider gets you back in. Keep access to that console before you close SSH. While SSH is open only through the VPN, qhost refuses to remove the hub and to take back the setup, joining or takeover of the VPN, and says so: run qhost vpn ssh open first, then try again. Removing a member or a device is allowed and cuts off every host that reaches SSH only through the VPN, which the confirmation says. When the VPN is already gone, name its network: qhost vpn ssh open --network <cidr>.

qhost vpn ssh open [--network <cidr>] is the action ssh.open-external. It adds the rule that lets everyone in on the SSH port (with firewalld the port in the default zone), with the reason SSH server, and then deletes the rule "SSH from the VPN only" for the network. It works at any time, has no deadline and needs no confirmation. It deletes only a rule that qhost made with that reason. The network is that of your VPN; --network names it when the VPN is gone.

'sudo qhost host undo' takes either action back. An agent may propose ssh.open-external, which a person then applies. ssh.close-external is decided by a person alone.`
