#!/bin/sh
# Part of scenario_control_propose: the second host, as a station of the role propose, acts on demo-stack of the first
# host. Without a grant a restart is a proposal and the other actions send nothing. A grant needs the key the station
# shows and then lets the restart run at once, logged with the station and the action; removed, it is a proposal again.
# The permission group stacks allows the actions on the stacks of the system engine, not of rootless instances, which
# take a grant of all stacks of their own. A grant is also withdrawn in the interface of the first host, and one of an
# earlier pairing does not act for a new one. Demo-stack keeps its version, and the station is left with the permissions
# it had. Needs the deploy service of the first host and the area control of the second host.
# Sourced by run.sh; defines only functions and constants.

# cso_started prints name and start time of every container of demo-stack.
cso_started() {
	docker exec "$host" sh -c 'docker inspect -f "{{.Name}} {{.State.StartedAt}}" $(docker ps -q --filter label=com.docker.compose.project=demo-stack) | sort'
}

# cso_proposals prints the number of proposals on the first host.
cso_proposals() {
	qd --output json proposal list | jq length
}

# cso_proposed checks that the answer $1 of a restart of demo-stack is an open proposal, then rejects it on the first host.
cso_proposed() {
	printf '%s' "$1" | jq -e '.state == "open" and .run == null' >/dev/null || fail "the restart is not an open proposal: $1 $(cat "$work/order.err")"
	docker exec -t -u "$admin" "$host" sudo qhost proposal reject "$(printf '%s' "$1" | jq -r .id)" --reason 'e2e: not now' >"$work/order.err" 2>&1 ||
		fail "the first host could not reject the proposal of the restart: $(cat "$work/order.err")"
}

# cso_refused requires that the action $1 of qhost control propose ends with an error and says that nothing was sent.
cso_refused() {
	if out=$(order_station "propose $1" sudo); then fail "$1 ran without a permission: $out"; fi
	grep -q 'nothing was sent' "$work/order.err" || fail "$1 does not say that nothing was sent: $(cat "$work/order.err")"
}

# cso_grant allows the station the restart of demo-stack and prints the ID of the grant.
cso_grant() {
	as_admin "sudo qhost --output json grant add --station $cp_prop --key '$co_key' stack.restart demo-stack --confirm </dev/null" |
		jq -er .id
}

# cso_grant_gone succeeds when the first host lists no grant $1 of the station.
cso_grant_gone() {
	qd --output json grant list --station "$cp_prop" | jq -e --arg id "$1" 'all(.[]; .id != $id)' >/dev/null
}

# cso_allows succeeds when what the station may run on the stacks, in the answer of control allowed, matches the jq filter $1.
cso_allows() {
	out=$(order_station allowed) || fail "allowed failed: $out $(cat "$work/order.err")"
	printf '%s' "$out" | jq -e "(.stacks // []) | $1" >/dev/null
}

# cso_restart_proposed requires that the restart of demo-stack is a proposal and restarts no container.
cso_restart_proposed() {
	cso_before=$(cso_started)
	out=$(order_station "propose restart-stack demo-stack --confirm" sudo) || fail "the restart failed: $out $(cat "$work/order.err")"
	cso_proposed "$out"
	[ "$(cso_started)" = "$cso_before" ] || fail 'a restart without a permission restarted a container of demo-stack'
}

