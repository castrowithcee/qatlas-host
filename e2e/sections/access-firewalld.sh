#!/bin/sh
# Part of section access: the steps with a firewall on the Rocky Linux hosts, with firewalld in place of ufw. They prove
# what the sections firewalld and firewalld-containers leave open: the undo of an opening, a closing with a deadline
# that is taken back, and the refusal to take nftables over on a host without ufw. Uses the helpers of the section
# firewalld (fwd_*) and of access.sh (fwt_*).
# Sourced by run.sh; defines only functions and constants.

# fwa_open_in_both succeeds when port $1 is open in the running and in the permanent configuration of the default zone.
fwa_open_in_both() {
	fwd_ports | grep -qw "$1/tcp" && fwd_ports permanent | grep -qw "$1/tcp"
}

# fwa_on keeps the state of the host and starts firewalld.
fwa_on() {
	fwd_save
	docker exec "$host" systemctl start firewalld >/dev/null 2>&1 || { fwd_restore; fail 'firewalld could not be started on the simulated host'; }
	wait_for 'firewalld to run' 30 docker exec "$host" firewall-cmd --state
}

# fwa_open proves that the undo of firewall.open takes the port out of firewalld, the list and the reasons.
fwa_open() {
	step 'firewalld is on, a port is opened with a reason and the opening is undone'
	fwa_port=18082
	fwa_on
	open_rc=0 undo_rc=0
	open_out=$(as_admin "sudo qhost --output json host apply firewall.open $fwa_port tcp 'e2e demo web port' --confirm 2>&1") || open_rc=$?
	open_both=yes
	fwa_open_in_both "$fwa_port" || open_both=''
	open_id=$(json_value "$(printf '%s' "$open_out" | tr -d ' \n')" journal_id)
	undo_out=$(as_admin "sudo qhost --output json host undo $open_id --confirm 2>&1") || undo_rc=$?
	after=$(fwd_ports; fwd_ports permanent)
	list_after=$(docker exec "$host" cat /etc/qhost-deploy/firewall-ports.json 2>&1) || true
	reasons_after=$(docker exec "$host" cat /etc/qhost/port-reasons.json 2>&1) || true
	fwd_restore

	[ "$open_rc" -eq 0 ] && [ -n "$open_both" ] || fail "firewall.open did not open $fwa_port in both configurations: $open_out"
	[ "$undo_rc" -eq 0 ] || fail "undo of the opening failed: $undo_out"
	! printf '%s' "$after" | grep -qw "$fwa_port/tcp" || fail "undo of the opening left the port in a configuration: $after"
	printf '%s' "$list_after" | jq -e --argjson p "$fwa_port" '[.ports[] | select(.port == $p)] | length == 0' >/dev/null ||
		fail "undo of the opening left the port in the list: $list_after"
	if printf '%s' "$reasons_after" | grep -q 'e2e demo web port'; then fail "undo of the opening left the reason: $reasons_after"; fi
	log "scenario: the undo of firewall.open took $fwa_port out of firewalld, the list and the reasons"
}

# fwa_taken_back succeeds when the revert of the closing $2 is done: port $1 is open again and the timer is gone.
fwa_taken_back() {
	fwa_open_in_both "$1" && ! docker exec "$host" test -e "/etc/systemd/system/qhost-revert-$2.timer"
}

# fwa_revert proves that a port closed with a deadline is open again in firewalld with its reason.
fwa_revert() {
	step 'firewalld is on, and a port closed with a deadline of a minute is taken back at the deadline'
	fwa_port=18086 fwa_reason='e2e revert port'
	fwa_on
	rc=0
	as_admin "sudo qhost host apply firewall.open $fwa_port tcp '$fwa_reason' --confirm" >/dev/null 2>&1 || rc=$?
	close_out=$(as_admin "sudo qhost --output json host apply firewall.close $fwa_port tcp --revert-after 1m --confirm 2>&1") || rc=$?
	close_id=$(json_value "$(printf '%s' "$close_out" | tr -d ' \n')" journal_id)
	before=$(fwd_ports)
	[ "$rc" -eq 0 ] && [ -n "$close_id" ] || { fwd_restore; fail "the closing with a deadline was not made: $close_out"; }
	wait_for 'the deadline revert to reach firewalld' 90 fwa_taken_back "$fwa_port" "$close_id"
	list_after=$(docker exec "$host" cat /etc/qhost-deploy/firewall-ports.json 2>&1) || true
	reasons_after=$(docker exec "$host" cat /etc/qhost/port-reasons.json 2>&1) || true
	units=$(docker exec "$host" journalctl -u "qhost-revert-$close_id.service" --no-pager -o cat 2>&1) || true
	failed=$(docker exec "$host" systemctl list-units --failed --plain --no-legend 'qhost-revert-*' 2>&1)
	undone=yes
	(wait_for "the journal to show $close_id as undone" 30 journal_undone "$close_id") || undone=''
	fwd_restore

	! printf '%s' "$before" | grep -qw "$fwa_port/tcp" || fail "the port was not closed before the deadline: $before"
	for f in "$list_after" "$reasons_after"; do
		printf '%s' "$f" | jq -e --argjson p "$fwa_port" --arg r "$fwa_reason" \
			'[(.ports // .reasons)[] | select(.port == $p and .reason == $r)] | length == 1' >/dev/null ||
			fail "the take-back of the closing did not bring the port back with its reason: $f"
	done
	! printf '%s' "$units" | grep -q 'Failed with result' || fail "the revert service failed: $units"
	[ -z "$failed" ] || fail "a revert service is in the failed state: $failed"
	[ -n "$undone" ] || fail "the journal does not show $close_id as undone"
	log "scenario: the deadline revert opened $fwa_port again in firewalld with its reason"
}

# fwa_takeover proves that without ufw, which RHEL does not have, the takeover of nftables is refused and changes nothing.
fwa_takeover() {
	step 'the takeover of rules of nftables is refused on a host without ufw'
	fwt_load || fail 'cannot load the nftables rules on the simulated host'
	report=$(as_admin 'sudo qhost --output json host firewall 2>&1') || true
	setup_args=$(printf '%s' "$report" | jq -r '.takeover.setup_args | join(" ")') || setup_args=''
	setup_rc=0
	setup_out=$(as_admin "sudo qhost --output json host apply firewall.takeover-setup $setup_args --confirm 2>&1") || setup_rc=$?
	chain=$(docker exec "$host" nft list chain inet qhost_e2e input 2>&1) || true
	docker exec "$host" nft delete table inet qhost_e2e >/dev/null 2>&1 || true

	printf '%s' "$report" | jq -e '.takeover.allows | map(.low) | sort == [22, 18090]' >/dev/null ||
		fail "the takeover of the nftables rules does not name the ports 22 and 18090: $report"
	[ "$setup_rc" -ne 0 ] && printf '%s' "$setup_out" | grep -q 'ufw is not installed' ||
		fail "step 1 of the takeover was not refused for the missing ufw: $setup_out"
	printf '%s' "$chain" | grep -qF 'tcp dport 18090' || fail "the refused takeover changed the rules of nftables: $chain"
	log "scenario: the takeover of the nftables rules was refused without ufw and left them as they were"
}
