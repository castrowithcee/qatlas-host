#!/bin/sh
# Part of section vpn: what differs between its two firewalls, ufw on Debian and firewalld on the Rocky Linux hosts.
# Under firewalld the hub forwards with the policy qhost-vpn and opens its port in the default zone with its reason in
# /etc/qhost/port-reasons.json. Uses fwd_save and fwd_restore of the section firewalld.
# Sourced by run.sh; defines only functions and constants.

vpn_reasons=/etc/qhost/port-reasons.json
# A rule somebody set in the running firewall only, which the reload for the policy has to keep.
vpn_fw_foreign_rule='rule family="ipv4" source address="192.0.2.99" drop'
vpn_fw_foreign_port=18099/tcp

vpn_rocky() { [ "${host_os:-debian}" != debian ]; }

# vpn_pkg_install installs wireguard-tools from the local package source on the container $1; vpn_pkg_purge takes it out
# of the host.
vpn_pkg_install() {
	if vpn_rocky; then
		docker exec "$1" dnf install -y -q --setopt=install_weak_deps=False wireguard-tools >/dev/null 2>&1
	else
		docker exec "$1" apt-get install -y -qq --no-install-recommends wireguard-tools >/dev/null 2>&1
	fi
}

vpn_pkg_purge() {
	if vpn_rocky; then
		docker exec "$host" dnf remove -y -q wireguard-tools >/dev/null 2>&1
	else
		docker exec "$host" apt-get purge -y wireguard-tools >/dev/null 2>&1
	fi
}

# vpn_fw_save remembers the firewall of the host and the list of open ports for vpn_fw_restore.
vpn_fw_save() {
	if vpn_rocky; then
		fwd_save
		return
	fi
	vpn_ufw_was=$(docker exec "$host" sh -c 'ufw status | head -n 1')
	vpn_ports_was=no
	docker exec "$host" test -e "$vpn_ports" && vpn_ports_was=yes
	return 0
}

# vpn_fw_on turns the firewall of the container $1 on. Docker writes its rules for firewalld when it starts, so a Docker
# that runs already starts again.
vpn_fw_on() {
	if ! vpn_rocky; then
		docker exec "$1" ufw --force enable >/dev/null || fail "ufw could not be turned on on $1"
		return
	fi
	docker exec "$1" systemctl start firewalld >/dev/null 2>&1 || fail "firewalld could not be started on $1"
	wait_for "firewalld of $1 to run" 30 docker exec "$1" firewall-cmd --state
	if docker exec "$1" systemctl is-active -q docker; then
		docker exec "$1" sh -c 'systemctl reset-failed docker && systemctl restart docker' || fail "Docker could not be restarted after firewalld on $1"
		wait_for "Docker of $1 to run again" 60 docker exec "$1" docker info
	fi
}

# vpn_fw_restore puts back what vpn_fw_save found.
vpn_fw_restore() {
	if vpn_rocky; then
		fwd_restore
		docker_restart || fail 'cannot restart Docker without firewalld'
		wait_for 'Docker to run without firewalld' 60 docker exec "$host" docker info
		return
	fi
	if [ "$vpn_ufw_was" = 'Status: inactive' ]; then
		docker exec "$host" ufw --force disable >/dev/null || fail 'cannot turn ufw off again'
	fi
	[ "$vpn_ports_was" = yes ] || docker exec "$host" rm -f "$vpn_ports"
}

# vpn_fw_show prints the rules of the host, for a failure.
vpn_fw_show() {
	if vpn_rocky; then
		docker exec "$host" sh -c 'firewall-cmd --list-all; firewall-cmd --info-policy=qhost-vpn; firewall-cmd --direct --get-all-rules; iptables -w -vnL FORWARD; nft list table inet firewalld | grep -A 12 qhost' 2>&1
	else
		docker exec "$host" ufw status 2>&1
	fi
}

# vpn_fw_cmd runs firewall-cmd with the options $3... on the container $1, in the running configuration, or with $2
# --permanent in the permanent one.
vpn_fw_cmd() {
	vf_c=$1 vf_layer=$2
	shift 2
	docker exec "$vf_c" firewall-cmd ${vf_layer:+"$vf_layer"} "$@"
}

