#!/bin/sh
# Part of section control: the second host, as a control station, sees the stacks of the first and proposes changes to
# them. A station of the role read reads the stacks over SSH, answered by the deploy service with name, engine, state,
# versions and last run and nothing else, and is refused a proposal. With the role propose, qhost control stacks lists
# demo-stack with the update within its rule; the proposal of that update waits on the first host with the id of the
# station, changes nothing until root approves it there, and then moves demo-stack to 1.1.0. A restart is withdrawn by the
# station and a deploy is rejected with a reason, both unchanged on the host. A stack and an engine that do not exist are
# refused alike. The instance of the rootless user is not mentioned until stacks-access is switched on. A session that is
# open when the station is removed gets no further answer. Called by scenario_control_propose and scenario_control_pairing.
# Sourced by run.sh; defines only functions and constants.

# control_on_station runs qhost control $* on the second host as its administrator without sudo and prints the JSON.
control_on_station() {
	docker exec -u "$admin" "$cp_station" sh -c "qhost control $* --host '$cp_name' --output json" 2>"$work/invite.err"
}

# stacks_plain succeeds when the answer $1 to station.stacks holds demo-stack and no field beside those of the contract.
stacks_plain() {
	printf '%s' "$1" | jq -e '.ok and (.result | keys - ["stacks", "unanswered", "more"] | length == 0) and
		all(.result.stacks[]; keys - ["name", "engine", "state", "versions", "last_result", "last_run"] | length == 0) and
		all(.result.stacks[].versions[]?; keys - ["variable", "version", "update"] | length == 0) and
		any(.result.stacks[]; .name == "demo-stack" and .engine == "system")' >/dev/null && ! printf '%s' "$1" | grep -qE '/opt/|registry\.'
}

# stacks_offered succeeds when the second host, asking now, lists demo-stack with the update $1.
stacks_offered() {
	control_on_station stacks --refresh | jq -e --arg v "$1" '.[] | select(.name == "demo-stack" and .engine == "system") | .update | tostring | contains($v)' >/dev/null
}

# scenario_control_stacks_read runs while the second host has the role read. It puts the deploy service back that
# selfupdate set aside; control_session_ended sets it aside again for uninstall.
scenario_control_stacks_read() {
	step 'the deploy service of the first host is back, and its setup gives it the channels for the control stations'
	docker exec "$host" sh -ec 'mv /root/qhost-deploy.service.aside /usr/local/lib/systemd/system/qhost-deploy.service
		systemctl daemon-reload' || fail 'cannot put the deploy service back'
	out=$(as_admin 'sudo qhost deploy-service setup --confirm --yes 2>&1') || fail "the setup of the deploy service failed: $out"
	docker exec "$host" systemctl enable --now qhost-deploy || fail 'cannot start the deploy service'
	wait_service

	step 'a station of the role read reads the stacks of the first host without a path or an image, and may not propose a change'
	for d in read propose; do
		[ "$(docker exec "$host" stat -c '%U %a' "/run/qhost-stations/$d/system")" = 'root 2750' ] || fail "the channel of the role $d is not set up"
	done
	out=$(station_answer '{"v":1,"question":"station.stacks"}')
	stacks_plain "$out" || fail "the first host does not answer its stacks as it should: $out"
	qd --output json audit --service deploy --action station.stacks --limit 100 | tr -d ' \n' | grep -q "\"station\":\"$cp_id\"" ||
		fail 'the log of the deploy service does not name the station that read the stacks'
	out=$(station_answer '{"v":1,"question":"station.stack.propose","args":{"stack":"demo-stack","engine":"system","action":"restart"}}')
	printf '%s' "$out" | jq -e '.ok == false and .error.code == "not-allowed"' >/dev/null || fail "the station of the role read was not refused: $out"
}

