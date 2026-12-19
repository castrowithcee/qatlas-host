#!/bin/sh
# Section rootless-move: a stack of a rootless engine comes to a rootless engine of another host, whose user has another
# name, another ID and another range of subordinate IDs. The stack has PostgreSQL in a named volume, a data folder with
# files of users of its containers and with ACLs that name such users, a secrets.env, and a link to a file of root.
# First host: the export refuses a file of another account and a volume whose folder was swapped for a link to a folder of
# root, names each and leaves the stack running; then it writes the archive. The regular backup saves the host with restic
# and with borg.
# Second host: the archive does not go into the system engine. An import whose first run fails, because the external
# network is missing, leaves the engine with the same containers, volumes, networks and images as before and nothing of
# the stack, both as a source of its own and with --into a source that exists, whose commit is reverted. With the network
# both imports work. The repository of each tool is set up there as a target: restore-stack brings the stack back into the
# rootless engine, and so does import-stack from a tar of the snapshot. After each of the six ways the database has its row,
# every owner and ACL has exactly the number it has in the range of the new engine, nothing in the folder and the volume
# belongs to a number outside of it, and nothing of the file of root arrived; only a tar of borg carries no ACLs. A tar
# with a file of a number outside the old range, a snapshot without the record of the engines and an engine with too small
# a range are refused with the reason, while the stack runs on.
# Needs install: the deploy service of the first host and the test release the second host installs. It sets up the deploy
# service of the rootless engine itself when the section instance did not. It uses the helpers of the sections stack-move
# (the second host and the import) and backups (the key on the screen, the regular backup).
# Leaves the first host as before and removes the second one. Debian only, as the second host is not prepared for others.
# Sourced by run.sh; defines only functions and constants.

em_stack=rootless-demo
em_source=/srv/e2e-rootless-move
em_folder=/srv/$em_stack
# The source of the second host that exists before the import, with the stack $em_other.
em_target=/srv/e2e-rootless-move-target
em_other=rootless-other
em_net=e2e-rootless-shared
# A folder only root can read, with one file, to which the links of the stack lead.
em_private=/root/e2e-rootless-move-private
em_repo=/mnt/e2e-rootless-move-repo
em_borg_repo=/mnt/e2e-rootless-move-borg
em_out=/srv/e2e-rootless-move-out
# The homes of the users of the second host lie on a volume, since an engine cannot keep its images on the layers of a
# container.
em_homes=/home/e2e-engines

# em_use makes the rootless engine of the user $2 with the ID $3 on the host $1 the one all helpers act on.
em_use() {
	host=$1 rootless_user=$2 rootless_uid=$3
	em_engine=rootless:$rootless_user
	em_unit=${release_template%.service}$rootless_user.service
	em_state=/var/lib/$instance_service-$rootless_user
	em_dropins=/etc/systemd/system/$em_unit.d
	em_gid=$(docker exec "$host" id -g "$rootless_user") || fail "$rootless_user has no group"
	em_subuid=$(docker exec "$host" awk -F: -v u="$rootless_user" '$1 == u { print $2 }' /etc/subuid)
	em_subgid=$(docker exec "$host" awk -F: -v u="$rootless_user" '$1 == u { print $2 }' /etc/subgid)
	em_count=$(docker exec "$host" awk -F: -v u="$rootless_user" '$1 == u { print $3 }' /etc/subuid)
	[ -n "$em_subuid" ] && [ -n "$em_subgid" ] && [ -n "$em_count" ] || fail "$rootless_user has no subordinate IDs"
}

# em_hostuid and em_hostgid print the number on the host of the user or group $1, not 0, of the containers.
em_hostuid() { echo $((em_subuid + $1 - 1)); }
em_hostgid() { echo $((em_subgid + $1 - 1)); }

# em_field prints the field $2 of the stack $1 in the status of the instance.
em_field() {
	qd --output json status | jq -r --arg k "instance.$rootless_user.stack.$1.$2" '.[$k] // ""'
}

# em_settled succeeds when the instance has no run of the stack $1 in progress and its last run succeeded.
em_settled() {
	[ -z "$(em_field "$1" active_run)" ] && [ -z "$(em_field "$1" busy)" ] && [ "$(em_field "$1" last_run)" = succeeded ]
}

em_never_deployed() { em_field "$em_stack" findings | grep -q 'never deployed'; }

# em_sql runs the SQL statement $1 in the database of the stack and prints the plain result.
em_sql() {
	as_rootless "docker exec \$(docker ps -q --filter label=com.docker.compose.project=$em_stack --filter label=com.docker.compose.service=db) psql -h 127.0.0.1 -U postgres -tAc \"$1\""
}

# em_running prints the containers of the stack $1 with their start, which a stop or a restart changes.
em_running() {
	as_rootless "docker ps -q --no-trunc --filter label=com.docker.compose.project=$1 | xargs -r docker inspect -f '{{.Id}} {{.State.StartedAt}}' | sort"
}

# em_runs_on fails unless the stack has the containers $1 that em_running printed before; $2 says after what.
em_runs_on() {
	[ -n "$1" ] || fail "$em_stack did not run before $2"
	[ "$(em_running "$em_stack")" = "$1" ] || fail "$em_stack did not run on through $2: before $1, now $(em_running "$em_stack")"
}

