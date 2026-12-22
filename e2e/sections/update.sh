#!/bin/sh
# Section update: backups of data and volumes with owners and modes, the update detection per update ceiling without
# changing anything, the automatic rollback (data restored from the run's backup, revert commit on the remote, a
# stack whose rollback fails stopped and paused until resume), qhost diagnose, and version updates with qhost stack
# update: qhost stack settings set commits and pushes the settings of a stack without a run, and they act on the next
# update: one direct step, a stepwise major jump and a jump whose middle step fails. qhost stack rollback then sets
# the stack back to the version before an update: with --restore-data the file written since is gone and the stack is
# pinned and refuses an update; after unpin and a new update, --keep-data leaves such a file. With little space for
# the next backup, stack size and stack check warn and a run writes the warning and goes on.
# The default backup: demo-stack with its settings reduced to the version has no backup section, and stack check and
# stack settings name the default; the failing run of the rollback then saves data/ and the volume in one backup and
# restores both. The switches follow: the host switch (qhost stack backup host off) and backup.enabled: false of the
# stack make no backup, and stack check names them off-host and off-stack. A stack without data/ and volume (demo-shop)
# reports none.
# Needs deploy: demo-stack on 1.0.1 with secrets.env (secret), and the rolled-back run of deploy that
# scenario_diagnose looks for.
# Sourced by run.sh; defines only functions and constants.

# scenario_diagnose proves qhost diagnose as an administrator without sudo: the package is a new file of mode 0600
# owned by the administrator, holds all twenty-two files with the log of a failed run, the service log and the
# containers, and holds neither the stack secret nor a registry token. It needs a failed run and a secret of demo-stack.
scenario_diagnose() {
	step 'qhost diagnose writes a package for an administrator without sudo that holds no secret value'
	diag_secret=not-a-real-secret-e2e
	token=diag-registry-token-e2e
	cred=registry.$tui_registry_host
	home=$(as_admin 'echo "$HOME"')
	file=$home/diag-e2e.tar.gz
	as_admin 'rm -rf ~/diag-e2e.tar.gz ~/diag-e2e'
	out=$(qd_in "$token" credential set "$cred") || fail "credential set failed: $out"
	failed_run=$(qd stack runs | grep 'rolled-back' | grep -m 1 -o '^[0-9]\{8\}T[0-9]\{6\}Z-[0-9a-f]\{8\}')
	[ -n "$failed_run" ] || fail "there is no failed run to find in the package: $(qd stack runs)"

	out=$(as_admin "qhost diagnose --out $file 2>&1") || fail "qhost diagnose without sudo failed: $out"
	printf '%s' "$out" | grep -qF -- "$file" || fail "qhost diagnose does not name the full path $file: $out"
	printf '%s' "$out" | grep -qF 'holds the host name and paths' || fail "qhost diagnose gives no notice about the host name and paths: $out"
	[ "$(as_admin "stat -c %a:%U $file")" = "600:$admin" ] || fail "the package has the wrong mode or owner: $(as_admin "stat -c %a:%U $file")"
	names=$(as_admin "tar -tzf $file") || fail 'the package is not a readable archive'
	[ "$(printf '%s\n' "$names" | grep -c .)" = 22 ] || fail "the package does not hold 22 files: $names"
	for part in manifest version services sources stacks check runs run-logs service-log containers doctor; do
		for ext in txt json; do
			printf '%s\n' "$names" | grep -qx "$part.$ext" || fail "the package lacks $part.$ext: $names"
		done
	done
	as_admin "mkdir ~/diag-e2e && tar -xzf $file -C ~/diag-e2e" || fail 'the package cannot be unpacked'
	as_admin "grep -qF 'result rolled-back' ~/diag-e2e/run-logs.txt && grep -qF '$failed_run' ~/diag-e2e/run-logs.txt" ||
		fail "run-logs.txt holds no log of the failed run $failed_run"
	as_admin "grep -q '^20[0-9-]*T' ~/diag-e2e/service-log.txt" || fail 'service-log.txt has no entry'
	ct=$(docker exec "$host" docker ps --format '{{.Names}}' | head -n 1)
	[ -n "$ct" ] || fail 'no container runs'
	as_admin "grep -qF '$ct' ~/diag-e2e/containers.txt" || fail "containers.txt does not name $ct"
	for value in "$diag_secret" "$token"; do
		if as_admin "grep -rqF -- '$value' ~/diag-e2e"; then fail 'a secret value or a registry token shows in the package'; fi
	done
	log "scenario: qhost diagnose wrote $file without sudo, with 22 files, the log of $failed_run and no secret value"

	step 'a second qhost diagnose with the same --out fails and leaves the file unchanged'
	sum=$(as_admin "sha256sum $file")
	if out=$(as_admin "qhost diagnose --out $file 2>&1"); then fail "qhost diagnose replaced an existing file: $out"; fi
	[ "$(as_admin "sha256sum $file")" = "$sum" ] || fail 'a refused qhost diagnose changed the file'

	step 'qhost diagnose without --out writes into the folder qhost of the administrator'
	out=$(as_admin 'qhost diagnose 2>&1') || fail "qhost diagnose without --out failed: $out"
	default=$(printf '%s' "$out" | grep -m 1 -o "$home/qhost/qhost-diagnose-[^ ]*\.tar\.gz")
	[ -n "$default" ] || fail "qhost diagnose without --out names no file in $home/qhost: $out"
	[ "$(as_admin "stat -c %a:%U $default")" = "600:$admin" ] || fail "the default package has the wrong mode or owner: $(as_admin "stat -c %a:%U $default")"
	as_admin "rm -rf ~/diag-e2e $file $default"
	out=$(qd credential delete "$cred" --yes) || fail "credential delete failed: $out"
	log "scenario: qhost diagnose refused to replace a file and wrote its default file $default"
}

# fixture_write fills /data with entries of mixed numeric owners and modes.
fixture_write() {
	fixture_run "$1" "$(fixture_write_script)"
}

fixture_change() {
	fixture_run "$1" "cd /data; $(fixture_change_script)"
}

# fixture_snap prints numeric owner, group, mode, type and link target of every entry, then the checksums.
fixture_snap() {
	docker exec -i "$host" docker run --rm --network none -v "$1:/data:ro" "$backup_image" sh -ec '
		cd /data
		find . -printf "%U:%G:%m:%y %p -> %l\n" | sort -k2
		find . -type f -exec sha256sum {} + | sort -k2'
}

stack_running() {
	[ "$(stack_images "$1")" = "registry.$domain/demo/app:1.0.1" ]
}

