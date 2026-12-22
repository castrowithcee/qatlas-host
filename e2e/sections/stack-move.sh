#!/bin/sh
# Section stack-move: a stack moves from one simulated host to another through an encrypted archive. The stack of the
# first host is one of a local source and has a PostgreSQL database in a named volume, an app with a data folder, a second volume, /etc/localtime,
# settings and a secrets.env. Its export stops it and writes a file that holds neither the secret nor the row of the
# database in the clear. A second host of the same image, with Docker and only the installed qhost, gets the file. There a
# wrong passphrase is refused, the preview changes nothing, and an import without --enable-deploy stops before any change.
# A port of the stack that is taken blocks the preview. An import without the external network of the app loads the dump and
# fails at the first run, in docker compose up, and leaves nothing of the stack: no container, volume, network,
# folder, source, drop-in entry, dump, private folder or pulled image. The archive has three routes, two of them to different services of the stack, and an open port with its
# reason. With the network, Traefik and ufw on the second host the import succeeds although one of the domains has a route
# there already, which is named: the other route is in the list, the proxy answers for it with the app, and the port is
# open with its reason. The database has the row, the data folder its file with the numeric owner, the volume its file, secrets.env
# and the settings are the same, the first commit lacks the secret, and the run succeeded. A second import of the same
# archive is refused and leaves the stack running. No journal or log of the second host holds the passphrase.
# Then the stack is removed there, with its route and its port, and the same archive goes into a local source that exists and has a stack of its own:
# without the network the import fails at its first run and its commit is reverted, the working copy is clean and nothing
# of the stack is left; with the network it succeeds with the same data in exactly one new commit, which holds the
# folder and the settings and no secret. The other stack of the source runs on without a restart through both.
# At last that source gets a remote that only SSH reaches, and the stack comes into it once more: while the remote cannot
# be reached the import stops before it changes anything and names the way out, the commit of an import whose first run
# fails and its revert both reach the remote, and so does the one commit of the import that works.
# Needs install: the deploy service of the first host and the test release the second host installs. It uses the helpers
# of the sections access (fwp_restore), software and traefik-routes (the answers of a proxy).
# Leaves the first host as before and removes the second one. Debian only, as the second host is not prepared for others.
# Sourced by run.sh; defines only functions and constants.

sm_stack=move-demo
sm_source=/srv/e2e-move-source
sm_folder=/srv/$sm_stack
sm_dropin=/etc/systemd/system/qhost-deploy.service.d/10-stack-folders.conf
sm_port=18090
sm_reason='e2e move port'
# The external network the app joins, the domain that moves and the one that is taken on the second host.
sm_net=e2e-move-shared
sm_domain=move.routes.test
sm_taken=taken.routes.test
sm_api=api.move.routes.test
# The source of the second host that exists before the import, with the stack $sm_other.
sm_target=/srv/e2e-move-target
sm_other=move-other
# The repository at the git server that source gets as its remote; the section makes and removes it.
sm_repo=stacks-move

# sm_sql runs the SQL statement $1 in the database of the stack on $host and prints the plain result.
sm_sql() {
	docker exec "$host" sh -c "docker exec \$(docker ps -q --filter label=com.docker.compose.project=$sm_stack --filter label=com.docker.compose.service=db) psql -h 127.0.0.1 -U postgres -tAc \"\$1\"" sh "$1"
}

# sm_objects prints what $host has of the stack: containers, volumes, networks with the one to the proxy, and the join.
sm_objects() {
	docker exec "$host" sh -c "docker ps -aq --filter label=com.docker.compose.project=$sm_stack; docker volume ls -q | grep '^$sm_stack' || true; docker network ls -q --filter label=com.docker.compose.project=$sm_stack
		docker network ls --format '{{.Name}}' | grep -x 'qhost-proxy-$sm_stack' || true; find /var/lib/qhost-deploy/networks -name '$sm_stack.yml' 2>/dev/null || true"
}

# sm_import imports the archive on the second host with the passphrase $1 and the further arguments.
sm_import() {
	sm_pass=$1
	shift
	printf '%s\n' "$sm_pass" | as_admin "sudo qhost --output json stack import /home/$admin/move.tar.age --passphrase-stdin $* 2>/tmp/e2e-move.err"
}

sm_err() { docker exec "$host" cat /tmp/e2e-move.err; }

# sm_nothing fails unless the second host has nothing of the stack; $1 says after what.
sm_nothing() {
	out=$(sm_objects)
	[ -z "$out" ] || fail "the engine of the second host has parts of $sm_stack after $1: $out"
	for f in "$sm_folder" "$sm_dropin" "/var/lib/qhost-deploy/restore/$sm_stack" "/var/lib/qhost-deploy/removals/$sm_stack.json" /var/lib/qhost-host/import /var/lib/qhost-deploy/sources/srv-$sm_stack; do
		if docker exec "$host" test -e "$f"; then fail "the second host has $f after $1"; fi
	done
	if docker exec "$host" docker image inspect "$test_postgres_image" >/dev/null 2>&1; then fail "the second host has the image of the database after $1"; fi
}