# em_engine_has prints everything the rootless engine has.
em_engine_has() {
	as_rootless 'echo containers; docker ps -aq --no-trunc | sort; echo volumes; docker volume ls -q | sort; echo networks; docker network ls -q --no-trunc | sort; echo images; docker images -q --no-trunc | sort -u'
}

# em_volume prints the folder of the volume of the database.
em_volume() { as_rootless "docker volume inspect -f '{{.Mountpoint}}' ${em_stack}_pgdata"; }

# em_acls prints the entries of the ACLs in the data folder of the stack folder $1 that name a user or a group by number.
em_acls() {
	docker exec "$host" getfacl -ncp "$1/data/note.txt" "$1/data/shared" | grep -E '^(default:)?(user|group):[0-9]' | LC_ALL=C sort | tr '\n' ' '
}

# em_acls_want prints what em_acls has to print in the range of the engine.
em_acls_want() { printf 'default:user:%s:r-x group:%s:r-- user:%s:r-- ' "$(em_hostuid 34)" "$(em_hostgid 98)" "$(em_hostuid 33)"; }

# em_outside prints everything in the folders $@ whose owner or group is no number of the engine. The database may remove
# files meanwhile.
em_outside() {
	docker exec "$host" find "$@" -ignore_readdir_race \( ! \( -uid "$rootless_uid" -o -uid "+$((em_subuid - 1))" -uid "-$((em_subuid + em_count))" \) \
		-o ! \( -gid "$em_gid" -o -gid "+$((em_subgid - 1))" -gid "-$((em_subgid + em_count))" \) \) -printf '%U:%G %p\n'
}

# em_data fails unless the stack in the folder $1 runs with the data, the secret, the owners and the ACLs of the stack of
# the first host, each number in the range of the engine here; $2 says after what. With $3 the data has no ACLs.
em_data() {
	wait_for "the database to answer after $2" 120 em_sql 'select 1'
	[ "$(em_sql 'select note from e2e_move')" = "$em_row" ] || fail "the database lacks the row after $2"
	[ -n "$(as_rootless "docker ps -q --filter label=com.docker.compose.project=$em_stack --filter label=com.docker.compose.service=app")" ] || fail "the app does not run after $2"
	[ "$(docker exec "$host" cat "$1/data/note.txt")" = 'the data of the app' ] || fail "the data folder lacks its file after $2"
	em_want="$(em_hostuid 12345):$(em_hostgid 12346):640"
	[ "$(docker exec "$host" stat -c %u:%g:%a "$1/data/note.txt")" = "$em_want" ] ||
		fail "the file of the data folder has the owner $(docker exec "$host" stat -c %u:%g:%a "$1/data/note.txt") after $2, want $em_want"
	em_want=
	[ -n "${3:-}" ] || em_want=$(em_acls_want)
	[ "$(em_acls "$1")" = "$em_want" ] || fail "the ACLs are '$(em_acls "$1")' after $2, want '$em_want'"
	em_dir=$(em_volume) || fail "the engine lacks the volume of the database after $2"
	em_want="$(em_hostuid 70):$(em_hostgid 70)"
	[ "$(docker exec "$host" stat -c %u:%g "$em_dir/PG_VERSION")" = "$em_want" ] ||
		fail "the files of the database have the owner $(docker exec "$host" stat -c %u:%g "$em_dir/PG_VERSION") after $2, want $em_want"
	em_found=$(em_outside "$1" "$em_dir") || fail "cannot read the owners in $1 and $em_dir after $2"
	[ -z "$em_found" ] || fail "files belong to numbers outside the range of $rootless_user after $2: $(printf '%s\n' "$em_found" | head -n 10)"
	[ "$(docker exec "$host" cat "$1/secrets.env")" = "PG_PASSWORD=$em_secret" ] || fail "secrets.env is another one after $2"
	[ "$(docker exec "$host" stat -c %u:%a "$1/secrets.env")" = "$rootless_uid:600" ] || fail "secrets.env is not 0600 of $rootless_user after $2"
	[ "$(docker exec "$host" readlink "$1/data/link")" = "$em_private/file" ] || fail "the link of the data folder is no link to the file of root after $2"
	if docker exec "$host" grep -rqsF -- "$em_root_text" "$1" "$em_dir"; then fail "the stack has the content of the file of root after $2"; fi
}

# em_diagnose logs what shows why the engine that is in use did not behave.
em_diagnose() {
	log "scenario: the stack of a rootless engine did not move as expected; the diagnosis of $em_engine on $host follows"
	log "scenario: last import: $(sm_err 2>&1 | tail -n 40)"
	log "scenario: containers: $(as_rootless "docker ps -a --format '{{.Names}} {{.Image}} {{.Status}}'" 2>&1)"
	log "scenario: volumes, networks and images: $(as_rootless 'docker volume ls; docker network ls; docker images' 2>&1)"
	log "scenario: status: $(qd --output json status | jq -c --arg p "instance.$rootless_user." 'with_entries(select(.key | startswith($p)))' 2>&1)"
	log "scenario: runs: $(qd stack runs "$em_stack" --engine "$em_engine" 2>&1 | head -n 20)"
	log "scenario: log of the database: $(as_rootless "docker ps -aq --filter label=com.docker.compose.project=$em_stack --filter label=com.docker.compose.service=db | xargs -r -n 1 docker logs --tail 30" 2>&1)"
	log "scenario: ranges and folders: $(docker exec "$host" sh -c "cat /etc/subuid /etc/subgid; ls -lan '$em_folder' '$em_source/$em_stack' '$em_source/$em_stack/data' '$em_target/$em_stack'" 2>&1)"
	log "scenario: regular backup: $(br_status 2>&1)"
	log "scenario: space: $(docker exec "$host" df -h /srv /home 2>&1)"
	log "scenario: journal of $em_unit: $(docker exec "$host" journalctl -u "$em_unit" -n 60 --no-pager -o cat 2>&1)"
	log "scenario: journal of the backup units: $(docker exec "$host" journalctl -u 'qhost-backup*' -n 40 --no-pager -o cat 2>&1)"
}

