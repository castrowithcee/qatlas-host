#!/bin/sh
# Section firewalld: host apply firewall.open and firewall.close on the simulated Rocky Linux host with firewalld
# running. A port opened with a reason is in the running and in the permanent configuration of the default zone, its
# reason is in /etc/qhost/port-reasons.json and the list of open ports, and host firewall shows firewalld as led with the
# reason; closing it and the undo of the closing bring it back with its reason; the SSH port is not closed; a port
# opened with a deadline is taken back in both configurations by the revert service of the root helper; the firewall
# for containers is refused. The image has firewalld installed and stopped: the section starts it and, before it checks
# anything, puts back what it found: the service, the folder /etc/firewalld, both files of qhost and the revert units.
# It runs on the Rocky Linux hosts only; on Debian the unit does nothing.
# Needs install: the host service and the release.
# Sourced by run.sh; defines only functions and constants.

# fwd_ports prints the ports of the default zone in the running configuration, or with the argument permanent in the
# permanent one.
fwd_ports() {
	docker exec "$host" sh -c "firewall-cmd ${1:+--$1} --list-ports" || true
}

# fwd_restore puts back what the section found, from the copies fwd_save made: firewalld stopped, its folder, the two
# files of qhost, the folder /etc/qhost and the units of the revert, so a failed check leaves nothing to the later sections.
fwd_restore() {
	docker exec "$host" sh -c "systemctl stop firewalld >/dev/null 2>&1
		rm -rf /etc/firewalld && cp -a $fwd_dir/firewalld /etc/firewalld
		for f in /etc/qhost/port-reasons.json /etc/qhost-deploy/firewall-ports.json; do
			rm -f \$f; test -e $fwd_dir/\$(basename \$f) && cp -a $fwd_dir/\$(basename \$f) \$f
		done
		test -e $fwd_dir/qhost-dir || rmdir /etc/qhost 2>/dev/null
		for t in /etc/systemd/system/qhost-revert-*.timer; do systemctl stop \$(basename \$t) >/dev/null 2>&1; done
		rm -f /etc/systemd/system/qhost-revert-* /etc/systemd/system/timers.target.wants/qhost-revert-*
		systemctl daemon-reload; systemctl reset-failed 'qhost-revert-*' >/dev/null 2>&1; true"
}

# fwd_save copies what fwd_restore puts back into a folder of the host.
fwd_save() {
	fwd_dir=$(docker exec "$host" mktemp -d) || fail 'no folder for the state of the simulated host'
	docker exec "$host" sh -c "cp -a /etc/firewalld $fwd_dir/firewalld
		for f in /etc/qhost/port-reasons.json /etc/qhost-deploy/firewall-ports.json; do test -e \$f && cp -a \$f $fwd_dir/; done
		test -d /etc/qhost && touch $fwd_dir/qhost-dir; mkdir -p /etc/qhost" || fail 'the state of the simulated host could not be saved'
}

# fwd_taken_back succeeds when the deadline revert of the order $2 is done: the port $1 is in neither configuration
# and the timer is gone.
fwd_taken_back() {
	! fwd_ports | grep -qw "$1/tcp" && ! fwd_ports permanent | grep -qw "$1/tcp" && ! docker exec "$host" test -e "/etc/systemd/system/qhost-revert-$2.timer"
}

