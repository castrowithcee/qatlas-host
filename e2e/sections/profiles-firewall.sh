#!/bin/sh
# Part of section profiles and of section firewalld: a profile wants the firewall on and no port open. Without sudo qhost
# profile compare only says that root is needed. While no firewall leads the host, the only step is to turn one on, on
# every simulated host. Then ufw on Debian, and firewalld in the section firewalld, lead with a port opened by hand: the
# comparison names it with its reason and a step that closes it, and notes the port of SSH, for which there is no step.
# sudo qhost profile apply shows the port and changes nothing without --confirm; with it the port is closed, a client
# outside the host still reaches SSH, and the undo opens the port again with its reason. The host has Docker, so the run
# can turn the firewall for containers on too, which is undone as well. A missing port of the profile is opened and an
# open one gets its missing reason. The scenarios put the firewall, the list of open ports and the profile folder back.
# Uses the helpers of the sections profiles (pf_*), access (fwp_restore, fwc_reach) and firewalld (fwd_*).
# Sourced by run.sh; defines only functions and constants.

pff_list=/etc/qhost-deploy/firewall-ports.json pff_save=/var/tmp/e2e-firewall-ports-before
pff_port=18093 pff_more=18094 pff_reason='e2e port by hand'

# pff_row prints the row of the block firewall, compared as root.
pff_row() {
	as_admin 'sudo qhost --output json profile compare 2>/dev/null' | jq -c '.[] | select(.block == "firewall")'
}

# pff_assign gives the base a profile with the ports $1, as YAML in one line.
pff_assign() {
	as_admin "printf 'format: 1\nfirewall: {ports: [$1]}\n' >~/e2e-profile-firewall.yaml" || fail 'cannot write the invented profile'
	out=$(as_admin 'sudo qhost profile assign base ~/e2e-profile-firewall.yaml --confirm 2>&1') || fail "profile assign failed: $out"
}

# pff_client starts a container outside the simulated host, whose packets pass its firewall like those of the internet.
pff_client() {
	fwc_client=$prefix-pff-client
	docker rm -f "$fwc_client" >/dev/null 2>&1 || true
	docker run -d --name "$fwc_client" --label "$label" --network "$net" "$(host_image)" sleep infinity >/dev/null || fail 'cannot start the client container'
	fwc_ip=$(docker inspect -f "{{(index .NetworkSettings.Networks \"$net\").IPAddress}}" "$host")
	[ -n "$fwc_ip" ] || fail 'the simulated host has no address in the test network'
}

# pff_keep keeps the list of open ports as it was found.
pff_keep() {
	docker exec "$host" sh -c "rm -f '$pff_save'; if [ -e '$pff_list' ]; then cp -a '$pff_list' '$pff_save'; fi" || fail 'cannot keep the list of open ports'
}

# pff_open succeeds when the firewall lets everyone in on the port $1: ufw on Debian, firewalld in both configurations else.
pff_open() {
	if [ "$host_os" = debian ]; then
		ssh_port_ufw_has "$1"
	else
		fwd_ports | grep -qw "$1/tcp" && fwd_ports permanent | grep -qw "$1/tcp"
	fi
}

# pff_prove runs with a firewall that leads the host, SSH open and the port $pff_port opened by hand with $pff_reason.
pff_prove() {
	step 'a port opened by hand is a difference with a step that closes it, and the port of SSH is only noted'
	out=$(pff_row)
	printf '%s' "$out" | jq -e --arg p "$pff_port" --arg r "$pff_reason" '.status == "differs" and
		([.steps[]? | select(.action == "firewall.close")] | length == 1 and .[0].args == [$p, "tcp"] and .[0].port.reason == $r) and
		([.steps[]?.action] - ["firewall.close", "firewall.containers"] == []) and (.message | contains("22/tcp (SSH)"))' >/dev/null ||
		fail "the comparison does not plan to close the port $pff_port alone: $out"

	step 'profile apply names the port and its reason, changes nothing without --confirm, and then closes it while SSH stays reachable'
	if out=$(as_admin 'sudo qhost profile apply firewall 2>&1'); then fail "profile apply without --confirm succeeded: $out"; fi
	printf '%s' "$out" | grep -q "Port $pff_port (tcp) closes: reason \"$pff_reason\"" || fail "profile apply does not name the port and its reason: $out"
	pff_open "$pff_port" || fail 'profile apply without --confirm closed the port'
	out=$(as_admin 'sudo qhost --output json profile apply firewall --confirm 2>&1') || fail "profile apply failed: $out"
	if pff_open "$pff_port"; then fail "the port $pff_port is still open after profile apply: $out"; fi
	fwc_reach 22 || fail 'SSH cannot be reached from outside after profile apply'
	pff_row | jq -e '[.steps[]? | select(.action == "firewall.close")] == []' >/dev/null || fail "a port to close is left: $(pff_row)"

	step 'the undo opens the port again with its reason'
	pf_undo firewall.close
	pff_open "$pff_port" || fail "the undo did not open the port $pff_port again"
	pff_row | jq -e --arg r "$pff_reason" '[.steps[]? | select(.port.reason == $r)] | length == 1' >/dev/null || fail "the undo did not bring the reason back: $(pff_row)"

	step 'a port the profile names is opened with its reason, and an open one without a reason gets it'
	pff_assign "{port: $pff_port, reason: e2e first port}, {port: $pff_more, reason: e2e second port}"
	if [ "$host_os" = debian ]; then
		docker exec "$host" ufw allow "$pff_port/tcp" comment '' >/dev/null 2>&1 || fail 'cannot take the comment of the rule away'
	else
		docker exec "$host" rm -f /etc/qhost/port-reasons.json || fail 'cannot take the file of reasons away'
	fi
	out=$(pff_row)
	printf '%s' "$out" | jq -e --arg a "$pff_port" --arg b "$pff_more" '[.steps[]? | select(.action != "firewall.containers") | [.action] + .args] ==
		[["firewall.open", $b, "tcp", "e2e second port"], ["firewall.reason-set", $a, "tcp", "e2e first port"]]' >/dev/null ||
		fail "the comparison does not plan the missing port and the missing reason: $out"
	out=$(as_admin 'sudo qhost --output json profile apply firewall --confirm 2>&1') || fail "profile apply failed: $out"
	pff_open "$pff_more" || fail "profile apply did not open the port $pff_more: $out"
	pff_row | jq -e '(.steps // []) == []' >/dev/null || fail "steps are left after profile apply: $(pff_row)"
	pf_undo firewall.reason-set
	pf_undo firewall.open
	if pff_open "$pff_more"; then fail "the undo left the port $pff_more open"; fi
	pff_open "$pff_port" || fail "the undo of the reason closed the port $pff_port"
}

