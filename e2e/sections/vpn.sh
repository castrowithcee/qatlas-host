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
# interface, and the kernel loads the module on the first use.
# While the hub runs, a second host of the same image joins it as a member: sudo qhost vpn members invite on the hub
# makes the invitation, sudo qhost vpn join on the second host installs the recipe wireguard and brings up its own
# interface with the address of the invitation and the hub as its only peer, and sudo qhost vpn members accept on the
# hub takes its answer. Both hosts then ping each other over the VPN, the list of the members shows the second host
# (its last contact only with sudo), the answer a second time is refused, and sudo qhost vpn members remove on the hub
# cuts the host off. The second host finds the DNS name of the hub through an entry in its /etc/hosts. The private
# keys stay each on its own host: in no output, state, journal or log of either host, and the hub holds no key of the
# second host. The second host runs only for this section.
# Before the hub, scenario_vpn_takeover sets WireGuard up by hand, as a hub on wg0 with one peer, and qhost vpn detect
# shows it: without sudo the interface with a note that the rest needs root, with sudo the role hub, the peer and that it
# can be taken over, and nowhere a private key. A configuration with PostUp and one with no ListenPort and two endpoints
# stay shown with their reason, and take-over refuses them. A unit file of headscale that does not run shows as
# Headscale. take-over of wg0 with --dns-name but without --confirm changes nothing; with --confirm qhost0 has the key
# and port of wg0, wg0 is gone and off, the hub and the peer as a member are shown, and sudo qhost host undo brings
# wg0 back and takes qhost0 away. Then the hand-made setup and the package are removed, so the hub starts on a fresh host.
# While the hub runs, devices of the admin join it too, each simulated by a container with wireguard-tools of the local
# package source and without qhost: sudo qhost --output json vpn devices add on the hub makes the key pair of the first
# device and prints its configuration in the field config, with --file also into a new file of the admin (0600), which a
# second use of the same path refuses; the device brings up an interface with it (wg-quick up, the DNS name of the hub
# through its /etc/hosts) and pings the hub. The hub keeps its private key nowhere: not in a file, the state, the journal
# or a log. A second device makes its key pair itself (wg genkey, wg pubkey), the hub gets only the public key with --key
# and prints a configuration without a private key, which the device completes. A third device with --internet --dns only
# needs the rules: ufw status shows the route rule with its comment and iptables the MASQUERADE rule for the network, and
# both are gone with the last such device. The list shows all as devices, and removing a device cuts it off. The devices
# run only for this section.
# While the hub runs, one device as a login of the admin proves closing SSH to the outside: the device logs in over the
# test network and over the VPN, and sudo qhost vpn ssh close --revert-after 1m --confirm leaves ufw one rule for the port
# of SSH, from the network of the VPN with the comment SSH from the VPN only, and none for everyone; qhost host ssh says
# vpn, and a login over the test network is refused. Unconfirmed, the change is taken back at its deadline (rule for
# everyone back, qhost host ssh says everyone). Closed again, a new SSH login over the VPN confirms it with sudo qhost host
# confirm, the change stays after its deadline and SSH stays reachable over the VPN only. sudo qhost vpn ssh open puts
# the rule for everyone back and deletes the one of the VPN. The driver reaches the host with docker exec, so the closing
# cuts off nothing of it; the rule for everyone and the key of the device are put back as found.
# Last, while the hub runs, it moves to a new host: a device C joins hub A, sudo qhost vpn hub export on A writes the
# moving package as a new file of the admin (0600) without the key in plain (the password comes through --stdin from a
# file, and script gives the call the terminal that --stdin needs), and a third host B of the same image refuses a wrong
# password without a change and, with the right one, sudo qhost vpn hub import makes it the hub: wg-quick@qhost0 runs, ufw
# opens the port for WireGuard, the configuration (root, 0600) holds the key of A, the device is a peer, and the key stands
# nowhere else. The DNS name still points to A, so qhost vpn hub dns on B says elsewhere; after the entry in /etc/hosts of B
# names B it says here. C names B in its /etc/hosts too. wg-quick resolves the endpoint only when its interface comes up, so
# C restarts the interface (wg-quick down and up) to resolve again, as an app would at its next connect; its configuration
# file stays as it was, and B shows a handshake with C. Then sudo qhost vpn hub remove takes A out of service, its key is
# gone, and C still reaches the hub. B and C run only for this section.
# Debian only: the recipe wireguard is apt only.
# Needs install: the host service, the release, the journal of the host changes and /etc/qhost-deploy of the deploy
# service, where the firewall actions keep the list of open ports, and the release the second host installs. ufw is
# turned on here and put back off at the end when it was off. It uses the helpers of the section software.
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

# vpn_run runs sudo qhost --output json $2... --confirm on the container $1 and prints its standard output. Standard
# output and error of every call are also kept in $work/vpn-seen, which the section searches for private keys; the
# standard error of the last call stays in $work/vpn.err.
vpn_run() {
	vr_host=$1
	shift
	docker exec -u "$admin" "$vr_host" sudo qhost --output json "$@" --confirm >"$work/vpn.out" 2>"$work/vpn.err"
	vr_rc=$?
	cat "$work/vpn.out" "$work/vpn.err" >>"$work/vpn-seen"
	cat "$work/vpn.out"
	return $vr_rc
}

# vpn_ping succeeds when the container $1 reaches the address $2 over the VPN.
vpn_ping() {
	docker exec "$1" ping -c 2 -W 2 "$2" >/dev/null 2>&1
}

# vpn_member prints the row of the member $1 in the list of the hub, as JSON; $2 is the prefix of the command.
vpn_member() {
	docker exec -u "$admin" "$host" sh -c "$2 qhost --output json vpn members list" | jq -c --arg n "$1" '.[] | select(.name == $n)'
}

# vpn_key_leak succeeds when the key $2 stands in the state, the journal of the host changes, the logs or the system
# journal of the container $1, or in what the calls of vpn_run printed.
vpn_key_leak() {
	grep -qF -e "$2" "$work/vpn-seen" && return 0
	docker exec "$1" sh -c 'grep -rqF -e "$1" /etc/qhost /var/lib/qhost-host /var/lib/qhost /var/log/qhost 2>/dev/null ||
		journalctl --no-pager -o cat 2>/dev/null | grep -qF -e "$1"' sh "$2"
}

# vpn_addr sets vpn_ip to the address of the container $1 on the test network.
vpn_addr() {
	vpn_ip=$(docker inspect -f "{{(index .NetworkSettings.Networks \"$net\").IPAddress}}" "$1") && [ -n "$vpn_ip" ] || fail "cannot read the address of $1 on the test network"
}

# vpn_host_start starts the container $1 as a second host of the same image (hostname $2), installs qhost on it and lets it
# find the DNS name $3 of the hub through /etc/hosts as the address of the hub. It has no wireguard-tools yet.
vpn_host_start() {
	docker run -d --name "$1" --label "$label" --hostname "$2" --network "$net" \
		--privileged --cgroupns=private --tmpfs /run --tmpfs /run/lock $(host_limits) "$(host_image)" >/dev/null || fail "cannot start the host $1"
	wait_for "the host $1 to boot" 90 docker exec "$1" sh -c 'systemctl is-system-running | grep -qE "^(running|degraded)$"'
	docker exec "$1" systemctl stop docker.socket docker containerd >/dev/null 2>&1 || true
	docker cp "$work/ctx/certs/ca.crt" "$1:$ca_dir/$prefix-ca.crt" && docker exec "$1" $ca_update >/dev/null || fail "cannot trust the test CA on the host $1"
	docker exec -u "$admin" "$1" sh -ec 'curl -fsSL -o /tmp/install.sh https://github.com/castrowithcee/qatlas-host/releases/latest/download/install.sh &&
		sudo sh /tmp/install.sh && rm -f /tmp/install.sh' >/dev/null 2>&1 || fail "the installer failed on the host $1"
	wait_for "the host service of $1 to serve" 30 docker exec "$1" sh -c 'qhost --output json status | grep -q "\"host_service\": *\"running\""'
	vpn_addr "$host"
	docker exec "$1" sh -c "echo '$vpn_ip $3' >>/etc/hosts" || fail "cannot name the hub on the host $1"
	(host=$1; [ -z "$(package_version wireguard-tools)" ]) || fail "wireguard-tools is installed on the host $1 before the section"
	(host=$1; packages_provide_updates) || fail "cannot refresh the local package source of the host $1"
}