# em_answers succeeds when the deploy service of the engine answers.
em_answers() { qd stack runs --engine "$em_engine"; }

# em_instance gives the rootless engine its deploy service and, by a drop-in, the local image of the backup helper, with
# which the service also reads the range of the engine.
em_instance() {
	out=$(as_admin "sudo qhost deploy-service setup --rootless $rootless_user --confirm --yes 2>&1") || fail "the setup of the deploy service for $em_engine failed: $out"
	docker save debian:12 | docker exec -i -u "$rootless_user" -e "DOCKER_HOST=unix:///run/user/$rootless_uid/docker.sock" "$host" \
		sh -ec "docker load -q >/dev/null; docker tag debian:12 $backup_image; docker rmi debian:12 >/dev/null" || fail "$em_engine cannot load the helper image"
	docker exec "$host" sh -ec "umask 022; mkdir -p '$em_dropins'
		printf '[Service]\nExecStart=\nExecStart=/usr/local/bin/qhost deploy-service run --instance $rootless_user --backup-image $backup_image --run-gap 2s,20s\n' >'$em_dropins/20-e2e-backup-image.conf'
		systemctl daemon-reload; systemctl restart '$em_unit'" || fail "cannot write the drop-in of $em_unit"
	wait_for "$em_unit to answer" 60 em_answers
}

# em_new_engine makes the user $1 with the ID $2 and $5 subordinate IDs from $3, for groups from $4, on the second host,
# and gives it a rootless engine with a deploy service.
em_new_engine() {
	docker exec "$host" sh -ec "umask 022; useradd --create-home --home-dir $em_homes/$1 --uid $2 --shell /bin/bash $1
		sed -i '/^$1:/d' /etc/subuid /etc/subgid; echo '$1:$3:$5' >>/etc/subuid; echo '$1:$4:$5' >>/etc/subgid" || fail "cannot make the user $1"
	em_use "$host" "$1" "$2"
	prepare_rootless
	em_instance
}

# em_make_stack makes the source with the stack on the first host, all as the user of the engine, gives the data folder
# files of users of the containers, ACLs that name such users and a link to a file of root, and waits for the first run.
em_make_stack() {
	docker exec "$host" sh -ec "test ! -e $em_source; umask 077; mkdir -p $em_private; printf '%s\n' '$em_root_text' >$em_private/file
		install -d -o $rootless_uid -g $em_gid -m 0755 $em_source" || fail 'cannot make the folder of the source'
	as_rootless "docker network create $em_net" >/dev/null || fail 'cannot create the external network'
	cat <<EOF | docker exec -i -u "$rootless_user" "$host" sh -ec "umask 022; mkdir -p $em_source/$em_stack/data $em_source/.qatlas/qhost; cat >$em_source/$em_stack/compose.yaml" || fail 'cannot write the compose file'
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
      DEMO_NAME: $em_stack
      DEMO_VERSION: 1.0.0
    networks:
      - default
      - shared
    volumes:
      - ./data:/data

volumes:
  pgdata: {}

networks:
  shared:
    external: true
    name: $em_net
EOF
	as_rootless "cd $em_source && umask 022 && printf 'secrets.env\ndata/\n' >$em_stack/.gitignore &&
		printf 'version: 2\nbackup:\n  paths:\n    - data\n  volumes:\n    - pgdata\n' >.qatlas/qhost/$em_stack.yaml &&
		git init -q -b main && git add -A && git -c user.name='E2E User' -c user.email=user.qhoste2e.test commit -q -m 'Add the $em_stack stack' &&
		umask 077 && printf 'PG_PASSWORD=$em_secret\n' >$em_stack/secrets.env && ln -s $em_private/file $em_stack/data/link" || fail 'cannot make the repository of the source'
	docker exec "$host" sh -ec "umask 022; cd $em_source/$em_stack/data; printf 'the data of the app\n' >note.txt; chmod 0640 note.txt; mkdir -m 0750 shared
		chown $(em_hostuid 12345):$(em_hostgid 12346) note.txt shared
		setfacl -m u:$(em_hostuid 33):r--,g:$(em_hostgid 98):r-- note.txt; setfacl -d -m u:$(em_hostuid 34):r-x shared" || fail 'cannot write the data folder'
	out=$(qd --output json source add "$em_source" --engine "$em_engine" --yes) || fail "source add of $em_source failed: $out"
	wait_for "$em_unit to answer" 60 em_answers
	wait_for "the first run of $em_stack" 300 em_settled "$em_stack"
	wait_for 'the database to answer' 120 em_sql 'select 1'
	em_sql "create table e2e_move (note text); insert into e2e_move values ('$em_row')" >/dev/null || fail 'cannot write the row'
	em_data "$em_source/$em_stack" 'the first deployment'
}

