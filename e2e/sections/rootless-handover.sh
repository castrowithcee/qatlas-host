#!/bin/sh
# Section rootless-handover: a control station without Docker leads the handover of a stack from the rootless engine of one
# simulated host to the rootless engine of another, whose user has another name, another ID and another range of subordinate
# IDs. Nobody carries a file or a passphrase, and each host approves its steps as root. The stack is the one of
# rootless-move: PostgreSQL in a named volume, a data folder with files of users of its containers and ACLs that name such
# users, a secrets.env, and a link to a file of root.
# The instances of both users, who are no administrators, do not answer the station until stacks-access is on: until then
# the handover is refused and neither host has a trace of it; afterwards it is taken. The first handover fails at the first
# run of the import, because the external network is missing on the target: the stack runs on the source again with its
# data, owners and ACLs, and the target has nothing and its engine is as before. The second moves the stack: it runs on the
# target with its data, secret, owners and ACLs, each number in the range of the new engine. The removal is not possible
# for a rootless engine, so the stack stays on the source, stopped, in the state kept. At every step the stack runs on at
# most one of the hosts.
# Needs install: the deploy service of the first host and the test release the second host installs. It uses the helpers of
# the sections rootless-move (the engines, the stack and its checks) and stack-handover (the station and the approvals).
# Leaves the first host as before and removes the second one and the station. Debian only, as the second host is not
# prepared for others.
# Sourced by run.sh; defines only functions and constants.

# rh_use makes the rootless engine of the first (a) or the second (b) host the one the helpers of rootless-move act on.
rh_use() {
	case $1 in
	a) em_use "$rh_a" "$rh_a_user" "$rh_a_uid" ;;
	b) em_use "$rh_b" "$rh_b_user" "$rh_b_uid" ;;
	esac
}

# rh_up prints how many containers of the stack run in the rootless engine of the user $2 with the ID $3 on the host $1.
rh_up() {
	docker exec -u "$2" -e "XDG_RUNTIME_DIR=/run/user/$3" -e "DOCKER_HOST=unix:///run/user/$3/docker.sock" "$1" \
		docker ps -q --filter "label=com.docker.compose.project=$em_stack" | wc -l | tr -d ' '
}

# rh_where requires that the stack runs on the host $1 only (a or b) or on none; $2 says after what.
rh_where() {
	rh_up_a=$(rh_up "$rh_a" "$rh_a_user" "$rh_a_uid") rh_up_b=$(rh_up "$rh_b" "$rh_b_user" "$rh_b_uid")
	[ "$rh_up_a" = 0 ] || [ "$rh_up_b" = 0 ] || fail "the stack runs on both hosts after $2"
	case $1 in
	a) [ "$rh_up_a" -gt 0 ] ;;
	b) [ "$rh_up_b" -gt 0 ] ;;
	none) [ "$rh_up_a" = 0 ] ;;
	esac || fail "the stack does not run as expected after $2: first host $rh_up_a, second host $rh_up_b, want $1"
}

# rh_runs_on_a succeeds when the stack runs on the first host.
rh_runs_on_a() { [ "$(rh_up "$rh_a" "$rh_a_user" "$rh_a_uid")" -gt 0 ]; }

# rh_access prints on or off for the instance of the host $1 (a or b).
rh_access() {
	rh_use "$1"
	as_admin "qhost --output json control stacks-access --engine $em_engine" | jq -r 'if .answers_control_stations then "on" else "off" end'
}

# rh_switch switches stacks-access of the host $1 (a or b) to $2 (on or off).
rh_switch() {
	rh_use "$1"
	out=$(as_admin "sudo qhost --output json control stacks-access $2 --engine $em_engine --confirm 2>&1") || fail "stacks-access $2 failed on $host: $out"
	[ "$(rh_access "$1")" = "$2" ] || fail "stacks-access of $em_engine on $host is not $2: $out"
}

# rh_start begins the handover of the stack from the first to the second host and keeps the answer in sh_stand.
rh_start() {
	sh_stand=$(docker exec -u "$admin" "$sh_station" qhost --output json control handover start "$em_stack" --from "$sh_a" --to "$sh_b" $sh_engine_args 2>"$work/handover.err")
}

# rh_traces requires that no host has a handover of the stack.
rh_traces() {
	for h in "$rh_a" "$rh_b"; do
		docker exec -u "$admin" "$h" qhost --output json stack handover list | jq -e --arg s "$em_stack" '[.[] | select(.stack == $s)] | length == 0' >/dev/null ||
			fail "$h has a handover of $em_stack, which $1"
	done
}

