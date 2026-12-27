#!/bin/sh
# Section docker-stack: a container recipe is a stack of the deployment. On the host, where the deploy service runs,
# the test recipe test-stack shows its plan without a change, then software install writes its files to
# /srv/qhost/stacks, which qhost creates as a local source, the deploy service commits them and the stack runs with its
# setting and its secret (the secret is in secrets.env, not in Git). A change by hand that was not committed is replaced
# by a new setting, and the undo leaves it uncommitted beside the state committed before, without a run. Removing stops
# the stack, removes the files with a commit and keeps secrets.env. A start brings the stack back with its data after its
# containers were removed, asks before it creates them anew when only their network is gone, and refuses once the source
# changed it, until a deploy rolls it out. Installed again with the same settings the stack runs again; the source is
# released afterwards, so later sections see the host as before.
# Needs install: the host service and the release with the recipe; the helpers of the section software.
# Sourced by run.sh; defines only functions and constants.

# recipe_stack_git runs git in the local source of the container recipes as root, which owns its .git.
recipe_stack_git() {
	docker exec "$host" git -C /srv/qhost/stacks "$@"
}

# recipe_stack_containers prints the ids of the running containers of the test stack.
recipe_stack_containers() {
	docker exec "$host" docker ps -q --filter label=com.docker.compose.project=test-stack
}

# recipe_stack_diagnose logs what shows why the test stack does not run: the runs and their last log, the state of the
# stack for qhost, the changes of the source, the containers of the project and the end of the journal of the deploy service.
recipe_stack_diagnose() {
	log 'scenario: the container stack is not as expected; its diagnosis follows'
	runs=$(qd stack runs test-stack)
	log "scenario: runs of test-stack: $runs"
	last_run=$(printf '%s\n' "$runs" | grep -o '[0-9]\{8\}T[0-9]\{6\}Z-[0-9a-z]*' | head -n 1)
	[ -z "$last_run" ] || log "scenario: log of the run $last_run: $(qd stack log "$last_run")"
	log "scenario: state of test-stack: $(qd --output json status | grep '"stack\.test-stack\.\|"sources\|"head\|poll_error' | tr -s ' ')"
	log "scenario: sources: $(qd --output json source list | tr -s ' \n' ' ')"
	log "scenario: git status of the source: $(recipe_stack_git status --short --untracked-files=all 2>&1)"
	log "scenario: git log of the source: $(recipe_stack_git log --oneline 2>&1)"
	log "scenario: containers of the project: $(docker exec "$host" docker ps -a --filter label=com.docker.compose.project=test-stack --format '{{.Names}} {{.Image}} {{.Status}}' 2>&1)"
	log "scenario: journal of the deploy service: $(docker exec "$host" journalctl -u qhost-deploy -n 60 --no-pager 2>&1)"
}

# recipe_stack_wait is wait_for that writes the diagnosis of the test stack before it fails, also at once when a run of
# the stack ended as failed, which no further waiting changes.
recipe_stack_wait() {
	what=$1 tries=$(($2 * 4))
	shift 2
	i=0
	until "$@" >/dev/null 2>&1; do
		i=$((i + 1))
		if [ "$i" -ge "$tries" ] || { [ $((i % 20)) -eq 0 ] && [ "$(stack_field test-stack last_run)" = failed ]; }; then
			recipe_stack_diagnose
			fail "timeout or a failed run while waiting for $what"
		fi
		sleep 0.25
	done
}

recipe_stack_running() {
	[ "$(stack_images test-stack)" = "$test_stack_image" ] && stack_idle test-stack
}

recipe_stack_stopped() {
	[ -z "$(recipe_stack_containers)" ] && stack_free test-stack
}

# recipe_stack_held succeeds when the deploy service holds the test stack back for a change that is not committed.
recipe_stack_held() {
	stack_field test-stack findings | grep -q local-changes && stack_free test-stack
}