# em_tools installs or removes ($1) the restic and the borg of the distribution by their recipes.
em_tools() {
	bt_source || fail 'cannot refresh the local package source'
	for s in restic borg; do
		out=$(as_admin "sudo qhost --output json software $1 $s --confirm 2>&1") || fail "software $1 $s failed: $out"
	done
	bt_source_reset || fail 'cannot reset the package source'
}

# em_target_add sets up the repository $2 of the tool $3 as the backup target $1 in a terminal: a new one, whose key goes to
# $em_new_key, or the one that exists with the key $4.
em_target_add() {
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'sudo qhost backup target add $1 local path=$2 --tool $3 ${4:+--existing} --confirm; echo add-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for backup target add'
	if [ -n "${4:-}" ]; then
		tui_wait 'Key of the backups in the repository' 30
		tui_type "$4"
	else
		tui_wait 'Type the last group of the key' 30
		em_new_key=$(bt_key_on_screen)
		[ -n "$em_new_key" ] || fail "backup target add shows no key of the backups: $(tui_screen)"
		tui_type "${em_new_key##*-}"
	fi
	tui_send Enter
	tui_wait 'add-exit=' 180
	tui_has 'add-exit=0' || fail "backup target add failed: $(tui_screen)"
	tui_tmux kill-server >/dev/null 2>&1 || true
}

# em_save saves the first host by the regular backup with the tool $3 to the new repository $2 as the target $1, whose key
# goes to $em_new_key, and the snapshot to $em_new_snap.
em_save() {
	docker exec "$host" test ! -e "$2" || fail "the first host has $2 already"
	em_target_add "$1" "$2" "$3"
	out=$(as_admin "sudo qhost backup enable $1 --confirm 2>&1") || fail "backup enable $1 failed: $out"
	br_run ok 600
	em_new_snap=$(as_admin 'qhost --output json backup snapshots 2>/dev/null' | jq -r '[.. | objects | select(has("id"))][0].id // empty')
	[ -n "$em_new_snap" ] || fail "backup snapshots shows no snapshot of $3"
}

# em_backup saves the first host with both tools, restic as $em_snap and borg as $em_borg_snap. $em_bare is a snapshot of
# the stack folder without the record of the engines, as an earlier release made them.
em_backup() {
	br_status | jq -e '.enabled == false' >/dev/null || fail "the regular backup of the first host is on before the scenario: $(br_status)"
	em_tools install
	em_save e2e-move-first "$em_repo" restic
	em_key=$em_new_key em_snap=$em_new_snap
	docker exec -e RESTIC_PASSWORD="$em_key" "$host" restic --no-cache -q -r "$em_repo" backup --tag qhost --tag e2e-bare "$em_source/$em_stack" /etc/machine-id >/dev/null ||
		fail 'cannot save a snapshot without the record of the engines'
	em_bare=$(docker exec -e RESTIC_PASSWORD="$em_key" "$host" restic --no-cache -r "$em_repo" snapshots --tag e2e-bare --json | jq -r '.[0].short_id // empty')
	[ -n "$em_bare" ] || fail 'the repository lacks the snapshot without the record of the engines'
	em_save e2e-move-borg "$em_borg_repo" borg
	em_borg_key=$em_new_key em_borg_snap=$em_new_snap
	case $em_borg_snap in qhost-*) ;; *) fail "the snapshot $em_borg_snap is no archive of borg" ;; esac
	out=$(as_admin 'sudo qhost backup disable --confirm 2>&1') || fail "backup disable failed: $out"
}

# em_export exports the stack to the archive of sm_import on the host and prints what it said.
em_export() {
	printf '{"passphrase":"%s","confirm":"%s"}' "$em_pass" "${em_pass##*-}" |
		as_admin "sudo qhost --output json host apply stack.export $em_stack /home/$admin/move.tar.age engine=$em_engine --confirm 2>&1"
}

# em_root_file prints the state and the content of the file of root.
em_root_file() { docker exec "$host" sh -ec "stat -c '%u:%g:%a:%Y' $em_private $em_private/file; cat $em_private/file"; }

# em_export_refused requires that an export is refused with the texts $2 and $3, leaves no archive, keeps the stack running
# and leaves the file of root alone; $1 says why it is refused.
em_export_refused() {
	em_before=$(em_running "$em_stack") em_file_before=$(em_root_file)
	if out=$(em_export); then fail "the export succeeded with $1: $out"; fi
	for s in "$2" "$3"; do printf '%s' "$out" | grep -qF -- "$s" || fail "the refusal of $1 does not name '$s': $out"; done
	if printf '%s' "$out" | grep -qF -- "$em_root_text"; then fail "the refusal of $1 shows the file of root"; fi
	if docker exec "$host" sh -c "ls -A /home/$admin | grep -F move.tar.age"; then fail "the refused export with $1 left a file"; fi
	em_runs_on "$em_before" "the refused export with $1"
	[ "$(em_root_file)" = "$em_file_before" ] || fail "the refused export with $1 changed the file of root"
}

# em_nothing fails when the second host has something of the stack outside the engine, whose content em_fails compares; $1
# says after what.
em_nothing() {
	for f in "$em_folder" "$em_target/$em_stack" "$em_target/.qhost-import" "$em_target/.qhost-import-withdrawn" "$em_target/.qatlas/qhost/$em_stack.yaml" \
		"$em_state/restore/$em_stack" "$em_state/removals/$em_stack.json" "$em_state/sources/srv-$em_stack" /var/lib/qhost-host/import; do
		if docker exec "$host" test -e "$f"; then fail "the second host has $f after $1"; fi
	done
	if list_has_path "$em_folder"; then fail "$em_folder is still a source after $1"; fi
}

