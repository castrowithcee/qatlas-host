#!/bin/sh
# Section proxy-network: a stack joins one service to its own network with the reverse proxy through a file qhost
# keeps outside the repository, and no other stack is in that network. demo-stack joins its service app, demo-cache
# does not: after the next rollout a throwaway container in qhost-proxy-demo-stack gets the answer of demo-stack by the
# name app and reaches neither cache nor the container of demo-cache. The join holds after qhost stack update and
# qhost stack rollback, every docker compose up of a run gets the file as its last compose file, and stack check warns
# after a docker compose up by hand without the file until a deploy repairs it. The lines that show prints, committed
# as compose.override.yaml, replace the file: show says compose and docker compose gets no file; adopt keeps the join
# as the file, which docker compose gets again once the lines are gone. leave disconnects and removes the network at
# once, and the next deploy runs demo-stack without the join. demo-cache keeps its container throughout.
# Needs deploy: demo-stack running 1.0.1 with its settings (stack update and rollback refuse a stack without them),
# demo-cache running, and the admin clone ~/stacks. The throwaway container is the backup helper image of the
# environment (Debian: bash with /dev/tcp, no curl or wget).
# Leaves demo-stack on 1.0.1, unpinned and deployed at the head of the branch, without a join, its file or its
# network; only its runs, backups, tags and commits are new.
# Sourced by run.sh; defines only functions and constants.

pnet=qhost-proxy-demo-stack

# pnet_get prints what GET / on port 8080 of the host name $1 answers to a throwaway container in the network of
# demo-stack, and fails when the name does not resolve or nothing answers.
pnet_get() {
	docker exec "$host" docker run --rm --network "$pnet" "$backup_image" timeout 10 bash -c \
		"exec 3<>/dev/tcp/$1/8080 && printf 'GET / HTTP/1.0\r\n\r\n' >&3 && cat <&3" 2>&1
}

# pnet_members prints the running containers of the Compose project $1 that are attached to the network of demo-stack.
pnet_members() {
	docker exec "$host" docker ps -q --filter "label=com.docker.compose.project=$1" --filter "network=$pnet"
}

# pnet_joined succeeds when demo-stack runs and each of its running containers is attached to its network.
pnet_joined() {
	all=$(docker exec "$host" docker ps -q --filter label=com.docker.compose.project=demo-stack)
	[ -n "$all" ] && [ "$(pnet_members demo-stack)" = "$all" ]
}

# pnet_exists succeeds when the engine has the network of demo-stack.
pnet_exists() {
	docker exec "$host" docker network ls --format '{{.Name}}' | grep -qxF "$pnet"
}

# pnet_up_calls prints the docker compose up calls that the log of the run $1 names.
pnet_up_calls() {
	qd stack log "$1" | grep 'run: docker compose .* up -d'
}

# pnet_run_with_file proves that the run $1 succeeded and that each of its up calls got the file of the join as its
# last compose file ($2 = yes) or none got it ($2 = no).
pnet_run_with_file() {
	run_log=$(qd stack log "$1")
	printf '%s' "$run_log" | grep -q ' result succeeded' || fail "the run $1 did not succeed: $run_log"
	calls=$(pnet_up_calls "$1") || fail "the log of the run $1 names no docker compose up: $run_log"
	if [ "$2" = yes ]; then
		if printf '%s\n' "$calls" | grep -vqF -- "-f $pnet_file up -d"; then
			fail "an up call of the run $1 lacks the file $pnet_file as its last compose file: $calls"
		fi
	elif printf '%s\n' "$calls" | grep -qF -- "$pnet_file"; then
		fail "an up call of the run $1 got the file $pnet_file: $calls"
	fi
}

# pnet_reaches proves that the throwaway container gets the answer of demo-stack on version $1 from the name app and
# that it reaches neither the service cache of demo-cache nor its container.
pnet_reaches() {
	out=$(pnet_get app) || fail "a container in $pnet does not reach app of demo-stack: $out"
	printf '%s\n' "$out" | grep -qxF "demo-stack $1" || fail "app in $pnet does not answer as demo-stack $1: $out"
	for name in cache "$pnet_cache_name"; do
		if out=$(pnet_get "$name"); then fail "a container in $pnet reaches $name of demo-cache: $out"; fi
	done
	[ -z "$(pnet_members demo-cache)" ] || fail "a container of demo-cache is in $pnet"
}

