#!/bin/sh
# Section stack-moves: a control station without Docker moves three small stacks of one source from one simulated host to
# another with qhost control move. While the second host gave the station only the role read, and while a host runs an
# earlier release than a move needs, the preview names the host and the reason and no move begins. With the newer release on
# both, the preview reports each stack and compares the selection with the target, and a stack of the same name there is
# named. The stacks move one after the other. A restart of the host service of the station in the middle of the first is
# taken up without a further command and without a second handover. The second stack fails on the target at its first run,
# without its external network, goes back and runs on the first host again, and the third begins all the same. The move
# then says for each stack what came of it and what is left to do outside of qhost, and no stack runs on both hosts.
# Needs install: the deploy service of the first host and the test release the two other hosts install. It uses the helpers
# of the sections stack-move (the second host) and stack-handover (the station and the approvals). The two hosts get a build
# of the sources with the release a move needs; the first gets its program back. Leaves the first host as before and
# removes the two others. Debian only. Sourced by run.sh; defines only functions and constants.

mv_source=/srv/e2e-moves-source
mv_taken=/srv/e2e-moves-taken
mv_net=e2e-moves-shared
mv_port=18091

# mv_write makes the stack $2 in the source $1 on $host; $3 is appended to its only service, $4 to the file.
mv_write() {
	docker exec "$host" mkdir -p "$1/$2" || fail "cannot create the stack $2"
	printf 'services:\n  app:\n    image: registry.%s/demo/app:1.0.0\n    restart: unless-stopped\n    environment:\n      DEMO_NAME: %s\n      DEMO_VERSION: 1.0.0\n%b%b' \
		"$domain" "$2" "${3:-}" "${4:-}" | docker exec -i "$host" sh -ec "cat >'$1/$2/compose.yaml'" || fail "cannot write the stack $2"
}

# mv_add_source commits the source $1 on $host, adds it and waits for the first run of the stacks $2...
mv_add_source() {
	mv_dir=$1
	shift
	docker exec "$host" sh -ec "cd '$mv_dir' && git init -q -b main && git add -A && git -c user.name='E2E Root' -c user.email=root.qhoste2e.test commit -q -m 'Add the stacks'" ||
		fail "cannot create the repository of $mv_dir"
	out=$(qd --output json source add "$mv_dir" --yes) || fail "source add of $mv_dir failed: $out"
	wait_for 'the deploy service to answer' 30 qd status
	for mv_name in "$@"; do wait_for "the first run of $mv_name" 300 stack_settled "$mv_name" succeeded; done
}

# mv_running succeeds when a container of the stack $2 runs on the host $1.
mv_running() { [ -n "$(docker exec "$1" docker ps -q --filter "label=com.docker.compose.project=$2")" ]; }

# mv_newer gives the host $1 the build of the sources with the release a move needs and waits for both services.
mv_newer() {
	docker cp "$work/qhost.newer" "$1:/usr/local/bin/qhost.new" &&
		docker exec "$1" sh -c 'chmod 755 /usr/local/bin/qhost.new && mv /usr/local/bin/qhost.new /usr/local/bin/qhost && systemctl restart qhost qhost-deploy' ||
		fail "cannot give $1 the newer release"
	sh_on "$1" wait_service
	sh_on "$1" wait_for "the host service of $1" 30 host_serving
	wait_for "the channel of the control stations of $1" 30 docker exec "$1" sh -c 'ls /run/qhost-control-propose | grep -q sock'
}

# The JSON of qhost leaves out empty lists, so those are null in the filters below.
# mv_station runs qhost with the arguments $@ on the station.
mv_station() { docker exec -u "$admin" "$sh_station" qhost "$@"; }

# mv_preview keeps the preview of the three stacks in mv_out and requires that it matches the jq filter $1.
mv_preview() {
	mv_out=$(mv_station --output json control handover preview mv-one mv-two mv-three --from "$sh_a" --to "$sh_b" 2>"$work/moves.err") ||
		fail "the preview failed: $mv_out $(cat "$work/moves.err")"
	printf '%s' "$mv_out" | jq -e --arg a "$sh_a" --arg b "$sh_b" --arg n "$mv_need" "$1" >/dev/null || fail "unexpected preview: $mv_out"
}