# em_writes prints the folders the deploy service of the engine may write; 'source remove' leaves an entry on purpose.
em_writes() { docker exec "$host" sh -c "cat '$em_dropins/10-stack-folders.conf' 2>/dev/null || true"; }

# em_fails requires that the import with the options $2.. fails at its first run and leaves the engine and the host as
# before; $1 names it.
em_fails() {
	em_what=$1
	shift
	em_before=$(em_engine_has) em_writes_before=$(em_writes)
	if out=$(sm_import "$em_pass" "$@" --confirm --yes); then fail "$em_what succeeded: $out"; fi
	sm_first_run_failed "$out"
	[ "$(em_engine_has)" = "$em_before" ] || fail "$em_what left the engine in another state: before $em_before, now $(em_engine_has)"
	[ "$(em_writes)" = "$em_writes_before" ] || fail "$em_what changed the folders the deploy service may write: before $em_writes_before, now $(em_writes)"
	em_nothing "$em_what"
}

# em_git runs git in the target source.
em_git() { docker exec "$host" git -c safe.directory='*' -C "$em_target" "$@"; }

# em_remove takes the source $1 with its stacks $2.. out of the rootless engine, whose stacks 'stack remove' does not take.
em_remove() {
	em_dir=$1
	shift
	out=$(qd --output json source remove "$em_dir" --yes) || fail "source remove of $em_dir failed: $out"
	for s in "$@"; do
		as_rootless "docker compose -p $s down --remove-orphans -v" >/dev/null 2>&1 || fail "cannot take the stack $s down"
		[ -z "$(as_rootless "docker ps -aq --filter label=com.docker.compose.project=$s; docker volume ls -q --filter label=com.docker.compose.project=$s")" ] || fail "the engine still has $s"
	done
	docker exec "$host" rm -rf -- "${em_dir:?}" || fail "cannot delete $em_dir"
	wait_for "$em_unit to answer" 60 em_answers
}

# em_import_own imports the archive as a source of its own, first without the external network.
em_import_own() {
	step 'the archive of a rootless engine does not go into the system engine'
	out=$(sm_import "$em_pass" --engine system --plan) || fail "stack import --engine system --plan failed: $(sm_err)"
	printf '%s' "$out" | jq -e '.blocked and any(.blocks[]; .code == "engine")' >/dev/null || fail "unexpected preview for the system engine: $out"
	if out=$(sm_import "$em_pass" --engine system --confirm --yes); then fail "the archive went into the system engine: $out"; fi
	sm_err | grep -q 'goes only into a rootless engine' || fail "the refusal does not name the kind of the engine: $(sm_err)"
	[ -z "$(docker exec "$host" sh -c "docker ps -aq --filter label=com.docker.compose.project=$em_stack; docker volume ls -q | grep $em_stack")" ] || fail 'the refused import left something in the system engine'
	em_nothing 'the refused import into the system engine'

	step 'an import whose first run fails leaves the rootless engine and the host as they were'
	out=$(sm_import "$em_pass" --plan) || fail "stack import --plan failed: $(sm_err)"
	printf '%s' "$out" | jq -e --arg e "$em_engine" --arg f "$em_folder" --argjson old "$em_first_subuid" --argjson new "$em_subuid" '.blocked == false and .engine == $e and .folder == $f and
		([.owners.from.uid_map[] | select(.inside == 1) | .outside] == [$old]) and ([.owners.to.uid_map[] | select(.inside == 1) | .outside] == [$new])' >/dev/null || fail "unexpected preview: $out $(sm_err)"
	em_fails 'the import without its external network'

	step 'with the network the stack runs with its data, and every owner and ACL has its number in the new range'
	as_rootless "docker network create $em_net" >/dev/null || fail 'cannot create the external network'
	out=$(sm_import "$em_pass" --confirm --yes) || fail "the import failed: $out $(sm_err)"
	wait_for 'the first run after the import' 30 em_settled "$em_stack"
	em_data "$em_folder" 'the import'
	em_remove "$em_folder" "$em_stack"
}