# vpn_members runs the steps of the second host while the hub runs; see the head.
vpn_members() {
	vm=$prefix-vpn-member vm_name=e2e-member vm_dns=vpn.example.org
	(umask 077 && : >"$work/vpn-seen")

	step 'a second host of the same image starts and finds the DNS name of the hub through its /etc/hosts'
	vpn_host_start "$vm" qhost-e2e-member "$vm_dns"

	step 'sudo qhost vpn members invite on the hub makes a single-use invitation without a private key, and the list shows it'
	out=$(vpn_run "$host" vpn members invite "$vm_name") || fail "vpn members invite failed: $out $(cat "$work/vpn.err")"
	invitation=$(printf '%s' "$out" | jq -r '.invitation // empty')
	member_ip=$(printf '%s' "$out" | jq -r '.address // empty')
	case $invitation in qhost-vpn-invitation-v1:*) ;; *) fail "the invitation has an unexpected form: $out" ;; esac
	[ "$member_ip" = 10.99.0.2 ] || fail "the invitation gives the address '$member_ip', want 10.99.0.2"
	printf '%s' "$invitation" | grep -qF "$vm_dns" || fail 'the invitation does not name the DNS name of the hub'
	vpn_member "$vm_name" '' | jq -e '.kind == "invitation" and .address == "10.99.0.2"' >/dev/null || fail "the list does not show the open invitation: $(vpn_member "$vm_name" '')"

	step 'sudo qhost vpn join on the second host installs the recipe wireguard, brings up qhost0 and shows an answer'
	out=$(vpn_run "$vm" vpn join "$invitation") || fail "vpn join failed: $out $(cat "$work/vpn.err")"
	answer=$(printf '%s' "$out" | jq -r '.answer // empty')
	case $answer in qhost-vpn-answer-v1:*) ;; *) fail "the answer has an unexpected form: $out" ;; esac
	(host=$vm; [ -n "$(package_version wireguard-tools)" ]) || fail 'wireguard-tools is not installed on the second host after the join'
	[ "$(docker exec "$vm" systemctl is-active "$vpn_unit")" = active ] || fail "$vpn_unit does not run on the second host: $(docker exec "$vm" journalctl -u $vpn_unit -n 20 --no-pager -o cat 2>&1)"
	[ "$(docker exec "$vm" systemctl is-enabled "$vpn_unit")" = enabled ] || fail "$vpn_unit is not enabled on the second host"
	docker exec "$vm" ip -4 -o addr show dev qhost0 2>&1 | grep -qF "inet $member_ip/24" || fail "qhost0 of the second host lacks the address $member_ip/24"
	[ "$(docker exec "$vm" stat -c '%U:%G %a' "$vpn_conf")" = 'root:root 600' ] || fail "$vpn_conf of the second host is not root:root 600"
	member_key=$(docker exec "$vm" sed -n 's/^PrivateKey = //p' "$vpn_conf")
	[ -n "$member_key" ] && [ "$member_key" != "$vpn_key" ] || fail 'the second host has no private key of its own'
	docker exec -u "$admin" "$vm" qhost --output json vpn answer | jq -e --arg a "$answer" '.answer == $a' >/dev/null || fail 'qhost vpn answer does not show the answer of the join again'

	step 'before the answer the hosts do not reach each other; sudo qhost vpn members accept makes the second host a member'
	if vpn_ping "$vm" 10.99.0.1; then fail 'the second host reaches the hub before the hub took its answer'; fi
	out=$(vpn_run "$host" vpn members accept "$answer") || fail "vpn members accept failed: $out $(cat "$work/vpn.err")"
	vpn_member "$vm_name" '' | jq -e '.kind == "member" and .address == "10.99.0.2"' >/dev/null || fail "the list does not show the member: $(vpn_member "$vm_name" '')"

	step 'both hosts ping each other over the VPN'
	wait_for 'the second host to reach the hub' 30 vpn_ping "$vm" 10.99.0.1
	wait_for 'the hub to reach the second host' 30 vpn_ping "$host" "$member_ip"

	step 'the list shows the last contact only with sudo'
	vpn_member "$vm_name" '' | jq -e '.last_contact == "needs-root"' >/dev/null || fail "the list without sudo does not say needs-root: $(vpn_member "$vm_name" '')"
	vpn_member "$vm_name" sudo | jq -e '.last_contact | test("^[0-9]{4}-[0-9]{2}-[0-9]{2}T")' >/dev/null || fail "the list with sudo shows no last contact: $(vpn_member "$vm_name" sudo)"

	step 'the answer a second time is refused and adds no member'
	if out=$(vpn_run "$host" vpn members accept "$answer"); then fail "the second use of the answer succeeded: $out"; fi
	[ "$(docker exec -u "$admin" "$host" qhost --output json vpn members list | jq '[.[] | select(.kind == "member")] | length')" = 1 ] ||
		fail 'the list holds more than one member after the second use of the answer'

	step 'the private keys stay on their hosts'
	if vpn_key_leak "$host" "$member_key"; then fail 'the private key of the second host stands in an output, state, journal or log of the hub'; fi
	if vpn_key_leak "$vm" "$member_key"; then fail 'the private key of the second host stands in an output, state, journal or log of the second host'; fi
	if vpn_key_leak "$vm" "$vpn_key"; then fail 'the private key of the hub stands in a state, journal or log of the second host'; fi
	if docker exec "$host" grep -qF -e "$member_key" "$vpn_conf"; then fail 'the configuration of the hub holds the private key of the second host'; fi

	step 'sudo qhost vpn members remove on the hub cuts the second host off'
	out=$(vpn_run "$host" vpn members remove "$vm_name") || fail "vpn members remove failed: $out $(cat "$work/vpn.err")"
	[ -z "$(vpn_member "$vm_name" '')" ] || fail 'the list still shows the member after the removal'
	if docker exec "$host" grep -qF "AllowedIPs = $member_ip/32" "$vpn_conf"; then fail "the configuration of the hub still holds the peer $member_ip"; fi
	if vpn_ping "$vm" 10.99.0.1; then fail 'the second host still reaches the hub after the removal'; fi
	if vpn_ping "$host" "$member_ip"; then fail 'the hub still reaches the second host after the removal'; fi

	docker rm -f -v "$vm" >/dev/null || fail 'cannot remove the second host'
	rm -f "$work/vpn-seen" "$work/vpn.out" "$work/vpn.err"
}

# vpn_detect prints qhost --output json vpn detect run with the prefix $1 ('' or sudo); the output is kept for the search
# for private keys.
vpn_detect() {
	docker exec -u "$admin" "$host" sh -c "$1 qhost --output json vpn detect" >"$work/vpn.out" 2>>"$work/vpn-seen" ||
		fail "qhost vpn detect failed: $(cat "$work/vpn.out")"
	cat "$work/vpn.out" >>"$work/vpn-seen"
	cat "$work/vpn.out"
}

# vpn_wg prints the entry of the interface $2 in the JSON $1 of vpn detect.
vpn_wg() {
	printf '%s' "$1" | jq -c --arg n "$2" '.wireguard[] | select(.name == $n)'
}

# vpn_conf_write writes standard input to the file $1 on the host, root only.
vpn_conf_write() {
	docker exec -i "$host" sh -c 'umask 077 && cat >"$1"' sh "$1"
}