# pnet_deploy starts a manual run of demo-stack, waits for it and prints its id.
pnet_deploy() {
	out=$(qd --output json stack deploy demo-stack) || fail "deploy of demo-stack failed: $out"
	id=$(json_values "$out" run | head -n 1)
	[ -n "$id" ] || fail "deploy reported no run: $out"
	wait_for "the run $id" 240 run_finished demo-stack "$id"
	printf '%s' "$id"
}

# pnet_commit runs the git commands $1 in the admin clone, reading standard input, commits with the subject $2 and
# pushes, restarts the service so that it polls, waits for the run of demo-stack and prints its id.
pnet_commit() {
	prev=$(newest_run demo-stack)
	msg=$(as_admin "cd ~/stacks && $1 && git -c user.name='E2E Admin' -c user.email=admin.qhoste2e.test commit -q -m '$2' &&
		git push -q origin main" 2>&1) || fail "cannot push the commit '$2': $msg"
	restart_service
	id=$(next_run demo-stack "$prev") || fail "no run of demo-stack started for the commit: $2"
	wait_for "the run $id" 240 run_finished demo-stack "$id"
	printf '%s' "$id"
}

# scenario_proxy_join proves the join: qhost writes its file outside the repository and changes nothing else, the
# next rollout creates the network before docker compose up and gives it the file last, and only demo-stack is in it.
scenario_proxy_join() {
	step 'stack network join keeps the join of demo-stack in a file of qhost and changes nothing before the rollout'
	wait_for 'demo-stack to be idle' 120 stack_idle demo-stack
	wait_for 'demo-cache to be idle' 120 stack_idle demo-cache
	[ "$(stack_images demo-stack)" = "registry.$domain/demo/app:1.0.1" ] || fail "demo-stack does not run 1.0.1: $(stack_images demo-stack)"
	pnet_cache_id=$(docker exec "$host" docker ps -q --filter label=com.docker.compose.project=demo-cache)
	pnet_cache_name=$(docker exec "$host" docker ps --filter label=com.docker.compose.project=demo-cache --format '{{.Names}}')
	[ -n "$pnet_cache_id" ] && [ -n "$pnet_cache_name" ] || fail 'demo-cache does not run'
	out=$(qd --output json stack network show demo-stack) || fail "stack network show failed: $out"
	printf '%s' "$out" | jq -e --arg n "$pnet" '.state == "none" and .network == $n' >/dev/null || fail "demo-stack has a join before join: $out"
	if pnet_exists; then fail "the network $pnet exists before the join"; fi
	pnet_lines=$(printf 'services:\n  app:\n    networks:\n      default: {}\n      %s:\n        aliases:\n          - app.demo-stack.qhost\nnetworks:\n  %s:\n    external: true' "$pnet" "$pnet")
	out=$(qd --output json stack network join demo-stack app) || fail "stack network join failed: $out"
	printf '%s' "$out" | jq -e --arg l "$pnet_lines" '.state == "file" and .changed == true and .services == ["app"] and (.lines | rtrimstr("\n")) == $l' >/dev/null ||
		fail "unexpected answer of the join: $out"
	pnet_file=$(printf '%s' "$out" | jq -r '.file // empty')
	case $pnet_file in /var/lib/qhost-deploy/networks/*/demo-stack.yml) ;; *) fail "the file of the join is not in the state of the service: $out" ;; esac
	[ "$(docker exec "$host" stat -c %U:%a "$pnet_file")" = root:600 ] || fail "the file $pnet_file is not private to root"
	dirty=$(docker exec "$host" git -C /opt/stacks status --porcelain 2>&1) || fail "git status failed: $dirty"
	[ -z "$dirty" ] || fail "the join changed the working copy: $dirty"
	[ -z "$(pnet_members demo-stack)" ] || fail 'demo-stack is in the network before its rollout'
	out=$(qd_stdout stack network show demo-stack) || fail "stack network show failed: $(qd stack network show demo-stack)"
	printf '%s' "$out" | grep -q 'merge these lines' && printf '%s' "$out" | grep -qF "      $pnet:" && printf '%s' "$out" | grep -qF -- '- app.demo-stack.qhost' ||
		fail "show does not print the lines to put into the compose file: $out"

	step 'the next deploy creates the network first and gives docker compose the file last; only demo-stack is in it'
	run=$(pnet_deploy)
	pnet_run_with_file "$run" yes
	first=$(qd stack log "$run" | grep -m 1 -e "creating the network $pnet" -e 'run: docker compose .* up -d') ||
		fail "the log of the run $run names neither the network nor docker compose up: $(qd stack log "$run")"
	case $first in *"creating the network $pnet"*) ;; *) fail "the run $run did not create the network before docker compose up: $first" ;; esac
	[ "$(docker exec "$host" docker network inspect -f '{{index .Labels "io.qhost.proxy-network"}}' "$pnet")" = demo-stack ] ||
		fail "the network $pnet does not carry the label of demo-stack"
	pnet_joined || fail "demo-stack is not in $pnet after the run $run"
	pnet_reaches 1.0.1
	log "scenario: run $run joined demo-stack to $pnet with $pnet_file; a container there reaches app and not demo-cache"
}

# scenario_proxy_update proves that the join holds after an update by qhost and after the rollback of that update.
scenario_proxy_update() {
	step 'stack update to 1.1.0 keeps demo-stack in its network'
	out=$(qd --output json stack update demo-stack --version 1.1.0 --yes) || fail "update to 1.1.0 failed: $out"
	run=$(json_values "$out" run | head -n 1)
	[ -n "$run" ] && [ "$(json_values "$out" result)" = succeeded ] || fail "the update to 1.1.0 did not succeed: $out"
	[ "$(stack_images demo-stack)" = "registry.$domain/demo/app:1.1.0" ] || fail "demo-stack does not run 1.1.0: $(stack_images demo-stack)"
	pnet_run_with_file "$run" yes
	pnet_joined || fail "demo-stack is not in $pnet after the update run $run"
	pnet_reaches 1.1.0

	step 'stack rollback of the update keeps demo-stack in its network'
	out=$(qd --output json stack rollback demo-stack "$run" --keep-data --yes) || fail "rollback of the update failed: $out"
	printf '%s' "$out" | jq -e '.result == "succeeded" and .pinned == true' >/dev/null || fail "unexpected answer of the rollback: $out"
	back=$(printf '%s' "$out" | jq -r '.run // empty')
	[ -n "$back" ] || fail "the rollback reported no run: $out"
	[ "$(stack_images demo-stack)" = "registry.$domain/demo/app:1.0.1" ] || fail "demo-stack does not run 1.0.1 after the rollback: $(stack_images demo-stack)"
	pnet_run_with_file "$back" yes
	pnet_joined || fail "demo-stack is not in $pnet after the rollback run $back"
	pnet_reaches 1.0.1
	out=$(qd stack unpin demo-stack) || fail "unpin failed: $out"
	log "scenario: demo-stack stayed in $pnet through the update run $run and the rollback run $back"
}

# scenario_proxy_by_hand proves that stack check warns when demo-stack was started by hand without the file of qhost,
# and that a deploy repairs it.
scenario_proxy_by_hand() {
	step 'after a docker compose up by hand without the file stack check warns proxy-network-not-connected'
	out=$(docker exec -w /opt/stacks/demo-stack "$host" docker compose --project-directory /opt/stacks/demo-stack \
		--env-file .env --env-file secrets.env -f compose.yaml up -d --force-recreate 2>&1) || fail "docker compose up by hand failed: $out"
	name=$(docker exec "$host" docker ps --filter label=com.docker.compose.project=demo-stack --format '{{.Names}}')
	[ -n "$name" ] || fail 'demo-stack does not run after docker compose up by hand'
	[ -z "$(pnet_members demo-stack)" ] || fail "demo-stack is still in $pnet after docker compose up by hand"
	out=$(qd --output json stack check demo-stack) || fail "stack check of demo-stack failed: $out"
	printf '%s' "$out" | jq -e --arg c "$name" '[.stacks[].findings[]? | select(.rule == "proxy-network-not-connected")] |
		length == 1 and .[0].severity == "warning" and (.[0].cause | contains($c))' >/dev/null ||
		fail "stack check does not warn proxy-network-not-connected for $name: $out"

	step 'a deploy puts demo-stack back into its network and the warning ends'
	run=$(pnet_deploy)
	pnet_run_with_file "$run" yes
	pnet_joined || fail "the deploy $run did not put demo-stack back into $pnet"
	out=$(qd --output json stack check demo-stack) || fail "stack check of demo-stack failed: $out"
	printf '%s' "$out" | jq -e '[.stacks[].findings[]? | select(.rule | startswith("proxy-network"))] | length == 0' >/dev/null ||
		fail "stack check still warns about the network after the deploy: $out"
	log "scenario: stack check warned for $name started by hand, and the run $run repaired it"
}

# scenario_proxy_compose proves that a join in the compose files replaces the file of qhost, and that adopt keeps it
# as the file once the lines are removed.
scenario_proxy_compose() {
	step 'the lines of show, committed as compose.override.yaml, replace the file: docker compose no longer gets it'
	run=$(printf '%s\n' "$pnet_lines" | pnet_commit 'cat >demo-stack/compose.override.yaml && git pull -q --ff-only &&
		git add demo-stack/compose.override.yaml' 'Join demo-stack to its proxy network in its compose files')
	pnet_run_with_file "$run" no
	qd stack log "$run" | grep 'run: docker compose .* up -d' | grep -qF -- '-f compose.override.yaml' ||
		fail "the run $run did not give docker compose the file compose.override.yaml: $(pnet_up_calls "$run")"
	pnet_joined || fail "demo-stack is not in $pnet with the join in its compose files"
	out=$(qd --output json stack network show demo-stack) || fail "stack network show failed: $out"
	printf '%s' "$out" | jq -e '.state == "compose" and .services == ["app"] and (has("file") | not) and (has("lines") | not)' >/dev/null ||
		fail "show does not report the join in the compose files: $out"

	step 'adopt keeps the join as the file, and docker compose gets it again once the lines are removed'
	out=$(qd --output json stack network adopt demo-stack) || fail "stack network adopt failed: $out"
	printf '%s' "$out" | jq -e --arg f "$pnet_file" '.state == "compose" and .changed == true and .file == $f' >/dev/null ||
		fail "unexpected answer of adopt: $out"
	run=$(pnet_commit 'git pull -q --ff-only && git rm -q demo-stack/compose.override.yaml' 'Remove the proxy network from the compose files of demo-stack' </dev/null)
	pnet_run_with_file "$run" yes
	pnet_joined || fail "demo-stack is not in $pnet after the lines were removed"
	out=$(qd --output json stack network show demo-stack) || fail "stack network show failed: $out"
	printf '%s' "$out" | jq -e --arg f "$pnet_file" --arg l "$pnet_lines" '.state == "file" and .file == $f and (.lines | rtrimstr("\n")) == $l' >/dev/null ||
		fail "show does not report the adopted file: $out"
	log "scenario: the compose join replaced $pnet_file, and adopt kept it as the file"
}

# scenario_proxy_leave proves that leave ends the join at once and that the next deploy runs demo-stack without it;
# demo-cache kept its container throughout.
scenario_proxy_leave() {
	step 'leave disconnects demo-stack, removes the network and the file, and prints the lines to keep the join'
	out=$(qd --output json stack network leave demo-stack) || fail "stack network leave failed: $out"
	printf '%s' "$out" | jq -e --arg l "$pnet_lines" '.state == "none" and .changed == true and (.lines | rtrimstr("\n")) == $l' >/dev/null ||
		fail "unexpected answer of leave: $out"
	if pnet_exists; then fail "the network $pnet is still there after leave: $out"; fi
	if docker exec "$host" test -e "$pnet_file"; then fail "the file $pnet_file is still there after leave"; fi
	[ "$(running_containers demo-stack)" -gt 0 ] || fail 'leave stopped demo-stack'

	step 'the next deploy runs demo-stack without the join; demo-cache kept its container'
	run=$(pnet_deploy)
	pnet_run_with_file "$run" no
	if pnet_exists; then fail "the deploy $run created $pnet without a join"; fi
	stack_healthy demo-stack || fail 'demo-stack is not healthy after the deploy without the join'
	out=$(qd --output json stack network show demo-stack) || fail "stack network show failed: $out"
	printf '%s' "$out" | jq -e '.state == "none"' >/dev/null || fail "demo-stack still has a join: $out"
	out=$(qd --output json stack network show demo-cache) || fail "stack network show of demo-cache failed: $out"
	printf '%s' "$out" | jq -e '.state == "none"' >/dev/null || fail "demo-cache has a join: $out"
	[ "$(docker exec "$host" docker ps -q --filter label=com.docker.compose.project=demo-cache)" = "$pnet_cache_id" ] ||
		fail 'the container of demo-cache changed while demo-stack joined and left its network'
	log "scenario: leave removed $pnet and $pnet_file, and the run $run deployed demo-stack without the join"
}