# em_import_into imports the archive into a source of the rootless engine that has a stack already, first without the
# external network.
em_import_into() {
	step 'an import into a source of the rootless engine that fails is reverted, and the other stack runs on'
	docker exec "$host" install -d -o "$rootless_uid" -g "$em_gid" -m 0755 "$em_target" || fail 'cannot make the target source'
	printf 'services:\n  app:\n    image: registry.%s/demo/app:1.0.0\n    restart: unless-stopped\n' "$domain" |
		docker exec -i -u "$rootless_user" "$host" sh -ec "umask 022; mkdir $em_target/$em_other; cat >$em_target/$em_other/compose.yaml; cd $em_target; git init -q -b main; git add -A
			git -c user.name='E2E User' -c user.email=user.qhoste2e.test commit -q -m 'Add the $em_other stack'" || fail 'cannot make the repository of the target source'
	out=$(qd --output json source add "$em_target" --engine "$em_engine" --yes) || fail "source add of $em_target failed: $out"
	wait_for "$em_unit to answer" 60 em_answers
	wait_for "the first run of $em_other" 180 em_settled "$em_other"
	em_base=$(em_git rev-parse HEAD) em_other_runs=$(em_running "$em_other")
	[ -n "$em_other_runs" ] || fail "$em_other does not run"
	out=$(sm_import "$em_pass" --into "$em_target" --plan) || fail "stack import --into --plan failed: $(sm_err)"
	printf '%s' "$out" | jq -e --arg e "$em_engine" --arg d "$em_target" '.blocked == false and .engine == $e and .into.path == $d' >/dev/null || fail "unexpected preview: $out"
	as_rootless "docker network rm $em_net" >/dev/null || fail 'cannot remove the external network'
	em_fails 'the import into a source without its external network' --into "$em_target"
	[ "$(em_git rev-parse 'HEAD^{tree}')" = "$(em_git rev-parse "$em_base^{tree}")" ] || fail "the failed import did not bring the source back: $(em_git log --oneline)"
	[ -z "$(em_git status --porcelain --untracked-files=all)" ] || fail "the source is not clean after the failed import: $(em_git status --porcelain)"
	[ "$(em_running "$em_other")" = "$em_other_runs" ] || fail "$em_other did not run on through the failed import"

	step 'with the network the stack joins the source in one commit with its data'
	as_rootless "docker network create $em_net" >/dev/null || fail 'cannot create the external network'
	em_base=$(em_git rev-parse HEAD)
	out=$(sm_import "$em_pass" --into "$em_target" --confirm --yes) || fail "the import into a source failed: $out $(sm_err)"
	wait_for 'the first run after the import into a source' 30 em_settled "$em_stack"
	em_data "$em_target/$em_stack" 'the import into a source'
	[ "$(em_git rev-list --count "$em_base..HEAD")" = 1 ] || fail "the import did not make exactly one commit: $(em_git log --oneline)"
	if em_git log -p --all | grep -qF -- "$em_secret"; then fail 'a commit of the source holds the secret'; fi
	[ "$(em_running "$em_other")" = "$em_other_runs" ] || fail "$em_other did not run on through the import"
	em_remove "$em_target" "$em_stack" "$em_other"
}

# em_stack_refused requires that the command $3 of the administrator is refused with the text $2 while the stack runs on; $1
# names it.
em_stack_refused() {
	em_before=$(em_running "$em_stack")
	if out=$(as_admin "$3 2>&1"); then fail "$1 was taken: $out"; fi
	printf '%s' "$out" | grep -qF -- "$2" || fail "the refusal of $1 does not say '$2': $out"
	em_runs_on "$em_before" "the refusal of $1"
	docker exec "$host" test ! -e /var/lib/qhost-host/restore || fail "the refusal of $1 left the private folder"
	em_data "$em_source/$em_stack" "the refusal of $1"
}

# em_repo_copy brings the repository $2 of the tool $3 from the first host and sets it up as the target $1 with the key $4.
em_repo_copy() {
	docker exec "$em_first" tar -C "${2%/*}" -cf - "${2##*/}" | docker exec -i "$host" tar -C "${2%/*}" -xf - || fail "cannot copy the repository $2"
	em_target_add "$1" "$2" "$3" "$4"
}

# em_lose takes data of the running stack away and adds a file that no backup has.
em_lose() {
	em_sql 'drop table e2e_move' >/dev/null || fail 'cannot drop the table'
	docker exec "$host" sh -ec "cd $em_source/$em_stack/data; rm note.txt; printf 'new\n' >late.txt; chown $rootless_uid:$em_gid late.txt" || fail 'cannot change the data'
}

# em_back is em_data for the stack that em_lose changed and $1 brought back; $2 is $3 of em_data.
em_back() {
	em_data "$em_source/$em_stack" "$1" "${2:-}"
	docker exec "$host" test ! -e "$em_source/$em_stack/data/late.txt" || fail "$1 kept a file the backup does not have"
}

# em_restore brings the stack back on the second host from the restic snapshot of the first one and from a tar of it.
em_restore() {
	step 'the second host sets up the copied repository of the first one as a target and gets the stack folder without its data'
	em_tools install
	em_repo_copy e2e-move-copy "$em_repo" restic "$em_key"
	out=$(as_admin "sudo qhost backup restore e2e-move-copy $em_snap $em_source --confirm 2>&1") || fail "the restore of the folder failed: $out"
	docker exec "$host" sh -ec "rm -r -- '${em_source:?}/${em_stack:?}/data'; chown -R $rootless_uid:$em_gid '$em_source'" || fail 'cannot give the folder to the user of the engine'
	out=$(qd source add "$em_source" --engine "$em_engine" --stopped --yes) || fail "source add --stopped of $em_source failed: $out"
	wait_for "$em_unit to answer" 60 em_answers
	wait_for 'the stack to show as never deployed' 60 em_never_deployed
	[ -z "$(em_running "$em_stack")" ] || fail 'a stack that was bound stopped runs'

	step 'restore-stack brings the stack of the other host back into the rootless engine'
	out=$(as_admin "sudo qhost backup restore-stack e2e-move-copy $em_snap $em_stack --confirm 2>&1") || fail "restore-stack failed: $out"
	wait_for 'the first run after restore-stack' 30 em_settled "$em_stack"
	em_data "$em_source/$em_stack" restore-stack

	step 'import-stack brings lost data back from a tar of the snapshot'
	docker exec "$host" sh -ec "mkdir -p $em_out; chown $admin $em_out" || fail 'cannot make the folder of the archive'
	out=$(as_admin "sudo qhost backup export e2e-move-copy $em_snap $em_out/host.tar --confirm 2>&1") || fail "the export of the snapshot failed: $out"
	em_lose
	out=$(as_admin "sudo qhost backup import-stack $em_out/host.tar $em_stack --confirm 2>&1") || fail "import-stack failed: $out"
	em_back import-stack

	step 'a file outside the old range and a snapshot without the record of the engines are refused while the stack runs on'
	docker exec "$host" sh -ec "cd $em_out; d=${em_source#/}/$em_stack/data; mkdir -p tree/\$d; printf 'foreign\n' >tree/\$d/foreign; chown 5:5 tree/\$d/foreign
		tar -C tree --numeric-owner -rf host.tar \$d/foreign" || fail 'cannot add a file to the archive'
	em_stack_refused 'an archive with a file of a number outside the old range' "the user ID 5 is outside the range of the engine the data comes from (for example $em_source/$em_stack/data/foreign)" \
		"sudo qhost backup import-stack $em_out/host.tar $em_stack --confirm"
	em_stack_refused 'a snapshot without the record of the engines' 'does not say which IDs the rootless engine of the stack had' \
		"sudo qhost backup restore-stack e2e-move-copy $em_bare $em_stack --confirm"
}

