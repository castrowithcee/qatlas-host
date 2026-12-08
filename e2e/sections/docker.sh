#!/bin/sh
# Section docker: the recipe Docker. On the simulated host, which has Docker CE from the package source of Docker,
# software list shows Docker as foreign, an install is refused in favour of the take-over, and the take-over changes
# no package and not the daemon.json: the packages, the file and the running daemon stay as they were, and removing
# the lead changes none of them either. On a second simulated host without Docker (the base image debian-nodocker,
# started here beside the first one), the deploy service cannot be set up and the refusal names the recipe; software
# install docker then writes the package source of Docker with its key, installs the five packages, starts the
# daemon and records the state, and the deploy service can be set up. The package source of that host is a local copy
# of the one of Docker, served for download.docker.com by the file server of the fakes inside that host.
# A container recipe is a stack of the deployment: on the first host, where the deploy service runs, the test recipe
# test-stack shows its plan without a change, then software install writes its files to /srv/qhost/stacks, which
# qhost creates as a local source, the deploy service commits them and the stack runs with its setting and its secret
# (the secret is in secrets.env, not in Git). Removing stops the stack, removes the files with a commit and keeps
# secrets.env; the source is released afterwards, so later sections see the host as before.
# Debian only. Needs install: the host service and the release with the recipe; the helpers of the section software.
# Sourced by run.sh; defines only functions and constants.

docker_packages='docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin'

# docker_state prints a digest of everything the take-over must leave alone on the host $host: the version of every
# installed package, the daemon.json and the id of the running daemon process.
docker_state() {
	docker exec "$host" sh -c "dpkg-query -W -f '\${Package} \${Version}\n' | sort | sha256sum; sha256sum /etc/docker/daemon.json; systemctl show -p MainPID --value docker"
}

# docker_nodocker_start starts the simulated host without Docker, ready for qhost: booted, trusting the test CA, with
# the package source of Docker at download.docker.com and qhost installed from the test release. It sets $host to it.
docker_nodocker_start() {
	host=$prefix-nodocker
	docker volume create --label "$label" "$host-docker" >/dev/null
	docker volume create --label "$label" "$host-containerd" >/dev/null
	docker run -d --name "$host" --label "$label" --hostname qhost-e2e-nodocker --network "$net" \
		--add-host download.docker.com:127.0.0.1 --privileged --cgroupns=private --tmpfs /run --tmpfs /run/lock $(host_limits) \
		-v "$host-docker:/var/lib/docker" -v "$host-containerd:/var/lib/containerd" \
		"$(base_image debian-nodocker)" >/dev/null || fail 'cannot start the host without Docker'
	wait_for 'the host without Docker to boot' 90 host_booted
	docker cp "$work/ctx/certs/ca.crt" "$host:$ca_dir/$prefix-ca.crt"
	docker exec "$host" $ca_update >/dev/null
	docker cp "$work/ctx/certs" "$host:/certs"
	docker cp "$work/ctx/fakes" "$host:/usr/local/bin/e2e-fakes"
	docker exec -d "$host" /usr/local/bin/e2e-fakes files /srv/e2e-docker
	wait_for 'the package source of Docker' 20 docker exec "$host" curl -fsS -o /dev/null https://download.docker.com/linux/debian/dists/bookworm/Release
	as_admin 'curl -fsSL -o /tmp/install.sh https://github.com/castrowithcee/qatlas-host/releases/latest/download/install.sh &&
		sudo sh /tmp/install.sh && rm -f /tmp/install.sh' || fail 'the installer failed on the host without Docker'
	wait_for 'the host service channel' 20 docker exec "$host" sh -c 'ls /run/qhost | grep -q sock'
}