# sm_diagnose logs what shows why the second host did not behave.
sm_diagnose() {
	log 'scenario: the move of the stack did not behave as expected; its diagnosis follows'
	log "scenario: import: $(sm_err 2>&1 | tail -n 40)"
	log "scenario: containers: $(docker exec "$host" docker ps -a --format '{{.Names}} {{.Image}} {{.Status}}' 2>&1)"
	log "scenario: volumes: $(docker exec "$host" docker volume ls 2>&1)"
	log "scenario: routes: $(as_admin 'qhost route list 2>&1')"
	log "scenario: state and runs of the proxy: $(qd stack runs traefik) $(qd --output json status | jq -c '[.. | objects | select(.name? == "traefik")]' 2>&1)"
	log "scenario: journal of the deploy service: $(docker exec "$host" journalctl -u qhost-deploy -n 60 --no-pager -o cat 2>&1)"
}

# sm_second_host starts the second host with an engine of its own and qhost from the installer, and sets $host to it; $@
# are further options of docker run.
sm_second_host() {
	host=$prefix-move
	docker volume create --label "$label" "$host-docker" >/dev/null
	docker volume create --label "$label" "$host-containerd" >/dev/null
	docker run -d --name "$host" --label "$label" --hostname qhost-e2e-move --network "$net" \
		--privileged --cgroupns=private --tmpfs /run --tmpfs /run/lock $(host_limits) \
		-v "$host-docker:/var/lib/docker" -v "$host-containerd:/var/lib/containerd" "$@" "$(host_image)" >/dev/null ||
		fail 'cannot start the second host'
	wait_for 'the second host to boot' 90 host_booted
	docker cp "$work/ctx/certs/ca.crt" "$host:$ca_dir/$prefix-ca.crt"
	docker exec "$host" $ca_update >/dev/null
	docker exec "$host" mkdir -p "/etc/docker/certs.d/registry.$domain"
	docker cp "$work/ctx/certs/ca.crt" "$host:/etc/docker/certs.d/registry.$domain/ca.crt"
	wait_docker_boot 'the engine of the second host'
	as_admin 'curl -fsSL -o /tmp/install.sh https://github.com/castrowithcee/qatlas-host/releases/latest/download/install.sh &&
		sudo sh /tmp/install.sh && rm -f /tmp/install.sh' >/dev/null 2>&1 || fail 'the installer failed on the second host'
	wait_for 'the host service of the second host' 30 docker exec "$host" sh -c 'ls /run/qhost | grep -q sock'
	sm_localtime >/dev/null || fail 'cannot make /etc/localtime on the second host'
}

# sm_localtime makes sure $host has /etc/localtime, which the stack mounts, and prints "made" when it had to make it.
sm_localtime() {
	docker exec "$host" sh -c 'test -e /etc/localtime || { : >/etc/localtime && echo made; }'
}