# vpn_fw_port_open succeeds when the firewall of the container $1 opens the port $2 (udp) with the reason WireGuard.
vpn_fw_port_open() {
	if ! vpn_rocky; then
		docker exec "$1" ufw status | grep -F "$2/udp" | grep -qF '# WireGuard'
		return
	fi
	for vf_l in '' --permanent; do
		vpn_fw_cmd "$1" "$vf_l" --list-ports | grep -qw "$2/udp" || return 1
	done
	docker exec "$1" cat "$vpn_reasons" | jq -e --argjson p "$2" \
		'[.reasons[] | select(.port == $p and .protocol == "udp" and .reason == "WireGuard")] | length == 1' >/dev/null
}

# vpn_fw_port_gone succeeds when the firewall of the host has nothing of the port $1 (udp).
vpn_fw_port_gone() {
	if ! vpn_rocky; then
		! docker exec "$host" ufw status | grep -qF "$1/udp"
		return
	fi
	for vf_l in '' --permanent; do
		if vpn_fw_cmd "$host" "$vf_l" --list-ports | grep -qw "$1/udp"; then return 1; fi
	done
	! docker exec "$host" cat "$vpn_reasons" 2>/dev/null | jq -e --argjson p "$1" 'any(.reasons[]; .port == $p and .protocol == "udp")' >/dev/null
}

# vpn_fw_rules prints the rules of the policy for the network $1: those that forward inside it, or with $2 internet those
# for the internet traffic of the devices.
vpn_fw_rules() {
	if [ "${2:-}" = internet ]; then
		printf 'rule priority="-20" family="ipv4" source address="%s" accept\n' "$1"
		printf 'rule family="ipv4" source address="%s" destination NOT address="%s" masquerade\n' "$1" "$1"
	else
		printf 'rule priority="-30" family="ipv4" source address="%s" destination address="%s" accept\n' "$1" "$1"
		printf 'rule priority="-10" family="ipv4" source address="%s" reject\n' "$1"
	fi
}

# vpn_fw_policy_has succeeds when the policy of the hub on the container $1 holds every rule of vpn_fw_rules $2 $3 in both
# configurations; vpn_fw_policy_lacks when it holds none of them in either.
vpn_fw_policy_has() {
	for vf_l in '' --permanent; do
		vf_there=$(vpn_fw_cmd "$1" "$vf_l" --policy=qhost-vpn --list-rich-rules) || return 1
		vpn_fw_rules "$2" "${3:-}" | while IFS= read -r vf_rule; do
			printf '%s\n' "$vf_there" | grep -qxF -e "$vf_rule" || exit 1
		done || return 1
	done
}

vpn_fw_policy_lacks() {
	for vf_l in '' --permanent; do
		vf_there=$(vpn_fw_cmd "$1" "$vf_l" --policy=qhost-vpn --list-rich-rules 2>/dev/null) || vf_there=
		vpn_fw_rules "$2" "${3:-}" | while IFS= read -r vf_rule; do
			! printf '%s\n' "$vf_there" | grep -qxF -e "$vf_rule" || exit 1
		done || return 1
	done
}

# vpn_fw_same fails when the running and the permanent configuration of firewalld differ in the default zone, the direct
# rules or the policy of the hub. ufw has one configuration only.
vpn_fw_same() {
	vpn_rocky || return 0
	for vf_q in --list-ports --list-services --list-rich-rules '--direct --get-all-rules' '--info-policy=qhost-vpn' --get-policies; do
		if [ "$vf_q" = '--info-policy=qhost-vpn' ] && ! vpn_fw_cmd "$host" '' --get-policies | grep -qw qhost-vpn; then continue; fi
		# shellcheck disable=SC2086
		vf_run=$(vpn_fw_cmd "$host" '' $vf_q 2>&1 | sed 's/ (active)$//' | tr ' ' '\n' | sort)
		# shellcheck disable=SC2086
		vf_perm=$(vpn_fw_cmd "$host" --permanent $vf_q 2>&1 | sed 's/ (active)$//' | tr ' ' '\n' | sort)
		[ "$vf_run" = "$vf_perm" ] || fail "firewalld differs between running and permanent for $vf_q: running
$vf_run
permanent
$vf_perm"
	done
}