scenario_backup() {
	bind=/opt/stacks/demo-stack/data
	vol=demo-stack_state
	store=/var/lib/qhost-deploy/backups/demo-stack

	step 'demo-stack data and volume get files with mixed owners and modes'
	wait_for 'demo-stack to be idle' 120 stack_idle demo-stack
	stack_running demo-stack || fail "demo-stack is not running before the backup: $(stack_images demo-stack)"
	fixture_write "$bind" || fail 'cannot write the fixture into data/'
	fixture_write "$vol" || fail 'cannot write the fixture into the volume'
	bind_before=$(fixture_snap "$bind") && vol_before=$(fixture_snap "$vol") || fail 'cannot read the fixture'
	printf '%s\n' "$bind_before" | grep -q '^1234:1234:640:f ./a.txt' || fail "the fixture lacks the owner 1234: $bind_before"
	printf '%s\n' "$bind_before" | grep -q '^0:0:600:f ./r.txt' || fail "the fixture lacks the root file: $bind_before"
	log "scenario: fixture written: $(printf '%s\n' "$bind_before" | grep -c ' ->') entries in data/ and in the volume"

	step 'backup create saves data/, the volume and the command output, and starts the stack again'
	out=$(qd --output json stack backup create demo-stack) || fail "backup create failed: $out"
	b1=$(printf '%s\n' "$out" | sed -n 's/.*"backup": *"\([^"]*\)".*/\1/p')
	[ -n "$b1" ] || fail "backup create reported no id: $out"
	printf '%s' "$out" | grep -q '"items": *3' || fail "the backup does not hold three items: $out"
	stack_running demo-stack || fail "demo-stack is not running after the backup: $(stack_images demo-stack)"
	[ "$(docker exec "$host" cat "$store/$b1/command.out")" = backup-command-output ] || fail "command.out of $b1 is wrong: $(docker exec "$host" ls -l "$store/$b1")"
	[ "$(docker exec "$host" stat -c %a:%U "$store/$b1/path-0.tar" "$store/$b1/volume-0.tar" | sort -u)" = 600:root ] ||
		fail "the archives are not private to root: $(docker exec "$host" ls -ln "$store/$b1")"
	log "scenario: backup $b1: $(docker exec "$host" sh -c "cd $store/$b1 && ls | tr '\n' ' '")"

	step 'the data changes after the backup'
	fixture_change "$bind" && fixture_change "$vol" || fail 'cannot change the data'
	bind_changed=$(fixture_snap "$bind") && vol_changed=$(fixture_snap "$vol") || fail 'cannot read the changed data'
	[ "$bind_changed" != "$bind_before" ] && [ "$vol_changed" != "$vol_before" ] || fail 'the change did not alter the data'

	step 'restore without confirmation and without a terminal is refused and changes nothing'
	out=$(qd_fails stack backup restore demo-stack "$b1") || fail "backup restore without confirmation succeeded: $out"
	printf '%s' "$out" | grep -q -- '--yes' || fail "the refusal does not name --yes: $out"
	[ "$(fixture_snap "$bind")" = "$bind_changed" ] && [ "$(fixture_snap "$vol")" = "$vol_changed" ] || fail 'the refused restore changed the data'
	stack_running demo-stack || fail 'the refused restore stopped the stack'
	log "scenario: restore refused: $out"

	step 'restore with --yes brings back data/ and the volume byte-identical, owners and modes included'
	out=$(qd stack backup restore demo-stack "$b1" --yes) || fail "backup restore failed: $out"
	[ "$(fixture_snap "$bind")" = "$bind_before" ] || fail "data/ differs after the restore: $(fixture_snap "$bind")"
	[ "$(fixture_snap "$vol")" = "$vol_before" ] || fail "the volume differs after the restore: $(fixture_snap "$vol")"
	stack_running demo-stack || fail "demo-stack is not running after the restore: $(stack_images demo-stack)"
	log "scenario: restored $b1; data/ and volume identical to the backed-up state"

	step 'retention keeps the newest two backups and deletes the oldest'
	out=$(qd --output json stack backup create demo-stack) || fail "second backup failed: $out"
	b2=$(printf '%s\n' "$out" | sed -n 's/.*"backup": *"\([^"]*\)".*/\1/p')
	out=$(qd --output json stack backup create demo-stack) || fail "third backup failed: $out"
	b3=$(printf '%s\n' "$out" | sed -n 's/.*"backup": *"\([^"]*\)".*/\1/p')
	printf '%s' "$out" | grep -q "\"removed\": *\"$b1\"" || fail "the third backup did not report removing $b1: $out"
	listed=$(backup_ids demo-stack | tr '\n' ' ')
	[ "$listed" = "$b3 $b2 " ] || fail "backup list shows '$listed', want '$b3 $b2 '"
	if docker exec "$host" test -e "$store/$b1"; then fail "the oldest backup $b1 is still in the store"; fi
	[ "$(docker exec "$host" ls "$store" | wc -l)" = 2 ] || fail "the store does not hold exactly two backups: $(docker exec "$host" ls "$store")"
	stack_running demo-stack || fail 'demo-stack is not running after the backups'
	log "scenario: retention: list shows $listed, $b1 deleted"

	step 'a backup path outside the stack directory is refused'
	out=$(qd_fails stack check demo-badpath) || fail "check accepted a path outside the stack: $out"
	printf '%s' "$out" | grep -q -- "'..' is not allowed" || fail "check does not name the path error: $out"
	log "scenario: check refused: $out"

	step 'stack check reports the functions of a stack with settings and of one without'
	out=$(qd --output json stack check demo-stack) || fail "stack check of demo-stack failed: $out"
	case $out in *"$secret"*) fail 'stack check shows a secret value' ;; esac
	printf '%s' "$out" | jq -e '.errors == 0 and (.stacks | length) == 1 and
		(.stacks[0].functions | map(.function)) == ["deploy", "update", "rollback", "backup", "redact"] and
		all(.stacks[0].functions[]; .works) and .stacks[0].functions[1].mode == "manual"' >/dev/null ||
		fail "unexpected check of demo-stack: $out"
	out=$(qd --output json stack check demo-shop) || fail "stack check of demo-shop failed: $out"
	printf '%s' "$out" | jq -e '.errors == 0 and
		([.stacks[0].functions[] | {(.function): .works}] | add) == {deploy: true, update: false, rollback: false, backup: false, redact: true} and
		.stacks[0].functions[3].source == "none" and
		.stacks[0].functions[1].mode == "none" and (.stacks[0].functions[1].action | length) > 0' >/dev/null ||
		fail "unexpected check of demo-shop: $out"
	log "scenario: check of demo-stack and demo-shop as expected"
	out=$(qd_fails stack backup create demo-badpath) || fail "backup create accepted a path outside the stack: $out"
	printf '%s' "$out" | grep -q -- 'config-invalid' || fail "backup create does not refuse the invalid settings: $out"
	if docker exec "$host" test -e /var/lib/qhost-deploy/backups/demo-badpath; then fail 'a refused backup left a store directory'; fi
	log "scenario: backup create refused: $out"

	step 'a backup proposed by an administrator without sudo is made when root approves it'
	pa_id=$(prop_admin_submit stack-backup '{"stack":"demo-stack"}') || fail "proposal submit --kind stack-backup failed: $pa_id"
	[ -n "$pa_id" ] || fail 'proposal submit printed no id for the backup'
	[ "$(backup_ids demo-stack | tr '\n' ' ')" = "$b3 $b2 " ] || fail "submitting the proposal changed the backups: $(qd stack backup list demo-stack)"
	out=$(prop_approve "$pa_id") || fail "proposal approve of the backup failed: $out"
	b4=$(printf '%s' "$out" | jq -er .backup) || fail "proposal approve printed no backup id: $out"
	printf '%s' "$out" | jq -e --arg p "$pa_id" --arg r "$b2" '.proposal == $p and .stack == "demo-stack" and .removed == $r' >/dev/null ||
		fail "the result of proposal approve is not the backup of demo-stack: $out"
	[ "$(backup_ids demo-stack | tr '\n' ' ')" = "$b4 $b3 " ] || fail "backup list does not show $b4 and $b3: $(qd stack backup list demo-stack)"
	prop_is "$pa_id" applied || fail "the proposal is $(prop_state "$pa_id"), want applied"
	stack_running demo-stack || fail 'demo-stack is not running after the approved backup'
	out=$(qd_fails --agent stack backup create demo-stack) || fail "stack backup create with --agent as root succeeded: $out"
	printf '%s' "$out" | grep -q -- '--kind stack-backup' || fail "the refusal does not name the kind stack-backup: $out"
	step 'a cleanup of the expired data proposed without sudo runs for one service only and leaves the backups'
	sc_before=$(backup_ids demo-stack | tr '\n' ' ')
	sc_id=$(prop_admin_submit storage-clean '{}' --engine system) || fail "proposal submit --kind storage-clean failed: $sc_id"
	sh_id=$(prop_admin_submit host-storage-clean '{}') || fail "proposal submit --kind host-storage-clean failed: $sh_id"
	out=$(prop_approve "$sc_id") || fail "proposal approve of the cleanup failed: $out"
	printf '%s' "$out" | jq -e --arg p "$sc_id" '.proposal == $p and .service == "system"' >/dev/null || fail "the result of the cleanup is not the one of the system engine: $out"
	prop_is "$sh_id" open || fail "the cleanup of the deploy service closed the proposal of the host: $(prop_state "$sh_id")"
	out=$(prop_approve "$sh_id") || fail "proposal approve of the host cleanup failed: $out"
	printf '%s' "$out" | jq -e --arg p "$sh_id" '.proposal == $p and .service == "host"' >/dev/null || fail "the result of the cleanup is not the one of the host: $out"
	prop_is "$sc_id" applied && prop_is "$sh_id" applied || fail 'a cleanup proposal is not applied'
	[ "$(backup_ids demo-stack | tr '\n' ' ')" = "$sc_before" ] || fail "a cleanup changed the backups: $(qd stack backup list demo-stack)"
	out=$(qd_fails --agent storage clean --yes) || fail "storage clean with --agent as root succeeded: $out"
	printf '%s' "$out" | grep -q -- '--kind host-storage-clean' || fail "the refusal does not name the kind host-storage-clean: $out"
	log "scenario: backup $b4 was proposed without sudo and made after the approval of $pa_id"
}