# sm_make_stack makes the source with the stack on the first host and waits for its first run.
sm_make_stack() {
	sm_dropin_saved=$work/stack-move-stack-folders.conf
	rm -f "$sm_dropin_saved"
	if docker exec "$host" test -e "$sm_dropin"; then docker exec "$host" cat "$sm_dropin" >"$sm_dropin_saved" || fail 'cannot keep the stack folders drop-in'; fi
	sm_localtime_made=$(sm_localtime) || fail 'cannot make /etc/localtime on the first host'
	docker exec "$host" sh -ec "rm -rf '$sm_source' && mkdir -p '$sm_source/$sm_stack/data' '$sm_source/.qatlas/qhost'" || fail 'cannot create the source'
	cat <<EOF | docker exec -i "$host" sh -ec "cat >'$sm_source/$sm_stack/compose.yaml'"
services:
  db:
    image: $test_postgres_image
    restart: unless-stopped
    environment:
      POSTGRES_PASSWORD: \${PG_PASSWORD}
    volumes:
      - pgdata:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -h 127.0.0.1 -U postgres"]
      interval: 2s
      timeout: 3s
      retries: 60
  api:
    image: registry.$domain/demo/app:1.0.0
    restart: unless-stopped
    environment:
      DEMO_NAME: $sm_stack-api
      DEMO_VERSION: 1.0.0
  app:
    image: registry.$domain/demo/app:1.0.0
    restart: unless-stopped
    environment:
      DEMO_NAME: $sm_stack
      DEMO_VERSION: 1.0.0
    ports:
      - "$sm_port:8080"
    networks:
      - default
      - shared
    volumes:
      - ./data:/data
      - state:/state
      - /etc/localtime:/etc/localtime:ro

volumes:
  pgdata: {}
  state: {}

networks:
  shared:
    external: true
    name: $sm_net
EOF
	docker exec "$host" docker network create "$sm_net" >/dev/null || fail 'cannot create the external network'
	docker exec "$host" sh -ec "cd '$sm_source' && umask 022 && printf 'secrets.env\ndata/\n' >$sm_stack/.gitignore &&
		printf 'version: 2\nbackup:\n  paths:\n    - data\n  volumes:\n    - pgdata\n    - state\n' >.qatlas/qhost/$sm_stack.yaml &&
		printf 'the data of the app\n' >$sm_stack/data/note.txt && chown 12345:12346 $sm_stack/data/note.txt && chmod 0640 $sm_stack/data/note.txt &&
		git init -q -b main && git add -A && git -c user.name='E2E Root' -c user.email=root.qhoste2e.test commit -q -m 'Add the $sm_stack stack' &&
		umask 077 && printf 'PG_PASSWORD=$sm_secret\n' >$sm_stack/secrets.env" || fail 'cannot create the repository of the source'
	out=$(qd --output json source add "$sm_source" --yes) || fail "source add of $sm_source failed: $out"
	wait_for 'the deploy service to answer' 30 qd status
	wait_for "the first run of $sm_stack" 300 stack_settled "$sm_stack" succeeded
	wait_for 'the database to answer' 60 sm_sql 'select 1'
	sm_sql "create table e2e_move (note text); insert into e2e_move values ('$sm_row')" >/dev/null || fail 'cannot write the row'
	docker exec "$host" sh -ec "printf 'kept in a volume\n' >/var/lib/docker/volumes/${sm_stack}_state/_data/state.txt" || fail 'cannot write into the volume'
}

# sm_remove_stack takes away what sm_make_stack made on the first host, which is $host again.
sm_remove_stack() {
	if [ "$sm_localtime_made" = made ]; then docker exec "$host" rm -f /etc/localtime; fi
	docker exec "$host" docker compose -p "$sm_stack" down --remove-orphans -v >/dev/null 2>&1 || true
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
}

# sm_make_routes gives the stack of the first host three routes, one of them to its second service, and opens its port. The first host has no proxy, so the list
# of routes is written as qhost writes it; the export only reads it.
sm_make_routes() {
	docker exec "$host" test ! -e /srv/qhost || fail 'the first host has /srv/qhost already'
	sm_target_json="{\"kind\": \"stack\", \"stack\": \"$sm_stack\", \"service\": \"app\", \"port\": 8080}"
	sm_api_json="{\"kind\": \"stack\", \"stack\": \"$sm_stack\", \"service\": \"api\", \"port\": 8080}"
	printf '{"version": 1, "routes": [{"domain": "%s", "target": %s, "cert": "internal"}, {"domain": "%s", "target": %s, "cert": "internal"}, {"domain": "%s", "target": %s, "cert": "internal"}]}\n' \
		"$sm_domain" "$sm_target_json" "$sm_taken" "$sm_target_json" "$sm_api" "$sm_api_json" |
		docker exec -i "$host" sh -ec 'mkdir -p /srv/qhost/stacks/.qhost && cat >/srv/qhost/stacks/.qhost/routes.json' || fail 'cannot write the list of routes'
	docker exec "$host" ufw --force enable >/dev/null 2>&1 || fail 'ufw could not be turned on'
	out=$(as_admin "sudo qhost host apply firewall.open $sm_port tcp '$sm_reason' --confirm 2>&1") || fail "firewall.open failed: $out"
}

# sm_make_proxy gives the second host the image of the backup helper, which the runs after the first one need, a proxy,
# ufw and a route for the domain $sm_taken.
sm_make_proxy() {
	load_backup_helper
	use_backup_image
	wait_for 'the deploy service to answer' 30 qd status
	out=$(as_admin 'sudo qhost --output json software install traefik --confirm 2>&1') || fail "software install traefik failed: $out"
	wait_for 'the proxy stack to run' 180 rt_proxy_running
	docker exec "$host" ufw --force enable >/dev/null 2>&1 || fail 'ufw could not be turned on'
	out=$(as_admin "sudo qhost route add $sm_taken host 9000 --cert internal --confirm 2>&1") || fail "route add failed: $out"
}