# vpn_by_hand sets WireGuard up by hand: the hub wg0 with one peer, and two configurations that do not fit the model of
# qhost. It sets tk_key, tk_pub (the public key of wg0), tk_peer and tk_keys (every private key).
vpn_by_hand() {
	docker exec "$host" mkdir -p /etc/wireguard
	tk_key=$(docker exec "$host" wg genkey) tk_peer=$(docker exec "$host" sh -c 'wg genkey | wg pubkey')
	tk_key1=$(docker exec "$host" wg genkey) tk_key2=$(docker exec "$host" wg genkey)
	tk_other=$(docker exec "$host" sh -c 'wg genkey | wg pubkey')
	tk_keys="$tk_key $tk_key1 $tk_key2"
	printf '[Interface]\nAddress = 10.77.0.1/24\nListenPort = 51830\nPrivateKey = %s\n\n[Peer]\nPublicKey = %s\nAllowedIPs = 10.77.0.2/32\n' \
		"$tk_key" "$tk_peer" | vpn_conf_write /etc/wireguard/wg0.conf || fail 'cannot write wg0.conf'
	printf '[Interface]\nAddress = 10.78.0.1/24\nListenPort = 51831\nPrivateKey = %s\nPostUp = true\n' "$tk_key1" |
		vpn_conf_write /etc/wireguard/wg1.conf || fail 'cannot write wg1.conf'
	printf '[Interface]\nAddress = 10.79.0.2/24\nPrivateKey = %s\n\n[Peer]\nPublicKey = %s\nAllowedIPs = 10.79.0.0/24\nEndpoint = a.example.org:51820\n\n[Peer]\nPublicKey = %s\nAllowedIPs = 10.80.0.0/24\nEndpoint = b.example.org:51820\n' \
		"$tk_key2" "$tk_peer" "$tk_other" | vpn_conf_write /etc/wireguard/wg2.conf || fail 'cannot write wg2.conf'
	docker exec "$host" systemctl enable --now "$tk_unit" >/dev/null 2>&1 || fail "$tk_unit does not start: $(docker exec "$host" journalctl -u "$tk_unit" -n 20 --no-pager -o cat 2>&1)"
	tk_pub=$(docker exec "$host" wg show wg0 public-key) && [ -n "$tk_pub" ] || fail 'wg0 has no public key'
}

# vpn_taken_over checks the host after the takeover of wg0 as the hub.
vpn_taken_over() {
	[ "$(docker exec "$host" systemctl is-active "$vpn_unit")" = active ] || fail "$vpn_unit does not run after the takeover: $(vpn_diagnose)"
	[ "$(docker exec "$host" systemctl is-enabled "$vpn_unit")" = enabled ] || fail "$vpn_unit is not enabled after the takeover"
	[ "$(docker exec "$host" systemctl is-active "$tk_unit")" != active ] || fail "$tk_unit still runs after the takeover"
	[ "$(docker exec "$host" systemctl is-enabled "$tk_unit" 2>/dev/null)" != enabled ] || fail "$tk_unit is still enabled after the takeover"
	if docker exec "$host" ip link show wg0 >/dev/null 2>&1; then fail 'the interface wg0 is still there after the takeover'; fi
	docker exec "$host" test ! -e /etc/wireguard/wg0.conf || fail 'wg0.conf is still there after the takeover'
	[ "$(docker exec "$host" wg show qhost0 public-key)" = "$tk_pub" ] || fail 'qhost0 has another public key than wg0 had'
	[ "$(docker exec "$host" wg show qhost0 listen-port)" = 51830 ] || fail 'qhost0 does not listen on the port of wg0'
	[ "$(docker exec "$host" stat -c '%U:%G %a' "$vpn_conf")" = 'root:root 600' ] || fail "$vpn_conf is not root:root 600 after the takeover"
	docker exec "$host" grep -qF -e "PrivateKey = $tk_key" "$vpn_conf" || fail 'qhost0.conf does not keep the private key of wg0'
	vpn_show | jq -e '.hub == true and .running == true and .dns_name == "vpn.example.org" and .network == "10.77.0.0/24" and
		.port == 51830 and .interface == "qhost0"' >/dev/null || fail "qhost vpn hub show does not read the taken over hub: $(vpn_show)"
	vpn_member peer-10-77-0-2 '' | jq -e '.kind == "member" and .address == "10.77.0.2"' >/dev/null ||
		fail "the list does not show the peer as a member: $(docker exec -u "$admin" "$host" qhost --output json vpn members list)"
	docker exec "$host" ufw status | grep -F '51830/udp' | grep -qF '# WireGuard' || fail "ufw does not open 51830/udp for WireGuard: $(docker exec "$host" ufw status 2>&1)"
	out=$(vpn_detect sudo)
	vpn_wg "$out" qhost0 | jq -e '.led_by_qhost == true and .can_take_over == false' >/dev/null || fail "detect does not show qhost0 as led by qhost: $out"
}

# vpn_undone checks the host after the undo of the takeover: wg0 as it was found, qhost0 gone.
vpn_undone() {
	[ "$(docker exec "$host" systemctl is-active "$tk_unit")" = active ] || fail "$tk_unit does not run after the undo"
	[ "$(docker exec "$host" systemctl is-enabled "$tk_unit")" = enabled ] || fail "$tk_unit is not enabled after the undo"
	[ "$(docker exec "$host" wg show wg0 public-key)" = "$tk_pub" ] || fail 'wg0 has another public key after the undo'
	[ "$(docker exec "$host" wg show wg0 peers)" = "$tk_peer" ] || fail 'wg0 lacks its peer after the undo'
	if docker exec "$host" ip link show qhost0 >/dev/null 2>&1; then fail 'the interface qhost0 is still there after the undo'; fi
	[ "$(docker exec "$host" systemctl is-active "$vpn_unit")" != active ] || fail "$vpn_unit still runs after the undo"
	[ "$(docker exec "$host" systemctl is-enabled "$vpn_unit" 2>/dev/null)" != enabled ] || fail "$vpn_unit is still enabled after the undo"
	[ "$(docker exec "$host" stat -c '%U:%G %a' /etc/wireguard/wg0.conf)" = 'root:root 600' ] || fail 'wg0.conf is not back as root:root 600'
	for f in "$vpn_conf" /etc/sysctl.d/90-qhost-vpn.conf /etc/qhost/vpn.json; do
		docker exec "$host" test ! -e "$f" || fail "$f is still there after the undo"
	done
	vpn_show | jq -e '.hub == false' >/dev/null || fail "qhost vpn hub show still names a hub after the undo: $(vpn_show)"
	if docker exec "$host" ufw status | grep -qF '51830/udp'; then fail 'ufw still opens 51830/udp after the undo'; fi
	out=$(vpn_detect sudo)
	vpn_wg "$out" wg0 | jq -e --arg k "$tk_pub" '.role == "hub" and .can_take_over == true and .public_key == $k' >/dev/null ||
		fail "detect does not show wg0 as a hub to take over after the undo: $out"
}