scenario_docker() {
	step 'a host that has Docker CE shows it as foreign, refuses an install and keeps everything through the take-over'
	[ "$(software_status docker)" = foreign ] || fail "software list shows $(software_status docker) for the Docker of the host, want foreign"
	if out=$(as_admin 'sudo qhost software install docker --confirm 2>&1'); then fail "software install replaced a Docker that was there: $out"; fi
	printf '%s' "$out" | grep -q 'take it over' || fail "software install over a Docker does not name the take-over: $out"
	before=$(docker_state)
	flat=$(software_apply take-over docker)
	takeover_id=$(json_value "$flat" journal_id)
	[ -n "$takeover_id" ] || fail "software take-over reports no journal entry: $flat"
	[ "$(software_status docker)" = taken-over ] || fail "software list shows $(software_status docker) after the take-over, want taken-over"
	[ "$(docker_state)" = "$before" ] || fail 'the take-over changed a package, the daemon.json or restarted the daemon'
	software_journal_has "$takeover_id" recipe.take-over
	software_apply remove docker >/dev/null
	[ "$(software_status docker)" = foreign ] || fail "software list shows $(software_status docker) after removing the lead, want foreign"
	[ "$(docker_state)" = "$before" ] || fail 'removing the lead of Docker changed a package, the daemon.json or the daemon'
	docker exec "$host" rm -f /etc/qhost/recipes.json

	step 'on a host without Docker the deploy service cannot be set up and the refusal names the recipe'
	main_host=$host
	docker_nodocker_start
	[ "$(software_status docker)" = missing ] || fail "software list shows $(software_status docker) on a host without Docker, want missing"
	if out=$(as_admin 'sudo qhost deploy-service setup --confirm --yes 2>&1'); then fail "the setup succeeded without Docker: $out"; fi
	printf '%s' "$out" | grep -q 'qhost software install docker' || fail "the refusal of the setup does not name the recipe: $out"

	step 'software install docker shows its plan, then writes the source with its key, installs Docker CE and starts it'
	if out=$(as_admin 'sudo qhost software install docker 2>&1'); then
		fail "software install without --confirm succeeded: $out"
	else
		rc=$?
		[ "$rc" -eq 2 ] || fail "software install without --confirm ended with the code $rc, want 2: $out"
	fi
	printf '%s' "$out" | grep -q 'qhost-docker.sources' || fail "the plan does not show the package source: $out"
	printf '%s' "$out" | grep -q 'docker-compose-plugin' || fail "the plan does not show the packages: $out"
	[ -z "$(package_version docker-ce)" ] || fail 'software install without --confirm installed Docker'
	flat=$(software_apply install docker)
	install_id=$(json_value "$flat" journal_id)
	[ -n "$install_id" ] || fail "software install reports no journal entry: $flat"
	for pkg in $docker_packages; do
		[ -n "$(package_version "$pkg")" ] || fail "$pkg is not installed after software install docker"
	done
	docker exec "$host" grep -qx 'URIs: https://download.docker.com/linux/debian' /etc/apt/sources.list.d/qhost-docker.sources || fail 'the package source of Docker is not written for this release'
	docker exec "$host" grep -qx 'Suites: bookworm' /etc/apt/sources.list.d/qhost-docker.sources || fail 'the package source of Docker names the wrong suite'
	docker exec "$host" grep -q 'BEGIN PGP PUBLIC KEY BLOCK' /etc/apt/keyrings/qhost-docker.asc || fail 'the key of Docker is not written'
	[ "$(docker exec "$host" systemctl is-active docker)" = active ] || fail 'the daemon does not run after software install docker'
	docker exec "$host" docker compose version >/dev/null || fail 'docker compose does not run after software install docker'
	[ "$(software_status docker)" = installed ] || fail "software list shows $(software_status docker) after the install, want installed"
	software_journal_has "$install_id" recipe.install

	step 'the deploy service can be set up on the host that got Docker from the recipe'
	out=$(as_admin 'sudo qhost --output json deploy-service setup --confirm --yes 2>&1') || fail "the setup failed after the recipe: $out"
	printf '%s' "$out" | grep -q '"changed": *true' || fail "the setup did not report a change: $out"
	wait_for 'the deploy service to run' 30 docker exec "$host" systemctl is-active qhost-deploy

	docker rm -f -v "$host" >/dev/null
	docker volume rm "$host-docker" "$host-containerd" >/dev/null
	host=$main_host
	log "scenario: Docker taken over as $takeover_id and installed as $install_id, deploy service set up on the new host"
}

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

scenario_software_stack() {
	stack_dir=/srv/qhost/stacks/test-stack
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

	step 'the source and the leftovers of the stack are taken away, so later sections see the host as before'
	docker exec "$host" docker compose -p test-stack down --remove-orphans >/dev/null 2>&1 || true
	out=$(qd --output json source remove /srv/qhost/stacks --yes) || fail "source remove of /srv/qhost/stacks failed: $out"
	docker exec "$host" rm -rf /srv/qhost
	log "scenario: container recipe installed as $install_id and removed as $remove_id; the commit of each stands in /srv/qhost/stacks"
}
