#!/bin/sh
# Section stack-handover: a control station without Docker leads the handover of the stack of stack-move, which has a
# PostgreSQL database, from one simulated host to another; nobody carries a file or a passphrase. Each host approves its
# steps as root. In the first handover an end without the proof of the target, sent to the source by hand while the
# import is proposed, does not start the stack there, and the source waits for an administrator. The import is then
# rejected on the target once the archive is there, and the station ends the handover with the proof of the target, so the
# stack runs on the source again. In the second the host service of the station restarts during the transfer, which goes on where it stopped; the
# import then fails at its first run, leaves nothing on the target, and the stack runs on the source again. The third
# moves the stack with its data, secret and owners. Until its removal is approved the stack stays on the source, stopped,
# and a cancel does not start it there. The fingerprint of the key and the checksum of the archive are the same on both
# hosts, the archive holds no secret and no data in the clear, and the station never has a part of it on its disk. No log
# or journal of the three hosts holds the secret of the stack or a private key.
# Needs install: the deploy service of the first host and the test release the two other hosts install. It uses the
# helpers of the section stack-move. Leaves the first host as before and removes the two others. Debian only.
# Sourced by run.sh; defines only functions and constants.

# sh_on runs the function or command $2... with $host set to $1.
sh_on() {
	sh_host_was=$host
	host=$1
	shift
	"$@"
	sh_code=$?
	host=$sh_host_was
	return "$sh_code"
}

# sh_start_station starts the control station, which has only the installed qhost and no engine.
sh_start_station() {
	docker run -d --name "$sh_station" --label "$label" --hostname qhost-e2e-station --network "$net" \
		--privileged --cgroupns=private --tmpfs /run --tmpfs /run/lock $(host_limits) "$(host_image)" >/dev/null ||
		fail 'cannot start the control station'
	sh_on "$sh_station" wait_for 'the control station to boot' 90 host_booted
	docker exec "$sh_station" systemctl disable --now docker.socket docker containerd >/dev/null 2>&1 || true
	docker cp "$work/ctx/certs/ca.crt" "$sh_station:$ca_dir/$prefix-ca.crt" && docker exec "$sh_station" $ca_update >/dev/null ||
		fail 'cannot trust the test CA on the control station'
	sh_on "$sh_station" as_admin 'curl -fsSL -o /tmp/install.sh https://github.com/castrowithcee/qatlas-host/releases/latest/download/install.sh &&
		sudo sh /tmp/install.sh && rm -f /tmp/install.sh' >/dev/null 2>&1 || fail 'the installer failed on the control station'
	wait_for 'the host service of the control station' 30 docker exec "$sh_station" sh -c 'ls /run/qhost | grep -q sock'
	sh_on "$sh_station" as_admin 'sudo qhost area on control' >/dev/null || fail 'cannot turn on the area control'
}

# sh_couple couples the station with the host $1 in the role propose.
sh_couple() {
	sh_token=$(docker exec -u "$admin" "$1" sudo qhost control invite --confirm --output json --address "$1" --id "$sh_id" --role propose 2>"$work/handover.err" |
		jq -r '.token // empty')
	[ -n "$sh_token" ] || fail "the invitation of $1 printed no token: $(cat "$work/handover.err")"
	out=$(printf '%s\n' "$sh_token" | docker exec -i -u "$admin" "$sh_station" sh -c 'sudo qhost control redeem --stdin --output json 2>&1') ||
		fail "the station could not redeem the token of $1: $out"
}

# sh_ask runs qhost control handover $1 about the handover $sh_move with the further arguments and keeps its JSON in
# sh_stand. It keeps the exit status. A handover between rootless engines sets sh_engine_args to --engine and --to-engine.
sh_ask() {
	sh_verb=$1
	shift
	sh_stand=$(docker exec -u "$admin" "$sh_station" qhost --output json control handover "$sh_verb" --id "$sh_move" --from "$sh_a" --to "$sh_b" ${sh_engine_args:-} "$@" 2>"$work/handover.err")
}

# sh_is fails unless the field $1 of the last answer is $2.
sh_is() {
	[ "$(printf '%s' "$sh_stand" | jq -r --arg f "$1" '.[$f]')" = "$2" ] || fail "the handover has $1 other than $2: $sh_stand $(cat "$work/handover.err")"
}

# sh_field prints the field $2 of the handover $sh_move on the host $1.
sh_field() {
	docker exec -u "$admin" "$1" qhost --output json stack handover list | jq -r --arg id "$sh_move" --arg f "$2" '.[] | select(.id == $id) | .[$f]'
}

