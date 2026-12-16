#!/bin/sh
# Section stack-move: a stack moves from one simulated host to another through an encrypted archive. The stack of the
# first host is one of a local source and has a PostgreSQL database in a named volume, an app with a data folder, a second volume,
# settings and a secrets.env. Its export stops it and writes a file that holds neither the secret nor the row of the
# database in the clear. A second host of the same image, with Docker and only the installed qhost, gets the file. There a
# wrong passphrase is refused, the preview changes nothing, and an import without --enable-deploy stops before any change.
# An import whose port is taken fails at the first run and leaves nothing of the stack: no container, volume, network,
# folder, source, drop-in entry, dump, private folder or pulled image. With the port free the import
# succeeds: the database has the row, the data folder its file with the numeric owner, the volume its file, secrets.env
# and the settings are the same, the first commit lacks the secret, and the run succeeded. A second import of the same
# archive is refused and leaves the stack running. No journal or log of the second host holds the passphrase.
# Needs install: the deploy service of the first host and the test release the second host installs.
# Leaves the first host as before and removes the second one. Debian only, as the second host is not prepared for others.
# Sourced by run.sh; defines only functions and constants.

sm_stack=move-demo
sm_source=/srv/e2e-move-source
sm_folder=/srv/$sm_stack
sm_dropin=/etc/systemd/system/qhost-deploy.service.d/10-stack-folders.conf
sm_port=18090

# sm_sql runs the SQL statement $1 in the database of the stack on $host and prints the plain result.
sm_sql() {
	docker exec "$host" sh -c "docker exec \$(docker ps -q --filter label=com.docker.compose.project=$sm_stack --filter label=com.docker.compose.service=db) psql -h 127.0.0.1 -U postgres -tAc \"\$1\"" sh "$1"
}

# sm_objects prints what the engine of $host has of the stack: containers, volumes and networks.
sm_objects() {
	docker exec "$host" sh -c "docker ps -aq --filter label=com.docker.compose.project=$sm_stack; docker volume ls -q | grep '^$sm_stack' || true; docker network ls -q --filter label=com.docker.compose.project=$sm_stack"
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
	log "scenario: journal of the deploy service: $(docker exec "$host" journalctl -u qhost-deploy -n 60 --no-pager -o cat 2>&1)"
}

# sm_second_host starts the second host with an engine of its own and qhost from the installer, and sets $host to it.
sm_second_host() {
	host=$prefix-move
	docker volume create --label "$label" "$host-docker" >/dev/null
	docker volume create --label "$label" "$host-containerd" >/dev/null
	docker run -d --name "$host" --label "$label" --hostname qhost-e2e-move --network "$net" \
		--privileged --cgroupns=private --tmpfs /run --tmpfs /run/lock $(host_limits) \
		-v "$host-docker:/var/lib/docker" -v "$host-containerd:/var/lib/containerd" "$(host_image)" >/dev/null ||
		fail 'cannot start the second host'
	wait_for 'the second host to boot' 90 host_booted
	docker cp "$work/ctx/certs/ca.crt" "$host:$ca_dir/$prefix-ca.crt"
	docker exec "$host" $ca_update >/dev/null
	docker exec "$host" mkdir -p "/etc/docker/certs.d/registry.$domain"
	docker cp "$work/ctx/certs/ca.crt" "$host:/etc/docker/certs.d/registry.$domain/ca.crt"
	wait_for 'the engine of the second host' 60 docker exec "$host" docker info
	as_admin 'curl -fsSL -o /tmp/install.sh https://github.com/castrowithcee/qatlas-host/releases/latest/download/install.sh &&
		sudo sh /tmp/install.sh && rm -f /tmp/install.sh' >/dev/null 2>&1 || fail 'the installer failed on the second host'
	wait_for 'the host service of the second host' 30 docker exec "$host" sh -c 'ls /run/qhost | grep -q sock'
}

