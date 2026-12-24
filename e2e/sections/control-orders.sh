#!/bin/sh
# Part of scenario_control_propose: the second host, as a station of the role propose, restarts a service of the first
# host. Without a permission it becomes a proposal. Once an administrator of the first host permits the group services for
# the key the station shows, the restart runs at once through the station runner under real systemd, and both logs, the
# journal of the host changes and the journal of the unit name the station. After the permission is removed it is a
# proposal again; removing the station ends a permission. The service is one of its own, and it is removed again.
# Before that, scenario_control_own_server couples the station with --own-server: the restart runs at once until the
# permission is turned off in the interface of the first host. It leaves the station paired and without a permission.
# Sourced by run.sh; defines only functions and constants.

# order_pid prints the main process of the service of this part on the first host.
order_pid() {
	docker exec "$host" systemctl show -p MainPID --value "$co_unit"
}

# order_station runs qhost control with the arguments $1 on the second host as the user $admin, with sudo when $2 is set.
order_station() {
	docker exec -u "$admin" "$cp_station" sh -c "${2:+sudo }qhost control $1 --host '$cp_name' --output json" 2>"$work/order.err"
}

# order_logged succeeds when the action log of the first host holds the change the order made, with the station.
order_logged() {
	as_admin 'qhost --output json audit --action host.change --limit 100' |
		jq -e --arg id "$cp_prop" '[.. | objects | select(.station? == $id)] | length > 0' >/dev/null
}

# order_proposed checks the answer $1 of a restart that became a proposal, then rejects it on the first host.
order_proposed() {
	[ "$(printf '%s' "$1" | jq -r .run)" = proposal ] && [ "$(printf '%s' "$1" | jq -r .state)" = open ] ||
		fail "the restart is not an open proposal: $1 $(cat "$work/order.err")"
	docker exec -t -u "$admin" "$host" sudo qhost proposal reject "$(printf '%s' "$1" | jq -r .id)" --reason 'e2e: not now' >"$work/order.err" 2>&1 ||
		fail "the first host could not reject the proposal of the restart: $(cat "$work/order.err")"
}

# order_pair removes the station from the first host and invites it again under the same ID with the role propose and
# the further arguments of control invite, then the second host redeems the token.
order_pair() {
	out=$(as_admin "sudo qhost control remove $cp_prop --confirm 2>&1") || fail "remove failed: $out"
	token=$(station_invite --id "$cp_prop" --role propose "$@") || fail "the invitation failed: $(cat "$work/invite.err")"
	[ -n "$token" ] || fail "the invitation printed no token: $(cat "$work/invite.err")"
	printf '%s\n' "$token" >>"$work/control-secrets"
	out=$(station_redeem "$token") || fail "redeem failed: $out"
}

# order_row succeeds when a cursor row on the screen holds $1.
order_row() {
	grep -Eq "^(│ |║ )?> .*$1"
}

# order_turn_off turns the permission services of the station off in the interface of the first host, with sudo.
order_turn_off() {
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'sudo qhost; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area host/stations
	tui_wait "$cp_prop" 30
	tui_walk_down "the station $cp_prop" order_row "$cp_prop "
	tui_send Enter
	tui_wait "Permissions of the control station $cp_prop" 15
	tui_wait 'services' 15
	tui_walk_down 'the group services' order_row 'services '
	tui_wait_action 'd turn off' 10
	tui_send d
	tui_wait 'Turn off the group services' 10
	tui_send y
	tui_wait 'Done: ' 60
	tui_send Enter
	tui_tmux kill-server >/dev/null 2>&1 || true
}

# order_permits succeeds when the first host permits the station the group $1, or something without one.
order_permits() {
	as_admin 'sudo qhost --output json control permission list' | jq -e --arg id "$cp_prop" --arg g "${1:-}" 'any(.[]; .id == $id and ($g == "" or .group == $g))' >/dev/null
}