# scenario_vpn_takeover runs the part of the section with WireGuard by hand; see its head.
scenario_vpn_takeover() {
	tk_unit=${vpn_unit%qhost0}wg0 tk_dns=vpn.example.org
	(umask 077 && : >"$work/vpn-seen")
	step 'WireGuard by hand: wireguard-tools from the local source, a key, wg0.conf with a peer, wg-quick runs wg0'
	[ -z "$(package_version wireguard-tools)" ] || fail 'wireguard-tools is installed before the section'
	tk_dir_was=no tk_ports_was=no
	docker exec "$host" test -e /etc/wireguard && tk_dir_was=yes
	docker exec "$host" test -e "$vpn_ports" && tk_ports_was=yes
	tk_ufw_was=$(docker exec "$host" sh -c 'ufw status | head -n 1')
	packages_provide_updates || fail 'cannot refresh the local package source'
	docker exec "$host" apt-get install -y wireguard-tools >/dev/null 2>&1 || fail 'cannot install wireguard-tools from the local source'
	docker exec "$host" ufw --force enable >/dev/null || fail 'ufw could not be turned on on the simulated host'
	vpn_by_hand

	step 'qhost vpn detect without sudo shows wg0 with a note, with sudo as a hub with its peer that can be taken over'
	out=$(vpn_detect '')
	printf '%s' "$out" | jq -e '.root == false and any(.notes[]; test("sudo"))' >/dev/null || fail "detect without sudo has no note about root: $out"
	vpn_wg "$out" wg0 | jq -e '.up == true and .can_take_over == false and (.problem | test("root")) and ((.peers | length) == 0)' >/dev/null ||
		fail "detect without sudo does not show wg0 as up with the hint: $out"
	out=$(vpn_detect sudo)
	vpn_wg "$out" wg0 | jq -e --arg k "$tk_pub" --arg p "$tk_peer" '.up == true and .role == "hub" and .listen_port == 51830 and .public_key == $k and
		.can_take_over == true and (.take_over_command | startswith("sudo qhost vpn take-over wg0")) and (.peers | length) == 1 and
		.peers[0].public_key == $p and .peers[0].allowed_ips == ["10.77.0.2/32"]' >/dev/null || fail "detect with sudo does not show the hub wg0 with its peer: $out"

	step 'a configuration with PostUp and one without ListenPort with two endpoints stay shown with their reason, and take-over refuses them'
	for tk_bad in wg1 wg2; do
		vpn_wg "$out" "$tk_bad" | jq -e '.can_take_over == false and ((.reason // "") != "")' >/dev/null || fail "detect does not show $tk_bad with a reason: $out"
		if tk_out=$(vpn_run "$host" vpn take-over "$tk_bad"); then fail "take-over of $tk_bad succeeded: $tk_out"; fi
		docker exec "$host" test -e "/etc/wireguard/$tk_bad.conf" && docker exec "$host" test ! -e "$vpn_conf" || fail "the refused take-over of $tk_bad changed the configurations"
	done

	step 'a unit file of headscale that does not run shows as Headscale'
	printf '[Unit]\nDescription=e2e headscale\n[Service]\nExecStart=/bin/sleep infinity\n' | docker exec -i "$host" sh -c 'cat >/etc/systemd/system/headscale.service && systemctl daemon-reload' ||
		fail 'cannot write the unit file of headscale'
	vpn_detect sudo | jq -e '[.other_vpns[] | select(.kind == "headscale" and .state == "not-running" and (.detail | test("headscale.service")))] | length == 1' >/dev/null ||
		fail "detect does not show headscale: $(vpn_detect sudo)"

	step 'take-over of wg0 without --confirm changes nothing'
	if out=$(as_admin "sudo qhost vpn take-over wg0 --dns-name $tk_dns 2>&1"); then
		fail "take-over without --confirm succeeded: $out"
	else
		rc=$?
		[ "$rc" -eq 2 ] || fail "take-over without --confirm ended with the code $rc, want 2: $out"
	fi
	docker exec "$host" test -e /etc/wireguard/wg0.conf && docker exec "$host" test ! -e "$vpn_conf" || fail 'take-over without --confirm moved the configuration'
	[ "$(docker exec "$host" systemctl is-active "$tk_unit")" = active ] || fail "take-over without --confirm stopped $tk_unit"

	step 'take-over of wg0 with --confirm: qhost0 has the key and port of wg0, wg0 is gone, the peer is a member'
	out=$(vpn_run "$host" vpn take-over wg0 --dns-name "$tk_dns") || fail "take-over failed: $out $(cat "$work/vpn.err")
$(vpn_diagnose)"
	tk_id=$(printf '%s' "$out" | jq -r '.journal_id // empty') && [ -n "$tk_id" ] || fail "take-over reports no journal id: $out"
	vpn_taken_over

	step 'sudo qhost host undo of the takeover brings wg0 back and takes qhost0 away'
	out=$(vpn_run "$host" host undo "$tk_id") || fail "undo of the takeover failed: $out $(cat "$work/vpn.err")"
	vpn_undone

	step 'no output, state, journal or log holds a private key'
	for k in $tk_keys; do
		if vpn_key_leak "$host" "$k"; then fail 'a private key of the hand-made WireGuard stands in an output, state, journal or log'; fi
	done

	step 'the hand-made setup and the package are removed again'
	docker exec "$host" systemctl disable --now "$tk_unit" >/dev/null 2>&1 || fail "cannot stop $tk_unit"
	docker exec "$host" rm -f /etc/wireguard/wg0.conf /etc/wireguard/wg1.conf /etc/wireguard/wg2.conf /etc/systemd/system/headscale.service
	docker exec "$host" systemctl daemon-reload
	if docker exec "$host" ip link show wg0 >/dev/null 2>&1; then fail 'the interface wg0 is still there after its unit stopped'; fi
	vpn_detect sudo | jq -e '(.wireguard | length) == 0 and (.other_vpns | length) == 0' >/dev/null || fail "detect still shows a VPN after the removal: $(vpn_detect sudo)"
	docker exec "$host" apt-get purge -y wireguard-tools >/dev/null 2>&1 || fail 'cannot remove wireguard-tools'
	[ "$tk_dir_was" = yes ] || docker exec "$host" rm -rf /etc/wireguard
	if [ "$tk_ufw_was" = 'Status: inactive' ]; then
		docker exec "$host" ufw --force disable >/dev/null || fail 'cannot turn ufw off again'
	fi
	[ "$tk_ports_was" = yes ] || docker exec "$host" rm -f "$vpn_ports"
	packages_reset_updates || fail 'cannot reset the package source'
	rm -f "$work/vpn-seen" "$work/vpn.out" "$work/vpn.err"
	log 'scenario: WireGuard by hand was shown, a hub that did not fit stayed shown with its reason, wg0 was taken over with its key and port and its peer became a member, and the undo brought wg0 back'
}

# vpn_state_leak succeeds when the key $2 stands in a file of the container $1 outside of the system, its state, its
# journal or its logs. The call of vpn_run is not searched: it prints the configuration of a device on purpose.
vpn_state_leak() {
	docker exec "$1" sh -c 'grep -rIqF -e "$1" /etc /home /root /tmp /var/lib/qhost /var/lib/qhost-host /var/log 2>/dev/null ||
		journalctl --no-pager -o cat 2>/dev/null | grep -qF -e "$1"' sh "$2"
}

# vpn_device_start starts the container $1 as a device: no qhost, wireguard-tools of the local package source, and the
# DNS name of the hub $3 through /etc/hosts as the address $2.
vpn_device_start() {
	docker run -d --name "$1" --label "$label" --network "$net" --privileged $(host_limits) "$(host_image)" sleep infinity >/dev/null ||
		fail "cannot start the device $1"
	docker exec "$1" sh -c "echo '$2 $3' >>/etc/hosts" || fail "cannot name the hub on the device $1"
	(host=$1; packages_provide_updates) || fail "cannot refresh the local package source of the device $1"
	docker exec "$1" apt-get install -y -qq --no-install-recommends wireguard-tools >/dev/null 2>&1 || fail "cannot install wireguard-tools on the device $1"
}

# vpn_device_up brings up qdev on the container $1 with the configuration $2.
vpn_device_up() {
	printf '%s\n' "$2" | docker exec -i "$1" sh -c 'umask 077; cat >/etc/wireguard/qdev.conf' || fail "cannot write the configuration on the device $1"
	docker exec "$1" wg-quick up qdev >/dev/null 2>&1 || fail "wg-quick up failed on the device $1: $(docker exec "$1" wg-quick up qdev 2>&1)"
}

# vpn_device_add adds the device $1 on the hub with the options $2... and sets vd_out, vd_conf and vd_address.
vpn_device_add() {
	vda_name=$1
	shift
	vd_out=$(vpn_run "$host" vpn devices add "$vda_name" "$@") || fail "vpn devices add $vda_name failed: $vd_out $(cat "$work/vpn.err")"
	vd_conf=$(printf '%s' "$vd_out" | jq -r '.config // empty')
	vd_address=$(printf '%s' "$vd_out" | jq -r '.address // empty')
	[ -n "$vd_conf" ] && [ -n "$vd_address" ] || fail "the report of vpn devices add $vda_name lacks config or address: $(printf '%s' "$vd_out" | jq 'del(.config)')"
}