# sm_set_up fails unless the import whose report is $1 set up the free route and the port and named the taken domain, with
# one run of the stack, which had $2 runs before.
sm_set_up() {
	[ "$(stack_run_count "$sm_stack")" = "$(($2 + 1))" ] || fail "the import did not make exactly one run, $2 were there before: $(qd stack runs "$sm_stack")"
	printf '%s' "$1" | jq -e --arg d "$sm_domain" --arg t "$sm_taken" --arg a "$sm_api" --arg p "$sm_port/tcp" '(.setup | map({key: .name, value: .}) | from_entries) as $s |
		$s[$d].result == "set-up" and $s[$a].result == "set-up" and $s[$p].result == "set-up" and $s[$t].result == "not-set-up" and ($s[$t].command | contains("route add"))' >/dev/null || fail "unexpected setup: $1 $(sm_err)"
	as_admin 'qhost route list' | grep -F "$sm_domain" | grep -q "$sm_stack" || fail "route list does not show the route: $(as_admin 'qhost route list')"
	as_admin 'qhost route list' | grep -F "$sm_taken" | grep -q 9000 || fail "the route of the taken domain changed: $(as_admin 'qhost route list')"
	docker exec "$host" ufw status | grep -F "$sm_port/tcp" | grep -qF "$sm_reason" || fail "the port is not open with its reason: $(docker exec "$host" ufw status)"
	wait_for "the proxy to answer for $sm_domain with the app" 180 rt_answers "$sm_domain" "$sm_stack 1.0.0"
	wait_for "the proxy to answer for $sm_api with the second service" 180 rt_answers "$sm_api" "$sm_stack-api 1.0.0"
}

# sm_first_run_failed fails unless the failed import, whose output is $1, got as far as its first run.
sm_first_run_failed() {
	printf '%s %s' "$1" "$(sm_err)" | grep -q 'the first run .* ended' || fail "the import did not fail at its first run: $1 $(sm_err)"
	printf '%s %s' "$1" "$(sm_err)" | grep -q 'nothing is left' || fail "the failed import does not say that nothing is left: $1 $(sm_err)"
}

# sm_take_port and sm_free_port occupy and free the port of the stack on $host.
sm_take_port() {
	docker exec "$host" docker run -d --name e2e-port -p "$sm_port:8080" "registry.$domain/demo/app:1.0.0" >/dev/null || fail 'cannot take the port'
}
sm_free_port() { docker exec "$host" docker rm -f e2e-port >/dev/null; }

# sm_git runs git in the target source on $host.
sm_git() { docker exec "$host" git -c safe.directory='*' -C "$sm_target" "$@"; }

# sm_other_state prints the container of the other stack with its start, which any restart changes.
sm_other_state() {
	docker exec "$host" sh -c "docker inspect -f '{{.Id}} {{.State.Running}} {{.State.StartedAt}} {{.RestartCount}}' \$(docker ps -aq --filter label=com.docker.compose.project=$sm_other)"
}

# sm_data fails unless the stack in the folder $1 has the data, the secret and the owners of the first host.
sm_data() {
	[ "$(sm_sql 'select note from e2e_move')" = "$sm_row" ] || fail 'the database of the second host lacks the row'
	[ "$(docker exec "$host" cat "$1/data/note.txt")" = 'the data of the app' ] || fail 'the data folder lacks its file'
	[ "$(docker exec "$host" stat -c %u:%g:%a "$1/data/note.txt")" = 12345:12346:640 ] || fail "the file has another owner or mode: $(docker exec "$host" stat -c %u:%g:%a "$1/data/note.txt")"
	[ "$(docker exec "$host" cat "/var/lib/docker/volumes/${sm_stack}_state/_data/state.txt")" = 'kept in a volume' ] || fail 'the volume lacks its file'
	[ "$(docker exec "$host" cat "$1/secrets.env")" = "PG_PASSWORD=$sm_secret" ] || fail 'secrets.env is another one'
	[ "$(docker exec "$host" stat -c %U:%a "$1/secrets.env")" = root:600 ] || fail 'secrets.env is not 0600 of root'
	[ "$(docker exec "$host" stat -c %U:%a "$1")" = root:755 ] || fail 'the folder of the stack is not 0755 of root'
	docker exec "$host" curl -sf --max-time 5 -o /dev/null "http://127.0.0.1:$sm_port/" || fail 'the app does not answer on its port'
}

# sm_run_proxy starts a run of the proxy and keeps its id in $sm_run; it fails while another run is active.
sm_run_proxy() { out=$(qd --output json stack deploy traefik) && sm_run=$(json_values "$out" run | head -n 1) && [ -n "$sm_run" ]; }

# sm_run_works succeeds once the run $1 stops its stack for the backup, the first step that changes something.
sm_run_works() { qd stack log "$1" | grep -q ' step .*stop'; }