# pff_containers_off takes back the firewall for containers where a run of this file turned it on.
pff_containers_off() {
	pff_id=$(as_admin 'sudo qhost --output json host journal 2>/dev/null' |
		jq -r '[.. | objects | select(.action? == "firewall.containers" and .result? == "applied" and .reversible? == true)][0].id // empty') || true
	[ -z "$pff_id" ] || as_admin "sudo qhost host undo $pff_id --confirm" >/dev/null 2>&1 || true
}

# pff_back puts back what the scenario changed, also after a failed check.
pff_back() {
	pff_rc=$?
	tui_tmux kill-server >/dev/null 2>&1 || true
	docker rm -f "$prefix-pff-client" >/dev/null 2>&1 || true
	if [ "$host_os" = debian ]; then
		pff_containers_off
		fwp_restore || true
		docker exec "$host" sh -c "if [ -e '$pff_save' ]; then mv '$pff_save' '$pff_list'; fi" || true
	fi
	pf_restore
	return "$pff_rc"
}

scenario_profile_firewall() {
	pf_restore
	pf_prepare
	pff_keep
	trap 'pff_back' EXIT
	pff_assign ''

	step 'the firewall is compared as root only, and while none leads the host the only step turns one on'
	[ "$(pf_status firewall)" = needs-root ] || fail "firewall is '$(pf_status firewall)' without sudo, want needs-root"
	out=$(pff_row)
	printf '%s' "$out" | jq -e '.status == "differs" and ([.steps[]?.action] - ["firewall.enable"] == [])' >/dev/null || fail "the comparison of a host without a firewall: $out"

	if [ "$host_os" = debian ]; then
		pff_client
		docker exec "$host" sh -c "ufw allow 22/tcp comment 'e2e ssh' && ufw allow $pff_port/tcp comment '$pff_reason' && ufw --force enable" >/dev/null 2>&1 ||
			fail 'ufw could not be turned on on the simulated host'
		pff_prove

		step 'Platform > Profiles shows the port after its comparison with sudo'
		pff_assign ''
		tui_tmux kill-server >/dev/null 2>&1 || true
		tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
			fail 'cannot start tmux for the interface'
		tui_wait "$tui_icon_overview Overview" 30
		tui_area platform/profiles
		tui_wait 'Only root can read this' 20
		tui_send v
		tui_wait "$pff_port/tcp" 30
		tui_send q
		tui_wait 'qhost-exit=0' 10
	else
		log 'scenario: the firewall of a profile under firewalld is proved by the section firewalld'
	fi
	trap - EXIT
	pff_back
	log 'scenario: a profile named the port opened by hand, closed it after the confirmation while SSH stayed reachable, and the undo opened it again'
}

# pff_back_firewalld is pff_back for the section firewalld.
pff_back_firewalld() {
	pff_rc=$?
	docker rm -f "$prefix-pff-client" >/dev/null 2>&1 || true
	pff_containers_off
	fwd_restore
	pf_restore
	return "$pff_rc"
}

scenario_firewalld_profile() {
	[ "${host_os:-debian}" != debian ] || { log 'scenario: firewalld runs on the Rocky Linux hosts only'; return 0; }
	pf_restore
	pf_prepare
	fwd_save
	trap 'pff_back_firewalld' EXIT
	docker exec "$host" systemctl start firewalld >/dev/null 2>&1 || fail 'firewalld could not be started on the simulated host'
	wait_for 'firewalld to run' 30 docker exec "$host" firewall-cmd --state
	pff_client
	pff_assign ''
	docker exec "$host" sh -c "firewall-cmd --add-port=$pff_port/tcp && firewall-cmd --permanent --add-port=$pff_port/tcp" >/dev/null 2>&1 ||
		fail "cannot open the port $pff_port by hand"
	out=$(as_admin "sudo qhost host apply firewall.reason-set $pff_port tcp '$pff_reason' --confirm 2>&1") || fail "firewall.reason-set failed: $out"
	pff_prove
	trap - EXIT
	pff_back_firewalld
	[ "$(docker exec "$host" systemctl is-active firewalld 2>&1)" = inactive ] || fail 'firewalld was not put back to stopped'
	log 'scenario: a profile closed the port opened by hand in both configurations of firewalld, SSH stayed reachable, and the undo opened it again'
}