# mv_refused requires that no move begins and that the refusal holds $1.
mv_refused() {
	if mv_out=$(mv_station control move start mv-one mv-two mv-three --from "$sh_a" --to "$sh_b" 2>&1); then fail "a move began with a host that cannot take part: $mv_out"; fi
	printf '%s' "$mv_out" | grep -qF -- "$1" || fail "the refusal does not say '$1': $mv_out"
	[ "$(mv_station --output json control move list | jq length)" = 0 ] || fail 'the refused start kept a move'
}

# mv_show prints the move $mv_id.
mv_show() { mv_station --output json control move show "$mv_id"; }

# mv_field prints the field $2 of the stack $1 of the move.
mv_field() { mv_show | jq -r --arg s "$1" --arg f "$2" '.stacks[] | select(.stack == $s) | .[$f]'; }

# mv_is succeeds when the field $2 of the stack $1 is $3.
mv_is() { [ "$(mv_field "$1" "$2")" = "$3" ]; }

# mv_over succeeds when the move is over.
mv_over() { [ "$(mv_show | jq -r .state)" = done ]; }

# mv_wait waits until the stack $1 is at the step $2 and keeps the id of its handover in sh_move for sh_approve.
mv_wait() {
	wait_for "$1 to reach the step $2" 300 mv_is "$1" step "$2"
	sh_move=$(mv_field "$1" handover)
	[ -n "$sh_move" ] || fail "$1 has no handover at the step $2: $(mv_show)"
}

# mv_moves leads the stack $1, which succeeds on the second host, through its three approvals.
mv_moves() {
	mv_wait "$1" approve-import
	sh_approve "$sh_b" || fail "the import of $1 failed: $sh_out"
	mv_wait "$1" approve-removal
	mv_running "$sh_b" "$1" || fail "$1 does not run on the second host"
	if mv_running "$sh_a" "$1"; then fail "$1 runs on both hosts"; fi
	sh_approve "$sh_a" --confirm-stack "$1" || fail "the removal of $1 failed: $sh_out"
	wait_for "$1 to be moved" 300 mv_is "$1" result moved
}

# mv_diagnose logs what shows why the move did not behave.
mv_diagnose() {
	log 'scenario: the move of the stacks did not behave as expected; its diagnosis follows'
	log "scenario: move: $(mv_show 2>&1) ${mv_out:-} $(cat "$work/moves.err" 2>&1)"
	for h in "$sh_a" "$sh_b"; do
		log "scenario: handovers of $h: $(docker exec "$h" qhost --output json stack handover list 2>&1)"
		log "scenario: deploy service of $h: $(docker exec "$h" journalctl -u qhost-deploy -n 40 --no-pager -o cat 2>&1)"
	done
	log "scenario: host service of the station: $(docker exec "$sh_station" journalctl -u qhost -n 40 --no-pager -o cat 2>&1)"
}