# recipe_stack_runs counts the runs of the test stack.
recipe_stack_runs() {
	qd stack runs test-stack | grep -o '[0-9]\{8\}T[0-9]\{6\}Z-[0-9a-z]*' | sort -u | wc -l
}

# recipe_stack_marker prints the file the test keeps in the volume of the test stack.
recipe_stack_marker() {
	docker exec "$host" sh -ec "docker cp '$1':/data/marker - | tar -xO"
}

# recipe_stack_mounted succeeds when the running container of the test stack has the volume at /data.
recipe_stack_mounted() {
	recipe_stack_running && docker exec "$host" sh -ec "docker inspect -f '{{range .Mounts}}{{.Destination}}{{end}}' $(recipe_stack_containers) | grep -qx /data"
}

# recipe_stack_down stops the test stack through qhost and then removes its containers and network by hand.
recipe_stack_down() {
	out=$(qd stack stop test-stack --yes) || fail "stack stop of test-stack failed: $out"
	docker exec "$host" docker compose -p test-stack down >/dev/null 2>&1 || fail 'cannot take the containers of the stack away'
}

# recipe_stack_drop_networks removes the networks of the stopped test stack and leaves its containers.
recipe_stack_drop_networks() {
	nets=$(docker exec "$host" docker network ls -q --filter label=com.docker.compose.project=test-stack)
	[ -n "$nets" ] || fail 'the test stack has no network of its own'
	for stack_net in $nets; do
		docker exec "$host" docker network rm "$stack_net" >/dev/null || fail 'cannot remove the network of the test stack'
	done
}