# vpn_fw_foreign_add sets rules in the running firewall only, vpn_fw_foreign_check requires them still there and only
# there, and takes them away again.
vpn_fw_foreign_add() {
	vpn_rocky || return 0
	vpn_fw_cmd "$host" '' "--add-rich-rule=$vpn_fw_foreign_rule" >/dev/null &&
		vpn_fw_cmd "$host" '' "--add-port=$vpn_fw_foreign_port" >/dev/null || fail 'cannot set rules in the running firewall only'
}

vpn_fw_foreign_check() {
	vpn_rocky || return 0
	vpn_fw_cmd "$host" '' --list-rich-rules | grep -qxF -e "$vpn_fw_foreign_rule" &&
		vpn_fw_cmd "$host" '' --list-ports | grep -qw "$vpn_fw_foreign_port" || fail "the reload lost rules of the running firewall only: $(vpn_fw_show)"
	if vpn_fw_cmd "$host" --permanent --list-rich-rules | grep -qxF -e "$vpn_fw_foreign_rule" ||
		vpn_fw_cmd "$host" --permanent --list-ports | grep -qw "$vpn_fw_foreign_port"; then
		fail 'the reload made a rule of the running firewall only permanent'
	fi
	vpn_fw_cmd "$host" '' "--remove-rich-rule=$vpn_fw_foreign_rule" >/dev/null &&
		vpn_fw_cmd "$host" '' "--remove-port=$vpn_fw_foreign_port" >/dev/null || fail 'cannot remove the rules of the running firewall'
}

# vpn_fw_hub fails unless the firewall opens the port $2 and forwards only inside the network $1.
vpn_fw_hub() {
	vpn_fw_port_open "$host" "$2" || fail "the firewall does not open $2/udp with the reason WireGuard: $(vpn_fw_show)"
	if ! vpn_rocky; then
		status=$(docker exec "$host" ufw status 2>&1)
		printf '%s\n' "$status" | grep -F 'ALLOW FWD' | grep -F "$1 on qhost0" | grep -qF '# WireGuard VPN forwarding' ||
			fail "ufw status does not show the forwarding rule inside $1 on qhost0: $status"
		docker exec "$host" grep -qF "route:allow any any $1 any $1 in_qhost0!out_qhost0" /etc/ufw/user.rules ||
			fail "user.rules lacks the forwarding rule: $(docker exec "$host" grep tuple /etc/ufw/user.rules)"
		return
	fi
	vpn_fw_policy_has "$host" "$1" || fail "the policy qhost-vpn lacks the forwarding rules inside $1: $(vpn_fw_show)"
	vpn_fw_policy_lacks "$host" "$1" internet || fail "the policy qhost-vpn lets the network into the internet: $(vpn_fw_show)"
	vpn_fw_zone
	if docker exec "$host" grep -qE '^(PostUp|PreDown)' "$vpn_conf"; then fail "$vpn_conf holds lines of the NAT under firewalld"; fi
}

# vpn_fw_zone fails unless the default zone names qhost0 and the policy qhost-vpn-guard is there from firewalld 2 on, and
# neither with an older one.
vpn_fw_zone() {
	vf_want=
	case $(docker exec "$host" firewall-cmd --version) in 0.* | 1.*) ;; *) vf_want=$(docker exec "$host" firewall-cmd --get-default-zone) ;; esac
	for vf_l in '' --permanent; do
		vf_zone=$(vpn_fw_cmd "$host" "$vf_l" --get-zone-of-interface=qhost0 2>/dev/null) || vf_zone=
		[ "$vf_zone" = "$vf_want" ] || fail "the interface qhost0 is in the zone '$vf_zone', want '$vf_want'"
		vf_guard=
		vpn_fw_cmd "$host" "$vf_l" --get-policies | tr ' ' '\n' | grep -qx qhost-vpn-guard && vf_guard=$vf_want
		[ "$vf_guard" = "$vf_want" ] || fail "the policy qhost-vpn-guard does not fit the version of firewalld: $(vpn_fw_show)"
	done
}