# sm_remove removes the imported stack from the second host with its route, its port and the image of its database, so that
# a failed import after it has to remove the image it pulled.
sm_remove() {
	out=$(qd stack remove "$sm_stack" --confirm-stack "$sm_stack" --close-port "$sm_port/tcp") || fail "stack remove of $sm_stack failed: $out"
	if as_admin 'qhost route list' | grep -qF "$sm_domain"; then fail 'the removal left the route of the stack'; fi
	if docker exec "$host" ufw status | grep -qF "$sm_port/tcp"; then fail 'the removal left the port of the stack open'; fi
	docker exec "$host" docker image rm "$test_postgres_image" >/dev/null || fail 'cannot remove the image of the database'
}

# sm_make_target removes the imported stack with its source from the second host and makes the target source with the
# other stack, which needs no port.
sm_make_target() {
	sm_remove
	out=$(qd source remove "$sm_folder" --yes) || fail "source remove of $sm_folder failed: $out"
	docker exec "$host" rm -rf "$sm_folder"
	docker exec "$host" mkdir -p "$sm_target/$sm_other" || fail 'cannot create the target source'
	printf 'services:\n  app:\n    image: registry.%s/demo/app:1.0.0\n    restart: unless-stopped\n    environment:\n      DEMO_NAME: %s\n      DEMO_VERSION: 1.0.0\n' "$domain" "$sm_other" |
		docker exec -i "$host" sh -ec "cat >'$sm_target/$sm_other/compose.yaml'"
	docker exec "$host" sh -ec "cd '$sm_target' && git init -q -b main && git add -A && git -c user.name='E2E Root' -c user.email=root.qhoste2e.test commit -q -m 'Add the $sm_other stack'" ||
		fail 'cannot create the repository of the target source'
	# Binding the folder restarts the deploy service, which must not cut off a run in progress and so pause its stack.
	# The run has to work already: one that still waits for its turn is dropped without harm.
	wait_for 'a run of the proxy to start' 60 sm_run_proxy
	wait_for 'the run of the proxy to work' 60 sm_run_works "$sm_run"
	out=$(qd --output json source add "$sm_target" --yes) || fail "source add of $sm_target failed: $out"
	wait_for 'the deploy service to answer' 30 qd status
	wait_for "the first run of $sm_other" 120 stack_settled "$sm_other" succeeded
	wait_for 'the run of the proxy to end' 60 stack_idle traefik
	qd stack log "$sm_run" | grep -q ' result succeeded' || fail "the restart of the service cut off the run of the proxy: $(qd stack log "$sm_run")"
}

# sm_into_fails imports the archive into the target source without the external network and requires that the source is as
# before with a commit and its revert, and that nothing else is left.
sm_into_fails() {
	sm_base=$(sm_git rev-parse HEAD)
	sm_runs=$(sm_other_state)
	docker exec "$host" docker network rm "$sm_net" >/dev/null || fail 'cannot remove the external network'
	if out=$(sm_import "$sm_passphrase" --into "$sm_target" --confirm --yes); then fail "an import without its external network succeeded: $out"; fi
	sm_first_run_failed "$out"
	sm_err | grep -q 'joins the network with the proxy' || fail "the app did not join the network with the proxy before the first run: $(sm_err)"
	printf '%s %s' "$out" "$(sm_err)" | grep -q "$(sm_git rev-parse HEAD)" || fail "the failed import does not name the commit that reverts it: $out $(sm_err)"
	[ "$(sm_git rev-list --count "$sm_base..HEAD")" = 2 ] || fail "the failed import did not make a commit and its revert: $(sm_git log --oneline)"
	sm_git log -1 --format=%s | grep -q "revert the import of stack $sm_stack" || fail "the last commit is no revert: $(sm_git log --oneline)"
	[ "$(sm_git rev-parse 'HEAD^{tree}')" = "$(sm_git rev-parse "$sm_base^{tree}")" ] || fail 'the revert did not bring the source back'
	[ -z "$(sm_git status --porcelain --untracked-files=all)" ] || fail "the source is not clean: $(sm_git status --porcelain)"
	out=$(sm_objects)
	[ -z "$out" ] || fail "the engine of the second host has parts of $sm_stack after the failed import into a source: $out"
	for f in "$sm_target/$sm_stack" "$sm_target/.qhost-import" "$sm_target/.qhost-import-withdrawn" "$sm_target/.qatlas/qhost/$sm_stack.yaml" "/var/lib/qhost-deploy/restore/$sm_stack" \
		"/var/lib/qhost-deploy/removals/$sm_stack.json" /var/lib/qhost-host/import; do
		if docker exec "$host" test -e "$f"; then fail "the second host has $f after the failed import into a source"; fi
	done
	if docker exec "$host" docker image inspect "$test_postgres_image" >/dev/null 2>&1; then fail 'the failed import into a source left the image of the database'; fi
	[ "$(sm_other_state)" = "$sm_runs" ] || fail "the other stack did not run on: $sm_runs, now $(sm_other_state)"
	docker exec "$host" docker network create "$sm_net" >/dev/null || fail 'cannot create the external network'
}