# em_restore_borg brings lost data of the stack back from the borg archive of the first host and from a tar of it.
em_restore_borg() {
	step 'restore-stack brings lost data back from the copied borg repository of the first host, with every owner and ACL'
	em_repo_copy e2e-move-copy-borg "$em_borg_repo" borg "$em_borg_key"
	em_lose
	out=$(as_admin "sudo qhost backup restore-stack e2e-move-copy-borg $em_borg_snap $em_stack --confirm 2>&1") || fail "restore-stack from borg failed: $out"
	em_back 'restore-stack from borg'

	step 'import-stack brings lost data back from a tar of the borg archive, which carries the owners but no ACLs'
	out=$(as_admin "sudo qhost backup export e2e-move-copy-borg $em_borg_snap $em_out/borg.tar --confirm 2>&1") || fail "the export of the borg archive failed: $out"
	em_lose
	out=$(as_admin "sudo qhost backup import-stack $em_out/borg.tar $em_stack --confirm 2>&1") || fail "import-stack from a tar of borg failed: $out"
	em_back 'import-stack from a tar of borg' without-acls
}

# em_too_small offers the archive to an engine whose range has no place for a number of the stack.
em_too_small() {
	step 'an engine with too small a range refuses the archive, names the number and a file, and nothing is made'
	em_new_engine e2e-small 1602 400000 500000 5000
	em_before=$(em_engine_has)
	out=$(sm_import "$em_pass" --engine "$em_engine" --plan) || fail "stack import --plan for $em_engine failed: $(sm_err)"
	printf '%s' "$out" | jq -e --arg n '12345 in the containers, does not fit' '.blocked and any(.blocks[]; .code == "owners" and any(.items[]; contains($n) and contains("data/note.txt")))' >/dev/null ||
		fail "the preview does not name the number that does not fit: $out"
	if out=$(sm_import "$em_pass" --engine "$em_engine" --confirm --yes); then fail "the import into too small a range succeeded: $out"; fi
	sm_err | grep -q '12345 in the containers, does not fit' || fail "the refusal does not name the number that does not fit: $(sm_err)"
	[ "$(em_engine_has)" = "$em_before" ] || fail "the refused import changed $em_engine: before $em_before, now $(em_engine_has)"
	em_nothing 'the refused import into too small a range'
}

# em_leave_first puts the first host back: the stack, its images, the backup, its tools and the deploy service of the engine.
em_leave_first() {
	em_remove "$em_source" "$em_stack"
	# A run of the dumps without the stack removes its dump. It needs the helper image.
	out=$(qd backup dumps) || fail "backup dumps failed: $out"
	as_rootless "docker network rm $em_net && docker rmi $test_postgres_image registry.$domain/demo/app:1.0.0 $backup_image" >/dev/null || fail 'cannot remove the network and the images'
	for t in e2e-move-first e2e-move-borg; do
		out=$(as_admin "sudo qhost backup target remove $t --confirm 2>&1") || fail "backup target remove $t failed: $out"
	done
	em_tools remove
	docker exec "$host" sh -ec "rm -f /home/$admin/move.tar.age /etc/qhost/backup.json /etc/qhost/backup-regular.json
		rm -rf $em_private $em_repo $em_borg_repo /var/lib/qhost-backup /var/cache/qhost-backup /var/lib/qhost-backup-check /var/cache/qhost-backup-check
		cd /etc/systemd/system; rm -f qhost-backup.service qhost-backup.timer qhost-backup-check.service qhost-backup-check.timer" || fail 'cannot remove the files of the scenario'
	em_restore_instance
}

# em_keep_instance notes what the first host has of the deploy service of the engine in use, which em_restore_instance
# puts back: the tmpfiles rule that tells whether the section made the service, and the drop-in of the stack folders.
em_keep_instance() {
	em_rule=/etc/tmpfiles.d/$instance_service-$rootless_user.conf
	if docker exec "$host" test -e "$em_rule"; then em_made=; else em_made=yes; fi
	em_dropin_saved=$work/rootless-move-stack-folders.conf
	rm -f "$em_dropin_saved"
	if docker exec "$host" test -e "$em_dropins/10-stack-folders.conf"; then
		docker exec "$host" cat "$em_dropins/10-stack-folders.conf" >"$em_dropin_saved" || fail 'cannot keep the stack folders drop-in'
	fi
}