# vpn_fw_hub_gone fails when the firewall still holds something of the hub with the port $1.
vpn_fw_hub_gone() {
	if ! vpn_rocky; then
		status=$(docker exec "$host" ufw status 2>&1)
		if printf '%s' "$status" | grep -qE "$1/udp|WireGuard"; then fail "ufw still holds a rule of the hub after the removal: $status"; fi
		if docker exec "$host" grep -qF 'in_qhost0!out_qhost0' /etc/ufw/user.rules; then fail 'user.rules still holds the forwarding rule after the removal'; fi
		return 0
	fi
	vpn_fw_port_gone "$1" || fail "firewalld still holds the port $1 of the hub: $(vpn_fw_show)"
	for vf_l in '' --permanent; do
		if vpn_fw_cmd "$host" "$vf_l" --get-policies | grep -qw qhost-vpn; then fail "the policy qhost-vpn is still there: $(vpn_fw_show)"; fi
		if vpn_fw_cmd "$host" "$vf_l" --get-zone-of-interface=qhost0 >/dev/null 2>&1; then fail 'the interface qhost0 is still in a zone'; fi
		if vpn_fw_cmd "$host" "$vf_l" --direct --get-all-rules | grep -qF qhost0; then fail "a direct rule for qhost0 is still there: $(vpn_fw_show)"; fi
	done
}

# vpn_fw_translates succeeds when the firewall translates the traffic of the network 10.99.0.0/24 to the outside.
vpn_fw_translates() {
	if vpn_rocky; then
		! vpn_fw_policy_lacks "$host" 10.99.0.0/24 internet
	else
		docker exec "$host" iptables -w -t nat -S POSTROUTING | grep -qF -e '-s 10.99.0.0/24'
	fi
}

# vpn_fw_internet_on fails unless the hub forwards and translates the internet traffic of its devices.
vpn_fw_internet_on() {
	if vpn_rocky; then
		vpn_fw_policy_has "$host" 10.99.0.0/24 internet || fail "the policy qhost-vpn lacks the rules for the internet: $(vpn_fw_show)"
		if docker exec "$host" grep -q 'MASQUERADE' "$vpn_conf"; then fail "$vpn_conf holds NAT lines under firewalld"; fi
		vpn_fw_same
		return
	fi
	status=$(docker exec "$host" ufw status 2>&1)
	printf '%s\n' "$status" | grep -F 'ALLOW FWD' | grep -F '10.99.0.0/24' | grep -qF '# WireGuard VPN internet' || fail "ufw status lacks the route rule with its comment: $status"
	docker exec "$host" iptables -w -t nat -S POSTROUTING | grep -qF -e '-s 10.99.0.0/24 ! -o qhost0 -j MASQUERADE' ||
		fail "iptables holds no MASQUERADE rule for the network: $(docker exec "$host" iptables -w -t nat -S POSTROUTING 2>&1)"
	docker exec "$host" grep -q '^PostUp = iptables .*MASQUERADE' "$vpn_conf" || fail "$vpn_conf lacks the PostUp line of the NAT"
}

# vpn_fw_internet_there succeeds while the rule that lets devices into the internet stands.
vpn_fw_internet_there() {
	if vpn_rocky; then
		vpn_fw_policy_has "$host" 10.99.0.0/24 internet
	else
		docker exec "$host" ufw status | grep -qF 'WireGuard VPN internet'
	fi
}