# sm_make_stack makes the source with the stack on the first host and waits for its first run.
sm_make_stack() {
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
  app:
    image: registry.$domain/demo/app:1.0.0
    restart: unless-stopped
    environment:
      DEMO_NAME: $sm_stack
      DEMO_VERSION: 1.0.0
    ports:
      - "$sm_port:8080"
    volumes:
      - ./data:/data
      - state:/state

volumes:
  pgdata: {}
  state: {}
EOF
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

scenario_stack_move() {
	sm_first=$host
	sm_secret=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
	sm_row=row-$(date +%s)
	# A passphrase in the form qhost makes: eight groups of four of a-z and 2-7.
	sm_passphrase=$(LC_ALL=C tr -dc 'a-z2-7' </dev/urandom | head -c 32 | sed 's/..../&-/g; s/-$//')
	step 'a stack with a database, a data folder, volumes, settings and a secret runs on the first host'
	sm_dropin_saved=$work/stack-move-stack-folders.conf
	rm -f "$sm_dropin_saved"
	if docker exec "$host" test -e "$sm_dropin"; then docker exec "$host" cat "$sm_dropin" >"$sm_dropin_saved" || fail 'cannot keep the stack folders drop-in'; fi
	sm_make_stack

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

	step 'a second host with Docker and only the installed qhost gets the file'
	sm_second_host
	trap 'sm_diagnose' EXIT
	docker cp "$work/move.tar.age" "$host:/home/$admin/move.tar.age" && docker exec "$host" sh -c "chown $admin /home/$admin/move.tar.age && chmod 0600 /home/$admin/move.tar.age" ||
		fail 'cannot bring the archive to the second host'

	step 'a wrong passphrase, the preview and an import without a deploy service change nothing'
	if sm_import aaaa-aaaa-aaaa-aaaa-aaaa-aaaa-aaaa-aaaa --confirm --yes >/dev/null; then fail 'a wrong passphrase opened the archive'; fi
	sm_err | grep -q 'passphrase does not open' || fail "the refusal does not name the passphrase: $(sm_err)"
	out=$(sm_import "$sm_passphrase" --plan) || fail "stack import --plan failed: $(sm_err)"
	printf '%s' "$out" | jq -e --arg s "$sm_stack" --arg d "$sm_folder" '.stack == $s and .folder == $d and .blocked == false and .host_checked == false and (.mounts | length) == 0 and
		(.rights | length) == 0 and ([.volumes[].name] | sort) == [$s + "_pgdata", $s + "_state"] and (.dumps | map(select(.load and .service == "db")) | length) == 1' >/dev/null || fail "unexpected preview: $out"
	if printf '%s' "$out" | grep -qF "$sm_secret"; then fail 'the preview shows the secret'; fi
	if sm_import "$sm_passphrase" --confirm --yes >/dev/null; then fail 'an import without a deploy service succeeded'; fi
	sm_err | grep -q -- '--enable-deploy' || fail "the refusal does not name --enable-deploy: $(sm_err)"
	if docker exec "$host" test -e /usr/local/lib/systemd/system/qhost-deploy.service; then fail 'a refused import set up the deploy service'; fi
	sm_nothing 'the refusals'

	step 'an import whose port is taken fails at its first run and leaves nothing of the stack'
	docker exec "$host" docker run -d --name e2e-port -p "$sm_port:8080" "registry.$domain/demo/app:1.0.0" >/dev/null || fail 'cannot take the port'
	if out=$(sm_import "$sm_passphrase" --enable-deploy --confirm --yes); then fail "an import without its port succeeded: $out"; fi
	printf '%s %s' "$out" "$(sm_err)" | grep -q 'nothing is left' || fail "the failed import does not say that nothing is left: $out $(sm_err)"
	sm_nothing 'the failed import'
	docker exec "$host" docker image inspect "registry.$domain/demo/app:1.0.0" >/dev/null || fail 'the failed import removed an image that was there before'
	[ "$(qd_stdout --output json source list | jq '[.. | strings | select(. == "'$sm_folder'")] | length')" = 0 ] || fail 'the failed import left its source'
	docker exec "$host" docker rm -f e2e-port >/dev/null

	step 'with the port free the import sets up the stack with its data, its settings and its secret'
	out=$(sm_import "$sm_passphrase" --confirm --yes) || fail "the import failed: $out $(sm_err)"
	if printf '%s %s' "$out" "$(sm_err)" | grep -qF "$sm_passphrase"; then fail 'the import printed the passphrase'; fi
	stack_settled "$sm_stack" succeeded || fail "the first run did not succeed: $(qd status)"
	[ "$(sm_sql 'select note from e2e_move')" = "$sm_row" ] || fail 'the database of the second host lacks the row'
	[ "$(docker exec "$host" cat "$sm_folder/data/note.txt")" = 'the data of the app' ] || fail 'the data folder lacks its file'
	[ "$(docker exec "$host" stat -c %u:%g:%a "$sm_folder/data/note.txt")" = 12345:12346:640 ] || fail "the file has another owner or mode: $(docker exec "$host" stat -c %u:%g:%a "$sm_folder/data/note.txt")"
	[ "$(docker exec "$host" cat "/var/lib/docker/volumes/${sm_stack}_state/_data/state.txt")" = 'kept in a volume' ] || fail 'the volume lacks its file'
	[ "$(docker exec "$host" cat "$sm_folder/secrets.env")" = "PG_PASSWORD=$sm_secret" ] || fail 'secrets.env is another one'
	[ "$(docker exec "$host" stat -c %U:%a "$sm_folder/secrets.env")" = root:600 ] || fail 'secrets.env is not 0600 of root'
	[ "$(docker exec "$host" stat -c %U:%a "$sm_folder")" = root:755 ] || fail 'the folder of the stack is not 0755 of root'
	[ "$(docker exec "$host" cat "$sm_folder/.qatlas/qhost/$sm_stack.yaml")" = "$(docker exec "$sm_first" cat "$sm_source/.qatlas/qhost/$sm_stack.yaml")" ] || fail 'the settings are others'
	out=$(docker exec "$host" git -c safe.directory='*' -C "$sm_folder" ls-files | sort | tr '\n' ' ')
	[ "$out" = ".gitignore .qatlas/qhost/$sm_stack.yaml compose.yaml " ] || fail "the first commit holds other files: $out"
	docker exec "$host" curl -sf --max-time 5 -o /dev/null "http://127.0.0.1:$sm_port/" || fail 'the app does not answer on its port'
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

	step 'the second host goes, and the first is as before'
	trap - EXIT
	docker rm -f -v "$host" >/dev/null
	docker volume rm "$host-docker" "$host-containerd" >/dev/null
	host=$sm_first
	rm -f "$work/move.tar.age"
	docker exec "$host" rm -f "/home/$admin/move.tar.age"
	docker exec "$host" docker compose -p "$sm_stack" down --remove-orphans -v >/dev/null 2>&1 || true
	out=$(qd --output json source remove "$sm_source" --yes) || fail "source remove of $sm_source failed: $out"
	docker exec "$host" rm -rf "$sm_source"
	if [ -e "$sm_dropin_saved" ]; then
		docker exec -i "$host" sh -c "cat >'$sm_dropin'" <"$sm_dropin_saved" || fail 'cannot put the stack folders drop-in back'
	else
		docker exec "$host" rm -f "$sm_dropin" || fail 'cannot remove the stack folders drop-in'
	fi
	docker exec "$host" systemctl daemon-reload || fail 'systemctl daemon-reload failed'
	restart_service
	log "scenario: $sm_stack moved to a second host with its database, data, volumes, settings and secret; a failed import left nothing"
}