# scenario_backup_space proves the warning for little space for the next backup, without a refusal. demo-stack gets a
# backup with 8 MiB in data/, then the file is removed. The backup store moves onto a tmpfs that holds the stored
# backups and 2 MiB more, so the free space is below the size of the last backup, which is the expected size of the next
# one, while a backup of the small data still fits. Then stack size --measure reports low, stack check warns with the
# row backup-space and keeps its exit code, and a deploy run with its backup writes the warning into the run log and
# succeeds. At the end the backups lie on the disk again and the service runs on it. Needs scenario_backup first:
# demo-stack with backup settings and the helper image.
scenario_backup_space() {
	store=/var/lib/qhost-deploy/backups
	keep=/var/tmp/qd-space-keep

	step 'a backup with 8 MiB in data/ is the last backup, then the file is gone'
	wait_for 'demo-stack to be idle' 120 stack_idle demo-stack
	docker exec "$host" sh -ec 'head -c 8388608 /dev/urandom >/opt/stacks/demo-stack/data/space-big.bin' || fail 'cannot write the big file'
	out=$(qd --output json stack backup create demo-stack) || fail "backup create with the big file failed: $out"
	space_b1=$(printf '%s\n' "$out" | sed -n 's/.*"backup": *"\([^"]*\)".*/\1/p')
	[ -n "$space_b1" ] || fail "backup create reported no id: $out"
	docker exec "$host" rm -f /opt/stacks/demo-stack/data/space-big.bin || fail 'cannot remove the big file'
	check_rc=0
	qd stack check demo-stack >/dev/null || check_rc=$?

	step 'the backup store moves onto a tmpfs with 2 MiB of free space'
	docker exec "$host" sh -ec "systemctl stop qhost-deploy && rm -rf '$keep' && cp -a '$store' '$keep' &&
		kib=\$(du -sk '$keep' | cut -f 1) &&
		mount -t tmpfs -o size=\$((kib + 2048))k tmpfs '$store' &&
		chmod --reference='$keep' '$store' && chown --reference='$keep' '$store' &&
		cp -a '$keep/.' '$store/'" || fail 'cannot move the backup store onto a tmpfs'
	docker exec "$host" systemctl start qhost-deploy || fail 'cannot start the deploy service'
	wait_service
	space_free=$(docker exec "$host" df -k --output=avail "$store" | tail -n 1 | tr -d ' ')
	log "scenario: free space at the backup store: $space_free KiB; last backup $space_b1"

	step 'a deploy of demo-stack with a backup runs on without refusal and writes the warning'
	size_rc=0
	size_out=$(docker exec -i "$host" qhost --output json stack size demo-stack --measure 2>/dev/null </dev/null) || size_rc=$?
	size_text=$(qd stack size demo-stack --measure) || fail "stack size --measure in text failed: $size_text"
	space_rc=0
	space_check=$(qd stack check demo-stack) || space_rc=$?
	prev=$(newest_run demo-stack)
	admin_commit demo-stack/.env '$a # space check' 'Note a space check in demo-stack'
	restart_service
	run=$(next_run demo-stack "$prev") || fail 'no run of demo-stack started for the space check'
	wait_for "the run $run" 240 run_finished demo-stack "$run"
	run_log=$(qd stack log "$run")
	space_ids=$(backup_ids demo-stack | tr '\n' ' ')

	step 'the backups move back onto the disk and the service restarts'
	docker exec "$host" sh -ec "systemctl stop qhost-deploy && rm -rf '$keep' && mkdir '$keep' && cp -a '$store/.' '$keep/' &&
		umount '$store' && rm -rf '$store'/* && cp -a '$keep/.' '$store/' && rm -rf '$keep'" || fail 'cannot move the backup store back onto the disk'
	[ "$(docker exec "$host" stat -f -c %T "$store")" != tmpfs ] || fail 'the backup store is still a tmpfs'
	restart_service

	[ "$size_rc" = 0 ] && printf '%s' "$size_out" | jq -e '.sizes[0].low == true and .sizes[0].measured != null and
		.sizes[0].free_bytes < .sizes[0].expected_backup.bytes and .sizes[0].expected_backup.from == "last_backup"' >/dev/null ||
		fail "stack size --measure does not report low space: $size_out"
	printf '%s' "$size_text" | grep -q 'little space for the backup of demo-stack' || fail "the text of stack size lacks the warning: $size_text"
	printf '%s' "$space_check" | grep -q 'backup-space' || fail "stack check lacks the row backup-space: $space_check"
	[ "$space_rc" = "$check_rc" ] || fail "little space changed the exit code of stack check from $check_rc to $space_rc: $space_check"
	printf '%s' "$run_log" | grep -q ' step backup space' || fail "the run log lacks the step backup space: $run_log"
	printf '%s' "$run_log" | grep -q 'warning: little space for the backup: ' || fail "the run log lacks the warning: $run_log"
	printf '%s' "$run_log" | grep -q ' result succeeded' || fail "the run did not succeed: $run_log"
	printf '%s' "$run_log" | grep -q ' info backup [0-9]\{8\}T' || fail "the run made no backup: $run_log"
	stack_healthy demo-stack || fail 'demo-stack is not healthy after the run'
	log "scenario: little space: stack size, stack check and run $run warn; the run made its backup; backups $space_ids"
}

# scenario_updates shows the update detection against the registry: the result the first run of the stack stored,
# the ceiling of the stack, the major hint and a stack without settings. Detection changes nothing; only commits do.
scenario_updates() {
	# Earlier sections may commit demo-stack/.env too, so the check compares with its last change from here.
	up_env=$(as_admin 'cd ~/stacks && git pull -q --ff-only && git log --format=%H -n 1 -- demo-stack/.env') ||
		fail 'cannot read the last change of demo-stack/.env'

	step 'the first successful run stored the versions without a refresh, and updated nothing'
	out=$(qd --output json stack updates demo-stack) || fail "updates failed: $out"
	updates_expect "$out" 1.0.1 1.1.0 5.0.0 update
	[ -n "$(json_value "$out" checked)" ] || fail "the result has no time of the check: $out"

	step 'updates --refresh asks the registry; the default ceiling is minor and a major version is only a hint'
	out=$(qd --output json stack updates demo-stack --refresh) || fail "updates --refresh failed: $out"
	updates_expect "$out" 1.0.1 1.1.0 5.0.0 update
	[ -n "$(json_value "$out" checked)" ] || fail "the result has no time of the check: $out"
	stored=$(qd --output json stack updates demo-stack) || fail "updates failed: $stored"
	[ "$stored" = "$out" ] || fail "updates without --refresh does not show the stored result: $stored"
	log "scenario: updates $out"

	step 'a stack without settings is listed too'
	out=$(qd --output json stack updates demo-cache --refresh) || fail "updates demo-cache failed: $out"
	updates_expect "$out" 1.1.0 1.1.0 5.0.0 current

	step 'ceiling patch offers no minor step; ceiling major offers 5.0.0 without a hint'
	settings_set demo-stack "$(demo_stack_settings 'update:\n  ceiling: patch\n')"
	out=$(qd --output json stack updates demo-stack --refresh) || fail "updates failed: $out"
	updates_expect "$out" 1.0.1 1.0.1 5.0.0 current
	settings_set demo-stack "$(demo_stack_settings 'update:\n  ceiling: major\n')"
	out=$(qd --output json stack updates demo-stack --refresh) || fail "updates failed: $out"
	updates_expect "$out" 1.0.1 5.0.0 '' update

	step 'the demo-stack settings are restored'
	settings_set demo-stack "$(demo_stack_settings)"
	out=$(qd --output json stack updates demo-stack --refresh) || fail "updates failed: $out"
	updates_expect "$out" 1.0.1 1.1.0 5.0.0 update
	[ "$(stack_images demo-stack)" = "registry.$domain/demo/app:1.0.1" ] || fail "updates changed the running image: $(stack_images demo-stack)"
	[ "$(as_admin 'cd ~/stacks && git pull -q --ff-only && git log --format=%H -n 1 -- demo-stack/.env')" = "$up_env" ] ||
		fail 'the version of demo-stack was changed'
}

# scenario_rollback runs the automatic rollback against the demo stacks: a good deploy with a backup, a bad
# deploy of a stack with data (data restored from the run's own backup, revert commit pushed, previous state
# healthy), and a bad deploy whose rollback fails (stack stopped and paused, deploy refused, resume).
scenario_rollback() {
	bind=/opt/stacks/demo-stack/data
	vol=demo-stack_state
	store=/var/lib/qhost-deploy/backups/demo-stack
	image=registry.$domain/demo/app

	step 'a good commit deploys demo-stack with a backup of its data'
	prev=$(newest_run demo-stack)
	admin_commit demo-stack/.env 's/^DEMO_APP_VERSION=.*/DEMO_APP_VERSION=1.1.0/' 'Update demo-stack to 1.1.0'
	good_stack=$(as_admin 'cd ~/stacks && git rev-parse HEAD')
	restart_service
	run=$(next_run demo-stack "$prev") || fail 'no run of demo-stack started for the good commit'
	wait_for "the run $run" 240 run_finished demo-stack "$run"
	run_log=$(qd stack log "$run")
	printf '%s' "$run_log" | grep -q ' result succeeded' || fail "the good run did not succeed: $run_log"
	[ "$(log_steps "$run_log")" = pull,stop,backup,up,check ] || fail "unexpected steps of the good run: $(log_steps "$run_log")"
	good_backup=$(printf '%s\n' "$run_log" | sed -n 's/^[^ ]* info backup \([0-9]\{8\}T[0-9]\{6\}Z-[0-9a-f]\{8\}\)$/\1/p')
	[ -n "$good_backup" ] || fail "the good run made no backup: $run_log"
	[ "$(backup_ids demo-stack | head -n 1)" = "$good_backup" ] || fail "backup list does not show $good_backup first: $(qd stack backup list demo-stack)"
	[ "$(stack_field demo-stack deployed)" = "$good_stack" ] || fail "demo-stack is not recorded as deployed at $good_stack"
	[ "$(stack_images demo-stack)" = "$image:1.1.0" ] || fail "demo-stack does not run 1.1.0: $(stack_images demo-stack)"
	log "scenario: good run $run deployed $good_stack, backup $good_backup"

	step 'a failing commit restores the data of the run backup, reverts the commit and runs the previous state'
	# Without a backup section the stack has the default backup: data/ and its named volume, keeping 3.
	settings_set demo-stack "$(printf 'version: 1\n')"
	backup_origin_is demo-stack default true || fail "stack check does not report the default backup: $(qd --output json stack check demo-stack)"
	out=$(qd --output json stack settings demo-stack) || fail "stack settings failed: $out"
	printf '%s' "$out" | jq -e '.backup.source == "default" and .backup.paths == ["data"] and .backup.volumes == ["state"] and .backup.keep == 3' >/dev/null ||
		fail "stack settings does not show the default backup: $out"
	marker=marker-$run
	for target in "$bind" "$vol"; do
		fixture_run "$target" "printf '%s\n' $marker >/data/marker.txt && chown 4242:4242 /data/marker.txt && chmod 604 /data/marker.txt" ||
			fail 'cannot write the marker'
	done
	bind_before=$(fixture_snap "$bind") && vol_before=$(fixture_snap "$vol") || fail 'cannot read the data before the run'
	printf '%s\n' "$bind_before" | grep -q '^4242:4242:604:f ./marker.txt' || fail "the marker is missing: $bind_before"
	old_backups=$(backup_ids demo-stack | tr '\n' ' ')
	prev=$run
	as_admin 'cd ~/stacks && git pull -q --ff-only &&
		sed -i "s/^DEMO_APP_VERSION=.*/DEMO_APP_VERSION=2.0.0/; s/^DEMO_HEALTH=.*/DEMO_HEALTH=fail/" demo-stack/.env &&
		git -c user.name="E2E Admin" -c user.email=admin.qhoste2e.test commit -q -am "Update demo-stack to 2.0.0 with a broken healthcheck" &&
		git push -q origin main'
	bad_stack=$(as_admin 'cd ~/stacks && git rev-parse HEAD')
	restart_service
	run=$(next_run demo-stack "$prev") || fail 'no run of demo-stack started for the failing commit'
	# Once the run has its backup, the data changes under the new version; only a restore can undo that.
	i=0
	until qd stack log "$run" | grep -q ' info backup [0-9]\{8\}T'; do
		i=$((i + 1))
		[ "$i" -lt 120 ] || fail "the run $run made no backup"
		sleep 0.2
	done
	docker exec -i "$host" docker run --rm --network none -v "$bind:/data" -v "$vol:/state" "$backup_image" sh -ec \
		"for d in /data /state; do cd \$d; $(fixture_change_script); done" </dev/null || fail 'cannot change the data during the run'
	wait_for "the run $run" 240 run_finished demo-stack "$run"
	run_log=$(qd stack log "$run")
	printf '%s' "$run_log" | grep -q ' result rolled-back' || fail "the run did not end rolled-back: $run_log"
	[ "$(log_steps "$run_log")" = "$rolled_back_steps" ] || fail "unexpected steps of the rolled-back run: $(log_steps "$run_log")"
	printf '%s\n' "$run_log" | grep -q ' info  *demo started .*version=2\.0\.0' ||
		fail "the run log lacks the container log of the rolled-back version: $run_log"
	run_backups=$(printf '%s\n' "$run_log" | sed -n 's/^[^ ]* info backup \([0-9]\{8\}T[0-9]\{6\}Z-[0-9a-f]\{8\}\)$/\1/p')
	[ "$(printf '%s\n' "$run_backups" | wc -l)" = 2 ] && [ "$(printf '%s\n' "$run_backups" | sort -u | wc -l)" = 1 ] ||
		fail "the backup and the restore do not name one backup: $run_backups"
	run_backup=$(printf '%s\n' "$run_backups" | head -n 1)
	case " $old_backups " in *" $run_backup "*) fail "the run restored an older backup: $run_backup" ;; esac
	backup_ids demo-stack | grep -qx "$run_backup" || fail "backup list does not know $run_backup: $(qd stack backup list demo-stack)"
	[ "$(fixture_snap "$bind")" = "$bind_before" ] || fail "data/ differs from the backed-up state after the rollback: $(fixture_snap "$bind")"
	[ "$(fixture_snap "$vol")" = "$vol_before" ] || fail "the volume differs from the backed-up state after the rollback: $(fixture_snap "$vol")"
	[ "$(docker exec "$host" cat "$bind/marker.txt")" = "$marker" ] || fail 'the marker of this run backup is not back'
	revert=$(as_admin 'cd ~/stacks && git pull -q --ff-only && git rev-parse HEAD')
	[ "$revert" != "$bad_stack" ] || fail 'no revert commit reached the remote branch'
	meta=$(as_admin "cd ~/stacks && git log -1 --format='%an|%ae|%cn|%ce|%s|%P' $revert")
	[ "$meta" = "qhost|qhost@localhost.invalid|qhost|qhost@localhost.invalid|Revert demo-stack to $(printf '%s' "$good_stack" | cut -c 1-12)|$bad_stack" ] ||
		fail "the revert commit has the wrong author, subject or parent: $meta"
	[ "$(as_admin "cd ~/stacks && git rev-parse $revert:demo-stack")" = "$(as_admin "cd ~/stacks && git rev-parse $good_stack:demo-stack")" ] ||
		fail 'the revert commit does not restore the demo-stack folder'
	[ "$(stack_field demo-stack deployed)" = "$revert" ] || fail "demo-stack is not recorded as deployed at the revert commit $revert"
	[ "$(stack_images demo-stack)" = "$image:1.1.0" ] || fail "demo-stack does not run the previous image 1.1.0: $(stack_images demo-stack)"
	stack_healthy demo-stack || fail 'demo-stack is not healthy after the rollback'
	log "scenario: run $run rolled back; restored $run_backup (not among $old_backups); revert $revert; data identical to the backed-up state"
	items=$(docker exec "$host" ls "$store/$run_backup" | grep -x -e 'volume-[0-9]*\.tar' -e 'path-[0-9]*\.tar' -e command.out | tr '\n' ' ')
	[ "$items" = 'path-0.tar volume-0.tar ' ] || fail "the default backup $run_backup does not hold exactly data/ and the volume: $items"

	step 'the host switch and the stack switch stop the automatic backups, and stack check names them'
	backups_before=$(backup_ids demo-stack | tr '\n' ' ')
	out=$(qd stack backup host off) || fail "stack backup host off failed: $out"
	qd --output json stack backup host show | jq -e '.host_backups == "off"' >/dev/null || fail "stack backup host show does not say off: $(qd stack backup host show)"
	backup_origin_is demo-stack off-host false || fail "stack check does not report off-host: $(qd --output json stack check demo-stack)"
	out=$(qd --output json stack deploy demo-stack) || fail "deploy failed: $out"
	run=$(json_values "$out" run | head -n 1)
	[ -n "$run" ] || fail "deploy reported no run: $out"
	wait_for "the run $run" 240 run_finished demo-stack "$run"
	run_log=$(qd stack log "$run")
	printf '%s' "$run_log" | grep -q ' result succeeded' || fail "the run with the host switch off did not succeed: $run_log"
	[ "$(log_steps "$run_log")" = pull,backup,up,check ] || fail "unexpected steps of the run with the host switch off: $(log_steps "$run_log")"
	[ -z "$(update_run_backup "$run_log")" ] || fail "the run made a backup although the host switch is off: $run_log"
	[ "$(backup_ids demo-stack | tr '\n' ' ')" = "$backups_before" ] || fail "the backups changed with the host switch off: $(qd stack backup list demo-stack)"
	out=$(qd stack backup host on) || fail "stack backup host on failed: $out"
	backup_origin_is demo-stack default true || fail "stack check does not report the default after host on: $(qd --output json stack check demo-stack)"
	# stack settings set cannot write backup.enabled, so the file is committed as heal does.
	as_admin 'cd ~/stacks && git pull -q --ff-only &&
		printf "version: 1\nbackup:\n  enabled: false\n" >.qatlas/qhost/demo-stack.yaml &&
		git -c user.name="E2E Admin" -c user.email=admin.qhoste2e.test commit -q -am "Switch the backups of demo-stack off" && git push -q origin main'
	restart_service
	wait_for 'the poll after the restart' 60 poll_done
	backup_origin_is demo-stack off-stack false || fail "stack check does not report off-stack: $(qd --output json stack check demo-stack)"
	settings_set demo-stack "$(demo_stack_settings)"
	backup_origin_is demo-stack configured true || fail "stack check does not report the configured backup again: $(qd --output json stack check demo-stack)"

	step 'a failing rollback leaves the stack stopped and paused'
	cache_good=$(stack_field demo-cache deployed)
	prev=$(newest_run demo-cache)
	admin_commit demo-cache/.env 's/^DEMO_HEALTH=.*/DEMO_HEALTH=fail/' 'Break the demo-cache healthcheck again'
	stuck=$(as_admin 'cd ~/stacks && git rev-parse HEAD')
	# The remote refuses every push from now on, so the revert commit cannot be published.
	docker exec "$prefix-git" sh -ec "printf '#!/bin/sh\necho rejected by the e2e hook >&2\nexit 1\n' >/srv/git/stacks.git/hooks/pre-receive &&
		chown git:git /srv/git/stacks.git/hooks/pre-receive && chmod 755 /srv/git/stacks.git/hooks/pre-receive"
	restart_service
	run=$(next_run demo-cache "$prev") || {
		docker exec "$prefix-git" rm -f /srv/git/stacks.git/hooks/pre-receive
		fail 'no run of demo-cache started for the failing commit'
	}
	wait_for "the run $run" 240 run_finished demo-cache "$run" || {
		docker exec "$prefix-git" rm -f /srv/git/stacks.git/hooks/pre-receive
		fail "the run $run did not finish"
	}
	docker exec "$prefix-git" rm -f /srv/git/stacks.git/hooks/pre-receive
	run_log=$(qd stack log "$run")
	printf '%s' "$run_log" | grep -q ' result rollback-failed' || fail "the run did not end rollback-failed: $run_log"
	[ "$(log_steps "$run_log")" = "$rollback_failed_steps" ] || fail "unexpected steps of the rollback-failed run: $(log_steps "$run_log")"
	printf '%s' "$run_log" | grep -q 'the remote refused the push' || fail "the run log does not show the remote refusing the push: $run_log"
	printf '%s' "$run_log" | grep -q 'rejected by the e2e hook' || fail "the run log does not show the output of the remote hook: $run_log"
	[ "$(as_admin "git ls-remote $repo refs/heads/main" | cut -f 1)" = "$stuck" ] || fail 'the remote branch moved although the push was refused'
	[ -z "$(stack_images demo-cache)" ] || fail "demo-cache is still running after the failed rollback: $(stack_images demo-cache)"
	[ -n "$(stack_field demo-cache paused)" ] || fail "status does not show demo-cache as paused: $(qd --output json status)"
	[ "$(stack_field demo-cache deployed)" = "$cache_good" ] || fail 'the failed rollback changed the deployed commit'
	log "scenario: run $run rollback-failed; demo-cache stopped and $(stack_field demo-cache paused)"

	step 'deploy is refused while the stack is paused and the poll does not run it'
	out=$(qd_fails stack deploy demo-cache) || fail "deploy of a paused stack succeeded: $out"
	printf '%s' "$out" | grep -q 'paused' || fail "the refusal does not name the pause: $out"
	count=$(qd stack runs demo-cache | grep -c '[0-9]\{8\}T[0-9]\{6\}Z-')
	restart_service
	wait_for 'the poll after the restart' 60 poll_done
	[ "$(qd stack runs demo-cache | grep -c '[0-9]\{8\}T[0-9]\{6\}Z-')" = "$count" ] || fail 'the poll ran a paused stack'
	[ -n "$(stack_field demo-cache paused)" ] || fail 'the restart cleared the pause'
	stack_field demo-cache findings | grep -q failed-commit || fail "the failed commit is not marked as a finding: $(stack_field demo-cache findings)"
	log "scenario: deploy refused: $out"

	step 'resume clears the pause, and the stack deploys a fixing commit'
	out=$(qd --output json stack resume demo-cache) || fail "resume failed: $out"
	printf '%s' "$out" | grep -q '"stack": *"demo-cache"' || fail "resume does not name the stack: $out"
	[ -z "$(stack_field demo-cache paused)" ] || fail 'status still shows the pause after resume'
	if stack_field demo-cache findings | grep -q paused; then fail 'the paused finding stays after resume'; fi
	out=$(qd_fails stack resume demo-cache) || fail "a second resume succeeded: $out"
	prev=$(newest_run demo-cache)
	admin_commit demo-cache/.env 's/^DEMO_HEALTH=.*/DEMO_HEALTH=ok/; s/^DEMO_APP_VERSION=.*/DEMO_APP_VERSION=2.0.0/' 'Fix the demo-cache healthcheck and update to 2.0.0'
	fix=$(as_admin 'cd ~/stacks && git rev-parse HEAD')
	restart_service
	run=$(next_run demo-cache "$prev") || fail 'no run of demo-cache started for the fixing commit'
	wait_for "the run $run" 240 run_finished demo-cache "$run"
	qd stack log "$run" | grep -q ' result succeeded' || fail "the run of the fixing commit did not succeed: $(qd stack log "$run")"
	[ "$(stack_field demo-cache deployed)" = "$fix" ] || fail "demo-cache is not recorded as deployed at $fix"
	[ "$(stack_images demo-cache)" = "$image:2.0.0" ] || fail "demo-cache does not run 2.0.0: $(stack_images demo-cache)"
	stack_healthy demo-cache || fail 'demo-cache is not healthy after the fix'
	log "scenario: resumed; fixing commit $fix deployed"
}