scenario_software_stack() {
	stack_dir=/srv/qhost/stacks/test-stack
	# binding /srv/qhost/stacks writes the stack folders drop-in of the deploy service, and source remove keeps the
	# folder in it; the last step puts it back as it found it
	stack_dropin=/etc/systemd/system/qhost-deploy.service.d/10-stack-folders.conf
	stack_dropin_saved=$work/docker-stack-stack-folders.conf
	rm -f "$stack_dropin_saved"
	if docker exec "$host" test -e "$stack_dropin"; then docker exec "$host" cat "$stack_dropin" >"$stack_dropin_saved" || fail 'cannot keep the stack folders drop-in'; fi
	step 'a container recipe shows its plan with the source and the commit and changes nothing without --confirm'
	[ "$(software_status test-stack)" = missing ] || fail "software list shows $(software_status test-stack) for the container recipe, want missing"
	docker exec "$host" test ! -e /srv/qhost || fail '/srv/qhost exists before the first container recipe'
	if out=$(as_admin 'sudo qhost software install test-stack 2>&1'); then fail "software install without --confirm succeeded: $out"; else
		rc=$?
		[ "$rc" -eq 2 ] || fail "software install without --confirm ended with the code $rc, want 2: $out"
	fi
	printf '%s' "$out" | grep -q 'source add /srv/qhost/stacks' || fail "the plan does not show the source: $out"
	printf '%s' "$out" | grep -q 'stack-commit test-stack' || fail "the plan does not show the commit: $out"
	docker exec "$host" test ! -e /srv/qhost || fail 'the plan without --confirm created /srv/qhost'

	step 'software install writes the stack, the deploy service commits it and it runs with its setting and its secret'
	stack_token=token-$(date +%s)
	out=$(as_admin "printf '{\"token\":\"%s\"}' '$stack_token' | sudo qhost --output json software install test-stack greeting=hi --secrets-stdin --confirm 2>&1") ||
		fail "software install of the container recipe failed: $out"
	install_id=$(json_value "$(printf '%s' "$out" | tr -d ' \n')" journal_id)
	[ -n "$install_id" ] || fail "software install reports no journal entry: $out"
	software_journal_has "$install_id" recipe.install
	recipe_stack_wait 'the stack of the container recipe to run' 180 recipe_stack_running
	[ "$(software_status test-stack)" = installed ] || fail "software list shows $(software_status test-stack) after the install, want installed"
	docker exec "$host" grep -qx 'GREETING=hi' "$stack_dir/.env" || fail 'the setting did not reach the .env of the stack'
	docker exec "$host" grep -q "$stack_token" "$stack_dir/secrets.env" || fail 'the secret did not reach secrets.env of the stack'
	[ "$(docker exec "$host" stat -c %U /srv/qhost/stacks/.git)" = root ] || fail '.git of the stack source does not belong to root'
	[ -z "$(recipe_stack_git remote)" ] || fail 'the stack source has a remote'
	files=$(recipe_stack_git ls-tree -r --name-only HEAD)
	printf '%s\n' "$files" | grep -qx 'test-stack/compose.yaml' || fail "the commit does not hold the compose file: $files"
	printf '%s\n' "$files" | grep -qx 'test-stack/.env' || fail "the commit does not hold the .env: $files"
	printf '%s\n' "$files" | grep -q 'secrets.env' && fail "the secret is in Git: $files"
	recipe_stack_git log -p | grep -q "$stack_token" && fail 'the secret is in the history of the stack source'
	qd --output json source list | grep -q '"path": *"/srv/qhost/stacks"' || fail 'the source /srv/qhost/stacks is not bound'

	step 'a start keeps the existing containers'
	docker exec "$host" sh -ec "cd '$stack_dir' && sed -i 's/^    restart: unless-stopped$/&\n    volumes:\n      - data:\/data/' compose.yaml && printf 'volumes:\n  data:\n' >>compose.yaml" ||
		fail 'cannot give the test stack a volume'
	# The volume does not exist yet: the backup before the run leaves it out and the run creates it.
	if docker exec "$host" docker volume inspect test-stack_data >/dev/null 2>&1; then fail 'the volume of the test exists before the run'; fi
	recipe_stack_git -c user.name='E2E Root' -c user.email=root.qhoste2e.test commit -q -am 'Give the test stack a volume' || fail 'cannot commit the volume'
	recipe_stack_wait 'the stack to run with its volume' 180 recipe_stack_mounted
	id=$(recipe_stack_containers)
	docker exec "$host" sh -ec "echo kept >/tmp/e2e-marker && docker cp /tmp/e2e-marker '$id':/data/marker && rm /tmp/e2e-marker" || fail 'cannot write into the volume'
	out=$(qd stack stop test-stack --yes) || fail "stack stop of test-stack failed: $out"
	out=$(qd stack start test-stack --yes) || fail "stack start of the stopped test-stack failed: $out"
	[ "$(recipe_stack_containers)" = "$id" ] || fail 'the start replaced an existing container'

	step 'a start asks before it creates the containers anew because their network is gone, and keeps version and data'
	out=$(qd stack stop test-stack --yes) || fail "stack stop of test-stack failed: $out"
	recipe_stack_drop_networks
	if out=$(qd stack start test-stack --yes); then fail "stack start created containers anew without being asked to: $out"; fi
	printf '%s' "$out" | grep -qF -- '--recreate' || fail "the refused start does not name --recreate: $out"
	[ "$(docker exec "$host" docker ps -aq --filter label=com.docker.compose.project=test-stack)" = "$id" ] || fail 'the refused start changed the containers'
	stack_field test-stack stopped | grep -q . || fail 'the refused start cleared the stopped mark'
	out=$(qd stack start test-stack --yes --recreate) || fail "stack start --recreate failed: $out"
	recipe_stack_running || fail 'the stack does not run with its rolled out version after it was created anew'
	[ "$(recipe_stack_containers)" != "$id" ] || fail 'the start with --recreate kept the container without a network'
	[ "$(recipe_stack_marker "$(recipe_stack_containers)")" = kept ] || fail 'the start with --recreate lost the data of the volume'
	id=$(recipe_stack_containers)
	out=$(qd stack stop test-stack --yes) || fail "stack stop of test-stack failed: $out"
	out=$(qd stack start test-stack --yes --recreate) || fail "stack start --recreate with its network failed: $out"
	[ "$(recipe_stack_containers)" = "$id" ] || fail 'the start with --recreate replaced a container whose network exists'

	step 'a start creates the removed containers from what was rolled out and keeps the data'
	recipe_stack_down
	out=$(qd stack start test-stack --yes) || fail "stack start without containers failed: $out"
	recipe_stack_running || fail 'the stack does not run with its rolled out version after the start'
	[ "$(recipe_stack_marker "$(recipe_stack_containers)")" = kept ] || fail 'the start lost the data of the volume'

	step 'a start refuses to create containers of a stack the source changed since, a deploy rolls it out'
	recipe_stack_down
	recipe_stack_git -c user.name='E2E Root' -c user.email=root.qhoste2e.test revert --no-edit HEAD >/dev/null || fail 'cannot take the volume out again'
	if out=$(qd stack start test-stack --yes); then fail "stack start created containers of a changed stack: $out"; fi
	printf '%s' "$out" | grep -qF 'qhost stack deploy' || fail "the refused start does not name the deploy: $out"
	[ -z "$(docker exec "$host" docker ps -aq --filter label=com.docker.compose.project=test-stack)" ] || fail 'the refused start created a container'
	out=$(qd stack deploy test-stack) || fail "stack deploy of the stopped test-stack failed: $out"
	recipe_stack_wait 'the stack to run after the deploy' 180 recipe_stack_running
	docker exec "$host" docker volume rm test-stack_data >/dev/null || fail 'cannot remove the volume of the test'

	step 'a compose.yaml changed by hand stays unless the change that shows it is chosen, and the undo brings it back'
	compose=$stack_dir/compose.yaml
	docker exec "$host" sh -c "printf '# changed by hand\n' >>'$compose'" || fail 'cannot change the compose file'
	if out=$(as_admin 'sudo qhost software remove test-stack --confirm 2>&1'); then fail "remove took a change by hand away: $out"; fi
	printf '%s' "$out" | grep -qF 'source discard' || fail "the refused removal does not name the way out: $out"
	recipe_stack_running || fail 'the refused removal stopped the stack'
	option=$(software_replace_option "$(software_refused configure test-stack greeting=ho)")
	docker exec "$host" grep -qx '# changed by hand' "$compose" || fail 'the refused configure changed the compose file'
	tree_before=$(recipe_stack_git rev-parse HEAD:test-stack)
	flat=$(software_apply configure test-stack greeting=ho "$option")
	replace_id=$(json_value "$flat" journal_id)
	docker exec "$host" grep -qx '# changed by hand' "$compose" && fail 'configure with the choice kept the change by hand'
	recipe_stack_wait 'the stack to run after the replacement' 180 recipe_stack_running
	[ "$(recipe_stack_git rev-parse HEAD:test-stack)" != "$tree_before" ] || fail 'configure committed no new setting'

	step 'the undo leaves the change by hand uncommitted beside the state committed before, and no run takes it'
	if out=$(as_admin "sudo qhost host undo $replace_id 2>&1"); then fail "undo without --confirm succeeded: $out"; fi
	printf '%s' "$out" | grep -qF "uncommitted: $compose" || fail "the plan of the undo does not name the file that stays uncommitted: $out"
	runs_before=$(recipe_stack_runs)
	out=$(as_admin "sudo qhost --output json host undo $replace_id --confirm 2>&1") || fail "undo of the replacement failed: $out"
	printf '%s' "$out" | grep -qF "uncommitted: $compose" || fail "the result of the undo does not name the file that stays uncommitted: $out"
	docker exec "$host" grep -qx '# changed by hand' "$compose" || fail 'the undo did not bring the change by hand back'
	docker exec "$host" grep -qx 'GREETING=hi' "$stack_dir/.env" || fail 'the undo did not bring the setting back'
	[ "$(recipe_stack_git rev-parse HEAD:test-stack)" = "$tree_before" ] || fail "the repository is not as before the change: $(recipe_stack_git diff --stat "$tree_before" HEAD:test-stack)"
	changes=$(recipe_stack_git status --porcelain --untracked-files=all | grep -v secrets.env)
	[ "$changes" = ' M test-stack/compose.yaml' ] || fail "the undo leaves other changes than the one by hand: $changes"
	recipe_stack_wait 'the deploy service to hold the stack back' 60 recipe_stack_held
	[ "$(recipe_stack_runs)" = "$runs_before" ] || fail 'a run started with the change by hand'
	# replaced again, so the stack goes on with the file of the recipe
	option=$(software_replace_option "$(software_refused configure test-stack greeting=hi)")
	software_apply configure test-stack greeting=hi "$option" >/dev/null
	recipe_stack_wait 'the stack to run with the file of the recipe' 180 recipe_stack_running
	commits_before=$(recipe_stack_git rev-list --count HEAD)

	step 'software remove stops the stack, removes its files with a commit and keeps its data'
	flat=$(software_apply remove test-stack)
	remove_id=$(json_value "$flat" journal_id)
	software_journal_has "$remove_id" recipe.remove
	recipe_stack_wait 'no container of the stack to run' 120 recipe_stack_stopped
	docker exec "$host" test ! -e "$stack_dir/compose.yaml" || fail 'the compose file is still there after the removal'
	docker exec "$host" test ! -e "$stack_dir/.env" || fail 'the .env is still there after the removal'
	docker exec "$host" test -e "$stack_dir/secrets.env" || fail 'the removal deleted secrets.env, which is data of the stack'
	[ "$(software_status test-stack)" = missing ] || fail "software list shows $(software_status test-stack) after the removal, want missing"
	[ "$(recipe_stack_git rev-list --count HEAD)" -gt "$commits_before" ] || fail 'the removal made no commit'
	recipe_stack_git ls-tree -r --name-only HEAD | grep -q '^test-stack/' && fail 'the commit of the removal still holds files of the stack'
	[ -z "$(recipe_stack_git status --porcelain --untracked-files=all | grep -v secrets.env)" ] || fail 'the stack source has uncommitted changes after the removal'

	step 'the same recipe installed again with the same settings runs without a further step'
	docker exec "$host" docker compose -p test-stack down --remove-orphans >/dev/null 2>&1 || fail 'cannot take the containers of the stack away'
	software_apply install test-stack greeting=hi >/dev/null
	recipe_stack_wait 'the stack installed again to run' 180 recipe_stack_running
	docker exec "$host" grep -qx 'GREETING=hi' "$stack_dir/.env" || fail 'the setting did not reach the .env of the stack installed again'
	software_apply remove test-stack >/dev/null
	recipe_stack_wait 'no container of the stack to run' 120 recipe_stack_stopped

	step 'the source and the leftovers of the stack are taken away, so later sections see the host as before'
	docker exec "$host" docker compose -p test-stack down --remove-orphans >/dev/null 2>&1 || true
	out=$(qd --output json source remove /srv/qhost/stacks --yes) || fail "source remove of /srv/qhost/stacks failed: $out"
	docker exec "$host" rm -rf /srv/qhost /etc/qhost/recipes.json
	if [ -e "$stack_dropin_saved" ]; then
		docker exec -i "$host" sh -c "cat >'$stack_dropin'" <"$stack_dropin_saved" || fail 'cannot put the stack folders drop-in back'
	else
		docker exec "$host" rm -f "$stack_dropin" || fail 'cannot remove the stack folders drop-in'
	fi
	docker exec "$host" systemctl daemon-reload || fail 'systemctl daemon-reload failed'
	log "scenario: container recipe installed as $install_id and removed as $remove_id; the commit of each stands in /srv/qhost/stacks"
}