# em_restore_instance puts the deploy service of the engine in use back as em_keep_instance found it: the drop-ins the
# sections made go, the one of the stack folders returns, and a service the section made goes with its state.
em_restore_instance() {
	docker exec "$host" rm -f "$em_dropins/20-e2e-backup-image.conf" "$em_dropins/10-stack-folders.conf" || fail 'cannot remove the drop-ins of the scenario'
	if [ -e "$em_dropin_saved" ]; then
		docker exec -i "$host" sh -c "cat >'$em_dropins/10-stack-folders.conf'" <"$em_dropin_saved" || fail 'cannot put the stack folders drop-in back'
	fi
	if [ -z "$em_made" ]; then
		docker exec "$host" sh -ec "systemctl daemon-reload; systemctl restart '$em_unit'" || fail "cannot restart $em_unit"
		wait_for "$em_unit to answer" 60 em_answers
		return 0
	fi
	docker exec "$host" sh -ec "systemctl disable --now '$em_unit' 2>/dev/null
		cd /usr/local/lib/systemd/system; rm -f '$release_template' '$em_rule'
		for d in '$em_dropins' '$em_state' '/run/${instance_service:?}-$rootless_user' '/etc/$instance_service-$rootless_user' '/var/spool/qhost-events/${rootless_user:?}'; do rm -rf -- \"\$d\"; done
		systemctl daemon-reload" || fail 'cannot take the deploy service of the rootless engine away'
}

scenario_rootless_move() {
	em_first=$host em_first_user=$rootless_user em_first_uid=$rootless_uid
	em_secret=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
	em_root_text=root-$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
	em_row=row-$(date +%s)
	# A passphrase in the form qhost makes: eight groups of four of a-z and 2-7.
	em_pass=$(LC_ALL=C tr -dc 'a-z2-7' </dev/urandom | head -c 32 | sed 's/..../&-/g; s/-$//')
	tui_log=$work/rootless-move-screens.log
	: >"$tui_log"

	step 'a stack with a database, a data folder with ACLs and a secret runs in the rootless engine of the first host'
	em_use "$host" "$rootless_user" "$rootless_uid"
	em_first_subuid=$em_subuid
	em_keep_instance
	trap em_diagnose EXIT
	em_instance
	em_make_stack

	step 'the regular backup saves the first host with restic and with borg, with the record of its rootless engine'
	em_backup

	step 'the export refuses a file of another account and a volume that was swapped for a link, and the stack runs on'
	em_file=$em_source/$em_stack/data/foreign
	docker exec "$host" sh -ec "printf 'foreign\n' >$em_file; chown 5:5 $em_file" || fail 'cannot write a file of another account'
	em_export_refused 'a file of another account' 'the user ID 5 is outside the range' data/foreign
	docker exec "$host" rm "$em_file"
	em_dir=$(em_volume) || fail 'the engine does not name the folder of the volume'
	as_rootless "mv $em_dir $em_dir.kept && ln -s $em_private $em_dir" || fail 'the user of the engine cannot swap the folder of the volume'
	em_export_refused 'a volume that is a link to a folder of root' "$em_dir" 'is a link'
	as_rootless "rm $em_dir && mv $em_dir.kept $em_dir" || fail 'cannot put the folder of the volume back'

	step 'the export writes the archive and leaves the stack stopped'
	em_file_before=$(em_root_file)
	out=$(em_export) || fail "the export failed: $out"
	[ "$(em_root_file)" = "$em_file_before" ] || fail 'the export changed the file of root'
	[ -z "$(em_running "$em_stack")" ] || fail 'the stack runs after the export'

	step 'a second host has a rootless engine of another user with another range'
	docker volume create --label "$label" "$prefix-move-engines" >/dev/null
	sm_second_host -v "$prefix-move-engines:$em_homes"
	em_second=$host
	# Both hosts come from one image with one machine-id, by which qhost tells whether a backup is of the same host.
	docker exec "$host" sh -ec "od -An -N16 -tx1 /dev/urandom | tr -d ' \n' >/etc/machine-id; echo >>/etc/machine-id; systemctl restart systemd-journald" ||
		fail 'cannot give the second host a machine-id of its own'
	out=$(as_admin 'sudo qhost deploy-service setup --confirm --yes 2>&1') || fail "the setup of the deploy service on the second host failed: $out"
	wait_for 'the deploy service of the second host' 30 qd status
	em_new_engine e2e-moved 1601 200000 300000 65536
	docker exec "$em_first" cat "/home/$admin/move.tar.age" | docker exec -i "$host" sh -ec "umask 077; cat >/home/$admin/move.tar.age; chown $admin /home/$admin/move.tar.age" ||
		fail 'cannot bring the archive to the second host'

	em_import_own
	em_import_into
	em_restore
	em_restore_borg
	em_too_small

	step 'the second host goes, and the first is as before'
	docker rm -f -v "$em_second" >/dev/null
	docker volume rm "$em_second-docker" "$em_second-containerd" "$prefix-move-engines" >/dev/null
	em_use "$em_first" "$em_first_user" "$em_first_uid"
	em_leave_first
	trap - EXIT
	log "scenario: $em_stack came from $em_first_user with the IDs from $em_first_subuid to the rootless engine of another user and range, by export and import, from the regular backup with restic and with borg and from a tar of each, each time with its data, owners and ACLs"
}