scenario_control_own_server() {
	co_unit=e2e-own-server.service
	docker exec "$host" sh -ec "printf '[Unit]\nDescription=e2e own server service\n\n[Service]\nExecStart=/bin/sleep infinity\n' >/etc/systemd/system/$co_unit
		systemctl daemon-reload
		systemctl start $co_unit" || fail "cannot start $co_unit"

	step 'a permission of an earlier pairing under the same ID does not act for a new one'
	out=$(order_station allowed) || fail "allowed failed: $out $(cat "$work/order.err")"
	co_key=$(printf '%s' "$out" | jq -r .station_key)
	out=$(as_admin "sudo qhost control permission add $cp_prop services --key '$co_key' --confirm 2>&1") || fail "permission add failed: $out"
	order_pair
	if order_permits; then fail 'the new pairing holds the permission of the earlier one'; fi
	co_first=$(order_pid)
	out=$(order_station "propose restart-service $co_unit --confirm" sudo) || fail "the restart failed: $out $(cat "$work/order.err")"
	order_proposed "$out"
	[ "$(order_pid)" = "$co_first" ] || fail 'the service was restarted by the permission of an earlier pairing'

	step 'an invitation with --own-server lets the station restart the service at once'
	order_pair --own-server
	for co_group in services updates recipes profiles stacks; do
		order_permits "$co_group" || fail "the invitation with --own-server does not permit the group $co_group"
	done
	out=$(order_station "propose restart-service $co_unit --confirm" sudo) || fail "the direct restart failed: $out $(cat "$work/order.err")"
	printf '%s' "$out" | jq -e '.run == "direct" and .state == "done"' >/dev/null || fail "the restart did not run directly: $out $(cat "$work/order.err")"
	co_second=$(order_pid)
	{ [ "$co_second" -gt 0 ] && [ "$co_second" != "$co_first" ]; } || fail "the main process is still $co_first"

	step 'turned off in the interface of the first host, the restart is a proposal again'
	order_turn_off
	if order_permits services; then fail 'the permission is still there after it was turned off'; fi
	for co_group in updates recipes profiles stacks; do
		order_permits "$co_group" || fail "turning services off also turned $co_group off"
		out=$(as_admin "sudo qhost control permission remove $cp_prop $co_group --confirm 2>&1") || fail "permission remove $co_group failed: $out"
	done
	if order_permits; then fail 'a permission is left after every group was turned off'; fi
	out=$(order_station "propose restart-service $co_unit --confirm" sudo) || fail "the restart failed: $out $(cat "$work/order.err")"
	order_proposed "$out"
	[ "$(order_pid)" = "$co_second" ] || fail 'the service was restarted after the permission was turned off'

	docker exec "$host" sh -ec "systemctl stop $co_unit
		rm -f /etc/systemd/system/$co_unit
		systemctl daemon-reload" || fail "cannot remove $co_unit"
	rm -f "$work/order.err"
}