scenario_firewalld() {
	[ "${host_os:-debian}" != debian ] || { log 'scenario: firewalld runs on the Rocky Linux hosts only'; return 0; }
	step 'firewalld runs, and a port is opened with a reason, closed, the closing undone, and a port taken back at its deadline'
	fwd_port=18090 fwd_rev=18091 fwd_reason='e2e demo web port'
	fwd_save
	docker exec "$host" systemctl start firewalld >/dev/null 2>&1 || { fwd_restore; fail 'firewalld could not be started on the simulated host'; }
	wait_for 'firewalld to run' 30 docker exec "$host" firewall-cmd --state
	none_rc=0 open_rc=0 ssh_rc=0 close_rc=0 undo_rc=0 cont_rc=0 rev_rc=0
	none_out=$(as_admin "sudo qhost host apply firewall.open $fwd_port tcp '' --confirm 2>&1") || none_rc=$?
	open_out=$(as_admin "sudo qhost --output json host apply firewall.open $fwd_port tcp '$fwd_reason' --confirm 2>&1") || open_rc=$?
	run_open=$(fwd_ports) perm_open=$(fwd_ports permanent)
	reasons_open=$(docker exec "$host" cat /etc/qhost/port-reasons.json 2>&1) || true
	list_open=$(docker exec "$host" cat /etc/qhost-deploy/firewall-ports.json 2>&1) || true
	report=$(as_admin 'sudo qhost --output json host firewall 2>&1') || true
	# The service ssh of the zone opens port 22, which qhost never closes; listed as a port too, the guard for the SSH
	# port is what refuses it.
	docker exec "$host" firewall-cmd --add-port=22/tcp >/dev/null 2>&1 || true
	ssh_out=$(as_admin 'sudo qhost host apply firewall.close 22 tcp --confirm 2>&1') || ssh_rc=$?
	docker exec "$host" firewall-cmd --remove-port=22/tcp >/dev/null 2>&1 || true
	close_out=$(as_admin "sudo qhost --output json host apply firewall.close $fwd_port tcp --confirm 2>&1") || close_rc=$?
	run_closed=$(fwd_ports) perm_closed=$(fwd_ports permanent)
	close_id=$(json_value "$(printf '%s' "$close_out" | tr -d ' \n')" journal_id)
	undo_out=$(as_admin "sudo qhost --output json host undo $close_id --confirm 2>&1") || undo_rc=$?
	run_undo=$(fwd_ports) perm_undo=$(fwd_ports permanent)
	reasons_undo=$(docker exec "$host" cat /etc/qhost/port-reasons.json 2>&1) || true
	cont_out=$(as_admin 'sudo qhost host apply firewall.containers --confirm 2>&1') || cont_rc=$?
	rev_out=$(as_admin "sudo qhost --output json host apply firewall.open $fwd_rev tcp 'e2e deadline port' --revert-after 1m --confirm 2>&1") || rev_rc=$?
	rev_id=$(json_value "$(printf '%s' "$rev_out" | tr -d ' \n')" journal_id)
	run_rev=$(fwd_ports)
	if [ "$rev_rc" -eq 0 ] && [ -n "$rev_id" ]; then
		wait_for 'the deadline revert to reach firewalld' 90 fwd_taken_back "$fwd_rev" "$rev_id"
	fi
	units=$(docker exec "$host" journalctl -u "qhost-revert-$rev_id.service" --no-pager -o cat 2>&1) || true
	failed=$(docker exec "$host" systemctl list-units --failed --plain --no-legend 'qhost-revert-*' 2>&1)
	rev_gone=$(fwd_ports; fwd_ports permanent)
	rev_list=$(docker exec "$host" cat /etc/qhost-deploy/firewall-ports.json 2>&1) || true
	journal_out=$(as_admin 'sudo qhost --output json host journal 2>&1') || true
	fwd_restore
	fwd_after=$(docker exec "$host" systemctl is-active firewalld 2>&1) || true

	[ "$none_rc" -ne 0 ] && printf '%s' "$none_out" | grep -q 'reason is required' || fail "firewall.open without a reason was not refused: $none_out"
	[ "$open_rc" -eq 0 ] && printf '%s' "$open_out" | grep -q '"result": *"applied"' || fail "firewall.open failed: $open_out"
	for p in "$run_open" "$perm_open"; do
		printf '%s' "$p" | grep -qw "$fwd_port/tcp" || fail "the opening is not in both configurations of firewalld: running '$run_open', permanent '$perm_open'"
	done
	printf '%s' "$reasons_open" | jq -e --argjson p "$fwd_port" --arg r "$fwd_reason" \
		'[.reasons[] | select(.port == $p and .protocol == "tcp" and .reason == $r)] | length == 1' >/dev/null ||
		fail "the file of reasons does not hold the reason: $reasons_open"
	printf '%s' "$list_open" | jq -e --argjson p "$fwd_port" --arg r "$fwd_reason" \
		'.format == 2 and .container_firewall == false and ([.ports[] | select(.port == $p and .protocol == "tcp" and .reason == $r)] | length == 1)' >/dev/null ||
		fail "the list of open ports does not hold the port with its reason: $list_open"
	printf '%s' "$report" | jq -e --argjson p "$fwd_port" --arg r "$fwd_reason" \
		'.kind == "firewalld" and .control == "can-lead" and ([.ports[] | select(.port == $p and .reason == $r)] | length == 1)' >/dev/null ||
		fail "host firewall does not show firewalld as led with the reason: $report"
	[ "$ssh_rc" -ne 0 ] && printf '%s' "$ssh_out" | grep -q 'SSH' || fail "closing the SSH port was not refused: $ssh_out"
	[ "$close_rc" -eq 0 ] || fail "firewall.close failed: $close_out"
	for p in "$run_closed" "$perm_closed"; do
		! printf '%s' "$p" | grep -qw "$fwd_port/tcp" || fail "the closing left the port in a configuration: running '$run_closed', permanent '$perm_closed'"
	done
	[ "$undo_rc" -eq 0 ] || fail "undo of the closing failed: $undo_out"
	for p in "$run_undo" "$perm_undo"; do
		printf '%s' "$p" | grep -qw "$fwd_port/tcp" || fail "undo of the closing did not bring the port back to both configurations: running '$run_undo', permanent '$perm_undo'"
	done
	printf '%s' "$reasons_undo" | jq -e --argjson p "$fwd_port" --arg r "$fwd_reason" \
		'[.reasons[] | select(.port == $p and .reason == $r)] | length == 1' >/dev/null || fail "undo of the closing did not bring the reason back: $reasons_undo"
	[ "$cont_rc" -ne 0 ] && printf '%s' "$cont_out" | grep -q 'firewalld' || fail "firewall.containers was not refused under firewalld: $cont_out"
	[ "$rev_rc" -eq 0 ] && [ -n "$rev_id" ] || fail "the opening with a deadline was not made: $rev_out"
	printf '%s' "$run_rev" | grep -qw "$fwd_rev/tcp" || fail "the port with a deadline was not open before the deadline: $run_rev"
	! printf '%s' "$rev_gone" | grep -qw "$fwd_rev/tcp" || fail "the deadline left the port in a configuration: $rev_gone"
	printf '%s' "$rev_list" | jq -e --argjson p "$fwd_rev" '[.ports[] | select(.port == $p)] | length == 0' >/dev/null ||
		fail "the list of open ports still holds the port taken back: $rev_list"
	# The revert removes its own unit file while it runs, so systemd may not log a line of success; a failure it logs.
	! printf '%s' "$units" | grep -q 'Failed with result' || fail "the revert service failed: $units"
	printf '%s' "$journal_out" | jq -e --arg id "$rev_id" '[.. | objects | select(.id? == $id)][0].result == "undone"' >/dev/null ||
		fail "the journal does not show $rev_id as undone: $journal_out"
	[ -z "$failed" ] || fail "a revert service is in the failed state: $failed"
	[ "$fwd_after" = inactive ] || fail "firewalld was not put back to stopped: $fwd_after"
	log "scenario: firewall.open put $fwd_port in both configurations of firewalld with its reason, the closing and the undo restored it, the deadline took $fwd_rev back, firewall.containers was refused"
}