# scenario_control_stacks runs while the second host has the role propose and its area control is on.
scenario_control_stacks() {
	image=registry.$domain/demo/app
	step 'demo-stack goes back to 1.0.1, and the second host lists it with the update to 1.1.0'
	prev=$(newest_run demo-stack)
	admin_commit demo-stack/.env 's/^DEMO_APP_VERSION=.*/DEMO_APP_VERSION=1.0.1/' 'Reset demo-stack to 1.0.1 for the control station'
	restart_service
	run=$(next_run demo-stack "$prev") || fail 'no run of demo-stack started for the reset to 1.0.1'
	wait_for "the run $run" 240 run_finished demo-stack "$run"
	[ "$(stack_images demo-stack)" = "$image:1.0.1" ] || fail "demo-stack does not run 1.0.1: $(stack_images demo-stack)"
	qd stack updates demo-stack --refresh >/dev/null || fail 'cannot check demo-stack for updates'
	wait_for 'the second host to list the update of demo-stack' 60 stacks_offered 1.1.0

	step 'the second host proposes the update; it waits on the first host with the id of the station and changes nothing'
	out=$(control_on_station propose update-stack demo-stack --reason e2e-update) || fail "the update could not be proposed: $out $(cat "$work/invite.err")"
	cs_up=$(printf '%s' "$out" | jq -r '.id // empty')
	[ -n "$cs_up" ] && [ "$(station_listed "$cs_up" state)" = open ] || fail "the proposal of the update is not open: $out"
	[ "$(station_listed "$cs_up" stack)" = demo-stack ] || fail 'the list of the second host does not name the stack'
	as_admin "qhost proposal show $cs_up 2>&1" | grep -qF "control station $cp_prop" || fail "the proposal does not name the station: $(as_admin "qhost proposal show $cs_up 2>&1")"
	[ "$(stack_images demo-stack)" = "$image:1.0.1" ] || fail 'the proposal changed demo-stack before the approval'

	step 'root approves it on the first host, the update runs, and the second host lists the proposal as applied'
	out=$(prop_approve "$cs_up") || fail "the approval of the update failed: $out"
	wait_for 'demo-stack to be free' 240 stack_free demo-stack
	[ "$(stack_images demo-stack)" = "$image:1.1.0" ] || fail "demo-stack does not run 1.1.0 after the approval: $(stack_images demo-stack)"
	[ "$(station_listed "$cs_up" state)" = applied ] || fail "the second host lists the update as $(station_listed "$cs_up" state), want applied"

	step 'a restart is withdrawn by the station, a deploy is rejected on the host, and neither starts a run'
	prev=$(newest_run demo-stack)
	cs_re=$(control_on_station propose restart-stack demo-stack | jq -r '.id // empty')
	[ -n "$cs_re" ] || fail "the restart could not be proposed: $(cat "$work/invite.err")"
	control_on_station withdraw "$cs_re" >/dev/null || fail "the restart could not be withdrawn: $(cat "$work/invite.err")"
	[ "$(prop_state "$cs_re")" = withdrawn ] || fail "the proposal $cs_re is $(prop_state "$cs_re"), want withdrawn"
	cs_de=$(control_on_station propose deploy-stack demo-stack | jq -r '.id // empty')
	[ -n "$cs_de" ] || fail "the deploy could not be proposed: $(cat "$work/invite.err")"
	docker exec -t -u "$admin" "$host" sudo qhost proposal reject "$cs_de" --reason 'e2e: not now' >"$work/invite.err" 2>&1 ||
		fail "the first host could not reject $cs_de: $(cat "$work/invite.err")"
	[ "$(station_listed "$cs_de" message)" = 'e2e: not now' ] || fail 'the list of the second host does not show the reason of the administrator'
	[ "$(newest_run demo-stack)" = "$prev" ] || fail 'a proposal that was not approved started a run'

	step 'a stack and an engine that do not exist are refused alike, and an update is refused when none is offered'
	one=$(station_answer '{"v":1,"question":"station.stack.propose","args":{"stack":"e2e-none","engine":"system","action":"restart"}}')
	two=$(station_answer "{\"v\":1,\"question\":\"station.stack.propose\",\"args\":{\"stack\":\"demo-stack\",\"engine\":\"rootless:$rootless_user\",\"action\":\"restart\"}}")
	three=$(station_answer '{"v":1,"question":"station.stack.propose","args":{"stack":"demo-stack","engine":"rootless:e2e-nobody","action":"restart"}}')
	printf '%s' "$one" | jq -e '.ok == false and .error.code == "no-such-stack"' >/dev/null || fail "an unknown stack is not refused as one: $one"
	[ "$one" = "$two" ] && [ "$one" = "$three" ] || fail "the refusals differ: $one / $two / $three"
	if out=$(control_on_station propose update-stack demo-stack); then fail "an update was proposed although none is offered: $out"; fi

	step 'the instance of the rootless user answers control stations only after root switches it on'
	out=$(as_admin "qhost --output json control stacks-access --engine rootless:$rootless_user") || fail "stacks-access failed: $out"
	printf '%s' "$out" | jq -e '.answers_control_stations == false and .always == false' >/dev/null || fail "the instance answers before it is switched on: $out"
	if as_admin "qhost control stacks-access on --engine rootless:$rootless_user --confirm" >/dev/null 2>&1; then fail 'stacks-access was switched without sudo'; fi
	for s in on off; do
		out=$(as_admin "sudo qhost --output json control stacks-access $s --engine rootless:$rootless_user --confirm") || fail "stacks-access $s failed: $out"
		printf '%s' "$out" | jq -e --arg s "$s" '.answers_control_stations == ($s == "on")' >/dev/null || fail "stacks-access $s did not switch the instance: $out"
	done
	log "scenario: the station $cp_prop proposed the update of demo-stack as $cs_up, which ran after the approval only"
}

# control_open_session asks the first host for its stacks twice in one session, the second time once the file go exists.
control_open_session() {
	rm -f "$work/session.go"
	{
		printf '{"v":1,"question":"station.stacks"}\n'
		i=0
		while [ ! -e "$work/session.go" ] && [ "$i" -lt 50 ]; do sleep 1 && i=$((i + 1)); done
		printf '{"v":1,"question":"station.stacks"}\n'
		sleep 3
	} | station_ssh >"$work/session.out" 2>&1 &
	cs_session=$!
	wait_for 'the answer in the open session' 30 grep -q '"ok":true' "$work/session.out"
}

# control_session_ended runs after the removal of the station and requires that the open session got no second answer. It
# also sets the deploy service aside again.
control_session_ended() {
	: >"$work/session.go"
	wait "$cs_session" || true
	[ "$(grep -c '"ok":true' "$work/session.out")" = 1 ] || fail "a removed station still got the stacks in an open session: $(cat "$work/session.out")"
	rm -f "$work/session.go" "$work/session.out"
	docker exec "$host" sh -ec 'systemctl disable --now qhost-deploy
		mv /usr/local/lib/systemd/system/qhost-deploy.service /root/qhost-deploy.service.aside
		systemctl daemon-reload' || fail 'cannot set the deploy service aside again'
}