# vpn_devices runs the steps of the devices while the hub runs; see the head.
vpn_devices() {
	vd_dns=vpn.example.org vd_file=/tmp/qhost-e2e-device.conf vd1=$prefix-vpn-device1 vd2=$prefix-vpn-device2
	hub_ip=$(docker inspect -f "{{(index .NetworkSettings.Networks \"$net\").IPAddress}}" "$host") && [ -n "$hub_ip" ] || fail 'cannot read the address of the hub on the test network'
	(umask 077 && : >"$work/vpn-seen")
	docker exec "$host" rm -f "$vd_file"

	step 'two containers stand in as devices with wireguard-tools and the DNS name of the hub'
	vpn_device_start "$vd1" "$hub_ip" "$vd_dns"
	vpn_device_start "$vd2" "$hub_ip" "$vd_dns"
	if docker exec "$host" iptables -w -t nat -S POSTROUTING | grep -qF -e '-s 10.99.0.0/24'; then fail 'the hub translates the network before a device uses the internet'; fi

	step 'sudo qhost vpn devices add makes the key of the first device, prints its configuration and writes it to a new file of the admin'
	vpn_device_add e2e-phone --file "$vd_file"
	printf '%s' "$vd_out" | jq -e --arg f "$vd_file" '.device == "e2e-phone" and .file == $f' >/dev/null || fail "the report does not name the device and the file: $(printf '%s' "$vd_out" | jq 'del(.config)')"
	printf '%s\n' "$vd_conf" | grep -q '^PrivateKey = ' || fail 'the configuration of the device holds no private key'
	printf '%s\n' "$vd_conf" | grep -qF "Endpoint = $vd_dns:51820" || fail 'the configuration of the device does not name the hub'
	dev1_key=$(printf '%s\n' "$vd_conf" | sed -n 's/^PrivateKey = //p')
	[ "$(docker exec "$host" stat -c '%U %a' "$vd_file")" = "$admin 600" ] || fail "$vd_file is $(docker exec "$host" stat -c '%U %a' "$vd_file"), want $admin 600"
	[ "$(docker exec "$host" cat "$vd_file")" = "$vd_conf" ] || fail 'the file differs from the configuration in the report'
	if grep -qF -e "$dev1_key" "$work/vpn.err"; then fail 'the standard error of vpn devices add shows the private key'; fi
	vpn_member e2e-phone '' | jq -e '.kind == "device" and .address == "'"$vd_address"'"' >/dev/null || fail "the list does not show the device: $(vpn_member e2e-phone '')"

	step 'a second use of the same file is refused and adds no device'
	if out=$(vpn_run "$host" vpn devices add e2e-tablet --file "$vd_file"); then fail "vpn devices add over an existing file succeeded: $out"; fi
	grep -q 'exists already' "$work/vpn.err" || fail "the refusal does not say that the file exists: $(cat "$work/vpn.err")"
	[ -z "$(vpn_member e2e-tablet '')" ] || fail 'the refused call added a device'
	[ "$(docker exec "$host" cat "$vd_file")" = "$vd_conf" ] || fail 'the refused call changed the file'

	step 'the first device brings up an interface with the configuration and pings the hub; the hub keeps no key of it'
	vpn_device_up "$vd1" "$vd_conf"
	wait_for 'the first device to reach the hub' 30 vpn_ping "$vd1" 10.99.0.1
	docker exec "$host" rm -f "$vd_file"
	if vpn_state_leak "$host" "$dev1_key"; then fail 'the private key of the first device stands in a file, state, journal or log of the hub'; fi
	if docker exec "$host" grep -qF -e "$dev1_key" "$vpn_conf"; then fail 'the configuration of the hub holds the private key of the first device'; fi

	step 'a second device makes its key itself: the hub gets only the public key and prints a configuration without a private key'
	dev2_key=$(docker exec "$vd2" wg genkey) && dev2_pub=$(printf '%s\n' "$dev2_key" | docker exec -i "$vd2" wg pubkey) && [ -n "$dev2_pub" ] || fail 'the second device cannot make its key pair'
	vpn_device_add e2e-laptop --key "$dev2_pub"
	if printf '%s\n' "$vd_conf" | grep -q '^PrivateKey'; then fail 'the configuration for a device with its own key holds a private key line'; fi
	printf '%s' "$vd_out" | jq -e --arg k "$dev2_pub" '.public_key == $k' >/dev/null || fail 'the report does not show the public key of the second device'
	vd_conf=$(printf '%s\n' "$vd_conf" | sed "s|^# PrivateKey: .*|PrivateKey = $dev2_key|")
	vpn_device_up "$vd2" "$vd_conf"
	wait_for 'the second device to reach the hub' 30 vpn_ping "$vd2" 10.99.0.1
	if vpn_key_leak "$host" "$dev2_key" || vpn_state_leak "$host" "$dev2_key"; then fail 'the private key of the second device stands on the hub'; fi

	step 'a device with --internet --dns shows in the list, and ufw and iptables hold the rules for the internet through the hub'
	vpn_device_add e2e-gateway --internet --dns 192.0.2.53
	printf '%s\n' "$vd_conf" | grep -qx 'DNS = 192.0.2.53' || fail 'the configuration lacks the DNS server'
	printf '%s\n' "$vd_conf" | grep -qx 'AllowedIPs = 0.0.0.0/0' || fail 'the configuration does not send all traffic through the hub'
	vpn_member e2e-gateway '' | jq -e '.kind == "device"' >/dev/null || fail "the list does not show the device with internet: $(vpn_member e2e-gateway '')"
	[ "$(docker exec -u "$admin" "$host" qhost --output json vpn members list | jq '[.[] | select(.kind == "device")] | length')" = 3 ] || fail 'the list does not show the three devices'
	status=$(docker exec "$host" ufw status 2>&1)
	printf '%s\n' "$status" | grep -F 'ALLOW FWD' | grep -F '10.99.0.0/24' | grep -qF '# WireGuard VPN internet' || fail "ufw status lacks the route rule with its comment: $status"
	docker exec "$host" iptables -w -t nat -S POSTROUTING | grep -qF -e '-s 10.99.0.0/24 ! -o qhost0 -j MASQUERADE' ||
		fail "iptables holds no MASQUERADE rule for the network: $(docker exec "$host" iptables -w -t nat -S POSTROUTING 2>&1)"
	docker exec "$host" grep -q '^PostUp = iptables .*MASQUERADE' "$vpn_conf" || fail "$vpn_conf lacks the PostUp line of the NAT"

	step 'the devices are members of the hub: remove cuts the first two off, and the last device with internet takes the rules with it'
	out=$(vpn_run "$host" vpn devices remove e2e-phone) || fail "vpn devices remove failed: $out $(cat "$work/vpn.err")"
	[ -z "$(vpn_member e2e-phone '')" ] || fail 'the list still shows the first device after the removal'
	if vpn_ping "$vd1" 10.99.0.1; then fail 'the first device still reaches the hub after the removal'; fi
	vpn_ping "$vd2" 10.99.0.1 || fail 'removing the first device cut the second one off'
	out=$(vpn_run "$host" vpn devices remove e2e-laptop) || fail "vpn devices remove failed: $out $(cat "$work/vpn.err")"
	if vpn_ping "$vd2" 10.99.0.1; then fail 'the second device still reaches the hub after the removal'; fi
	docker exec "$host" ufw status | grep -qF 'WireGuard VPN internet' || fail 'the rules of the internet went before the last device with internet'
	out=$(vpn_run "$host" vpn devices remove e2e-gateway) || fail "vpn devices remove failed: $out $(cat "$work/vpn.err")"
	if docker exec "$host" ufw status | grep -qF 'WireGuard VPN internet'; then fail 'the ufw route rule is still there after the last device with internet'; fi
	if docker exec "$host" iptables -w -t nat -S POSTROUTING | grep -qF -e '-s 10.99.0.0/24'; then fail 'the MASQUERADE rule is still there after the last device with internet'; fi
	if docker exec "$host" grep -q 'MASQUERADE' "$vpn_conf"; then fail "$vpn_conf still holds the NAT lines after the last device with internet"; fi
	[ "$(docker exec -u "$admin" "$host" qhost --output json vpn members list | jq '[.[] | select(.kind == "device")] | length')" = 0 ] || fail 'the list still shows a device'

	docker rm -f -v "$vd1" "$vd2" >/dev/null || fail 'cannot remove the devices'
	rm -f "$work/vpn-seen" "$work/vpn.out" "$work/vpn.err"
}