# sm_into_works imports the archive into the target source and requires exactly one commit without a secret.
sm_into_works() {
	sm_base=$(sm_git rev-parse HEAD)
	sm_count=$(stack_run_count "$sm_stack")
	out=$(sm_import "$sm_passphrase" --into "$sm_target" --confirm --yes) || fail "the import into a source failed: $out $(sm_err)"
	stack_settled "$sm_stack" succeeded || fail "the first run did not succeed: $(qd status)"
	sm_data "$sm_target/$sm_stack"
	sm_set_up "$out" "$sm_count"
	[ "$(sm_git rev-list --count "$sm_base..HEAD")" = 1 ] || fail "the import did not make exactly one commit: $(sm_git log --oneline)"
	sm_git log -1 --format=%s | grep -q "Import stack $sm_stack by $admin" || fail "the commit does not name the person: $(sm_git log -1 --format=%s)"
	out=$(sm_git show --format= --name-only HEAD | LC_ALL=C sort | tr '\n' ' ')
	[ "$out" = ".qatlas/qhost/$sm_stack.yaml $sm_stack/.gitignore $sm_stack/compose.yaml " ] || fail "the commit holds other files: $out"
	if sm_git log -p --all | grep -qF "$sm_secret"; then fail 'a commit of the source holds the secret'; fi
	[ -z "$(sm_git status --porcelain --untracked-files=all)" ] || fail "the source is not clean: $(sm_git status --porcelain)"
	if docker exec "$host" test -e "$sm_target/.qhost-import"; then fail 'the import left its hidden folder in the source'; fi
	[ "$(sm_other_state)" = "$sm_runs" ] || fail "the other stack did not run on: $sm_runs, now $(sm_other_state)"
}

# sm_into imports the archive into the target source on the second host, first without the external network.
sm_into() {
	step 'the stack leaves the second host, which gets a local source with another stack'
	sm_make_target
	out=$(sm_import "$sm_passphrase" --into "$sm_target" --plan) || fail "stack import --into --plan failed: $(sm_err)"
	printf '%s' "$out" | jq -e --arg d "$sm_target" --arg s "$sm_stack" '.into.path == $d and .into.remote == false and .folder == $d + "/" + $s and .can_import' >/dev/null || fail "unexpected preview: $out"

	step 'an import into that source whose first run fails is reverted and leaves the other stack running'
	sm_into_fails

	step 'with the network the stack joins the source in one commit and the other stack runs on'
	sm_into_works
}

# sm_remote_is fails unless the branch at the git server is at the head of the target source; $1 says after what.
sm_remote_is() {
	out=$(docker exec -u git "$prefix-git" git -C "/srv/git/$sm_repo.git" rev-parse refs/heads/main 2>&1) || fail "the remote has no branch after $1: $out"
	[ "$out" = "$(sm_git rev-parse HEAD)" ] || fail "the remote is at $out after $1, the source has: $(sm_git log --oneline)"
}

# sm_into_remote gives the target source a remote over SSH and imports the archive into it once more: while the remote is
# away, without the external network, and with it.
sm_into_remote() {
	step 'the source gets a remote over SSH, and an import while the remote cannot be reached changes nothing and names the way out'
	sm_remove
	docker exec "$prefix-git" su git -s /bin/sh -c "rm -rf /srv/git/$sm_repo.git && git init -q --bare --initial-branch=main /srv/git/$sm_repo.git" ||
		fail "cannot create the repository $sm_repo"
	register_folder_key "$sm_target"
	sm_url=git@git.$domain:$sm_repo.git
	out=$(qd --output json source remote "$sm_target" "$sm_url" --fingerprint "$(git_ed25519_fingerprint)" --yes) || fail "source remote failed: $out"
	sm_remote_is 'source remote'
	out=$(sm_import "$sm_passphrase" --into "$sm_target" --plan) || fail "stack import --into --plan failed: $(sm_err)"
	printf '%s' "$out" | jq -e --arg d "$sm_target" --arg u "$sm_url" '.into.path == $d and .into.remote and .into.url == $u and .can_import' >/dev/null || fail "unexpected preview: $out"
	sm_base=$(sm_git rev-parse HEAD)
	sm_runs=$(sm_other_state)
	docker network disconnect "$net" "$prefix-git" || fail 'cannot take the git server away'
	if out=$(sm_import "$sm_passphrase" --into "$sm_target" --confirm --yes); then fail "an import into a source without its remote succeeded: $out"; fi
	docker network connect --alias "git.$domain" "$net" "$prefix-git" || fail 'cannot bring the git server back'
	printf '%s %s' "$out" "$(sm_err)" | grep -q 'sudo qhost repo fetch' || fail "the refusal does not name the way out: $out $(sm_err)"
	[ "$(sm_git rev-parse HEAD)" = "$sm_base" ] || fail "the refused import made a commit: $(sm_git log --oneline)"
	[ -z "$(sm_git status --porcelain --untracked-files=all)" ] || fail "the source is not clean: $(sm_git status --porcelain)"
	out=$(sm_objects)
	[ -z "$out" ] || fail "the engine of the second host has parts of $sm_stack after the refused import: $out"
	[ "$(sm_other_state)" = "$sm_runs" ] || fail "the other stack did not run on: $sm_runs, now $(sm_other_state)"
	out=$(qd repo fetch --dir "$sm_target") || fail "repo fetch does not reach the remote again: $out"

	step 'an import whose first run fails pushes its commit and the revert'
	sm_into_fails
	sm_remote_is 'the failed import'

	step 'with the network the one commit of the import reaches the remote'
	sm_into_works
	sm_remote_is 'the import'
	docker exec "$prefix-git" rm -rf "/srv/git/$sm_repo.git" || fail "cannot remove the repository $sm_repo"
}

