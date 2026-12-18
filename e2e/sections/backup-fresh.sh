#!/bin/sh
# Part of section backup-archive: a stack comes back on a server that has nothing of it, with its data and without an
# empty start before. The stack has PostgreSQL in a named volume and an app with a bound data folder. The regular backup
# saves it. On the first host its containers, volumes, source and folder go; the folder comes back from the snapshot
# without its data, is bound with its stacks stopped, and restore-stack creates the volume and the folder, fills them and
# starts the stack, whose state then counts as deployed. A run after that ends well. Then a second host with only the
# installed qhost gets the snapshot as an archive file and brings the same stack back from it with import-stack. On both
# hosts the app starts once, after the data is there. Leaves the first host as before and removes the second one. Uses the
# helpers of the sections backups (br_*) and stack-move (the second host).
# Sourced by run.sh; defines only functions and constants.

bf_stack=fresh-demo
bf_source=/srv/e2e-fresh
bf_file=/srv/e2e-fresh-out/host.tar
bf_dropin=/etc/systemd/system/qhost-deploy.service.d/10-stack-folders.conf

bf_sql() {
	docker exec "$host" sh -c "docker exec \$(docker ps -q --filter label=com.docker.compose.project=$bf_stack --filter label=com.docker.compose.service=db) psql -h 127.0.0.1 -U postgres -tAc \"\$1\"" sh "$1"
}

# bf_make_stack commits the stack in a local source on the first host and writes its data.
bf_make_stack() {
	bf_password=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
	bf_row=row-$(date +%s)
	docker exec "$host" sh -ec "rm -rf '$bf_source' && mkdir -p '$bf_source/$bf_stack/data'" || fail 'cannot create the source'
	cat <<EOF | docker exec -i "$host" sh -ec "cat >'$bf_source/$bf_stack/compose.yaml'"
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
      DEMO_NAME: $bf_stack
      DEMO_VERSION: 1.0.0
    volumes:
      - ./data:/data

volumes:
  pgdata: {}
EOF
	docker exec "$host" sh -ec "cd '$bf_source' && umask 022 && printf 'secrets.env\ndata/\n' >$bf_stack/.gitignore &&
		printf 'the data of the app\n' >$bf_stack/data/note.txt && chown 12345:12346 $bf_stack/data/note.txt && chmod 0640 $bf_stack/data/note.txt &&
		git init -q -b main && git add -A && git -c user.name='E2E Root' -c user.email=root.qhoste2e.test commit -q -m 'Add the $bf_stack stack' &&
		umask 077 && printf 'PG_PASSWORD=$bf_password\n' >$bf_stack/secrets.env" || fail 'cannot create the repository of the source'
	out=$(qd --output json source add "$bf_source" --yes) || fail "source add of $bf_source failed: $out"
	wait_for 'the deploy service to answer' 30 qd status
	wait_for "the first run of $bf_stack" 300 stack_settled "$bf_stack" succeeded
	wait_for 'the database to answer' 60 bf_sql 'select 1'
	bf_sql "create table e2e_fresh (note text); insert into e2e_fresh values ('$bf_row')" >/dev/null || fail 'cannot write the row'
}

# bf_bind_stopped binds the folder, whose data is gone, with its stacks stopped and proves that a poll starts nothing.
bf_bind_stopped() {
	docker exec "$host" rm -rf "$bf_source/$bf_stack/data"
	out=$(qd source add "$bf_source" --stopped --yes) || fail "source add --stopped of $bf_source failed: $out"
	printf '%s' "$out" | grep -q 'qhost stack deploy' || fail "source add --stopped does not name the way on: $out"
	restart_service
	wait_for 'the stack to show as stopped' 60 bf_stopped
	[ -z "$(docker exec "$host" docker ps -aq --filter "label=com.docker.compose.project=$bf_stack")" ] || fail 'a stack that was bound stopped has containers'
	if docker exec "$host" docker volume inspect "${bf_stack}_pgdata" >/dev/null 2>&1; then fail 'a stack that was bound stopped has its volume'; fi
	bf_since=$(docker exec "$host" date +%s)
}

bf_stopped() { stack_field "$bf_stack" findings | grep -q 'never deployed'; }

# bf_back proves that the stack runs with its data, that its state counts as deployed and that its app started once.
bf_back() {
	stack_settled "$bf_stack" succeeded || fail "the first run after $1 did not succeed: $(qd status)"
	[ "$(stack_field "$bf_stack" deployed)" = "$(docker exec "$host" git -c safe.directory='*' -C "$bf_source" rev-parse HEAD)" ] || fail "the state after $1 does not count as deployed"
	[ "$(bf_sql 'select note from e2e_fresh')" = "$bf_row" ] || fail "$1 did not bring the row of the database back"
	[ "$(docker exec "$host" cat "$bf_source/$bf_stack/data/note.txt")" = 'the data of the app' ] || fail "$1 did not bring the data folder back"
	[ "$(docker exec "$host" stat -c %u:%g:%a "$bf_source/$bf_stack/data/note.txt")" = 12345:12346:640 ] || fail "$1 did not keep the owner and the mode of a file"
	[ "$(docker exec "$host" docker volume inspect -f '{{index .Labels "com.docker.compose.project"}}/{{index .Labels "com.docker.compose.volume"}}' "${bf_stack}_pgdata")" = "$bf_stack/pgdata" ] ||
		fail "the volume made by $1 lacks the labels of Compose"
	starts=$(docker exec "$host" sh -c "docker events --since $bf_since --until \$(date +%s) --filter label=com.docker.compose.project=$bf_stack --filter label=com.docker.compose.service=app --filter event=start --format '{{.Action}}' | wc -l")
	[ "$starts" = 1 ] || fail "the app started $starts times during $1, not once"
	docker exec "$host" test ! -e /var/lib/qhost-host/restore || fail "$1 left the private folder behind"
}