# update_reset sets the major strategy $2 of demo-stack, commits the version $1 and waits for its run.
update_reset() {
	settings_set demo-stack "$(demo_stack_settings "update:\\n  major: $2\\n")"
	prev=$(newest_run demo-stack)
	admin_commit demo-stack/.env "s/^DEMO_APP_VERSION=.*/DEMO_APP_VERSION=$1/" "Reset demo-stack to $1"
	restart_service
	run=$(next_run demo-stack "$prev") || fail "no run of demo-stack started for the reset to $1"
	wait_for "the run $run" 240 run_finished demo-stack "$run"
	qd stack log "$run" | grep -q ' result succeeded' || fail "the run for the reset to $1 did not succeed: $(qd stack log "$run")"
	[ "$(stack_images demo-stack)" = "registry.$domain/demo/app:$1" ] || fail "demo-stack does not run $1: $(stack_images demo-stack)"
}

# scenario_update takes version steps with 'qhost stack update' against the real git server and registry: a direct
# update, a stepwise major jump with a commit and a backup per step, and a stepwise jump whose middle step has a
# failing healthcheck. The image 4.0.0 is unhealthy by itself, so no commit but the update's own can break it.
scenario_update() {
	image=registry.$domain/demo/app

	step 'a stack without settings is not updated'
	out=$(qd_fails stack update demo-cache) || fail "update accepted a stack without settings: $out"
	printf '%s' "$out" | grep -q 'has no settings' || fail "the refusal does not say that the stack has no settings: $out"

	step 'stack settings set commits and pushes the settings of demo-stack without a run; equal settings commit nothing'
	direct=$(demo_stack_settings 'update:\n  major: direct\n')
	head_before=$(as_admin 'cd ~/stacks && git pull -q --ff-only && git rev-parse HEAD')
	deployed_before=$(stack_field demo-stack deployed)
	runs_before=$(qd stack runs demo-stack | grep -c '[0-9]\{8\}T[0-9]\{6\}Z-')
	settings_set demo-stack "$direct"
	printf '%s' "$settings_out" | grep -q '"changed": *true' || fail "settings set reports no change: $settings_out"
	commit=$(printf '%s\n' "$settings_out" | sed -n 's/.*"commit": *"\([0-9a-f]*\)".*/\1/p')
	[ -n "$commit" ] || fail "settings set reports no commit: $settings_out"
	[ "$(as_admin "git ls-remote $repo refs/heads/main" | cut -f 1)" = "$commit" ] || fail "the settings commit $commit is not the head of the remote branch"
	as_admin 'cd ~/stacks && git pull -q --ff-only'
	meta=$(as_admin "cd ~/stacks && git log -1 --format='%s|%P' $commit")
	case $meta in
	"qhost: settings of demo-stack: update.major "*" -> direct|$head_before") ;;
	*) fail "the settings commit has the wrong subject or parent: $meta" ;;
	esac
	files=$(as_admin "cd ~/stacks && git show --format= --name-only $commit")
	[ "$files" = .qatlas/qhost/demo-stack.yaml ] || fail "the settings commit touches more than the settings file: $files"
	as_admin 'cd ~/stacks && grep -qx "  major: direct" .qatlas/qhost/demo-stack.yaml' ||
		fail "the settings file does not hold major direct: $(as_admin 'cat ~/stacks/.qatlas/qhost/demo-stack.yaml')"
	[ "$(docker exec "$host" git -C /opt/stacks rev-parse HEAD)" = "$commit" ] || fail 'the working copy on the host did not follow the settings commit'
	dirty=$(docker exec "$host" git -C /opt/stacks status --porcelain 2>&1) || fail "git status failed: $dirty"
	[ -z "$dirty" ] || fail "the settings left the working copy on the host dirty: $dirty"
	out=$(qd --output json stack settings demo-stack) || fail "stack settings failed: $out"
	printf '%s' "$out" | grep -q '"major": *"direct"' || fail "stack settings does not show major direct: $out"
	settings_set demo-stack "$direct"
	printf '%s' "$settings_out" | grep -q '"changed": *false' || fail "equal settings were committed again: $settings_out"
	if printf '%s' "$settings_out" | grep -q '"commit"'; then fail "equal settings report a commit: $settings_out"; fi
	[ "$(as_admin "git ls-remote $repo refs/heads/main" | cut -f 1)" = "$commit" ] || fail 'equal settings moved the remote branch'
	[ "$(stack_field demo-stack deployed)" = "$deployed_before" ] || fail 'the settings commit changed the deployed commit of demo-stack'
	[ "$(qd stack runs demo-stack | grep -c '[0-9]\{8\}T[0-9]\{6\}Z-')" = "$runs_before" ] || fail 'the settings started a run of demo-stack'
	log "scenario: settings commit $commit pushed; the working copy on the host is clean; a second set changed nothing"

	step 'with major direct, an update creates one commit that moves only the image variable, and the stack runs the new version'
	[ "$(stack_images demo-stack)" = "$image:1.1.0" ] || fail "demo-stack does not run 1.1.0 before the update: $(stack_images demo-stack)"
	head_before=$(as_admin 'cd ~/stacks && git pull -q --ff-only && git rev-parse HEAD')
	runs_before=$(qd stack runs demo-stack | grep -c '[0-9]\{8\}T[0-9]\{6\}Z-')
	out=$(qd --output json stack update demo-stack --version 3.0.0 --yes) || fail "update to 3.0.0 failed: $out"
	[ "$(json_values "$out" to | tr '\n' ' ')" = '3.0.0 ' ] || fail "a direct update is not one step to 3.0.0: $out"
	run=$(json_values "$out" run | head -n 1)
	commit=$(json_values "$out" commit | head -n 1)
	[ -n "$run" ] && [ -n "$commit" ] || fail "update reported no run and commit: $out"
	run_log=$(qd stack log "$run")
	log "scenario: direct update steps: $(update_steps "$run_log")"
	printf '%s' "$run_log" | grep -q ' result succeeded' || fail "the update run did not succeed: $run_log"
	[ "$(update_steps "$run_log")" = pull,stop,backup,commit,push,fast-forward,up,check ] || fail "unexpected steps of the update run: $(update_steps "$run_log")"
	as_admin 'cd ~/stacks && git pull -q --ff-only'
	[ "$(as_admin "cd ~/stacks && git rev-list --count $head_before..HEAD")" = 1 ] || fail 'the update did not create exactly one commit'
	[ "$(as_admin 'cd ~/stacks && git rev-parse HEAD')" = "$commit" ] || fail "the head of the branch is not the update commit $commit"
	[ "$(as_admin "git ls-remote $repo refs/heads/main" | cut -f 1)" = "$commit" ] || fail 'the update commit is not the head of the remote branch'
	update_commit_only_version "$commit" 1.1.0 3.0.0
	[ "$(qd stack runs demo-stack | grep -c '[0-9]\{8\}T[0-9]\{6\}Z-')" = "$((runs_before + 1))" ] || fail 'the update did not make exactly one run'
	[ "$(stack_field demo-stack deployed)" = "$commit" ] || fail "demo-stack is not recorded as deployed at $commit"
	[ "$(stack_images demo-stack)" = "$image:3.0.0" ] || fail "demo-stack does not run 3.0.0: $(stack_images demo-stack)"
	stack_healthy demo-stack || fail 'demo-stack is not healthy after the update'
	[ -n "$(update_run_backup "$run_log")" ] || fail "the update run made no backup: $run_log"
	log "scenario: direct update: run $run, commit $commit, demo-stack runs 3.0.0"

	scenario_promote

	step 'a stepwise major jump takes one step per major version, each with its own commit and backup'
	update_reset 1.1.0 stepwise
	head_before=$(as_admin 'cd ~/stacks && git pull -q --ff-only && git rev-parse HEAD')
	runs_before=$(qd stack runs demo-stack | grep -c '[0-9]\{8\}T[0-9]\{6\}Z-')
	out=$(qd --output json stack update demo-stack --version 3.0.0 --yes) || fail "stepwise update to 3.0.0 failed: $out"
	[ "$(json_values "$out" to | tr '\n' ' ')" = '2.0.0 3.0.0 ' ] || fail "the jump to 3.0.0 is not the steps 2.0.0 and 3.0.0: $out"
	[ "$(json_values "$out" result | sort -u)" = succeeded ] || fail "not every step succeeded: $out"
	runs=$(json_values "$out" run)
	commits=$(json_values "$out" commit)
	[ "$(printf '%s\n' "$runs" | sort -u | wc -l)" = 2 ] && [ "$(printf '%s\n' "$commits" | sort -u | wc -l)" = 2 ] ||
		fail "the steps do not have their own run and commit: $out"
	as_admin 'cd ~/stacks && git pull -q --ff-only'
	[ "$(as_admin "cd ~/stacks && git rev-list --count $head_before..HEAD")" = 2 ] || fail 'the stepwise update did not create exactly two commits'
	[ "$(as_admin "cd ~/stacks && git log --reverse --format=%H $head_before..HEAD")" = "$commits" ] || fail "the commits on the branch are not the steps' commits: $commits"
	first_commit=$(printf '%s\n' "$commits" | sed -n 1p) second_commit=$(printf '%s\n' "$commits" | sed -n 2p)
	update_commit_only_version "$first_commit" 1.1.0 2.0.0
	update_commit_only_version "$second_commit" 2.0.0 3.0.0
	backups=
	for id in $runs; do
		run_log=$(qd stack log "$id")
		printf '%s' "$run_log" | grep -q ' result succeeded' || fail "the step run $id did not succeed: $run_log"
		[ "$(update_steps "$run_log")" = pull,stop,backup,commit,push,fast-forward,up,check ] || fail "unexpected steps of the run $id: $(update_steps "$run_log")"
		this_backup=$(update_run_backup "$run_log")
		[ -n "$this_backup" ] || fail "the step run $id made no backup"
		case " $backups " in *" $this_backup "*) fail "the step runs share the backup $this_backup" ;; esac
		backup_ids demo-stack | grep -qx "$this_backup" || fail "backup list does not know $this_backup"
		backups="$backups $this_backup"
	done
	[ "$(qd stack runs demo-stack | grep -c '[0-9]\{8\}T[0-9]\{6\}Z-')" = "$((runs_before + 2))" ] || fail 'the stepwise update did not make exactly two runs'
	[ "$(stack_images demo-stack)" = "$image:3.0.0" ] || fail "demo-stack does not run 3.0.0: $(stack_images demo-stack)"
	[ "$(stack_field demo-stack deployed)" = "$second_commit" ] || fail "demo-stack is not recorded as deployed at $second_commit"
	log "scenario: stepwise update: commits $(printf '%s' "$commits" | tr '\n' ' '), backups$backups"

	step 'a failing middle step ends with a revert commit, the previous step stays, later steps are not attempted'
	update_reset 2.0.0 stepwise
	head_before=$(as_admin 'cd ~/stacks && git pull -q --ff-only && git rev-parse HEAD')
	deployed_before=$(stack_field demo-stack deployed)
	runs_before=$(qd stack runs demo-stack | grep -c '[0-9]\{8\}T[0-9]\{6\}Z-')
	out=$(qd_fails --output json stack update demo-stack --version 5.0.0 --yes) || fail "update across a failing step succeeded: $out"
	log "scenario: failing jump: $out"
	[ "$(json_values "$out" to | tr '\n' ' ')" = '3.0.0 4.0.0 5.0.0 ' ] || fail "the jump to 5.0.0 is not the steps 3.0.0, 4.0.0 and 5.0.0: $out"
	[ "$(json_values "$out" result | tr '\n' ' ')" = 'succeeded rolled-back skipped ' ] || fail "unexpected results of the steps: $out"
	runs=$(json_values "$out" run)
	[ "$(printf '%s\n' "$runs" | wc -l)" = 2 ] || fail "only the first two steps should have a run: $out"
	[ "$(qd stack runs demo-stack | grep -c '[0-9]\{8\}T[0-9]\{6\}Z-')" = "$((runs_before + 2))" ] || fail 'the later step was attempted or a step made no run'
	good_run=$(printf '%s\n' "$runs" | sed -n 1p) bad_run=$(printf '%s\n' "$runs" | sed -n 2p)
	good_log=$(qd stack log "$good_run") bad_log=$(qd stack log "$bad_run")
	printf '%s' "$good_log" | grep -q ' result succeeded' || fail "the run of the 3.0.0 step did not succeed: $good_log"
	printf '%s' "$bad_log" | grep -q ' result rolled-back' || fail "the run of the 4.0.0 step did not end rolled-back: $bad_log"
	printf '%s' "$bad_log" | grep -q 'unhealthy' || fail "the failed run does not name the unhealthy container: $bad_log"
	log "scenario: failed step steps: $(update_steps "$bad_log")"
	[ "$(update_steps "$bad_log")" = pull,stop,backup,commit,push,fast-forward,up,check,rollback,stop,restore,revert,push,fast-forward,up,check ] ||
		fail "unexpected steps of the failed step: $(update_steps "$bad_log")"
	[ -n "$(update_run_backup "$bad_log")" ] || fail "the failed step made no backup: $bad_log"
	as_admin 'cd ~/stacks && git pull -q --ff-only'
	[ "$(as_admin "cd ~/stacks && git rev-list --count $head_before..HEAD")" = 3 ] || fail 'the failing jump did not leave exactly the step, the failed step and its revert on the branch'
	step_commit=$(as_admin "cd ~/stacks && git log --reverse --format=%H $head_before..HEAD" | sed -n 1p)
	bad_step=$(as_admin "cd ~/stacks && git log --reverse --format=%H $head_before..HEAD" | sed -n 2p)
	revert=$(as_admin 'cd ~/stacks && git rev-parse HEAD')
	update_commit_only_version "$step_commit" 2.0.0 3.0.0
	update_commit_only_version "$bad_step" 3.0.0 4.0.0
	[ "$(as_admin "git ls-remote $repo refs/heads/main" | cut -f 1)" = "$revert" ] || fail 'the revert commit is not the head of the remote branch'
	meta=$(as_admin "cd ~/stacks && git log -1 --format='%an|%ae|%cn|%ce|%s|%P' $revert")
	[ "$meta" = "qhost|qhost@localhost.invalid|qhost|qhost@localhost.invalid|Revert demo-stack to $(printf '%s' "$step_commit" | cut -c 1-12)|$bad_step" ] ||
		fail "the revert commit has the wrong author, subject or parent: $meta"
	[ "$(as_admin "cd ~/stacks && git rev-parse $revert:demo-stack")" = "$(as_admin "cd ~/stacks && git rev-parse $step_commit:demo-stack")" ] ||
		fail 'the revert commit does not restore the demo-stack folder of the previous step'
	if [ -n "$(as_admin "cd ~/stacks && git log --format=%s --grep='to 5.0.0'")" ]; then fail 'a commit for 5.0.0 reached the branch'; fi
	[ "$(as_admin "cd ~/stacks && git show $revert:demo-stack/.env | grep '^DEMO_APP_VERSION='")" = DEMO_APP_VERSION=3.0.0 ] || fail 'the branch does not hold 3.0.0'
	[ "$(stack_field demo-stack deployed)" = "$revert" ] || fail "demo-stack is not recorded as deployed at the revert commit $revert"
	[ "$(stack_images demo-stack)" = "$image:3.0.0" ] || fail "demo-stack does not run the previous step 3.0.0: $(stack_images demo-stack)"
	stack_healthy demo-stack || fail 'demo-stack is not healthy after the rollback'
	[ -z "$deployed_before" ] || [ "$deployed_before" != "$revert" ] || fail 'no revert was made'
	log "scenario: failing jump: run $bad_run rolled back, step commit $step_commit kept, revert $revert, 5.0.0 not attempted"

	step 'with update.line minor a jump takes one step per release line, also with update.major direct'
	update_reset 1.0.0 stepwise
	settings_set demo-stack "$(demo_stack_settings 'update:\n  major: direct\n  line:\n    DEMO_APP_VERSION: minor\n')"
	head_before=$(as_admin 'cd ~/stacks && git pull -q --ff-only && git rev-parse HEAD')
	out=$(qd --output json stack update demo-stack --version 2.0.0 --yes) || fail "line update to 2.0.0 failed: $out"
	[ "$(json_values "$out" to | tr '\n' ' ')" = '1.0.1 1.1.0 2.0.0 ' ] || fail "the jump to 2.0.0 is not one step per release line: $out"
	[ "$(json_values "$out" result | sort -u)" = succeeded ] || fail "not every line step succeeded: $out"
	as_admin 'cd ~/stacks && git pull -q --ff-only'
	[ "$(as_admin "cd ~/stacks && git rev-list --count $head_before..HEAD")" = 3 ] || fail 'the line update did not create exactly three commits'
	[ "$(stack_images demo-stack)" = "$image:2.0.0" ] || fail "demo-stack does not run 2.0.0: $(stack_images demo-stack)"
	log "scenario: line update: $out"

	step 'the demo-stack settings and version are restored'
	update_reset 1.1.0 stepwise
	settings_set demo-stack "$(demo_stack_settings)"
	[ "$(stack_images demo-stack)" = "$image:1.1.0" ] || fail "demo-stack does not run 1.1.0 again: $(stack_images demo-stack)"

	step 'with several stacks, a refused one is reported and does not hold the others back'
	update_reset 1.0.1 stepwise
	settings_set demo-stack "$(demo_stack_settings)"
	out=$(qd_fails --output json stack update demo-cache demo-stack) || fail "update of a refused and an updatable stack succeeded: $out"
	[ "$(json_values "$out" result | tr '\n' ' ')" = 'refused succeeded ' ] || fail "unexpected results for demo-cache and demo-stack: $out"
	printf '%s' "$out" | grep -q 'has no settings' || fail "the refusal does not say that demo-cache has no settings: $out"
	printf '%s' "$out" | grep -q '1 of 2 stack(s) were not updated completely' || fail "the failure does not count the refused stack: $out"
	[ "$(stack_images demo-stack)" = "$image:1.1.0" ] || fail "demo-stack does not run 1.1.0 after the call: $(stack_images demo-stack)"

	scenario_return
	scenario_default_image
	scenario_group_update
}