# rh_begin starts a handover and requires that the stack runs on the first host and nowhere else before the approval.
rh_begin() {
	rh_start || fail "the handover could not begin: $sh_stand $(cat "$work/handover.err")"
	sh_move=$(printf '%s' "$sh_stand" | jq -r '.id // empty')
	[ -n "$sh_move" ] || fail "the handover has no id: $sh_stand"
	sh_is source_state export-proposed
	sh_is target_state open
	sh_is source_engine "rootless:$rh_a_user"
	sh_is target_engine "rootless:$rh_b_user"
	rh_where a 'the start of the handover'
}

# rh_archive prints the archive of the handover on the host of the engine that is in use.
rh_archive() { echo "$em_state/handover/$sh_move/stack.tar.age"; }

# rh_export approves the export on the first host and requires a stopped stack and an archive without a secret.
rh_export() {
	sh_engine=rootless:$rh_a_user
	sh_approve "$sh_a" || fail "the approval of the export failed: $sh_out"
	printf '%s' "$sh_effect" | grep -qF "$(sh_field "$sh_b" fingerprint)" || fail "the effect of the export does not show the key of the target: $sh_effect"
	rh_use a
	[ -z "$(em_running "$em_stack")" ] || fail 'the stack runs after the export'
	docker exec "$host" head -c 21 "$(rh_archive)" | grep -q '^age-encryption.org/v1' || fail 'the archive is no file of age'
	for s in "$em_secret" "$em_row"; do
		if docker exec "$host" grep -qF "$s" "$(rh_archive)"; then fail 'the archive holds a secret or data in the clear'; fi
	done
	rh_where none 'the export'
}

# rh_back requires that the station ends a handover that did not move the stack, the stack runs on the first host again with
# its data, and no archive is left.
rh_back() {
	if sh_ask continue --wait 5m; then fail "the station does not fail a handover that did not move the stack: $sh_stand"; fi
	sh_is next 'done'
	rh_use a
	wait_for 'the stack to run on the first host again' 120 rh_runs_on_a
	em_data "$em_source/$em_stack" 'the failed handover'
	rh_where a 'the failed handover'
	if docker exec "$host" test -e "$(rh_archive)"; then fail 'the archive is still on the first host'; fi
	rh_use b
	if docker exec "$host" test -e "$(rh_archive)"; then fail 'the archive is still on the second host'; fi
}

# rh_diagnose logs what shows why the handover did not behave.
rh_diagnose() {
	sh_diagnose
	for h in "$rh_a" "$rh_b"; do
		[ -n "$h" ] || continue
		log "scenario: rootless deploy services of $h: $(docker exec "$h" sh -c "journalctl -u '${release_template%.service}*' -n 40 --no-pager -o cat" 2>&1)"
		log "scenario: containers of $h: $(docker exec "$h" sh -c "ls /run/user | while read -r u; do echo uid \$u; DOCKER_HOST=unix:///run/user/\$u/docker.sock XDG_RUNTIME_DIR=/run/user/\$u docker ps -a --format '{{.Names}} {{.Status}}' 2>&1; done" 2>&1)"
	done
}

