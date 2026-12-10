#!/bin/sh
# Section vpn: the hub of the own WireGuard network. On a host without a hub qhost vpn hub show says so without sudo,
# and sudo qhost vpn hub setup without --confirm changes nothing. With ufw turned on, setup with --confirm installs the
# recipe wireguard first, with the real package wireguard-tools of the local package source (see base.Dockerfile), and
# makes this host the hub: wg-quick@qhost0 runs and is enabled, the interface qhost0 has the first address of the
# network and listens on the port, ufw opens the port with the reason WireGuard as its comment and keeps the one
# forwarding rule inside the network with its comment, forwarding of IPv4 is on through the file in /etc/sysctl.d, and
# qhost vpn hub show reads the hub as running without sudo. The private key stands only in /etc/wireguard/qhost0.conf
# (root, 0600): not in /etc/qhost/vpn.json (root:qhost, 0640), the outputs, the journal or the logs of qhost. sudo qhost
# vpn hub remove takes all of it back but the forwarding, and removing the recipe leaves the packages as they were.
# The interface needs the WireGuard module of the kernel of the machine; the privileged host container makes the
# interface, and the kernel loads the module on the first use. There is no second host: members are not part of the hub.
# Debian only: the recipe wireguard is apt only.
# Needs install: the host service, the release, the journal of the host changes and /etc/qhost-deploy of the deploy
# service, where the firewall actions keep the list of open ports. ufw is turned on here and put back off at the end
# when it was off. It uses the helpers of the section software.
# Sourced by run.sh; defines only functions and constants.

vpn_conf=/etc/wireguard/qhost0.conf
vpn_unit=wg-quick@qhost0
vpn_ports=/etc/qhost-deploy/firewall-ports.json

# vpn_show prints what qhost vpn hub show reads without sudo, as JSON.
vpn_show() {
	out=$(as_admin 'qhost --output json vpn hub show 2>&1') || fail "qhost vpn hub show failed: $out"
	printf '%s' "$out"
}

# vpn_diagnose prints what tells why the interface did not come up: the log of the unit and the module of the kernel.
vpn_diagnose() {
	docker exec "$host" sh -c "journalctl -u $vpn_unit -n 20 --no-pager -o cat
		grep -w '^wireguard' /proc/modules || echo 'the kernel has no wireguard module loaded'" 2>&1
}