# scenario_default_image updates a stack whose image only gets its version from defaults in the compose file, a whole
# image (${DEMO_IMAGE:-...}) and a tag (${DEMO_TAG:-...}): the update adds the line to .env and leaves the compose
# file alone, and a return removes the added line. The stack is made here and removed again at the end, so no other
# scenario sees it.
scenario_default_image() {
	image=registry.$domain/demo/app
	step 'demo-default, whose images take their versions from defaults in the compose file, is deployed'
	as_admin "cd ~/stacks && git pull -q --ff-only && mkdir demo-default &&
		printf 'services:\n  whole:\n    image: \${DEMO_IMAGE:-$image:1.0.1}\n    restart: unless-stopped\n    environment:\n      DEMO_NAME: demo-default\n      DEMO_HEALTH: \${DEMO_HEALTH}\n  launcher:\n    image: \${DEMO_IMAGE:-$image:1.0.1}\n    restart: unless-stopped\n    environment:\n      - DEMO_NAME=demo-launcher\n      - DEMO_HEALTH=\${DEMO_HEALTH}\n      - DEMO_RUNNER_IMAGE=\${DEMO_RUNNER_IMAGE:-$image:1.0.1}\n' >demo-default/compose.yaml &&
		printf 'DEMO_HEALTH=ok\n' >demo-default/.env &&
		git add demo-default && git -c user.name='E2E Admin' -c user.email=admin.qhoste2e.test commit -q -m 'Add demo-default' &&
		git push -q origin main" || fail 'cannot add demo-default to the stacks repository'
	restart_service
	wait_for 'the first run of demo-default' 240 stack_idle demo-default
	[ "$(stack_images demo-default | sort -u)" = "$image:1.0.1" ] || fail "demo-default does not run 1.0.1: $(stack_images demo-default)"
	settings_set demo-default 'version: 1
update:
  major: direct
'

	step 'stack check names the variable as a hint, not as a problem'
	out=$(qd --output json stack check demo-default) || fail "stack check of demo-default failed: $out"
	printf '%s' "$out" | jq -e '(.stacks[0].findings | map(select(.rule == "default-version-updated" and .severity == "hint")) | length) == 2 and
		(.stacks[0].functions[] | select(.function == "update") | .works) == true' >/dev/null || fail "unexpected check of demo-default: $out"

	step 'the update adds DEMO_IMAGE to .env, leaves the compose file alone and runs the new image'
	out=$(qd --output json stack update demo-default --var DEMO_IMAGE --version 1.1.0) || fail "update of demo-default failed: $out"
	update_run=$(json_values "$out" run | head -n 1)
	[ -n "$update_run" ] && [ "$(json_values "$out" result)" = succeeded ] || fail "the update of demo-default did not succeed: $out"
	[ "$(stack_images demo-default | sort -u)" = "$image:1.1.0" ] || fail "demo-default does not run 1.1.0: $(stack_images demo-default)"
	as_admin 'cd ~/stacks && git pull -q --ff-only'
	[ "$(as_admin 'cd ~/stacks && git show HEAD:demo-default/.env')" = "$(printf 'DEMO_HEALTH=ok\nDEMO_IMAGE=%s:1.1.0' "$image")" ] || fail "the branch does not hold the added line: $(as_admin 'cd ~/stacks && git show HEAD:demo-default/.env')"
	[ "$(as_admin 'cd ~/stacks && git diff --name-only HEAD~1 HEAD')" = demo-default/.env ] || fail 'the update changed more than demo-default/.env'
	as_admin 'cd ~/stacks && git log -1 --format=%s' | grep -qF "added the line DEMO_IMAGE=$image:1.1.0 to .env" || fail 'the commit message does not name the added line'

	step 'the return removes the added line and runs the default again'
	out=$(qd --output json stack rollback demo-default "$update_run" --keep-data --yes) || fail "rollback of demo-default failed: $out"
	printf '%s' "$out" | jq -e '.result == "succeeded"' >/dev/null || fail "unexpected answer of the rollback: $out"
	[ "$(stack_images demo-default | sort -u)" = "$image:1.0.1" ] || fail "demo-default does not run 1.0.1 after the return: $(stack_images demo-default)"
	as_admin 'cd ~/stacks && git pull -q --ff-only'
	[ "$(as_admin 'cd ~/stacks && git show HEAD:demo-default/.env')" = DEMO_HEALTH=ok ] || fail "the branch still holds the added line: $(as_admin 'cd ~/stacks && git show HEAD:demo-default/.env')"
	out=$(qd stack unpin demo-default) || fail "unpin failed: $out"

	step 'the image in the environment of the launcher is updated too: pulled first, line added to .env, no container runs it'
	docker exec "$host" docker rmi "$image:2.0.0" >/dev/null 2>&1 || true
	out=$(qd --output json stack updates demo-default --refresh) || fail "stack updates of demo-default failed: $out"
	printf '%s' "$out" | jq -e '[.[] | select(.variable == "DEMO_RUNNER_IMAGE" and .origin == "environment")] | length == 1' >/dev/null ||
		fail "stack updates does not show DEMO_RUNNER_IMAGE with the origin environment: $out"
	out=$(qd --output json stack update demo-default --var DEMO_RUNNER_IMAGE --version 2.0.0 --yes) || fail "update of DEMO_RUNNER_IMAGE failed: $out"
	[ "$(json_values "$out" result)" = succeeded ] || fail "the update of DEMO_RUNNER_IMAGE did not succeed: $out"
	docker exec "$host" docker image inspect "$image:2.0.0" >/dev/null || fail "the image of DEMO_RUNNER_IMAGE was not pulled"
	as_admin 'cd ~/stacks && git pull -q --ff-only'
	[ "$(as_admin 'cd ~/stacks && git show HEAD:demo-default/.env')" = "$(printf 'DEMO_HEALTH=ok\nDEMO_RUNNER_IMAGE=%s:2.0.0' "$image")" ] || fail "the branch does not hold the added line of DEMO_RUNNER_IMAGE: $(as_admin 'cd ~/stacks && git show HEAD:demo-default/.env')"
	[ "$(stack_images demo-default | sort -u)" = "$image:1.0.1" ] || fail "the update of DEMO_RUNNER_IMAGE changed the images the containers run: $(stack_images demo-default)"

	step 'demo-default is removed again'
	docker exec "$host" sh -c 'cd /opt/stacks/demo-default && docker compose down' || fail 'cannot stop demo-default'
	as_admin "cd ~/stacks && git pull -q --ff-only && git rm -rq demo-default .qatlas/qhost/demo-default.yaml &&
		git -c user.name='E2E Admin' -c user.email=admin.qhoste2e.test commit -q -m 'Remove demo-default' && git push -q origin main" || fail 'cannot remove demo-default'
	restart_service
	log "scenario: default image: DEMO_IMAGE was added by the update and removed by the return"
}

