#!/bin/sh
# Section firewalld-containers: host apply firewall.containers on the simulated Rocky Linux host with firewalld running
# and Docker restarted after it, as at boot. A client container in the test network, outside the host, asks the
# published ports of containers. firewall.containers opens the port a container published before (reason 'published by
# Docker'), which stays reachable; a port published afterwards is blocked until firewall.open releases it with a
# reason; blocked stays blocked and released stays released after firewall-cmd --reload; a port released with a
# deadline is closed again by the revert service and blocked for the container; the undo removes the table
# inet qhost, its unit and its file and closes the port opened for Docker. The image has firewalld installed and
# stopped: the section starts it and, before it checks anything, puts back what it found: firewalld stopped with its
# folder, the files of qhost, the revert units, the unit and table of the firewall for containers, the containers, and
# Docker restarted without firewalld. It does not restart the host.
# It runs on the Rocky Linux hosts only; on Debian the unit does nothing.
# Needs install: the host service and the release. Uses the helpers fwd_save, fwd_restore, fwd_ports and fwd_taken_back
# of the section firewalld.
# Sourced by run.sh; defines only functions and constants.

fct_unit=qhost-firewall-containers.service
fct_file=/etc/qhost/firewall-containers.nft

# fct_until runs a command once a second until it succeeds, at most $1 times.
fct_until() {
	fct_n=$1
	shift
	until "$@" >/dev/null 2>&1; do
		fct_n=$((fct_n - 1))
		[ "$fct_n" -gt 0 ] || return 1
		sleep 1
	done
}

# fct_answers succeeds when the container answers the client outside the host on port $1 of the host.
fct_answers() {
	docker exec "$fct_client" curl -fsS -m 3 "http://$fct_ip:$1/" 2>/dev/null | grep -q '^demo '
}

# fct_outbound succeeds when a container on the host reaches the test registry in the test network.
fct_outbound() {
	docker exec "$host" docker run --rm "${backup_image:-}" timeout 4 bash -c "exec 3<>/dev/tcp/$fct_reg/443"
}

# fct_diagnosis prints a short diagnosis: the tables, the table of qhost, the zone, the unit and the containers.
fct_diagnosis() {
	docker exec "$host" sh -c "nft list tables; nft list table inet qhost; echo zone running: \$(firewall-cmd --list-ports)
		echo zone permanent: \$(firewall-cmd --permanent --list-ports); systemctl status $fct_unit --no-pager | head -n 8
		docker ps --format '{{.Names}} {{.Ports}}'" 2>&1 | head -n 60
}

# fct_finding adds the finding $2 of the phase $1 to $fct_bad and keeps the diagnosis of the first one.
fct_finding() {
	fct_bad="$fct_bad
- $1: $2"
	[ -n "$fct_diag" ] || fct_diag=$(fct_diagnosis)
}

# fct_expect checks for the phase $1 that port $3 answers the client outside the host ($2 open) or does not ($2 shut).
fct_expect() {
	if [ "$2" = open ]; then
		fct_until 15 fct_answers "$3" || fct_finding "$1" "the port $3 does not answer the client outside the host"
	elif fct_answers "$3"; then
		fct_finding "$1" "the port $3, not released, answers the client outside the host"
	fi
}

# fct_released succeeds when the live table releases port $1 for TCP; with the argument file, its file does.
fct_released() {
	if [ "${2:-}" = file ]; then
		docker exec "$host" grep -qE "elements = \\{.*\\b$1\\b" "$fct_file"
	else
		docker exec "$host" sh -c "nft list set inet qhost released_tcp | grep -qE 'elements = \\{.*\\b$1\\b'"
	fi
}

# fct_apply runs the action $@ of qhost host apply; its output is in $fct_out, its code in $fct_rc.
fct_apply() {
	fct_rc=0
	fct_out=$(as_admin "sudo qhost --output json host apply $* --confirm 2>&1") || fct_rc=$?
}

# fct_restore puts back what the section found, so a failed check leaves nothing to the later sections.
fct_restore() {
	docker rm -f "$fct_client" >/dev/null 2>&1 || true
	docker exec "$host" sh -c "docker rm -f $fct_app_a $fct_app_b >/dev/null 2>&1
		systemctl disable --now $fct_unit >/dev/null 2>&1; rm -f /etc/systemd/system/$fct_unit $fct_file
		systemctl reset-failed $fct_unit >/dev/null 2>&1; nft delete table inet qhost >/dev/null 2>&1; true"
	fwd_restore
	docker exec "$host" systemctl restart docker >/dev/null 2>&1 || true
	fct_until 60 docker exec "$host" docker info || true
}

# fct_setup_fail puts back what the section found and fails with $1.
fct_setup_fail() {
	fct_restore
	fail "$1"
}