# vpn_pw_put writes the password $2 for the next vpn_tty_run into a file of the admin on the container $1 (0600).
vpn_pw_put() {
	printf '%s\n' "$2" | docker exec -i -u "$admin" "$1" sh -c 'umask 077; cat >/tmp/qhost-e2e-pw' || fail "cannot hand the password to $1"
}

# vpn_tty_run runs sudo qhost --output json $2... --stdin --confirm on the container $1 and prints its standard output.
# The password comes from the file of vpn_pw_put on standard input, and script gives the call the terminal that --stdin
# demands besides it. Standard output and error are also kept like those of vpn_run. Whatever script itself says (when
# sudo qhost never ran) is added to the standard error, and the files of an earlier call are removed first, so a failed
# call never shows the files of another. The status of script is caught: the shell of the section is dash, where set -e
# also ends this function inside $(...) at the first failing command, before the output is read.
vpn_tty_run() {
	vt_c=$1
	shift
	: >"$work/vpn.out" && : >"$work/vpn.err" || fail "cannot write $work"
	vt_rc=0
	docker exec -i -u "$admin" "$vt_c" sh -c "rm -f /tmp/qhost-e2e-out /tmp/qhost-e2e-err
		script -qec 'sudo qhost --output json $* --stdin --confirm </tmp/qhost-e2e-pw >/tmp/qhost-e2e-out 2>/tmp/qhost-e2e-err' /dev/null" \
		</dev/null >"$work/vpn.script" 2>&1 || vt_rc=$?
	docker exec "$vt_c" cat /tmp/qhost-e2e-out >"$work/vpn.out" 2>/dev/null || :
	docker exec "$vt_c" cat /tmp/qhost-e2e-err >"$work/vpn.err" 2>/dev/null || :
	if [ -s "$work/vpn.script" ]; then
		{ printf '[script, status %s] ' "$vt_rc"; cat "$work/vpn.script"; } >>"$work/vpn.err"
	elif [ "$vt_rc" != 0 ] && [ ! -s "$work/vpn.err" ]; then
		printf '[no output of sudo qhost, status %s]\n' "$vt_rc" >>"$work/vpn.err"
	fi
	rm -f "$work/vpn.script"
	cat "$work/vpn.out" "$work/vpn.err" >>"$work/vpn-seen"
	cat "$work/vpn.out"
	return $vt_rc
}

# vpn_dns_point lets the DNS name $3 on the container $1 point to the address $2, in place of any address it had.
vpn_dns_point() {
	docker exec "$1" sh -c 'grep -v -F " $2" /etc/hosts >/tmp/hosts.new; cat /tmp/hosts.new >/etc/hosts; echo "$1 $2" >>/etc/hosts; rm -f /tmp/hosts.new' sh "$2" "$3" ||
		fail "cannot point $3 to $2 on $1"
}

# vpn_handshake succeeds when the hub on the container $1 had a handshake with the peer $2.
vpn_handshake() {
	[ "$(docker exec "$1" wg show qhost0 latest-handshakes | awk -v k="$2" '$1 == k { print $2 }')" -gt 0 ]
}

# vpn_dns prints the verdict of qhost vpn hub dns on the container $1.
vpn_dns() {
	docker exec -u "$admin" "$1" qhost --output json vpn hub dns | jq -r '.dns'
}