# scenario_group_update updates a stack whose two image versions form an update group: one run, one commit that sets
# both lines, both containers on the new version, and one return that sets both back. The stack is made here and
# removed again at the end, so no other scenario sees it.
scenario_group_update() {
	image=registry.$domain/demo/app
	step 'demo-group, whose two image versions form an update group, is deployed'
	as_admin "cd ~/stacks && git pull -q --ff-only && mkdir demo-group &&
		printf 'services:\n  one:\n    image: $image:\${DEMO_ONE_VERSION}\n    restart: unless-stopped\n    environment:\n      DEMO_NAME: demo-group-one\n      DEMO_HEALTH: \${DEMO_HEALTH}\n  two:\n    image: $image:\${DEMO_TWO_VERSION}\n    restart: unless-stopped\n    environment:\n      DEMO_NAME: demo-group-two\n      DEMO_HEALTH: \${DEMO_HEALTH}\n' >demo-group/compose.yaml &&
		printf 'DEMO_HEALTH=ok\nDEMO_ONE_VERSION=1.0.1\nDEMO_TWO_VERSION=1.0.1\n' >demo-group/.env &&
		git add demo-group && git -c user.name='E2E Admin' -c user.email=admin.qhoste2e.test commit -q -m 'Add demo-group' &&
		git push -q origin main" || fail 'cannot add demo-group to the stacks repository'
	restart_service
	wait_for 'the first run of demo-group' 240 stack_idle demo-group
	settings_set demo-group 'version: 2
update:
  major: direct
  groups:
    demo: [DEMO_ONE_VERSION, DEMO_TWO_VERSION]
'

	step 'naming one variable of the group with a version updates both in one run and one commit'
	out=$(qd --output json stack update demo-group --version 1.1.0 --var DEMO_ONE_VERSION) || fail "update of demo-group failed: $out"
	update_run=$(json_values "$out" run | head -n 1)
	[ -n "$update_run" ] && [ "$(json_values "$out" run | wc -l)" = 1 ] && [ "$(json_values "$out" result)" = succeeded ] || fail "the update of demo-group was not one successful run: $out"
	[ "$(stack_images demo-group | grep -cx "$image:1.1.0")" = 2 ] || fail "demo-group does not run 1.1.0 twice: $(stack_images demo-group)"
	as_admin 'cd ~/stacks && git pull -q --ff-only'
	[ "$(as_admin 'cd ~/stacks && git show HEAD:demo-group/.env')" = "$(printf 'DEMO_HEALTH=ok\nDEMO_ONE_VERSION=1.1.0\nDEMO_TWO_VERSION=1.1.0')" ] || fail "the branch does not hold both versions: $(as_admin 'cd ~/stacks && git show HEAD:demo-group/.env')"
	[ "$(as_admin 'cd ~/stacks && git diff --name-only HEAD~1 HEAD')" = demo-group/.env ] || fail 'the update changed more than demo-group/.env'

	step 'the return sets both versions back in one run'
	out=$(qd --output json stack rollback demo-group "$update_run" --keep-data --yes) || fail "rollback of demo-group failed: $out"
	printf '%s' "$out" | jq -e '.result == "succeeded"' >/dev/null || fail "unexpected answer of the rollback: $out"
	[ "$(stack_images demo-group | grep -cx "$image:1.0.1")" = 2 ] || fail "demo-group does not run 1.0.1 twice after the return: $(stack_images demo-group)"
	out=$(qd stack unpin demo-group) || fail "unpin failed: $out"

	step 'demo-group is removed again'
	docker exec "$host" sh -c 'cd /opt/stacks/demo-group && docker compose down' || fail 'cannot stop demo-group'
	as_admin "cd ~/stacks && git pull -q --ff-only && git rm -rq demo-group .qatlas/qhost/demo-group.yaml &&
		git -c user.name='E2E Admin' -c user.email=admin.qhoste2e.test commit -q -m 'Remove demo-group' && git push -q origin main" || fail 'cannot remove demo-group'
	restart_service
	log "scenario: group update: both versions were set by one run and set back by one return"
}