# scenario_vpn_hub runs the section; see its head.
scenario_vpn_hub() {
	step 'on a host without a hub show says so, and setup without --confirm changes nothing'
	[ -z "$(package_version wireguard-tools)" ] || fail 'wireguard-tools is installed before the section, so the recipe would not run'
	vpn_show | jq -e '.hub == false' >/dev/null || fail "qhost vpn hub show names a hub on a fresh host: $(vpn_show)"
	packages_provide_updates || fail 'cannot refresh the local package source'
	if out=$(as_admin 'sudo qhost vpn hub setup vpn.example.org 2>&1'); then
		fail "vpn hub setup without --confirm succeeded: $out"
	else
		rc=$?
		[ "$rc" -eq 2 ] || fail "vpn hub setup without --confirm ended with the code $rc, want 2: $out"
	fi
	[ -z "$(package_version wireguard-tools)" ] || fail 'vpn hub setup without --confirm installed wireguard-tools'
	docker exec "$host" test ! -e "$vpn_conf" || fail "vpn hub setup without --confirm wrote $vpn_conf"

	step 'with ufw on, sudo qhost vpn hub setup installs wireguard-tools and makes this host the hub'
	vpn_ufw_was=$(docker exec "$host" sh -c 'ufw status | head -n 1')
	vpn_ports_was=no
	docker exec "$host" test -e "$vpn_ports" && vpn_ports_was=yes
	docker exec "$host" ufw --force enable >/dev/null || fail 'ufw could not be turned on on the simulated host'
	setup_out=$(as_admin 'sudo qhost --output json vpn hub setup vpn.example.org --network 10.99.0.0/24 --port 51820 --confirm 2>&1') ||
		fail "vpn hub setup failed: $setup_out
$(vpn_diagnose)"
	[ -n "$(package_version wireguard-tools)" ] || fail 'wireguard-tools is not installed after vpn hub setup'
	[ "$(software_status wireguard)" = installed ] || fail "software list shows $(software_status wireguard) for wireguard after the setup, want installed"

	step 'wg-quick@qhost0 runs, and the interface has the address of the hub and listens on the port'
	[ "$(docker exec "$host" systemctl is-active "$vpn_unit")" = active ] || fail "$vpn_unit is not active: $(vpn_diagnose)"
	[ "$(docker exec "$host" systemctl is-enabled "$vpn_unit")" = enabled ] || fail "$vpn_unit is not enabled at boot"
	out=$(docker exec "$host" ip -4 -o addr show dev qhost0 2>&1) || fail "the interface qhost0 does not exist: $out"
	printf '%s' "$out" | grep -qF 'inet 10.99.0.1/24' || fail "qhost0 lacks the address 10.99.0.1/24: $out"
	[ "$(docker exec "$host" wg show qhost0 listen-port)" = 51820 ] || fail "qhost0 does not listen on 51820: $(docker exec "$host" wg show qhost0 2>&1)"

	step 'ufw opens 51820/udp with the reason WireGuard and keeps the forwarding rule inside the network'
	status=$(docker exec "$host" ufw status 2>&1)
	printf '%s\n' "$status" | grep -F '51820/udp' | grep -qF '# WireGuard' || fail "ufw status does not show 51820/udp with the reason WireGuard: $status"
	printf '%s\n' "$status" | grep -F 'ALLOW FWD' | grep -F '10.99.0.0/24 on qhost0' | grep -qF '# WireGuard VPN forwarding' ||
		fail "ufw status does not show the forwarding rule inside 10.99.0.0/24 on qhost0: $status"
	docker exec "$host" grep -qF 'route:allow any any 10.99.0.0/24 any 10.99.0.0/24 in_qhost0!out_qhost0' /etc/ufw/user.rules ||
		fail "user.rules lacks the forwarding rule: $(docker exec "$host" grep tuple /etc/ufw/user.rules)"
	docker exec "$host" cat "$vpn_ports" | jq -e '[.ports[] | select(.port == 51820 and .protocol == "udp" and .reason == "WireGuard")] | length == 1' >/dev/null ||
		fail "the list of open ports does not hold 51820/udp with the reason WireGuard: $(docker exec "$host" cat "$vpn_ports" 2>&1)"
	docker exec "$host" grep -qx 'net.ipv4.ip_forward = 1' /etc/sysctl.d/90-qhost-vpn.conf || fail 'the file in /etc/sysctl.d does not turn on forwarding'
	[ "$(docker exec "$host" cat /proc/sys/net/ipv4/ip_forward)" = 1 ] || fail 'forwarding of IPv4 is off after the setup'

	step 'qhost vpn hub show reads the hub as running without sudo'
	show=$(vpn_show)
	printf '%s' "$show" | jq -e '.hub == true and .running == true and .dns_name == "vpn.example.org" and .network == "10.99.0.0/24" and
		.port == 51820 and .interface == "qhost0"' >/dev/null || fail "qhost vpn hub show does not read the running hub: $show"

	step 'the private key stands only in its configuration file'
	[ "$(docker exec "$host" stat -c '%U:%G %a' "$vpn_conf")" = 'root:root 600' ] ||
		fail "$vpn_conf is $(docker exec "$host" stat -c '%U:%G %a' "$vpn_conf"), want root:root 600"
	[ "$(docker exec "$host" stat -c '%U:%G %a' /etc/qhost/vpn.json)" = 'root:qhost 640' ] ||
		fail "/etc/qhost/vpn.json is $(docker exec "$host" stat -c '%U:%G %a' /etc/qhost/vpn.json), want root:qhost 640"
	vpn_key=$(docker exec "$host" sed -n 's/^PrivateKey = //p' "$vpn_conf")
	[ -n "$vpn_key" ] || fail "$vpn_conf holds no private key"
	# The failures never print the key.
	if docker exec "$host" grep -qF -e "$vpn_key" /etc/qhost/vpn.json; then fail '/etc/qhost/vpn.json holds the private key'; fi
	if printf '%s\n%s' "$setup_out" "$show" | grep -qF -e "$vpn_key"; then fail 'an output of qhost shows the private key'; fi
	if docker exec "$host" sh -c 'grep -rqF -e "$1" /var/lib/qhost-host /var/lib/qhost /var/log/qhost 2>/dev/null' sh "$vpn_key"; then
		fail 'the journal or a log of qhost holds the private key'
	fi

	step 'sudo qhost vpn hub remove takes the hub back, and the recipe is removed'
	out=$(as_admin 'sudo qhost --output json vpn hub remove --confirm 2>&1') || fail "vpn hub remove failed: $out"
	if docker exec "$host" ip link show qhost0 >/dev/null 2>&1; then fail 'the interface qhost0 is still there after the removal'; fi
	[ "$(docker exec "$host" systemctl is-active "$vpn_unit")" != active ] || fail "$vpn_unit still runs after the removal"
	[ "$(docker exec "$host" systemctl is-enabled "$vpn_unit" 2>/dev/null)" != enabled ] || fail "$vpn_unit is still enabled after the removal"
	for f in "$vpn_conf" /etc/sysctl.d/90-qhost-vpn.conf /etc/qhost/vpn.json; do
		docker exec "$host" test ! -e "$f" || fail "$f is still there after the removal"
	done
	status=$(docker exec "$host" ufw status 2>&1)
	if printf '%s' "$status" | grep -qE '51820/udp|WireGuard'; then fail "ufw still holds a rule of the hub after the removal: $status"; fi
	if docker exec "$host" grep -qF 'in_qhost0!out_qhost0' /etc/ufw/user.rules; then fail 'user.rules still holds the forwarding rule after the removal'; fi
	docker exec "$host" cat "$vpn_ports" | jq -e '[.ports[] | select(.port == 51820)] | length == 0' >/dev/null ||
		fail "the list of open ports still holds 51820 after the removal: $(docker exec "$host" cat "$vpn_ports" 2>&1)"
	vpn_show | jq -e '.hub == false' >/dev/null || fail "qhost vpn hub show still names a hub after the removal: $(vpn_show)"
	software_apply remove wireguard >/dev/null
	[ -z "$(package_version wireguard-tools)" ] || fail 'wireguard-tools is still installed after software remove wireguard'

	if [ "$vpn_ufw_was" = 'Status: inactive' ]; then
		docker exec "$host" ufw --force disable >/dev/null || fail 'cannot turn ufw off again'
	fi
	[ "$vpn_ports_was" = yes ] || docker exec "$host" rm -f "$vpn_ports"
	docker exec "$host" rm -f /etc/qhost/recipes.json
	packages_reset_updates || fail 'cannot reset the package source'
	log 'scenario: the hub of WireGuard ran on qhost0 with its port open for the reason WireGuard, kept its key in its file and was removed again'
}