scenario_firewalld_containers() {
	[ "${host_os:-debian}" != debian ] || { log 'scenario: firewalld-containers runs on the Rocky Linux hosts only'; return 0; }
	step 'firewall.containers under firewalld: published ports stay, new ones are blocked until released, reload and deadline, undo'
	fct_a=18083 fct_b=18084 fct_c=18085 fct_bad= fct_diag=
	fct_client=$prefix-fct-client fct_app_a=$prefix-fct-a fct_app_b=$prefix-fct-b
	fct_reason='e2e container port' fct_image="registry.$domain/demo/app:1.0.0"
	fwd_save
	docker exec "$host" systemctl start firewalld >/dev/null 2>&1 || fct_setup_fail 'firewalld could not be started on the simulated host'
	fct_until 30 docker exec "$host" firewall-cmd --state || fct_setup_fail 'firewalld does not run on the simulated host'
	# Docker sets up its rules for firewalld when it starts; at boot it starts after firewalld.
	docker exec "$host" systemctl restart docker >/dev/null 2>&1 || fct_setup_fail 'Docker could not be restarted after firewalld'
	fct_until 60 docker exec "$host" docker info || fct_setup_fail 'Docker does not run after its restart under firewalld'
	docker run -d --name "$fct_client" --label "$label" --network "$net" "$(host_image)" sleep infinity >/dev/null ||
		fct_setup_fail 'cannot start the client container outside the host'
	docker exec "$host" docker run -d --name "$fct_app_a" -p "$fct_a:8080" "$fct_image" >/dev/null ||
		fct_setup_fail 'cannot start the container that publishes the first port'
	fct_ip=$(docker inspect -f "{{(index .NetworkSettings.Networks \"$net\").IPAddress}}" "$host")
	fct_reg=$(docker inspect -f "{{(index .NetworkSettings.Networks \"$net\").IPAddress}}" "$prefix-registry")
	[ -n "$fct_ip" ] && [ -n "$fct_reg" ] || fct_setup_fail 'the simulated host or the registry has no address in the test network'
	fct_until 20 fct_answers "$fct_a" || fct_setup_fail "the published port $fct_a does not answer the client outside the host before the setup: $(fct_diagnosis)"

	fct_apply firewall.containers
	fct_cont_id=$(json_value "$(printf '%s' "$fct_out" | tr -d ' \n')" journal_id)
	[ "$fct_rc" -eq 0 ] && [ -n "$fct_cont_id" ] || fct_finding 'firewall.containers' "the setup failed: $fct_out"
	for p in "$(fwd_ports)" "$(fwd_ports permanent)"; do
		printf '%s' "$p" | grep -qw "$fct_a/tcp" || fct_finding 'firewall.containers' "the port $fct_a of the running container is not open in both configurations: $p"
	done
	docker exec "$host" cat /etc/qhost/port-reasons.json 2>&1 | jq -e --argjson p "$fct_a" \
		'[.reasons[] | select(.port == $p and .protocol == "tcp" and .reason == "published by Docker")] | length == 1' >/dev/null ||
		fct_finding 'firewall.containers' "the file of reasons does not hold the reason 'published by Docker' for $fct_a"
	[ "$(docker exec "$host" systemctl is-active "$fct_unit" 2>&1)" = active ] && [ "$(docker exec "$host" systemctl is-enabled "$fct_unit" 2>&1)" = enabled ] ||
		fct_finding 'firewall.containers' "the unit $fct_unit is not active and enabled"
	fct_released "$fct_a" || fct_finding 'firewall.containers' "the live table does not release $fct_a"
	fct_list=$(docker exec "$host" cat /etc/qhost-deploy/firewall-ports.json 2>&1)
	printf '%s' "$fct_list" | jq -e '.format == 2 and .container_firewall == true' >/dev/null ||
		fct_finding 'firewall.containers' "the list of open ports is not format 2 with container_firewall true: $fct_list"
	fct_expect 'a port published before the setup' open "$fct_a"
	fct_outbound || fct_finding 'firewall.containers' "a container on the host does not reach the registry $fct_reg:443 in the test network"

	docker exec "$host" docker run -d --name "$fct_app_b" -p "$fct_b:8080" -p "$fct_c:8080" "$fct_image" >/dev/null ||
		fct_finding 'new container' 'cannot start the container that publishes the two new ports'
	fct_expect 'ports published after the setup' shut "$fct_b"
	fct_expect 'ports published after the setup' shut "$fct_c"
	fct_apply firewall.open "$fct_b" tcp "'$fct_reason'"
	[ "$fct_rc" -eq 0 ] || fct_finding 'firewall.open' "failed: $fct_out"
	fct_expect 'after firewall.open' open "$fct_b"
	fct_expect 'after firewall.open' shut "$fct_c"
	fct_released "$fct_b" file || fct_finding 'firewall.open' "the file of the table does not release $fct_b"

	fct_reload=$(docker exec "$host" firewall-cmd --reload 2>&1) || fct_finding 'reload of firewalld' "firewall-cmd --reload failed: $fct_reload"
	fct_expect 'after firewall-cmd --reload' open "$fct_a"
	fct_expect 'after firewall-cmd --reload' open "$fct_b"
	fct_expect 'after firewall-cmd --reload' shut "$fct_c"
	fct_released "$fct_b" || fct_finding 'reload of firewalld' "the live table lost $fct_b"

	fct_apply firewall.open "$fct_c" tcp "'$fct_reason'" --revert-after 1m
	fct_rev_id=$(json_value "$(printf '%s' "$fct_out" | tr -d ' \n')" journal_id)
	if [ "$fct_rc" -eq 0 ] && [ -n "$fct_rev_id" ]; then
		fct_expect 'before the deadline' open "$fct_c"
		fct_until 100 fwd_taken_back "$fct_c" "$fct_rev_id" || fct_finding 'deadline' "the port $fct_c was not taken back in 100 s: running '$(fwd_ports)', permanent '$(fwd_ports permanent)'"
		fct_expect 'after the deadline' shut "$fct_c"
		fct_expect 'after the deadline' open "$fct_b"
		! fct_released "$fct_c" || fct_finding 'deadline' "the live table still releases $fct_c"
		! fct_released "$fct_c" file || fct_finding 'deadline' "the file of the table still releases $fct_c"
	else
		fct_finding 'firewall.open with a deadline' "failed: $fct_out"
	fi
	fct_failed=$(docker exec "$host" systemctl list-units --failed --plain --no-legend 'qhost-revert-*' 2>&1)
	[ -z "$fct_failed" ] || fct_finding 'deadline' "a revert service is in the failed state: $fct_failed"

	fct_undo_rc=0
	fct_undo_out=$(as_admin "sudo qhost --output json host undo $fct_cont_id --confirm 2>&1") || fct_undo_rc=$?
	[ "$fct_undo_rc" -eq 0 ] || fct_finding 'undo' "failed: $fct_undo_out"
	! docker exec "$host" nft list table inet qhost >/dev/null 2>&1 || fct_finding 'undo' 'the table inet qhost is still loaded'
	fct_list=$(docker exec "$host" cat /etc/qhost-deploy/firewall-ports.json 2>&1)
	printf '%s' "$fct_list" | jq -e '.format == 2 and .container_firewall == false' >/dev/null ||
		fct_finding 'undo' "the list of open ports is not format 2 with container_firewall false: $fct_list"
	docker exec "$host" sh -c "test ! -e /etc/systemd/system/$fct_unit && test ! -e $fct_file" || fct_finding 'undo' 'the unit or the file of the table is still there'
	for p in "$(fwd_ports)" "$(fwd_ports permanent)"; do
		! printf '%s' "$p" | grep -qw "$fct_a/tcp" || fct_finding 'undo' "the port $fct_a opened for Docker is still open: $p"
		printf '%s' "$p" | grep -qw "$fct_b/tcp" || fct_finding 'undo' "the port $fct_b opened with firewall.open was closed: $p"
	done
	docker exec "$host" cat /etc/qhost/port-reasons.json 2>&1 | jq -e --argjson p "$fct_a" '[.reasons[] | select(.port == $p)] | length == 0' >/dev/null ||
		fct_finding 'undo' "the file of reasons still holds a reason for $fct_a"
	# Without the table firewalld accepts every connection Docker redirects: the closed port answers again.
	fct_expect 'after the undo' open "$fct_c"

	fct_restore
	fct_after=$(docker exec "$host" sh -c "systemctl is-active firewalld; systemctl is-active docker; nft list table inet qhost >/dev/null 2>&1 && echo table
		test -e /etc/systemd/system/$fct_unit && echo unit; test -e $fct_file && echo file; docker ps -aq --filter name=$prefix-fct-" 2>&1 | tr '\n' ' ')

	[ -z "$fct_bad" ] || fail "firewall.containers under firewalld:$fct_bad
diagnosis at the first finding:
$fct_diag"
	[ "$fct_after" = 'inactive active ' ] || fail "the section did not put back the host it found (firewalld stopped, Docker running, no table, unit, file or container): $fct_after"
	log "scenario: firewall.containers kept $fct_a, blocked $fct_b and $fct_c until firewall.open, kept the state after a reload of firewalld, took $fct_c back at its deadline and the undo removed the table, the unit and the file"
}