# sh_begin starts a handover of the stack and requires that nothing happens before the approval.
sh_begin() {
	sh_stand=$(docker exec -u "$admin" "$sh_station" qhost --output json control handover start "$sm_stack" --from "$sh_a" --to "$sh_b" 2>"$work/handover.err") ||
		fail "the handover could not begin: $sh_stand $(cat "$work/handover.err")"
	sh_move=$(printf '%s' "$sh_stand" | jq -r '.id // empty')
	[ -n "$sh_move" ] || fail "the handover has no id: $sh_stand"
	sh_is source_state export-proposed
	sh_is target_state open
	stack_healthy_db || fail 'the stack does not run before the approval of the export'
}

# stack_healthy_db succeeds when the stack runs on the first host with its row.
stack_healthy_db() { [ "$(sm_sql 'select note from e2e_move' 2>/dev/null)" = "$sm_row" ]; }

# sh_stopped succeeds when no container of the stack runs on the first host.
sh_stopped() { [ -z "$(docker exec "$host" docker ps -q --filter "label=com.docker.compose.project=$sm_stack")" ]; }

# sh_approve approves the waiting proposal of the handover on the host $1 as root, first for its effect and then bound to it,
# with the further options. It keeps the exit status, the output in sh_out and the effect in sh_effect. A handover between
# rootless engines sets sh_engine to the engine whose deploy service stores the proposal.
sh_approve() {
	sh_at=$1
	shift
	sh_prop=$(sh_field "$sh_at" proposal)
	sh_fp=$(docker exec -u "$admin" "$sh_at" qhost --output json proposal show "$sh_prop" ${sh_engine:+--engine "$sh_engine"} | jq -er .fingerprint) || fail "the proposal $sh_prop has no fingerprint"
	docker exec -u "$admin" "$sh_at" script -qec "sudo qhost --output json proposal approve $sh_prop --fingerprint $sh_fp ${sh_engine:+--engine $sh_engine} $* >/dev/null 2>/tmp/e2e-effect" /dev/null >/dev/null || true
	sh_effect=$(docker exec "$sh_at" cat /tmp/e2e-effect)
	sh_bound=$(printf '%s\n' "$sh_effect" | sed -n 's/^Effect fingerprint: //p' | tr -d '\r')
	[ -n "$sh_bound" ] || fail "the effect of $sh_prop cannot be approved: $sh_effect"
	sh_code=0
	docker exec -u "$admin" "$sh_at" script -qec "sudo qhost --output json proposal approve $sh_prop --fingerprint $sh_fp --confirm --expect-effect $sh_bound ${sh_engine:+--engine $sh_engine} $* >/tmp/e2e-approve 2>&1" /dev/null >/dev/null || sh_code=$?
	sh_out=$(docker exec "$sh_at" cat /tmp/e2e-approve)
	return "$sh_code"
}

# sh_export approves the export and requires a stopped stack and an archive without a secret.
sh_export() {
	sh_approve "$sh_a" || fail "the approval of the export failed: $sh_out"
	printf '%s' "$sh_effect" | grep -qF "$(sh_field "$sh_b" fingerprint)" || fail "the effect of the export does not show the key of the target: $sh_effect"
	sh_stopped || fail 'the stack runs after the export'
	sh_archive=/var/lib/qhost-deploy/handover/$sh_move/stack.tar.age
	docker exec "$host" head -c 21 "$sh_archive" | grep -q '^age-encryption.org/v1' || fail 'the archive is no file of age'
	for s in "$sm_secret" "$sm_row"; do
		if docker exec "$host" grep -qF "$s" "$sh_archive"; then fail 'the archive holds a secret or data in the clear'; fi
	done
}

# sh_carry lets the station go on until the import waits for its approval, with the same checksum on both hosts.
sh_carry() {
	sh_ask continue --wait 10m || fail "the transfer failed: $sh_stand $(cat "$work/handover.err")"
	sh_is target_state import-proposed
	sh_is next approve
	[ "$(sh_field "$sh_a" sha256)" = "$(sh_field "$sh_b" sha256)" ] && [ "$(sh_field "$sh_a" fingerprint)" = "$(sh_field "$sh_b" fingerprint)" ] ||
		fail 'the two hosts show another checksum or fingerprint'
}

# sh_back requires that the station ends the handover after a failure and the stack runs on the first host again.
sh_back() {
	if sh_ask continue --wait 5m; then fail "the station does not fail a handover that did not move the stack: $sh_stand"; fi
	sh_is next 'done'
	wait_for 'the stack to run on the first host again' 120 stack_healthy_db
	if docker exec "$host" test -e "$sh_archive"; then fail 'the archive is still on the first host'; fi
	out=$(sh_on "$sh_b" sm_objects)
	[ -z "$out" ] || fail "the second host has parts of $sm_stack: $out"
	if docker exec "$sh_b" test -e "$sm_folder"; then fail "the second host has $sm_folder"; fi
	if docker exec "$sh_b" test -e "$sh_archive"; then fail 'the archive is still on the second host'; fi
}