# demo_app_digest prints the manifest digest the test registry reports for the demo image tag $1.
demo_app_digest() {
	docker exec "$host" curl -fsSI -H 'Accept: application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json' \
		"https://registry.$domain/v2/demo/app/manifests/$1" | tr -d '\r' | sed -n 's/^[Dd]ocker-[Cc]ontent-[Dd]igest: *//p'
}

# scenario_promote stores demo-stack as the source of demo-cache and takes the version of demo-stack, which runs
# 3.0.0, over to demo-cache, which has the same image repository and runs 2.0.0 since scenario_rollback: the preview
# changes nothing, the confirmed command is a run with the trigger promote and one commit that names the source, and
# the return of that run leaves demo-cache on 2.0.0 without settings.
# The tag 3.0.0 is overwritten with the image of 1.1.0 for the comparison of fingerprints: refused when the setting
# is on, taken over when it is off; the original image is put back under the tag before the later scenarios pull it.
scenario_promote() {
	image=registry.$domain/demo/app

	step 'promote shows the versions of demo-stack for demo-cache without --confirm and changes nothing'
	wait_for 'demo-cache to be idle' 120 stack_idle demo-cache
	settings_set demo-cache "$(printf 'version: 1\nupdate:\n  major: direct\n  promote_source: demo-stack\n')"
	[ "$(stack_images demo-cache)" = "$image:2.0.0" ] || fail "demo-cache does not run 2.0.0 before the promotion: $(stack_images demo-cache)"
	out=$(qd --output json stack list) || fail "stack list failed: $out"
	printf '%s' "$out" | jq -e '.[] | select(.stack == "demo-cache") | .promote_source == "demo-stack" and (.promote_versions | endswith("=3.0.0"))' >/dev/null ||
		fail "the list does not show the version 3.0.0 of the source beside demo-cache: $out"
	out=$(qd_fails --output json stack promote demo-cache) || fail "promote without --confirm succeeded: $out"
	printf '%s' "$out" | grep -q '"to": *"3.0.0"' || fail "the preview does not show 3.0.0: $out"
	[ "$(stack_images demo-cache)" = "$image:2.0.0" ] || fail "the preview changed demo-cache: $(stack_images demo-cache)"
	source_commit=$(json_values "$out" source_commit | head -n 1)
	[ -n "$source_commit" ] || fail "the preview names no source commit: $out"

	step 'with promote.compare_images on, a source version whose tag was overwritten in the registry is refused'
	orig_digest=$(demo_app_digest 3.0.0)
	case $orig_digest in sha256:*) ;; *) fail "the test registry gives no digest for demo/app:3.0.0: $orig_digest" ;; esac
	# --all: an image built with buildx is an index, whose digest only the whole copy keeps.
	copy_image "registry.$domain/demo/app:1.1.0" demo/app:3.0.0 --all
	[ "$(demo_app_digest 3.0.0)" != "$orig_digest" ] || fail 'overwriting the tag 3.0.0 did not change its digest'
	runs_before=$(qd stack runs demo-cache | grep -c '[0-9]\{8\}T[0-9]\{6\}Z-')
	settings_set demo-cache "$(printf 'version: 1\nupdate:\n  major: direct\n  promote_source: demo-stack\npromote:\n  compare_images: true\n')"
	out=$(qd_fails stack promote demo-stack demo-cache --confirm --source-commit "$source_commit") || fail "promote with an overwritten tag succeeded: $out"
	printf '%s' "$out" | grep -q 'no longer names the image' || fail "the refusal does not say the tag changed: $out"
	printf '%s' "$out" | grep -q "$orig_digest" || fail "the refusal does not name the source's digest $orig_digest: $out"
	[ "$(stack_images demo-cache)" = "$image:2.0.0" ] || fail "the refused promotion changed demo-cache: $(stack_images demo-cache)"
	[ "$(qd stack runs demo-cache | grep -c '[0-9]\{8\}T[0-9]\{6\}Z-')" = "$runs_before" ] || fail 'the refused promotion made a run'
	settings_set demo-cache "$(printf 'version: 1\nupdate:\n  major: direct\n  promote_source: demo-stack\n')"

	step 'promote --confirm is a run of demo-cache with the trigger promote and a commit that names demo-stack'
	out=$(qd --output json stack promote demo-cache --confirm --source-commit "$source_commit") || fail "promote failed: $out"
	[ "$(json_values "$out" result)" = succeeded ] || fail "the promotion did not succeed: $out"
	run=$(json_values "$out" run | head -n 1)
	commit=$(json_values "$out" commit | head -n 1)
	[ -n "$run" ] && [ -n "$commit" ] || fail "promote reported no run and commit: $out"
	qd --output json stack runs demo-cache | jq -e --arg r "$run" 'any(.[]; .run == $r and .trigger == "promote" and .result == "succeeded")' >/dev/null ||
		fail "the run $run of demo-cache has no trigger promote: $(qd --output json stack runs demo-cache)"
	as_admin 'cd ~/stacks && git pull -q --ff-only'
	[ "$(as_admin "git ls-remote $repo refs/heads/main" | cut -f 1)" = "$commit" ] || fail "the promotion commit $commit is not the head of the remote branch"
	as_admin "cd ~/stacks && git log -1 --format=%s $commit" | grep -q 'from demo-stack' || fail "the commit does not name demo-stack: $(as_admin "cd ~/stacks && git log -1 --format=%s $commit")"
	[ "$(as_admin "cd ~/stacks && git show --format= --numstat $commit")" = "$(printf '1\t1\tdemo-cache/.env')" ] || fail 'the promotion commit touches more than one line of demo-cache/.env'
	[ "$(stack_images demo-cache)" = "$image:3.0.0" ] || fail "demo-cache does not run 3.0.0: $(stack_images demo-cache)"
	stack_healthy demo-cache || fail 'demo-cache is not healthy after the promotion'
	copy_image "registry.$domain/demo/app@$orig_digest" demo/app:3.0.0 --all --preserve-digests
	[ "$(demo_app_digest 3.0.0)" = "$orig_digest" ] || fail "the tag 3.0.0 is not restored: $(demo_app_digest 3.0.0)"
	out=$(qd stack promote demo-stack demo-cache --confirm --source-commit "$source_commit") || fail "promote of the same version failed: $out"
	printf '%s' "$out" | grep -q 'Nothing to promote' || fail "the same version is not reported as nothing to do: $out"

	step 'the return of the promotion and the removal of the settings leave demo-cache as it was'
	out=$(qd --output json stack rollback demo-cache "$run" --keep-data --yes) || fail "rollback of the promotion failed: $out"
	printf '%s' "$out" | jq -e '.result == "succeeded"' >/dev/null || fail "unexpected answer of the rollback: $out"
	out=$(qd stack unpin demo-cache) || fail "unpin failed: $out"
	out=$(qd --output json stack settings remove demo-cache) || fail "settings remove failed: $out"
	[ "$(stack_images demo-cache)" = "$image:2.0.0" ] || fail "demo-cache does not run 2.0.0 again: $(stack_images demo-cache)"
	log "scenario: promote: run $run, commit $commit"

	step 'an administrator proposes the promotion, root approves it bound to the source commit and an agent as root is pointed to the proposal'
	out=$(qd --agent stack promote demo-stack demo-cache --confirm) && fail "stack promote as an agent of root succeeded: $out"
	printf '%s' "$out" | grep -q 'agent-as-root' || fail "the refusal of an agent as root is unclear: $out"
	printf '%s' "$out" | grep -q -- '--kind stack-promote' || fail "the refusal does not name the proposal kind stack-promote: $out"
	settings_set demo-cache "$(printf 'version: 1\nupdate:\n  major: direct\n')"
	out=$(printf '%s' '{"stack":"demo-cache","source":"demo-stack","reason":"e2e: release the tested version"}' |
		as_admin 'qhost --output json proposal submit --kind stack-promote' 2>&1) || fail "submit --kind stack-promote failed: $out"
	pp_id=$(printf '%s' "$out" | jq -er '.id') || fail "proposal submit printed no id: $out"
	pp_fp=$(as_admin "qhost --output json proposal show $pp_id" | jq -r .fingerprint)
	[ -n "$pp_fp" ] && [ "$pp_fp" != null ] || fail 'proposal show gave no fingerprint'
	[ "$(stack_images demo-cache)" = "$image:2.0.0" ] || fail "the proposal changed demo-cache: $(stack_images demo-cache)"
	pp_dir=$(as_admin 'mktemp -d') || fail 'cannot make the folder for the approval output'
	as_admin "script -qec 'sudo qhost --output json proposal approve $pp_id --fingerprint $pp_fp --confirm >$pp_dir/out 2>/dev/null' /dev/null" >/dev/null ||
		fail 'proposal approve failed'
	as_admin "cat $pp_dir/out" | jq -e --arg p "$pp_id" '.proposal == $p and .stack == "demo-cache" and .source == "demo-stack" and .result == "succeeded" and (.source_commit | length) >= 40' >/dev/null ||
		fail "the result of proposal approve is not the promotion of demo-cache: $(as_admin "cat $pp_dir/out")"
	pp_run=$(as_admin "cat $pp_dir/out" | jq -r .run)
	as_admin "rm -rf $pp_dir"
	[ "$(prop_state "$pp_id")" = applied ] || fail "the proposal is $(prop_state "$pp_id"), want applied"
	[ "$(stack_images demo-cache)" = "$image:3.0.0" ] || fail "demo-cache does not run 3.0.0 after the approved promotion: $(stack_images demo-cache)"
	stack_healthy demo-cache || fail 'demo-cache is not healthy after the approved promotion'
	out=$(qd --output json stack rollback demo-cache "$pp_run" --keep-data --yes) || fail "rollback of the approved promotion failed: $out"
	out=$(qd stack unpin demo-cache) || fail "unpin failed: $out"
	out=$(qd --output json stack settings remove demo-cache) || fail "settings remove failed: $out"
	[ "$(stack_images demo-cache)" = "$image:2.0.0" ] || fail "demo-cache does not run 2.0.0 after the second return: $(stack_images demo-cache)"
	log "scenario: $pp_id was approved by root and promoted demo-cache in run $pp_run; an agent as root was pointed to stack-promote"
}