scenario_backup_fresh() {
	step 'a stack with PostgreSQL in a named volume and a data folder is saved by the regular backup'
	bf_dropin_saved=$work/backup-fresh-stack-folders.conf
	rm -f "$bf_dropin_saved"
	if docker exec "$host" test -e "$bf_dropin"; then docker exec "$host" cat "$bf_dropin" >"$bf_dropin_saved" || fail 'cannot keep the stack folders drop-in'; fi
	bf_make_stack
	br_run ok 300
	bf_snap=$(as_admin 'qhost --output json backup snapshots 2>/dev/null' | jq -r '[.. | objects | select(has("id"))][0].id // empty')
	[ -n "$bf_snap" ] || fail 'backup snapshots shows no snapshot'
	docker exec "$host" sh -ec "mkdir -p ${bf_file%/*} && chown $admin ${bf_file%/*}"
	out=$(as_admin "sudo qhost backup export e2e-regular '$bf_snap' $bf_file --confirm 2>&1") || fail "the export of the snapshot failed: $out"

	step 'nothing of the stack is left, its folder comes back without its data and is bound with its stacks stopped'
	out=$(qd --output json source remove "$bf_source" --yes) || fail "source remove of $bf_source failed: $out"
	docker exec "$host" docker compose -p "$bf_stack" down --remove-orphans -v >/dev/null 2>&1 || fail 'cannot take the stack down'
	docker exec "$host" rm -rf "$bf_source"
	out=$(as_admin "sudo qhost backup restore e2e-regular $bf_snap $bf_source --confirm 2>&1") || fail "the restore of the folder failed: $out"
	bf_bind_stopped

	step 'restore-stack creates the volume and the folder, brings the data back and only then starts the stack'
	out=$(as_admin "sudo qhost backup restore-stack e2e-regular $bf_snap $bf_stack 2>&1") && fail "restore-stack without --confirm succeeded: $out"
	printf '%s' "$out" | grep -q "new volumes: ${bf_stack}_pgdata" || fail "the sentence does not name the new volume: $out"
	if docker exec "$host" docker volume inspect "${bf_stack}_pgdata" >/dev/null 2>&1; then fail 'restore-stack without --confirm created the volume'; fi
	out=$(as_admin "sudo qhost backup restore-stack e2e-regular $bf_snap $bf_stack --confirm 2>&1") || fail "restore-stack failed: $out"
	bf_back restore-stack

	step 'a run after the restore ends well with a backup of the volume'
	bf_run=$(newest_run "$bf_stack")
	out=$(qd --output json stack deploy "$bf_stack") || fail "stack deploy after the restore failed: $out"
	bf_run=$(next_run "$bf_stack" "$bf_run") || fail 'no run started after the restore'
	wait_for "the run $bf_run" 240 run_finished "$bf_stack" "$bf_run"
	out=$(qd stack log "$bf_run")
	printf '%s' "$out" | grep -q ' result succeeded' && [ "$(log_steps "$out")" = pull,stop,backup,up,check ] || fail "the run after the restore did not end well with a backup: $out"

	step 'a second host with only the installed qhost brings the same stack back from the archive file'
	bf_first=$host
	docker exec "$host" cat "$bf_file" >"$work/fresh-host.tar"
	sm_second_host
	docker exec "$host" mkdir -p "${bf_file%/*}" && docker cp "$work/fresh-host.tar" "$host:$bf_file" && docker exec "$host" sh -c "chown -R $admin ${bf_file%/*} && chmod 0600 $bf_file" ||
		fail 'cannot bring the archive to the second host'
	out=$(as_admin 'sudo qhost deploy-service setup --confirm --yes 2>&1') || fail "the setup of the deploy service on the second host failed: $out"
	wait_for 'the deploy service of the second host' 30 qd status
	out=$(as_admin "sudo qhost backup import $bf_file $bf_source --confirm 2>&1") || fail "the import of the folder failed: $out"
	bf_bind_stopped
	out=$(as_admin "sudo qhost backup import-stack $bf_file $bf_stack --confirm 2>&1") || fail "import-stack failed: $out"
	bf_back import-stack

	step 'the second host goes, and the first is as before'
	docker rm -f -v "$host" >/dev/null
	docker volume rm "$host-docker" "$host-containerd" >/dev/null
	host=$bf_first
	rm -f "$work/fresh-host.tar"
	docker exec "$host" docker compose -p "$bf_stack" down --remove-orphans -v >/dev/null 2>&1 || true
	out=$(qd --output json source remove "$bf_source" --yes) || fail "source remove of $bf_source failed: $out"
	docker exec "$host" rm -rf "$bf_source" "${bf_file%/*}"
	# a run of the dumps without the stack removes its dump
	out=$(qd backup dumps) || fail "backup dumps failed: $out"
	if [ -e "$bf_dropin_saved" ]; then
		docker exec -i "$host" sh -c "cat >'$bf_dropin'" <"$bf_dropin_saved" || fail 'cannot put the stack folders drop-in back'
	else
		docker exec "$host" rm -f "$bf_dropin" || fail 'cannot remove the stack folders drop-in'
	fi
	docker exec "$host" systemctl daemon-reload || fail 'systemctl daemon-reload failed'
	restart_service
	log "scenario: $bf_stack came back with its database and data on a server that had nothing of it, from a snapshot and from an archive file, and never ran empty"
}