# sh_end_bare sends the end of the handover to the source as a control station that has no proof of the target, over SSH
# with the key of the station, and keeps the answer in sh_stand.
sh_end_bare() {
	docker exec "$sh_station" cat /var/lib/qhost/control-key.json | jq -r .private_key |
		docker exec -i "$sh_station" sh -ec 'umask 077; cat >/tmp/e2e-station-key' || fail 'cannot read the key of the control station'
	sh_stand=$(printf '{"v":1,"question":"station.handover.end","args":{"id":"%s","engine":"system"}}\n' "$sh_move" |
		docker exec -i "$sh_station" ssh -i /tmp/e2e-station-key -o BatchMode=yes -o IdentitiesOnly=yes -o StrictHostKeyChecking=no \
			-o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=10 "qhost-control-propose@$sh_a" 2>&1)
	docker exec "$sh_station" rm -f /tmp/e2e-station-key
}

# sh_diagnose logs what shows why the handover did not behave.
sh_diagnose() {
	log 'scenario: the handover of the stack did not behave as expected; its diagnosis follows'
	log "scenario: station: ${sh_stand:-} $(cat "$work/handover.err" 2>&1)"
	for h in "$sh_a" "$sh_b"; do
		log "scenario: handovers of $h: $(docker exec "$h" qhost --output json stack handover list 2>&1)"
		log "scenario: deploy service of $h: $(docker exec "$h" journalctl -u qhost-deploy -n 40 --no-pager -o cat 2>&1)"
	done
	log "scenario: host service of the station: $(docker exec "$sh_station" journalctl -u qhost -n 40 --no-pager -o cat 2>&1)"
}