scenario_control_orders() {
	co_unit=e2e-restart.service
	step 'the first host has a harmless service of its own and the socket of the station runner'
	docker exec "$host" sh -ec "printf '[Unit]\nDescription=e2e harmless service\n\n[Service]\nExecStart=/bin/sleep infinity\n' >/etc/systemd/system/$co_unit
		systemctl daemon-reload
		systemctl start $co_unit" || fail "cannot start $co_unit"
	docker exec "$host" systemctl is-active --quiet qhost-station-runner.socket || fail 'the socket of the station runner is not active'
	co_first=$(order_pid)
	[ "$co_first" -gt 0 ] || fail "$co_unit has no main process"

	step 'without a permission the restart becomes a proposal and nothing restarts, and the output shows the key of the station'
	out=$(order_station "propose restart-service $co_unit") || fail "the restart failed: $out $(cat "$work/order.err")"
	grep -q 'does not permit' "$work/order.err" || fail "the station does not say that the host permits nothing: $(cat "$work/order.err")"
	order_proposed "$out"
	co_key=$(printf '%s' "$out" | jq -r '.station_key // empty')
	[ -n "$co_key" ] || fail "the output shows no key of the station: $out"
	as_admin 'qhost --output json control list' | jq -e --arg id "$cp_prop" --arg k "$co_key" 'any(.[]; .id == $id and .fingerprint == $k)' >/dev/null ||
		fail "the key $co_key is not the one the first host holds of $cp_prop"
	out=$(order_station allowed) || fail "allowed failed: $out $(cat "$work/order.err")"
	printf '%s' "$out" | jq -e --arg k "$co_key" '.permitted == "none" and .station_key == $k' >/dev/null || fail "allowed: $out"
	[ "$(order_pid)" = "$co_first" ] || fail 'the service was restarted without a permission'

	step 'the administrator permits the station the group services, and it sees that'
	out=$(as_admin "sudo qhost control permission add $cp_prop services --key '$co_key' --confirm 2>&1") || fail "permission add failed: $out"
	out=$(order_station allowed) || fail "allowed failed: $out $(cat "$work/order.err")"
	printf '%s' "$out" | jq -e '.permitted == "some" and (.groups | index("services"))' >/dev/null || fail "allowed after the permission: $out"

	step 'without --confirm nothing is sent'
	if out=$(order_station "propose restart-service $co_unit" sudo); then fail "the restart ran without --confirm: $out"; fi
	grep -q -- '--confirm' "$work/order.err" || fail "the refusal does not name --confirm: $(cat "$work/order.err")"
	[ "$(order_pid)" = "$co_first" ] || fail 'the service was restarted without --confirm'

	step 'with --confirm the restart runs at once, and the service has a new main process'
	out=$(order_station "propose restart-service $co_unit --confirm" sudo) || fail "the direct restart failed: $out $(cat "$work/order.err")"
	printf '%s' "$out" | jq -e '.run == "direct" and .state == "done"' >/dev/null || fail "the restart did not run directly: $out $(cat "$work/order.err")"
	co_second=$(order_pid)
	{ [ "$co_second" -gt 0 ] && [ "$co_second" != "$co_first" ]; } || fail "the main process is still $co_first"
	co_number=$(printf '%s' "$out" | jq -r .number)
	out=$(order_station "order $co_number") || fail "order failed: $out $(cat "$work/order.err")"
	[ "$(printf '%s' "$out" | jq -r .state)" = done ] || fail "the order is not done: $out"

	step 'the action logs, the journal of the changes and the journal of the runner name the station'
	wait_for 'the change in the action log of the first host' 30 order_logged
	docker exec "$cp_station" qhost --output json audit --action control.order --limit 100 | jq -e --arg id "$cp_prop" '[.. | objects | select(.station? == $id)] | length > 0' >/dev/null ||
		fail 'the action log of the second host does not name the order'
	as_admin 'sudo qhost --output json host journal' | jq -e --arg id "$cp_prop" '[.. | objects | select(.station? == $id and .action? == "service.restart")] | length > 0' >/dev/null ||
		fail 'the journal of the host changes does not name the station'
	docker exec "$host" journalctl -u 'qhost-station-runner@*' --no-pager -o cat | grep -q "order of the control station $cp_prop: service.restart" ||
		fail 'the journal of the station runner does not name the order'

	step 'after the permission is removed the restart is a proposal again and nothing restarts'
	out=$(as_admin "sudo qhost control permission remove $cp_prop services --confirm 2>&1") || fail "permission remove failed: $out"
	out=$(order_station "propose restart-service $co_unit --confirm" sudo) || fail "the restart failed: $out $(cat "$work/order.err")"
	order_proposed "$out"
	[ "$(order_pid)" = "$co_second" ] || fail 'the service was restarted after the permission was removed'

	# Given again, so that the removal of the station can be seen to end it.
	out=$(as_admin "sudo qhost control permission add $cp_prop services --key '$co_key' --confirm 2>&1") || fail "permission add failed: $out"
	docker exec "$host" sh -ec "systemctl stop $co_unit
		rm -f /etc/systemd/system/$co_unit
		systemctl daemon-reload" || fail "cannot remove $co_unit"
	rm -f "$work/order.err"
}