# scenario_return sets demo-stack back with 'qhost stack rollback' after an update by qhost, which has backup rules:
# with --restore-data the file written after the update is gone, the stack is pinned and refuses an update; after
# unpin and a new update, --keep-data leaves a file written after that update. It starts and leaves demo-stack
# on 1.1.0, unpinned, without the marker files.
scenario_return() {
	image=registry.$domain/demo/app
	bind=/opt/stacks/demo-stack/data

	step 'an update of demo-stack to 2.0.0 is followed by a file in its backed-up data directory'
	wait_for 'demo-stack to be idle' 120 stack_idle demo-stack
	out=$(qd --output json stack update demo-stack --version 2.0.0 --yes) || fail "update to 2.0.0 failed: $out"
	update_run=$(json_values "$out" run | head -n 1)
	[ -n "$update_run" ] && [ "$(json_values "$out" result)" = succeeded ] || fail "the update to 2.0.0 did not succeed: $out"
	[ "$(stack_images demo-stack)" = "$image:2.0.0" ] || fail "demo-stack does not run 2.0.0: $(stack_images demo-stack)"
	[ -n "$(update_run_backup "$(qd stack log "$update_run")")" ] || fail "the update run $update_run made no backup"
	fixture_run "$bind" 'printf after-update >/data/after-update.txt' || fail 'cannot write the file after the update'

	step 'a return needs exactly one data choice, and without a terminal it needs --yes; both change nothing'
	out=$(qd_fails stack rollback demo-stack "$update_run") || fail "rollback without a data choice succeeded: $out"
	printf '%s' "$out" | grep -q 'exactly one of --restore-data and --keep-data' || fail "the refusal does not name the data choice: $out"
	out=$(qd_fails stack rollback demo-stack "$update_run" --restore-data --keep-data --yes) || fail "rollback with both data choices succeeded: $out"
	printf '%s' "$out" | grep -q 'exactly one of --restore-data and --keep-data' || fail "the refusal does not name the data choice: $out"
	out=$(qd_fails stack rollback demo-stack "$update_run" --restore-data) || fail "rollback without a terminal and without --yes succeeded: $out"
	printf '%s' "$out" | grep -q -- '--yes' || fail "the refusal does not name --yes: $out"
	[ "$(stack_images demo-stack)" = "$image:2.0.0" ] || fail "a refused rollback changed the stack: $(stack_images demo-stack)"
	[ -z "$(stack_field demo-stack pinned)" ] || fail 'a refused rollback pinned the stack'
	fixture_run "$bind" 'test -f /data/after-update.txt' || fail 'a refused rollback removed the file'

	step 'rollback --restore-data returns demo-stack to 1.1.0 with the data of the update, and pins it'
	out=$(qd --output json stack rollback demo-stack "$update_run" --restore-data --yes) || fail "rollback --restore-data failed: $out"
	log "scenario: rollback $out"
	printf '%s' "$out" | jq -e --arg run "$update_run" '.result == "succeeded" and .pinned == true and .update_run == $run and
		.data == "restore" and .versions == "DEMO_APP_VERSION 2.0.0 -> 1.1.0" and (.note | contains("qhost stack unpin demo-stack"))' >/dev/null ||
		fail "unexpected answer of the rollback: $out"
	return_run=$(printf '%s' "$out" | jq -r .run)
	return_log=$(qd stack log "$return_run")
	printf '%s' "$return_log" | grep -q ' result succeeded' || fail "the return run did not succeed: $return_log"
	log "scenario: return steps: $(update_steps "$return_log")"
	[ "$(stack_images demo-stack)" = "$image:1.1.0" ] || fail "demo-stack does not run 1.1.0 after the rollback: $(stack_images demo-stack)"
	stack_healthy demo-stack || fail 'demo-stack is not healthy after the rollback'
	fixture_run "$bind" 'test ! -e /data/after-update.txt' || fail 'the file written after the update is still there after --restore-data'
	as_admin 'cd ~/stacks && git pull -q --ff-only'
	[ "$(as_admin "cd ~/stacks && git show HEAD:demo-stack/.env | grep '^DEMO_APP_VERSION='")" = DEMO_APP_VERSION=1.1.0 ] ||
		fail 'the branch does not hold 1.1.0 after the rollback'
	[ "$(stack_field demo-stack last_run)" = succeeded ] || fail "the last run of demo-stack is not succeeded: $(stack_field demo-stack last_run)"

	step 'the pinned demo-stack is shown as pinned and refuses an update'
	[ -n "$(stack_field demo-stack pinned)" ] || fail "status does not show demo-stack as pinned: $(qd --output json status | grep 'stack.demo-stack')"
	out=$(qd_fails stack update demo-stack) || fail "update of the pinned demo-stack succeeded: $out"
	printf '%s' "$out" | grep -q 'pinned' || fail "the refusal does not say that the stack is pinned: $out"
	[ "$(stack_images demo-stack)" = "$image:1.1.0" ] || fail "the refused update changed the stack: $(stack_images demo-stack)"

	step 'after unpin and a new update, rollback --keep-data leaves the file written after that update'
	out=$(qd stack unpin demo-stack) || fail "unpin failed: $out"
	out=$(qd --output json stack update demo-stack --version 2.0.0 --yes) || fail "second update to 2.0.0 failed: $out"
	update_run=$(json_values "$out" run | head -n 1)
	[ -n "$update_run" ] && [ "$(json_values "$out" result)" = succeeded ] || fail "the second update to 2.0.0 did not succeed: $out"
	[ "$(stack_images demo-stack)" = "$image:2.0.0" ] || fail "demo-stack does not run 2.0.0 again: $(stack_images demo-stack)"
	fixture_run "$bind" 'printf kept >/data/kept.txt' || fail 'cannot write the file after the second update'
	out=$(qd --output json stack rollback demo-stack "$update_run" --keep-data --yes) || fail "rollback --keep-data failed: $out"
	printf '%s' "$out" | jq -e '.result == "succeeded" and .pinned == true and .data == "keep"' >/dev/null || fail "unexpected answer of the rollback: $out"
	[ "$(stack_images demo-stack)" = "$image:1.1.0" ] || fail "demo-stack does not run 1.1.0 after the second rollback: $(stack_images demo-stack)"
	stack_healthy demo-stack || fail 'demo-stack is not healthy after the second rollback'
	[ "$(fixture_run "$bind" 'cat /data/kept.txt')" = kept ] || fail 'the file written after the update is gone after --keep-data'
	[ -n "$(stack_field demo-stack pinned)" ] || fail 'demo-stack is not pinned after the second rollback'

	step 'demo-stack is released and left on 1.1.0 without the marker files'
	out=$(qd stack unpin demo-stack) || fail "unpin failed: $out"
	[ -z "$(stack_field demo-stack pinned)" ] || fail 'demo-stack is still pinned after unpin'
	fixture_run "$bind" 'rm -f /data/kept.txt /data/after-update.txt' || fail 'cannot remove the marker files'
	log "scenario: return: demo-stack is back on 1.1.0, unpinned"
}