scenario_rootless_handover() {
	rh_a=$host rh_a_user=$rootless_user rh_a_uid=$rootless_uid
	sh_a=$host sh_b=$prefix-move sh_station=$prefix-control-station sh_id=e2e-mover
	em_secret=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
	em_root_text=root-$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
	em_row=row-$(date +%s)
	# The hosts exist only from the second step; the diagnosis must not need them before.
	rh_b= rh_b_user= rh_b_uid=
	sh_engine= sh_engine_args=

	step 'a stack with a database, a data folder with ACLs and a secret runs in the rootless engine of the first host'
	rh_use a
	rh_a_subuid=$em_subuid
	em_keep_instance
	trap rh_diagnose EXIT
	em_instance
	em_make_stack

	step 'a second host has a rootless engine of another user, another ID and another range of subordinate IDs'
	docker volume create --label "$label" "$prefix-move-engines" >/dev/null
	sm_second_host -v "$prefix-move-engines:$em_homes"
	# Both hosts start from one image, and a station tells its hosts apart by their SSH host keys.
	docker exec "$host" sh -ec 'rm -f /etc/ssh/ssh_host_* && ssh-keygen -A >/dev/null && systemctl restart ssh' || fail 'cannot renew the host keys of the second host'
	out=$(as_admin 'sudo qhost deploy-service setup --confirm --yes 2>&1') || fail "the setup of the deploy service on the second host failed: $out"
	wait_for 'the deploy service of the second host' 30 qd status
	em_new_engine e2e-moved 1601 200000 300000 65536
	rh_b=$host rh_b_user=$rootless_user rh_b_uid=$rootless_uid
	[ "$rh_a_user" != "$rh_b_user" ] && [ "$rh_a_uid" != "$rh_b_uid" ] && [ "$rh_a_subuid" != "$em_subuid" ] ||
		fail "the engines share a user, an ID or a range: $rh_a_user $rh_a_uid $rh_a_subuid, $rh_b_user $rh_b_uid $em_subuid"
	sh_engine_args="--engine rootless:$rh_a_user --to-engine rootless:$rh_b_user"

	step 'a control station without Docker is coupled with both hosts'
	sh_start_station
	sh_couple "$sh_a"
	sh_couple "$sh_b"

	step 'the instances of users without admin right do not answer the station until stacks-access is on, so the handover is refused'
	rh_a_access=$(rh_access a) rh_b_access=$(rh_access b)
	[ "$rh_a_access" = off ] || rh_switch a off
	[ "$rh_b_access" = off ] || rh_switch b off
	if rh_start; then fail "a handover began with the instances off: $sh_stand"; fi
	rh_traces 'began although the instances answer no station'
	rh_where a 'the refused handover'
	rh_switch a on
	rh_switch b on

	step 'the import fails at its first run without its external network, leaves nothing, and the stack runs on the first host again'
	rh_begin
	rh_export
	sh_carry
	rh_where none 'the transfer'
	rh_use b
	em_before=$(em_engine_has) em_writes_before=$(em_writes)
	sh_engine=$em_engine
	if sh_approve "$sh_b"; then fail "an import without its external network succeeded: $sh_out"; fi
	printf '%s' "$sh_out" | grep -q 'the first run .* ended' || fail "the import did not fail at its first run: $sh_out"
	rh_back
	rh_use b
	[ "$(em_engine_has)" = "$em_before" ] || fail "the failed import left the engine of the second host in another state: before $em_before, now $(em_engine_has)"
	[ "$(em_writes)" = "$em_writes_before" ] || fail 'the failed import changed the folders the deploy service of the second host may write'
	em_nothing 'the failed handover'

	step 'with the network the stack runs on the second host with its data, owners and ACLs in the range of the new engine, and not on the first'
	as_rootless "docker network create $em_net" >/dev/null || fail 'cannot create the external network'
	rh_begin
	rh_export
	sh_carry
	rh_where none 'the transfer of the second handover'
	rh_use b
	sh_engine=$em_engine
	sh_approve "$sh_b" || fail "the import failed: $sh_out"
	wait_for 'the first run after the import' 60 em_settled "$em_stack"
	em_data "$em_folder" 'the handover'
	rh_where b 'the import'
	[ "$(sh_field "$sh_b" state)" = imported ] || fail "the second host has the handover in the state $(sh_field "$sh_b" state)"
	if sh_ask cancel; then fail "a handover whose stack moved was cancelled: $sh_stand"; fi
	rh_where b 'the refused cancel'

	step 'the removal is not possible for a rootless engine: the stack stays on the first host, stopped, in the state kept'
	sh_ask continue --wait 1m || true
	sh_ask show || fail "show failed: $sh_stand $(cat "$work/handover.err")"
	sh_is next 'done'
	sh_is source_state kept
	sh_is target_state imported
	printf '%s' "$sh_stand" | jq -e '.reason | contains("stopped")' >/dev/null || fail "the handover does not say that the stack stays stopped: $sh_stand"
	[ "$(sh_field "$sh_a" state)" = kept ] || fail "the first host has the handover in the state $(sh_field "$sh_a" state)"
	rh_where b 'the refused removal'
	docker exec "$rh_a" test -e "$em_source/$em_stack/compose.yaml" || fail 'the first host lost the stack folder, which it has to keep'

	step 'the other hosts go, and the first is as before'
	trap - EXIT
	docker rm -f -v "$sh_b" "$sh_station" >/dev/null
	docker volume rm "$sh_b-docker" "$sh_b-containerd" "$prefix-move-engines" >/dev/null
	rh_use a
	out=$(as_admin "sudo qhost control remove $sh_id --confirm 2>&1") || fail "remove of the station failed: $out"
	rh_switch a "$rh_a_access"
	em_remove "$em_source" "$em_stack"
	as_rootless "docker network rm $em_net && docker rmi $test_postgres_image registry.$domain/demo/app:1.0.0 $backup_image" >/dev/null || fail 'cannot remove the network and the images'
	docker exec "$host" rm -rf "$em_private" || fail 'cannot remove the folder of the file of root'
	em_restore_instance
	rm -f "$work/handover.err"
	log "scenario: $em_stack moved from $rh_a_user to the rootless engine of $rh_b_user on another host under a control station without Docker, after a failed try; the first host keeps it stopped"
}