scenario_stack_move() {
	sm_first=$host
	sm_secret=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
	sm_row=row-$(date +%s)
	# A passphrase in the form qhost makes: eight groups of four of a-z and 2-7.
	sm_passphrase=$(LC_ALL=C tr -dc 'a-z2-7' </dev/urandom | head -c 32 | sed 's/..../&-/g; s/-$//')
	step 'a stack with a database, a data folder, volumes, settings, a secret, three routes to two services and an open port runs on the first host'
	sm_make_stack
	sm_make_routes

	step 'the export stops the stack and writes a file only the passphrase opens'
	out=$(printf '{"passphrase":"%s","confirm":"%s"}' "$sm_passphrase" "${sm_passphrase##*-}" |
		as_admin "sudo qhost --output json host apply stack.export $sm_stack /home/$admin/move.tar.age --confirm 2>&1") || fail "the export failed: $out"
	if printf '%s' "$out" | grep -qF "$sm_passphrase"; then fail 'the export printed the passphrase'; fi
	[ "$(docker exec "$host" stat -c %U:%a "/home/$admin/move.tar.age")" = "$admin:600" ] || fail 'the archive is not 0600 of the administrator'
	docker exec "$host" head -c 21 "/home/$admin/move.tar.age" | grep -q '^age-encryption.org/v1' || fail 'the archive is no file of age'
	for s in "$sm_secret" "$sm_row"; do
		if docker exec "$host" grep -qF "$s" "/home/$admin/move.tar.age"; then fail 'the archive holds a secret or data in the clear'; fi
	done
	[ -z "$(docker exec "$host" docker ps -q --filter "label=com.docker.compose.project=$sm_stack")" ] || fail 'the stack runs after the export'
	docker exec "$host" cat "/home/$admin/move.tar.age" >"$work/move.tar.age"
	fwp_restore
	docker exec "$host" rm -rf /srv/qhost

	step 'a second host with Docker and only the installed qhost gets the file'
	sm_second_host
	trap 'sm_diagnose' EXIT
	docker cp "$work/move.tar.age" "$host:/home/$admin/move.tar.age" && docker exec "$host" sh -c "chown $admin /home/$admin/move.tar.age && chmod 0600 /home/$admin/move.tar.age" ||
		fail 'cannot bring the archive to the second host'

	step 'a wrong passphrase, the preview and an import without a deploy service change nothing'
	if sm_import aaaa-aaaa-aaaa-aaaa-aaaa-aaaa-aaaa-aaaa --confirm --yes >/dev/null; then fail 'a wrong passphrase opened the archive'; fi
	sm_err | grep -q 'passphrase does not open' || fail "the refusal does not name the passphrase: $(sm_err)"
	out=$(sm_import "$sm_passphrase" --plan) || fail "stack import --plan failed: $(sm_err)"
	printf '%s' "$out" | jq -e --arg s "$sm_stack" --arg d "$sm_folder" '.stack == $s and .folder == $d and .blocked == false and .host_checked == false and ([.mounts[].path] == ["/etc/localtime"]) and (.mounts | all(.socket | not)) and ([.warnings[].code] | index("system-path") != null) and
		([.rights[].key] == ["external"]) and ([.routes[].code] == ["route-no-proxy", "route-no-proxy", "route-no-proxy"]) and ([.ports[].code] == ["port-no-firewall"]) and ([.volumes[].name] | sort) == [$s + "_pgdata", $s + "_state"] and (.dumps | map(select(.load and .service == "db")) | length) == 1' >/dev/null || fail "unexpected preview: $out"
	if printf '%s' "$out" | grep -qF "$sm_secret"; then fail 'the preview shows the secret'; fi
	if sm_import "$sm_passphrase" --confirm --yes >/dev/null; then fail 'an import without a deploy service succeeded'; fi
	sm_err | grep -q -- '--enable-deploy' || fail "the refusal does not name --enable-deploy: $(sm_err)"
	if docker exec "$host" test -e /usr/local/lib/systemd/system/qhost-deploy.service; then fail 'a refused import set up the deploy service'; fi
	sm_nothing 'the refusals'

	step 'a port that is taken blocks the import, and an import without its external network fails at its first run and leaves nothing of the stack'
	sm_take_port
	out=$(sm_import "$sm_passphrase" --plan) || fail "stack import --plan failed: $(sm_err)"
	printf '%s' "$out" | jq -e --arg p "$sm_port/tcp" '.blocked and ([.blocks[].code] == ["port-taken"]) and (.blocks[0].items[0] | contains($p))' >/dev/null || fail "the preview does not name the taken port: $out"
	sm_free_port
	if out=$(sm_import "$sm_passphrase" --enable-deploy --confirm --yes); then fail "an import without its external network succeeded: $out"; fi
	sm_first_run_failed "$out"
	sm_nothing 'the failed import'
	docker exec "$host" docker image inspect "registry.$domain/demo/app:1.0.0" >/dev/null || fail 'the failed import removed an image that was there before'
	[ "$(qd_stdout --output json source list | jq '[.. | strings | select(. == "'$sm_folder'")] | length')" = 0 ] || fail 'the failed import left its source'

	step 'with the network, a proxy and ufw the import sets up the stack with its data, settings and secret, its free route and its port'
	docker exec "$host" docker network create "$sm_net" >/dev/null || fail 'cannot create the external network'
	sm_make_proxy
	sm_count=$(stack_run_count "$sm_stack")
	out=$(sm_import "$sm_passphrase" --confirm --yes) || fail "the import failed: $out $(sm_err)"
	if printf '%s %s' "$out" "$(sm_err)" | grep -qF "$sm_passphrase"; then fail 'the import printed the passphrase'; fi
	stack_settled "$sm_stack" succeeded || fail "the first run did not succeed: $(qd status)"
	sm_data "$sm_folder"
	sm_set_up "$out" "$sm_count"
	[ "$(docker exec "$host" cat "$sm_folder/.qatlas/qhost/$sm_stack.yaml")" = "$(docker exec "$sm_first" cat "$sm_source/.qatlas/qhost/$sm_stack.yaml")" ] || fail 'the settings are others'
	out=$(docker exec "$host" git -c safe.directory='*' -C "$sm_folder" ls-files | sort | tr '\n' ' ')
	[ "$out" = ".gitignore .qatlas/qhost/$sm_stack.yaml compose.yaml " ] || fail "the first commit holds other files: $out"
	for f in "/var/lib/qhost-deploy/restore/$sm_stack" /var/lib/qhost-host/import; do
		if docker exec "$host" test -e "$f"; then fail "the import left $f"; fi
	done
	if docker exec "$host" sh -c 'cat /var/lib/qhost-host/journal/* /var/lib/qhost/logs/* /var/lib/qhost-deploy/logs/* 2>/dev/null; journalctl --no-pager -o cat' | grep -qF "$sm_passphrase"; then
		fail 'a journal or log of the second host holds the passphrase'
	fi

	step 'a second import of the same archive is refused and the stack runs on'
	sm_before=$(docker exec "$host" docker ps -q --filter "label=com.docker.compose.project=$sm_stack" | sort)
	if sm_import "$sm_passphrase" --confirm --yes >/dev/null; then fail 'the same stack was imported twice'; fi
	[ "$(docker exec "$host" docker ps -q --filter "label=com.docker.compose.project=$sm_stack" | sort)" = "$sm_before" ] || fail 'the refused import changed the containers of the stack'
	[ "$(sm_sql 'select note from e2e_move')" = "$sm_row" ] || fail 'the refused import changed the database'

	sm_into
	sm_into_remote

	step 'the second host goes, and the first is as before'
	trap - EXIT
	docker rm -f -v "$host" >/dev/null
	docker volume rm "$host-docker" "$host-containerd" >/dev/null
	host=$sm_first
	rm -f "$work/move.tar.age"
	docker exec "$host" rm -f "/home/$admin/move.tar.age"
	sm_remove_stack
	log "scenario: $sm_stack moved to a second host with its database, data, volumes, settings, secret, route and port; a failed import left nothing, also in a source that existed, and an import into a source with a remote was pushed"
}