# vpn_move moves the hub to a new host while hub A runs, up to the point where the device reaches the new hub; see the
# head. It sets vpn_key (the key of the hub, from the section) and leaves mv_b (the new hub) and mv_c (the device) running.
vpn_move() {
	mv_dns=vpn.example.org mv_b=$prefix-vpn-new-hub mv_c=$prefix-vpn-move-device mv_file=/tmp/qhost-e2e-move.pkg
	mv_pw=e2e-moving-passphrase mv_wrong=e2e-wrong-passphrase
	(umask 077 && : >"$work/vpn-seen")

	step 'a device C joins hub A with a key made by qhost and pings it'
	vpn_addr "$host"
	mv_a_ip=$vpn_ip
	vpn_device_start "$mv_c" "$mv_a_ip" "$mv_dns"
	vpn_device_add e2e-move
	vpn_device_up "$mv_c" "$vd_conf"
	mv_c_pub=$(docker exec "$mv_c" wg show qdev public-key) && [ -n "$mv_c_pub" ] || fail 'the device C has no public key'
	mv_c_sum=$(docker exec "$mv_c" sha256sum /etc/wireguard/qdev.conf)
	wait_for 'the device C to reach hub A' 30 vpn_ping "$mv_c" 10.99.0.1

	step 'sudo qhost vpn hub export on hub A writes a package as a new file of the admin (0600) without the key in plain'
	docker exec "$host" rm -f "$mv_file"
	vpn_pw_put "$host" "$mv_pw"
	out=$(vpn_tty_run "$host" vpn hub export "$mv_file") || fail "vpn hub export failed: $out $(cat "$work/vpn.err")"
	[ "$(docker exec "$host" stat -c '%U %a' "$mv_file")" = "$admin 600" ] || fail "$mv_file is $(docker exec "$host" stat -c '%U %a' "$mv_file"), want $admin 600"
	if docker exec "$host" grep -qF -e "$vpn_key" "$mv_file"; then fail 'the moving package holds the private key in plain'; fi

	step 'a new host B starts; the DNS name still points to hub A, which qhost vpn hub dns says there'
	vpn_host_start "$mv_b" qhost-e2e-new-hub "$mv_dns"
	# Like hub A, B runs the deploy service: the firewall actions of a hub write the list of open ports into its folder
	# /etc/qhost-deploy, which only its setup makes, and the setup needs Docker running.
	docker exec "$mv_b" systemctl start docker >/dev/null || fail 'Docker does not start on the new host'
	out=$(docker exec -u "$admin" "$mv_b" sudo qhost --output json deploy-service setup --confirm --yes 2>&1) ||
		fail "the setup of the deploy service failed on the new host: $out"
	docker exec "$mv_b" ufw --force enable >/dev/null || fail 'ufw could not be turned on on the new host'
	vpn_addr "$mv_b"
	mv_b_ip=$vpn_ip
	docker cp "$host:$mv_file" "$work/move.pkg" && docker cp "$work/move.pkg" "$mv_b:$mv_file" && rm -f "$work/move.pkg" &&
		docker exec "$mv_b" chown "$admin" "$mv_file" || fail 'cannot take the moving package to the new host'
	vpn_show_on() { docker exec -u "$admin" "$1" qhost --output json vpn hub show; }
	vpn_show_on "$mv_b" | jq -e '.hub == false' >/dev/null || fail 'the new host is a hub before the import'

	step 'a wrong password is refused on B and changes nothing'
	vpn_pw_put "$mv_b" "$mv_wrong"
	if out=$(vpn_tty_run "$mv_b" vpn hub import "$mv_file"); then fail "vpn hub import with a wrong password succeeded: $out"; fi
	grep -qi 'password' "$work/vpn.err" "$work/vpn.out" || fail "the refusal does not name the password: $(cat "$work/vpn.err")"
	docker exec "$mv_b" test ! -e "$vpn_conf" && ! docker exec "$mv_b" ip link show qhost0 >/dev/null 2>&1 || fail 'the refused import changed the new host'
	vpn_show_on "$mv_b" | jq -e '.hub == false' >/dev/null || fail 'the refused import made the new host a hub'
	(host=$mv_b; [ -z "$(package_version wireguard-tools)" ]) || fail 'the refused import installed wireguard-tools'

	step 'sudo qhost vpn hub import on B makes it the hub with the key and the device of A'
	vpn_pw_put "$mv_b" "$mv_pw"
	out=$(vpn_tty_run "$mv_b" vpn hub import "$mv_file") || fail "vpn hub import failed: $out $(cat "$work/vpn.err")
$(host=$mv_b; vpn_diagnose)"
	[ "$(docker exec "$mv_b" systemctl is-active "$vpn_unit")" = active ] || fail "$vpn_unit does not run on B: $(host=$mv_b; vpn_diagnose)"
	[ "$(docker exec "$mv_b" systemctl is-enabled "$vpn_unit")" = enabled ] || fail "$vpn_unit is not enabled on B"
	docker exec "$mv_b" ip -4 -o addr show dev qhost0 2>&1 | grep -qF 'inet 10.99.0.1/24' || fail 'qhost0 of B lacks the address 10.99.0.1/24'
	[ "$(docker exec "$mv_b" wg show qhost0 listen-port)" = 51820 ] || fail 'qhost0 of B does not listen on 51820'
	docker exec "$mv_b" ufw status | grep -F '51820/udp' | grep -qF '# WireGuard' || fail "ufw of B does not open 51820/udp for WireGuard: $(docker exec "$mv_b" ufw status 2>&1)"
	docker exec "$mv_b" cat "$vpn_ports" | jq -e '[.ports[] | select(.port == 51820 and .protocol == "udp" and .reason == "WireGuard")] | length == 1' >/dev/null ||
		fail "the list of open ports of B does not hold 51820/udp with the reason WireGuard: $(docker exec "$mv_b" cat "$vpn_ports" 2>&1)"
	[ "$(docker exec "$mv_b" stat -c '%U:%G %a' "$vpn_conf")" = 'root:root 600' ] || fail "$vpn_conf of B is not root:root 600"
	[ "$(docker exec "$mv_b" stat -c '%U:%G %a' /etc/qhost/vpn.json)" = 'root:qhost 640' ] || fail '/etc/qhost/vpn.json of B is not root:qhost 640'
	[ "$(docker exec "$mv_b" sed -n 's/^PrivateKey = //p' "$vpn_conf")" = "$vpn_key" ] || fail 'B has not the private key of hub A'
	vpn_show_on "$mv_b" | jq -e '.hub == true and .running == true and .dns_name == "vpn.example.org" and .network == "10.99.0.0/24" and .port == 51820' >/dev/null ||
		fail "qhost vpn hub show does not read B as the running hub: $(vpn_show_on "$mv_b")"
	docker exec -u "$admin" "$mv_b" qhost --output json vpn members list | jq -e '[.[] | select(.name == "e2e-move" and .kind == "device")] | length == 1' >/dev/null ||
		fail 'the list of B does not show the device'
	docker exec "$mv_b" wg show qhost0 peers | grep -qxF "$mv_c_pub" || fail 'qhost0 of B lacks the peer of the device'

	step 'the key stays in the configuration of B and in no state, journal, log or output'
	if vpn_key_leak "$mv_b" "$vpn_key"; then fail 'the private key of the hub stands in an output, state, journal or log of B'; fi
	if vpn_key_leak "$host" "$vpn_key"; then fail 'the private key of the hub stands in an output, state, journal or log of A'; fi

	step 'after the import the DNS name still points to A; once B has the name, qhost vpn hub dns on B says here'
	[ "$(vpn_dns "$mv_b")" = elsewhere ] || fail "qhost vpn hub dns on B before the switch says $(vpn_dns "$mv_b"), want elsewhere"
	docker exec -u "$admin" "$mv_b" qhost --output json vpn hub dns | jq -e --arg a "$mv_a_ip" '.dns_addresses | contains($a)' >/dev/null || fail 'the check does not name the address of A'
	vpn_dns_point "$mv_b" "$mv_b_ip" "$mv_dns"
	[ "$(vpn_dns "$mv_b")" = here ] || fail "qhost vpn hub dns on B after the switch says $(vpn_dns "$mv_b"), want here"

	step 'the device C names B, re-resolves with a restart of its interface and reaches B with the same configuration'
	# wg-quick resolves the endpoint once, when the interface comes up, and the kernel keeps the address. A device with
	# an app resolves again at its next connect; C stands in for it with wg-quick down and up, which read the unchanged file.
	vpn_dns_point "$mv_c" "$mv_b_ip" "$mv_dns"
	docker exec "$mv_c" sh -c 'wg-quick down qdev && wg-quick up qdev' >/dev/null 2>&1 || fail "cannot restart the interface of C: $(docker exec "$mv_c" wg-quick up qdev 2>&1)"
	[ "$(docker exec "$mv_c" sha256sum /etc/wireguard/qdev.conf)" = "$mv_c_sum" ] || fail 'the configuration of C changed'
	[ "$(docker exec "$mv_c" wg show qdev endpoints | awk '{ print $2 }')" = "$mv_b_ip:51820" ] || fail "C does not name B as its endpoint: $(docker exec "$mv_c" wg show qdev endpoints)"
	wait_for 'the device C to reach B' 30 vpn_ping "$mv_c" 10.99.0.1
	wait_for 'B to have a handshake with C' 30 vpn_handshake "$mv_b" "$mv_c_pub"
}

# vpn_move_finish ends the move after hub A was removed: C still reaches the hub, which is B now, the key is gone from A,
# and B and C are removed with their files.
vpn_move_finish() {
	step 'with hub A out of service the device C still reaches the hub, which is B, and the key is gone from A'
	docker exec "$host" rm -f "$mv_file" /tmp/qhost-e2e-pw /tmp/qhost-e2e-out /tmp/qhost-e2e-err
	wait_for 'the device C to reach B alone' 30 vpn_ping "$mv_c" 10.99.0.1
	if vpn_state_leak "$host" "$vpn_key"; then fail 'the private key of the hub is still on A after its removal'; fi
	docker rm -f -v "$mv_b" "$mv_c" >/dev/null || fail 'cannot remove the new host and the device'
	rm -f "$work/vpn-seen" "$work/vpn.out" "$work/vpn.err"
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

	vpn_members
	vpn_devices
	vpn_ssh_close
	vpn_move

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
	vpn_move_finish
	software_apply remove wireguard >/dev/null
	[ -z "$(package_version wireguard-tools)" ] || fail 'wireguard-tools is still installed after software remove wireguard'

	if [ "$vpn_ufw_was" = 'Status: inactive' ]; then
		docker exec "$host" ufw --force disable >/dev/null || fail 'cannot turn ufw off again'
	fi
	[ "$vpn_ports_was" = yes ] || docker exec "$host" rm -f "$vpn_ports"
	docker exec "$host" rm -f /etc/qhost/recipes.json
	packages_reset_updates || fail 'cannot reset the package source'
	log 'scenario: the hub of WireGuard ran on qhost0 with its port open for the reason WireGuard, took a second host by invitation, pinged it both ways, cut it off, took devices with a key made by qhost and with a key of their own, routed the internet of one, kept its key in its file, moved with a package to a new host that took over the key and the device while the DNS name changed, and was removed again'
}

# vpn_ssh_ext prints who reaches SSH from the network, as qhost host ssh reads it on the hub.
vpn_ssh_ext() {
	docker exec "$host" qhost --output json host ssh | jq -r '.ssh_external'
}

# vpn_ssh_ext_is succeeds when qhost host ssh says $1.
vpn_ssh_ext_is() { [ "$(vpn_ssh_ext)" = "$1" ]; }

# vpn_ssh_world succeeds when ufw has the rule that lets everyone in on port 22.
vpn_ssh_world() { docker exec "$host" ufw status | grep -Eq '^22/tcp( \(v6\))? +ALLOW +Anywhere'; }

# vpn_ssh_vpnrule succeeds when ufw has the rule for the network of the VPN on port 22 with its reason.
vpn_ssh_vpnrule() { docker exec "$host" ufw status | grep -E '^22/tcp +ALLOW +10\.99\.0\.0/24' | grep -qF '# SSH from the VPN only'; }