scenario_stack_handover() {
	sm_first=$host
	sh_a=$host sh_b=$prefix-move sh_station=$prefix-control-station sh_id=e2e-mover
	sm_secret=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
	sm_row=row-$(date +%s)
	step 'the stack with its database runs on the first host'
	sm_dropin_saved=$work/stack-handover-stack-folders.conf
	rm -f "$sm_dropin_saved"
	if docker exec "$host" test -e "$sm_dropin"; then docker exec "$host" cat "$sm_dropin" >"$sm_dropin_saved" || fail 'cannot keep the stack folders drop-in'; fi
	sm_make_stack
	# Random data keeps the transfer busy long enough to break it off.
	docker exec "$host" sh -c "head -c 200000000 /dev/urandom >'$sm_source/$sm_stack/data/blob'" || fail 'cannot write the large file'

	step 'a second host with a deploy service and a control station without Docker join, and the station is coupled with both hosts'
	sm_second_host
	host=$sm_first
	# Both hosts start from one image, and a station tells its hosts apart by their SSH host keys.
	docker exec "$sh_b" sh -ec 'rm -f /etc/ssh/ssh_host_* && ssh-keygen -A >/dev/null && systemctl restart ssh' || fail 'cannot renew the host keys of the second host'
	sh_on "$sh_b" as_admin 'sudo qhost deploy-service setup --confirm --yes && sudo qhost area on deploy' >/dev/null 2>&1 || fail 'cannot set up the deploy service of the second host'
	sh_on "$sh_b" load_backup_helper
	sh_on "$sh_b" use_backup_image
	sh_on "$sh_b" wait_service
	sh_start_station
	sh_couple "$sh_a"
	sh_couple "$sh_b"
	trap 'sh_diagnose' EXIT

	step 'the handover waits for the approval of the export, and after it the archive reaches the second host through the station'
	sh_begin
	sh_export
	sh_carry

	step 'an end without the proof of the target does not start the stack on the first host while the import is proposed'
	sh_end_bare
	[ "$(printf '%s' "$sh_stand" | jq -r '.result.state // empty')" = needs-admin ] || fail "the first host did not wait for an administrator: $sh_stand"
	sh_stopped || fail 'the first host started the stack without the proof of the target'
	[ "$(sh_field "$sh_b" state)" = import-proposed ] || fail 'the import is no longer proposed on the second host'

	step 'the second host rejects the import, and the stack runs on the first host again'
	docker exec -t -u "$admin" "$sh_b" sudo qhost proposal reject "$(sh_field "$sh_b" proposal)" --reason 'e2e: not here' >"$work/handover.err" 2>&1 ||
		fail "the import could not be rejected: $(cat "$work/handover.err")"
	sh_back

	step 'a restart of the station breaks the transfer off, and it goes on where it stopped'
	sh_begin
	sh_export
	sh_ask continue || fail "the transfer did not begin: $sh_stand $(cat "$work/handover.err")"
	sh_is transferring true
	docker exec "$sh_station" systemctl restart qhost || fail 'cannot restart the host service of the station'
	wait_for 'the host service of the station to serve again' 30 docker exec "$sh_station" sh -c 'qhost --output json status | grep -q "\"host_service\": *\"running\""'
	[ "$(sh_field "$sh_b" state)" = open ] || fail 'the restart did not break the transfer off'
	sh_carry

	step 'the import fails at its first run without its external network, leaves nothing, and the stack runs on the first host again'
	if sh_approve "$sh_b"; then fail "an import without its external network succeeded: $sh_out"; fi
	printf '%s' "$sh_out" | grep -q 'the first run .* ended' || fail "the import did not fail at its first run: $sh_out"
	sh_back

	step 'with the network the stack runs on the second host with its data, and stays on the first, stopped'
	docker exec "$sh_b" docker network create "$sm_net" >/dev/null || fail 'cannot create the external network'
	sh_begin
	sh_export
	sh_carry
	sh_approve "$sh_b" || fail "the import failed: $sh_out"
	sh_on "$sh_b" stack_settled "$sm_stack" succeeded || fail "the first run did not succeed: $sh_out"
	sh_on "$sh_b" sm_data "$sm_folder"
	if sh_ask cancel; then fail "a handover whose stack moved was cancelled: $sh_stand"; fi
	sh_stopped || fail 'the stack runs on both hosts'

	step 'the removal waits for its approval on the first host and then leaves nothing of the stack there'
	sh_ask continue --wait 1m || fail "the removal was not proposed: $sh_stand $(cat "$work/handover.err")"
	sh_is source_state remove-proposed
	sh_stopped || fail 'the stack started on the first host'
	sh_approve "$sh_a" --confirm-stack "$sm_stack" || fail "the removal failed: $sh_out"
	out=$(sm_objects)
	[ -z "$out" ] || fail "the first host has parts of $sm_stack after the removal: $out"
	if docker exec "$host" test -e "$sm_source/$sm_stack"; then fail 'the removal left the folder of the stack'; fi
	sh_ask show || fail "show failed: $sh_stand"
	sh_is next 'done'
	sh_is source_state removed
	sh_is target_state imported

	step 'the station has no part of an archive on its disk, and no log of the three hosts holds a secret'
	out=$(docker exec "$sh_station" sh -c 'grep -rlF age-encryption.org/v1 /var /tmp /home /root /srv 2>/dev/null' || true)
	[ -z "$out" ] || fail "the station has a part of an archive: $out"
	for h in "$sh_a" "$sh_b" "$sh_station"; do
		for s in "$sm_secret" AGE-SECRET-KEY; do
			if docker exec "$h" sh -c 'cat /var/lib/qhost-host/journal/* /var/lib/qhost/logs/* /var/lib/qhost-deploy/logs/* 2>/dev/null; journalctl --no-pager -o cat' | grep -qF -- "$s"; then
				fail "a journal or log of $h holds a secret"
			fi
		done
	done

	step 'the other hosts go, and the first is as before'
	trap - EXIT
	docker rm -f -v "$sh_b" "$sh_station" >/dev/null
	docker volume rm "$sh_b-docker" "$sh_b-containerd" >/dev/null
	out=$(as_admin "sudo qhost control remove $sh_id --confirm 2>&1") || fail "remove of the station failed: $out"
	if [ "$sm_localtime_made" = made ]; then docker exec "$host" rm -f /etc/localtime; fi
	docker exec "$host" docker network rm "$sm_net" >/dev/null || fail 'cannot remove the external network'
	out=$(qd --output json source remove "$sm_source" --yes) || fail "source remove of $sm_source failed: $out"
	docker exec "$host" rm -rf "$sm_source"
	if [ -e "$sm_dropin_saved" ]; then
		docker exec -i "$host" sh -c "cat >'$sm_dropin'" <"$sm_dropin_saved" || fail 'cannot put the stack folders drop-in back'
	else
		docker exec "$host" rm -f "$sm_dropin" || fail 'cannot remove the stack folders drop-in'
	fi
	docker exec "$host" systemctl daemon-reload || fail 'systemctl daemon-reload failed'
	restart_service
	rm -f "$work/handover.err"
	log "scenario: $sm_stack moved to a second host under a control station without Docker, after a rejected, a broken off and a failed try"
}