scenario_stack_moves() {
	sm_first=$host
	sh_a=$host sh_b=$prefix-move sh_station=$prefix-control-station sh_id=e2e-mover
	mv_need=$(sed -n 's/^const StationMovePreviewSince = "\(.*\)"$/\1/p' "$root/internal/control/station_movepreview.go")
	[ -n "$mv_need" ] || fail 'cannot read the release a move needs'

	step 'three small stacks of one source run on the first host, the second one with an external network'
	sm_dropin_saved=$work/stack-moves-stack-folders.conf
	rm -f "$sm_dropin_saved"
	if docker exec "$host" test -e "$sm_dropin"; then docker exec "$host" cat "$sm_dropin" >"$sm_dropin_saved" || fail 'cannot keep the stack folders drop-in'; fi
	docker exec "$host" rm -rf "$mv_source" || fail 'cannot clear the source'
	mv_write "$mv_source" mv-one "    ports:\n      - \"$mv_port:8080\"\n"
	mv_write "$mv_source" mv-two '    networks:\n      - shared\n' "networks:\n  shared:\n    external: true\n    name: $mv_net\n"
	mv_write "$mv_source" mv-three
	docker exec "$host" docker network create "$mv_net" >/dev/null || fail 'cannot create the external network'
	mv_add_source "$mv_source" mv-one mv-two mv-three

	step 'a second host with a deploy service and a control station without Docker join; the second host gives the station the role read'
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
	mv_token=$(docker exec -u "$admin" "$sh_b" sudo qhost control invite --confirm --output json --address "$sh_b" --id "$sh_id" 2>"$work/moves.err" | jq -r '.token // empty')
	[ -n "$mv_token" ] || fail "the invitation of the role read printed no token: $(cat "$work/moves.err")"
	out=$(printf '%s\n' "$mv_token" | docker exec -i -u "$admin" "$sh_station" sh -c 'sudo qhost control redeem --stdin --output json 2>&1') ||
		fail "the station could not redeem the token: $out"
	trap 'mv_diagnose' EXIT

	step 'a host of the role read, then one of an earlier release, cannot take part, and no move begins'
	(cd "$root" && GOOS=linux GOARCH=$(host_arch) CGO_ENABLED=0 GOPROXY=off GOTOOLCHAIN=local \
		go build -ldflags "-X github.com/castrowithcee/qatlas-host/internal/buildinfo.Version=$mv_need" -o "$work/qhost.newer" .) || fail 'cannot build the newer release'
	docker exec "$sh_a" cp -p /usr/local/bin/qhost /root/qhost.e2e-moves || fail 'cannot keep the program of the first host'
	mv_newer "$sh_a"
	mv_preview '.source == $a + ": ready" and (.target | contains("role read")) and .findings == null and .fits == null'
	mv_refused 'the role read'
	docker exec -u "$admin" "$sh_b" sudo qhost control remove "$sh_id" --confirm >"$work/moves.err" 2>&1 || fail "remove of the station failed: $(cat "$work/moves.err")"
	sh_couple "$sh_b"
	mv_preview '.source == $a + ": ready" and (.target | contains("needs qhost " + $n + " or newer"))'
	mv_refused "needs qhost $mv_need or newer"
	mv_newer "$sh_b"

	step 'the preview reports each stack, compares the selection with the second host and names a stack of the same name there'
	docker exec "$sh_b" mkdir -p "$mv_taken" || fail 'cannot create the source of the second host'
	host=$sh_b
	mv_write "$mv_taken" mv-one
	mv_add_source "$mv_taken" mv-one
	host=$sm_first
	mv_preview '.source == $a + ": ready" and .target == $b + ": ready" and (.stacks | length == 3 and all(.[]; contains("(system): no block"))) and
		any(.findings[]; startswith("possible-conflict: The target has a stack mv-one in the engine system already.")) and
		(.findings + .fits | join(" ") | ascii_downcase | test("space|disk") and test("memory") and test("cpu") and test("port") and test("engine system"))'
	out=$(sh_on "$sh_b" qd stack remove mv-one --confirm-stack mv-one) || fail "stack remove on the second host failed: $out"
	out=$(sh_on "$sh_b" qd source remove "$mv_taken" --yes) || fail "source remove on the second host failed: $out"
	docker exec "$sh_b" rm -rf "$mv_taken"

	step 'the move begins with the first stack, and the others wait'
	mv_out=$(mv_station --output json control move start mv-one mv-two mv-three --from "$sh_a" --to "$sh_b" 2>"$work/moves.err") ||
		fail "the move could not begin: $mv_out $(cat "$work/moves.err")"
	mv_id=$(printf '%s' "$mv_out" | jq -r '.id // empty')
	[ -n "$mv_id" ] || fail "the move has no id: $mv_out"
	printf '%s' "$mv_out" | jq -e '.background and .state == "running"' >/dev/null || fail "the host service does not lead the move: $mv_out"
	mv_wait mv-one approve-export
	mv_is mv-two step waiting && mv_is mv-three step waiting || fail "a second stack began before the first was over: $(mv_show)"

	step 'the host service of the station restarts in the middle of the first stack and goes on by itself with the same handover'
	sh_approve "$sh_a" || fail "the export of mv-one failed: $sh_out"
	mv_handover=$sh_move
	docker exec "$sh_station" systemctl restart qhost || fail 'cannot restart the host service of the station'
	wait_for 'the host service of the station to serve again' 30 docker exec "$sh_station" sh -c 'qhost --output json status | grep -q "\"host_service\": *\"running\""'
	mv_wait mv-one approve-import
	[ "$sh_move" = "$mv_handover" ] || fail "mv-one got another handover after the restart: $mv_handover, then $sh_move"
	for h in "$sh_a" "$sh_b"; do
		[ "$(docker exec -u "$admin" "$h" qhost --output json stack handover list | jq '[.[] | select(.stack == "mv-one")] | length')" = 1 ] ||
			fail "$h has not exactly one handover of mv-one"
	done
	mv_moves mv-one

	step 'the second stack fails at its first run on the second host and runs on the first again, and the third begins'
	mv_wait mv-two approve-export
	sh_approve "$sh_a" || fail "the export of mv-two failed: $sh_out"
	mv_wait mv-two approve-import
	if sh_approve "$sh_b"; then fail "an import without its external network succeeded: $sh_out"; fi
	printf '%s' "$sh_out" | grep -q 'the first run .* ended' || fail "the import did not fail at its first run: $sh_out"
	wait_for 'mv-two to stay on the first host' 300 mv_is mv-two result stays
	wait_for 'mv-two to run on the first host again' 120 mv_running "$sh_a" mv-two
	mv_wait mv-three approve-export
	sh_approve "$sh_a" || fail "the export of mv-three failed: $sh_out"
	mv_moves mv-three

	step 'the move is over, names for each stack what came of it and what is left to do, and no stack runs on both hosts'
	wait_for 'the move to be over' 120 mv_over
	mv_out=$(mv_show)
	printf '%s' "$mv_out" | jq -e --arg b "$sh_b" --arg p "tcp/$mv_port" '.state == "done" and
		([.stacks[] | [.stack, .result]] == [["mv-one", "moved"], ["mv-two", "stays"], ["mv-three", "moved"]]) and
		.stacks[1].reason == "failed" and .stacks[1].reason_on == $b and .stacks[1].todo == null and
		.stacks[0].todo == [{code: "dns", values: [$b]}, {code: "ports", values: [$p]}] and .stacks[2].todo == [{code: "dns", values: [$b]}]' >/dev/null ||
		fail "unexpected end of the move: $mv_out"
	out=$(mv_station control move show "$mv_id" 2>&1) || fail "show failed: $out"
	for s in "stays on $sh_a: the work on $sh_b failed" "point the DNS records that lead to it at $sh_b"; do
		printf '%s' "$out" | grep -qF -- "$s" || fail "show does not say '$s': $out"
	done
	if out=$(mv_station control move continue "$mv_id" 2>&1); then fail "a move with a stack that did not move succeeded: $out"; fi
	printf '%s' "$out" | grep -qF 'did not move: mv-two' || fail "the failure does not name the stack: $out"
	for s in mv-one mv-three; do
		mv_running "$sh_b" "$s" || fail "$s does not run on the second host"
		[ -z "$(docker exec "$sh_a" docker ps -aq --filter "label=com.docker.compose.project=$s")" ] || fail "the first host still has containers of $s"
		if docker exec "$sh_a" test -e "$mv_source/$s"; then fail "the first host still has the folder of $s"; fi
	done
	mv_running "$sh_a" mv-two || fail 'mv-two does not run on the first host'
	[ -z "$(docker exec "$sh_b" docker ps -aq --filter label=com.docker.compose.project=mv-two)" ] || fail 'the second host has containers of mv-two'

	step 'the other hosts go, and the first is as before'
	trap - EXIT
	docker rm -f -v "$sh_b" "$sh_station" >/dev/null
	docker volume rm "$sh_b-docker" "$sh_b-containerd" >/dev/null
	out=$(as_admin "sudo qhost control remove $sh_id --confirm 2>&1") || fail "remove of the station failed: $out"
	docker exec "$host" docker compose -p mv-two down --remove-orphans -v >/dev/null 2>&1 || fail 'cannot take mv-two down'
	docker exec "$host" docker network rm "$mv_net" >/dev/null || fail 'cannot remove the external network'
	out=$(qd --output json source remove "$mv_source" --yes) || fail "source remove of $mv_source failed: $out"
	docker exec "$host" rm -rf "$mv_source"
	if [ -e "$sm_dropin_saved" ]; then
		docker exec -i "$host" sh -c "cat >'$sm_dropin'" <"$sm_dropin_saved" || fail 'cannot put the stack folders drop-in back'
	else
		docker exec "$host" rm -f "$sm_dropin" || fail 'cannot remove the stack folders drop-in'
	fi
	docker exec "$host" sh -c 'mv /root/qhost.e2e-moves /usr/local/bin/qhost && systemctl daemon-reload && systemctl restart qhost' || fail 'cannot put the program of the first host back'
	restart_service
	wait_for 'the host service of the first host' 30 host_serving
	rm -f "$work/moves.err" "$work/handover.err" "$work/qhost.newer"
	log 'scenario: two of three stacks moved under a control station without Docker; the one that failed runs on its host again'
}