scenario_control_stack_orders() {
	image=registry.$domain/demo/app
	cso_images=$(stack_images demo-stack)
	out=$(order_station allowed) || fail "allowed failed: $out $(cat "$work/order.err")"
	co_key=$(printf '%s' "$out" | jq -r .station_key)
	cso_services=
	if order_permits services; then cso_services=1; fi

	step 'without a grant the restart of demo-stack is a proposal, and restart-container and check-stack send nothing'
	cso_restart_proposed
	cso_count=$(cso_proposals)
	cso_before=$(cso_started)
	cso_refused 'restart-container demo-stack e2e-none --confirm'
	cso_refused 'check-stack demo-stack --confirm'
	[ "$(cso_proposals)" = "$cso_count" ] || fail 'a refused action stored a proposal'
	[ "$(cso_started)" = "$cso_before" ] || fail 'a refused action restarted a container of demo-stack'

	step 'a grant for another key is refused without naming the stored one, and without --confirm only the plan is shown'
	cso_wrong=SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA
	if out=$(as_admin "sudo qhost grant add --station $cp_prop --key $cso_wrong stack.restart demo-stack --confirm 2>&1 </dev/null"); then
		fail "a grant for another key was stored: $out"
	fi
	printf '%s' "$out" | grep -q 'another key' || fail "the refusal of another key is unclear: $out"
	if printf '%s' "$out" | grep -qF "$co_key"; then fail "the refusal names the stored key: $out"; fi
	if out=$(as_admin "sudo qhost grant add --station $cp_prop --key '$co_key' stack.restart demo-stack 2>&1 </dev/null"); then
		fail "grant add without --confirm succeeded: $out"
	fi
	printf '%s' "$out" | grep -q 'backup: ' && printf '%s' "$out" | grep -q 'check: ' || fail "the plan does not show backup and check: $out"
	[ "$(qd --output json grant list --station "$cp_prop" | jq length)" = 0 ] || fail 'a refused grant or a plan stored a grant'
	cso_id=$(cso_grant) || fail 'grant add failed'
	qd --output json grant list --station "$cp_prop" | jq -e --arg id "$cso_id" --arg h "control station $cp_prop" \
		'any(.[]; .id == $id and .holder == $h and .action == "stack.restart" and .stack == "demo-stack" and .state == "valid")' >/dev/null ||
		fail "grant list does not show the grant of the station: $(qd --output json grant list)"

	step 'with the grant the restart runs at once, and the order, the list and the log of the deploy service name it'
	cso_allows 'index("demo-stack (system): stack.restart")' || fail "the station does not see the grant: $(order_station allowed)"
	cso_before=$(cso_started)
	out=$(order_station "propose restart-stack demo-stack --confirm" sudo) || fail "the direct restart failed: $out $(cat "$work/order.err")"
	printf '%s' "$out" | jq -e '.run == "direct" and .state == "done" and .action == "stack.restart"' >/dev/null ||
		fail "the restart did not run directly: $out $(cat "$work/order.err")"
	[ "$(cso_started)" != "$cso_before" ] || fail 'the direct restart restarted no container'
	cso_number=$(printf '%s' "$out" | jq -r .number)
	out=$(order_station "order $cso_number") || fail "order failed: $out $(cat "$work/order.err")"
	[ "$(printf '%s' "$out" | jq -r .state)" = done ] || fail "the order is not done: $out"
	out=$(order_station order) || fail "the list of orders failed: $out $(cat "$work/order.err")"
	printf '%s' "$out" | jq -e --arg n "$cso_number" 'any(.[]; .number == $n and .engine == "system" and .action == "stack.restart")' >/dev/null ||
		fail "the list of orders does not name the restart of the stack: $out"
	qd --output json audit --service deploy --limit 100 |
		jq -e --arg s "$cp_prop" --arg id "$cso_id" 'any(.[]; .station == $s and .action == "stack.restart" and .grant == $id)' >/dev/null ||
		fail 'the log of the deploy service does not name the station and the action of the restart'
	cso_refused 'check-stack demo-stack --confirm'
	cso_refused 'update-stack demo-stack --direct-only --confirm'

	step 'after the grant is removed the same restart is a proposal again'
	out=$(as_admin "sudo qhost grant remove $cso_id --confirm 2>&1 </dev/null") || fail "grant remove failed: $out"
	cso_restart_proposed

	step 'the group stacks lets a restart of a container and a check run at once, and reaches no rootless engine'
	out=$(as_admin "sudo qhost control permission add $cp_prop stacks --key '$co_key' --confirm 2>&1") || fail "permission add stacks failed: $out"
	cso_allows 'index("demo-stack (system): stack.restart container.restart update.check update.run") and all(.[]; contains("(rootless:") | not)' ||
		fail "the group stacks does not allow demo-stack as it should: $(order_station allowed)"
	if out=$(order_station "propose restart-container demo-stack --confirm" sudo); then fail "a restart without a container ran: $out"; fi
	cso_ct=$(sed -n 's/.*Name one of: \([A-Za-z0-9_-]*\).*/\1/p' "$work/order.err" | head -n 1)
	[ -n "$cso_ct" ] || fail "the refusal without a container names none: $(cat "$work/order.err")"
	cso_before=$(cso_started | grep "^/$cso_ct ") || fail "demo-stack has no container $cso_ct"
	out=$(order_station "propose restart-container demo-stack $cso_ct --confirm" sudo) || fail "the restart of $cso_ct failed: $out $(cat "$work/order.err")"
	printf '%s' "$out" | jq -e '.run == "direct" and .state == "done"' >/dev/null || fail "the container was not restarted directly: $out"
	[ "$(cso_started | grep "^/$cso_ct ")" != "$cso_before" ] || fail "$cso_ct was not restarted"
	out=$(order_station "propose check-stack demo-stack --confirm" sudo) || fail "the check failed: $out $(cat "$work/order.err")"
	printf '%s' "$out" | jq -e '.run == "direct" and .state == "done"' >/dev/null || fail "the check did not run directly: $out"
	out=$(as_admin "sudo qhost control permission remove $cp_prop stacks --confirm 2>&1") || fail "permission remove stacks failed: $out"
	cso_allows 'length == 0' || fail "the station still may act on a stack: $(order_station allowed)"

	step 'all stacks are granted on a rootless instance only, not on the system engine'
	if out=$(as_admin "sudo qhost grant add --station $cp_prop --key '$co_key' --all-stacks --engine system --confirm 2>&1 </dev/null"); then
		fail "all stacks of the system engine were granted: $out"
	fi
	printf '%s' "$out" | grep -q 'permission group stacks' || fail "the refusal does not name the group stacks: $out"
	cso_engine=rootless:$rootless_user
	out=$(as_admin "sudo qhost --output json grant add --station $cp_prop --key '$co_key' --all-stacks --engine $cso_engine --confirm </dev/null") ||
		fail "the grant of all stacks of $cso_engine failed: $out"
	cso_all=$(printf '%s' "$out" | jq -er 'select(.all_stacks) | .id') || fail "grant add printed no grant of all stacks: $out"
	out=$(as_admin "sudo qhost grant remove $cso_all --engine $cso_engine --confirm 2>&1 </dev/null") || fail "grant remove failed: $out"

	step 'the administrator withdraws the grant in the interface of the first host, and the station may no longer restart'
	cso_id=$(cso_grant) || fail 'grant add failed'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'sudo qhost; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area host/stations
	tui_wait "$cp_prop" 30
	tui_walk_down "the station $cp_prop" order_row "$cp_prop "
	tui_send Enter
	tui_wait "Permissions of the control station $cp_prop" 15
	tui_wait 'demo-stack: restart the stack' 30
	tui_walk_down 'the grant of demo-stack' order_row 'demo-stack: restart the stack'
	tui_wait_action 'd turn off' 10
	tui_send d
	tui_wait 'Withdraw the grant' 10
	tui_send y
	tui_wait 'The grant of the control station' 60
	tui_send Enter
	tui_tmux kill-server >/dev/null 2>&1 || true
	cso_grant_gone "$cso_id" || fail 'the grant is still listed after it was withdrawn in the interface'
	cso_allows 'length == 0' || fail "the station still may act on a stack: $(order_station allowed)"

	step 'a grant of an earlier pairing under the same ID does not act for a new one'
	cso_id=$(cso_grant) || fail 'grant add failed'
	order_pair
	cso_allows 'length == 0' || fail "the new pairing holds the grant of the earlier one: $(order_station allowed)"
	cso_restart_proposed
	# The deploy service ends the grants of a removed station in its next round.
	wait_for 'the grant of the earlier pairing to end' 40 cso_grant_gone "$cso_id"
	if [ -n "$cso_services" ]; then
		out=$(as_admin "sudo qhost control permission add $cp_prop services --key '$co_key' --confirm 2>&1") || fail "permission add failed: $out"
	fi

	[ "$(stack_images demo-stack)" = "$cso_images" ] || fail "demo-stack changed its images: $(stack_images demo-stack), was $cso_images"
	rm -f "$work/order.err"
}