# vpn_ssh_login runs the command $3 in a new SSH login of the admin on the address $2 from the container $1 with the
# key of the device, with a terminal, and prints what it wrote; an unreachable address ends it after 5 seconds.
vpn_ssh_login() {
	docker exec "$1" ssh -tt -i /root/e2e-vpn-ssh -o IdentitiesOnly=yes -o BatchMode=yes -o ConnectTimeout=5 -o StrictHostKeyChecking=no \
		-o UserKnownHostsFile=/dev/null -o LogLevel=ERROR "$admin@$2" "$3" </dev/null 2>&1
}

# vpn_ssh_past succeeds when the time $1, in seconds, has passed.
vpn_ssh_past() { [ "$(date +%s)" -ge "$1" ]; }

# vpn_ssh_close runs the steps of closing SSH while the hub runs; see the head.
vpn_ssh_close() {
	vs_dev=$prefix-vpn-ssh vs_dns=vpn.example.org vs_hub=10.99.0.1
	vs_ip=$(docker inspect -f "{{(index .NetworkSettings.Networks \"$net\").IPAddress}}" "$host") && [ -n "$vs_ip" ] || fail 'cannot read the address of the hub on the test network'
	(umask 077 && : >"$work/vpn-seen")
	vs_world_was=no
	vpn_ssh_world && vs_world_was=yes

	step 'a device with a key of the admin logs in over the test network and over the VPN while SSH is open to everyone'
	[ "$vs_world_was" = yes ] || docker exec "$host" ufw allow 22/tcp comment 'SSH server' >/dev/null || fail 'cannot open port 22 in ufw'
	vpn_device_start "$vs_dev" "$vs_ip" "$vs_dns"
	vpn_device_add e2e-ssh
	vpn_device_up "$vs_dev" "$vd_conf"
	wait_for 'the device to reach the hub' 30 vpn_ping "$vs_dev" "$vs_hub"
	docker exec "$vs_dev" ssh-keygen -q -t ed25519 -N '' -C e2e-vpn-ssh -f /root/e2e-vpn-ssh || fail 'the device cannot make an SSH key'
	docker exec "$vs_dev" cat /root/e2e-vpn-ssh.pub | as_admin 'cat >>~/.ssh/authorized_keys' || fail 'cannot authorize the key of the device'
	vs_who='echo $SSH_CONNECTION'
	out=$(vpn_ssh_login "$vs_dev" "$vs_ip" "$vs_who") || fail "the login over the test network failed while SSH is open: $out"
	out=$(vpn_ssh_login "$vs_dev" "$vs_hub" "$vs_who") || fail "the login over the VPN failed while SSH is open: $out"
	printf '%s' "$out" | grep -q '^10\.99\.0\.' || fail "the login over the VPN does not come from the network of the VPN: $out"
	vpn_ssh_ext_is everyone || fail "qhost host ssh does not say everyone while SSH is open: $(vpn_ssh_ext)"

	step 'closing SSH without a confirmation leaves ufw the rule of the VPN only, and a login from outside is refused'
	out=$(vpn_run "$host" vpn ssh close --revert-after 1m) || fail "vpn ssh close failed: $out $(cat "$work/vpn.err")"
	vs_id=$(printf '%s' "$out" | jq -r '.journal_id // empty')
	[ -n "$vs_id" ] || fail "vpn ssh close reports no journal entry: $out"
	vpn_ssh_vpnrule || fail "ufw lacks the rule of the VPN for port 22: $(docker exec "$host" ufw status)"
	if vpn_ssh_world; then fail "ufw still lets everyone in on port 22: $(docker exec "$host" ufw status)"; fi
	vpn_ssh_ext_is vpn || fail "qhost host ssh does not say vpn: $(vpn_ssh_ext)"
	docker exec "$host" qhost --output json host ssh | jq -e --arg id "$vs_id" '.vpn_network == "10.99.0.0/24" and .ssh_close_id == $id' >/dev/null ||
		fail "qhost host ssh does not name the network and the change: $(docker exec "$host" qhost --output json host ssh)"
	if out=$(vpn_ssh_login "$vs_dev" "$vs_ip" "$vs_who"); then fail "a login over the test network worked while SSH is closed to the outside: $out"; fi
	vpn_ssh_login "$vs_dev" "$vs_hub" true >/dev/null || fail 'a login over the VPN failed while SSH is closed to the outside'

	step 'the unconfirmed closing is taken back at its deadline'
	wait_for 'SSH to be open to everyone again' 150 vpn_ssh_ext_is everyone
	vpn_ssh_world || fail "ufw has no rule for everyone on port 22 after the take-back: $(docker exec "$host" ufw status)"
	if vpn_ssh_vpnrule; then fail 'the rule of the VPN is still there after the take-back'; fi
	vpn_ssh_login "$vs_dev" "$vs_ip" true >/dev/null || fail 'a login over the test network failed after the take-back'

	step 'closing again, a new SSH login over the VPN confirms it, and SSH stays reachable over the VPN only after the deadline'
	out=$(vpn_run "$host" vpn ssh close --revert-after 1m) || fail "vpn ssh close failed: $out $(cat "$work/vpn.err")"
	vs_id=$(printf '%s' "$out" | jq -r '.journal_id // empty')
	vs_until=$(date -d "$(printf '%s' "$out" | jq -r '.revert_at // empty')" +%s) || fail "vpn ssh close reports no deadline: $out"
	[ -n "$vs_id" ] || fail "vpn ssh close reports no journal entry: $out"
	# qhost reads the start of a login from the boot time in whole seconds, so a login in the second of the change may
	# count as older than the change; the login waits until that second is over.
	vs_closed=$(date +%s)
	wait_for 'the second of the closing to pass' 5 vpn_ssh_past $((vs_closed + 2))
	out=$(vpn_ssh_login "$vs_dev" "$vs_hub" "sudo qhost --output json host confirm $vs_id") || fail "the confirmation in a new SSH login over the VPN failed: $out"
	printf '%s' "$out" | tr -d ' \r\n' | grep -q "\"journal_id\":\"$vs_id\"" || fail "the confirmation does not name $vs_id: $out"
	wait_for 'the deadline of the closing to pass' 90 vpn_ssh_past $((vs_until + 10))
	vpn_ssh_ext_is vpn || fail "SSH is not closed to the outside after the deadline of a confirmed closing: $(vpn_ssh_ext)"
	vpn_ssh_vpnrule && ! vpn_ssh_world || fail "ufw does not hold the rule of the VPN only after the deadline: $(docker exec "$host" ufw status)"
	if out=$(vpn_ssh_login "$vs_dev" "$vs_ip" true); then fail "a login over the test network worked after the confirmed closing: $out"; fi
	vpn_ssh_login "$vs_dev" "$vs_hub" true >/dev/null || fail 'a login over the VPN failed after the confirmed closing'

	step 'vpn ssh open puts the rule for everyone back and deletes the rule of the VPN'
	out=$(vpn_run "$host" vpn ssh open) || fail "vpn ssh open failed: $out $(cat "$work/vpn.err")"
	vpn_ssh_world || fail "ufw has no rule for everyone on port 22 after the opening: $(docker exec "$host" ufw status)"
	if vpn_ssh_vpnrule; then fail 'the rule of the VPN is still there after the opening'; fi
	vpn_ssh_ext_is everyone || fail "qhost host ssh does not say everyone after the opening: $(vpn_ssh_ext)"
	vpn_ssh_login "$vs_dev" "$vs_ip" true >/dev/null || fail 'a login over the test network failed after the opening'

	as_admin "sed -i '/e2e-vpn-ssh/d' ~/.ssh/authorized_keys; [ -s ~/.ssh/authorized_keys ] || rm -f ~/.ssh/authorized_keys"
	[ "$vs_world_was" = yes ] || docker exec "$host" ufw delete allow 22/tcp >/dev/null || fail 'cannot close port 22 in ufw again'
	out=$(vpn_run "$host" vpn devices remove e2e-ssh) || fail "vpn devices remove failed: $out $(cat "$work/vpn.err")"
	docker rm -f -v "$vs_dev" >/dev/null || fail 'cannot remove the device'
	rm -f "$work/vpn-seen" "$work/vpn.out" "$work/vpn.err"
}