# vpn_fw_internet_gone fails when something of the internet traffic of the devices is left.
vpn_fw_internet_gone() {
	if vpn_rocky; then
		vpn_fw_policy_lacks "$host" 10.99.0.0/24 internet || fail "the rules for the internet are still there after the last device with internet: $(vpn_fw_show)"
		vpn_fw_policy_has "$host" 10.99.0.0/24 || fail "the forwarding inside the network went with the internet: $(vpn_fw_show)"
		vpn_fw_same
		return
	fi
	if docker exec "$host" ufw status | grep -qF 'WireGuard VPN internet'; then fail 'the ufw route rule is still there after the last device with internet'; fi
	if docker exec "$host" iptables -w -t nat -S POSTROUTING | grep -qF -e '-s 10.99.0.0/24'; then fail 'the MASQUERADE rule is still there after the last device with internet'; fi
	if docker exec "$host" grep -q 'MASQUERADE' "$vpn_conf"; then fail "$vpn_conf still holds the NAT lines after the last device with internet"; fi
}

# vpn_other_start starts a machine of another network than the VPN, which answers the network through the hub, and lets
# the device $1 send its traffic for it into the tunnel. It runs on the Rocky Linux hosts only and sets vpn_other and vpn_other_ip.
vpn_other_start() {
	vpn_rocky || return 0
	vpn_other=$prefix-vpn-other
	docker run -d --name "$vpn_other" --label "$label" --network "$net" --privileged $(host_limits) "$(host_image)" sleep infinity >/dev/null ||
		fail 'cannot start the machine of another network'
	docker exec "$vpn_other" ip route add 10.99.0.0/24 via "$hub_ip" || fail 'cannot route the network of the VPN through the hub'
	vpn_other_ip=$(docker inspect -f "{{(index .NetworkSettings.Networks \"$net\").IPAddress}}" "$vpn_other") && [ -n "$vpn_other_ip" ] ||
		fail 'the machine of another network has no address'
	vpn_ping "$host" "$vpn_other_ip" || fail 'the hub does not reach the machine of another network'
	docker exec "$1" sh -c 'wg set qdev peer "$(wg show qdev peers)" allowed-ips "10.99.0.0/24,$1/32" && ip route add "$1/32" dev qdev' sh "$vpn_other_ip" ||
		fail 'cannot send the traffic for the other network into the tunnel'
}

vpn_other_remove() {
	vpn_rocky || return 0
	docker rm -f -v "$prefix-vpn-other" >/dev/null || fail 'cannot remove the machine of another network'
}

# vpn_ssh_world succeeds when the firewall lets everyone in on port 22.
vpn_ssh_world() {
	if vpn_rocky; then
		docker exec "$host" sh -c 'firewall-cmd --list-services | grep -qw ssh || firewall-cmd --list-ports | grep -qw 22/tcp'
	else
		docker exec "$host" ufw status | grep -Eq '^22/tcp( \(v6\))? +ALLOW +Anywhere'
	fi
}

# vpn_ssh_vpnrule succeeds when the firewall has the rule for the network of the VPN on port 22.
vpn_ssh_vpnrule() {
	if vpn_rocky; then
		docker exec "$host" firewall-cmd --list-rich-rules |
			grep -qxF 'rule family="ipv4" source address="10.99.0.0/24" port port="22" protocol="tcp" accept'
	else
		docker exec "$host" ufw status | grep -E '^22/tcp +ALLOW +10\.99\.0\.0/24' | grep -qF '# SSH from the VPN only'
	fi
}

# vpn_ssh_reason succeeds when the rule of the VPN carries its reason; ufw keeps it in the comment vpn_ssh_vpnrule reads.
vpn_ssh_reason() {
	vpn_rocky || return 0
	docker exec "$host" cat "$vpn_reasons" |
		jq -e 'any(.reasons[]; .port == 22 and .protocol == "tcp" and .reason == "SSH from the VPN only")' >/dev/null
}

# vpn_ssh_world_open lets everyone in on port 22; vpn_ssh_world_close takes that back on ufw, and on firewalld
# vpn_fw_restore does.
vpn_ssh_world_open() {
	if vpn_rocky; then
		vpn_fw_cmd "$host" '' --add-service=ssh >/dev/null && vpn_fw_cmd "$host" --permanent --add-service=ssh >/dev/null
	else
		docker exec "$host" ufw allow 22/tcp comment 'SSH server' >/dev/null
	fi
}

vpn_ssh_world_close() {
	vpn_rocky || docker exec "$host" ufw delete allow 22/tcp >/dev/null
}
