#!/bin/sh
# Section old-release: the release $old_release, built from its tag and signed with the test key, is installed with
# its own installer on a host without qhost. Its deploy service is set up the way it did that, as the user
# qhost-deploy, with the webhook receiver beside it, and deploys a stack of a local source, which gives a run history;
# the engine state is then put into format 1. /etc/qhost-deploy is given to qhost-deploy, as a setup before v0.4.0
# left it, and the stack folder gets a data folder and a secrets.env with its number.
# The real self-update of $old_release installs $mid_release, built from its tag: without any other command the
# deploy service runs as root, the tmpfiles rules, the channel and the marker folder name root and qhost-hook, the
# account and the group qhost-deploy are gone, the state belongs to root, the run history stays, the state in format
# 1 is read, the journal shows the transition deploy-service-as-root, status answers and the manpage of the setup is
# the one of the program. The .git that $old_release made group-writable for its service user is root-only without
# core.sharedRepository, the journal shows the transition stack-git-root-only with the folder, no finding git-unsafe
# shows and a new run succeeds, all without source secure.
# Before that update the deploy service of $mid_release is killed with SIGKILL, so its socket and lock stay, and
# both are given to the numbers of the removed account, as a service of an earlier release leaves them.
# The real self-update of $mid_release then installs $or_fail, a test release of the sources whose register of
# 'update migrate' ends with a transition that always fails: the run takes back what deploy-orphan-ids did and ends
# with exit code 79, the self-update of $mid_release only warns, keeps $or_fail and restarts, and the deploy service
# does not start, because its start step sees the mark of the run that was taken back and names 'sudo qhost doctor'.
# /etc/qhost-deploy, the stack folder and the tmpfiles rules are as before that update, and the transitions have no
# log. The self-update of $or_fail, which runs the transition step of the kit, then installs $or_new, a test release of
# the sources: the numbers of the removed account are still on /etc/qhost-deploy and the stack folder, and the
# transition deploy-orphan-ids, which the output of the update shows, gives them to root, the drop folders for events
# /var/spool/qhost-events (root:qhost 751) and its system (root:qhost 2770) exist, the start step removes the
# socket and lock left to them: /etc/qhost-deploy is root:root 755, nothing outside the data folder carries the
# numbers any more, the file in the data folder keeps them, the deploy service runs, status shows no pending
# transition, the terminal interface answers, window set succeeds, and stack check reports the default backup of old-demo, which has no backup section but a data folder.
# stack backup then saves old-demo as before the updates, and no list of backup targets exists.
# The service of a weekly backup check of v0.12.0-rc.1, written as a file, keeps to the snapshots of its own host after
# that update (transition backup-own-host), and the service of the backup reads its credentials in one command and
# has the step that describes the host (transition backup-description renews the service of an existing backup).
# The unit qhost-heavy-turn@.service of the sources is installed by that update, which no earlier self-update
# knows, and runs as qhost. It also gives the deploy service its channels for the control stations.
# A channel added by $old_release for the event failed has the events not-ready and ready after the update
# (notification format 3 reads format 1), a channel for update-available has check-failed and patch-available and one for failed alone
# has neither, and a stack of a local source whose HTTP check stays red after the start
# ends its update not-ready: exit code 4, no rollback, the commit deployed, the observation running and the webhook
# told not-ready. After a restart of the host, which makes /run afresh, the services start again and the start step
# reports all three transitions as already recorded in its log.
# Before all that, scenario_old_vault proves the vault of the last release that had one: $vault_release, built from its
# tag, sets up a vault in the normal mode with a channel of the host holding a signing value; its real self-update
# installs $ov_new, a test release of the sources, which opens the vault with the machine key without any other command,
# keeps the signing value (the channel sends), shows renew_keys, renews the keys with the passphrase, and opens the
# vault with the new machine key after a restart of the host service. It then uninstalls qhost with --purge, so the
# rest of the section finds the host without qhost and without a vault.
# Needs no other section, but a host without qhost: it runs alone or after uninstall, the last section of the full
# run, whose leftover drop-in of the deploy unit it removes.
# Sourced by run.sh; defines only functions and constants.

# or_base is the local source of the section, or_state the engine state of its stack, or_page the manpage that
# the self-update of $old_release leaves as it was, and or_saved a copy of it on the host.
or_base=/srv/qd-old
or_state=/var/lib/qhost-deploy/sources/srv-qd-old/deploy/state.json
or_page=/usr/local/share/man/man1/qhost-deploy-service-setup.1
or_saved=/root/qhost-deploy-service-setup.1.old
# or_fail is the version of the test release of the sources with the failing transition, newer than $mid_release;
# or_new is the version of the test release of the sources, newer than $or_fail.
or_fail=v0.8.9
or_new=v0.9.0
# or_transitions is the folder of the log of the transitions on the host.
or_transitions=/var/lib/qhost-host/transitions
# ov_new is the version of the test release of the sources that scenario_old_vault installs, newer than $vault_release
# and than every release the later steps publish as the newest stable one.
ov_new=v0.13.0
# ov_passphrase is the invented passphrase of the vault of scenario_old_vault; ov_key the machine key of the vault.
ov_passphrase='e2e-not-a-real-passphrase'
ov_key=/var/lib/qhost-host/vault/machine-key

# old_release_build builds the release $1 from its tag in the code repository, signed and trusted like the test
# releases of release_build, with the modules of its own go.mod.
old_release_build() {
	dir=$work/oldrelease/$1
	src=$dir/src
	rm -rf "$dir"
	mkdir -p "$src"
	git -C "$root" archive "$1" | tar -x -C "$src" || fail "cannot unpack the tag $1"
	release_trust "$src" "$dir"
	sed "s|\"targets\": .*|\"targets\": [\"linux/$(host_arch)\"],|" \
		"$src/release.json" >"$dir/release.json"
	release_make "$src" "$dir/release.json" "$dir/overlay.json" "$1"
}

# ov_state succeeds when the vault status of the host service shows the state $1.
ov_state() {
	qd_stdout --output json vault status | jq -e --arg s "$1" '.state == $s' >/dev/null
}

# ov_renew_keys prints the value of renew_keys in the vault status.
ov_renew_keys() {
	qd_stdout --output json vault status | jq -r '.renew_keys'
}

# ov_send makes the channel ovhost send a test message and waits until the receiver recorded one more; the signing
# value is not printed.
ov_send() {
	tests=$(or_test_count)
	out=$(qd notify test ovhost) || fail "the channel ovhost cannot send: $out"
	wait_for "the test message through the channel ovhost $1" 30 or_test_more "$tests"
}

# ov_tty runs sudo qhost --output json $@ --stdin as the administrator with the passphrase of the vault on standard
# input and prints its standard output; script gives the call the controlling terminal that --stdin demands besides it.
# Its standard error goes to that of the section, the answer with the recovery key only to the caller.
ov_tty() {
	printf '%s\n' "$ov_passphrase" | docker exec -i -u "$admin" "$host" sh -ec 'umask 077 && cat >/tmp/qhost-e2e-ov' ||
		fail 'cannot hand over the passphrase'
	ov_rc=0
	docker exec -u "$admin" "$host" sh -c "rm -f /tmp/qhost-e2e-ov-out
		script -qec 'sudo qhost --output json $* --stdin </tmp/qhost-e2e-ov >/tmp/qhost-e2e-ov-out' /dev/null" </dev/null >&2 || ov_rc=$?
	docker exec "$host" cat /tmp/qhost-e2e-ov-out 2>/dev/null || :
	docker exec "$host" rm -f /tmp/qhost-e2e-ov /tmp/qhost-e2e-ov-out
	return $ov_rc
}

# scenario_old_vault proves that a vault of $vault_release, which holds a channel of the host, opens after the real
# self-update without handwork, keeps the credential, and that the renewal of its keys works. It leaves the host without
# qhost, as it found it.
scenario_old_vault() {
	step "$vault_release is built from its tag and installed with its installer, and the test release $ov_new is built from the sources"
	if docker exec "$host" test -e /usr/local/bin/qhost; then
		fail 'qhost is installed; the section old-release needs a host without it, so run it alone or after uninstall'
	fi
	old_release_build "$vault_release"
	release_build "$ov_new"
	release_publish "$vault_release"
	# The newest stable release is the one of the installer, so the prerelease is named.
	as_admin "curl -fsSL -o /tmp/install.sh https://github.com/castrowithcee/qatlas-host/releases/download/$vault_release/install.sh &&
		sudo sh /tmp/install.sh $vault_release && rm -f /tmp/install.sh" || fail "the installer of $vault_release failed"
	docker exec "$host" qhost version 2>&1 | grep -q "$vault_release" || fail "the installed version is not $vault_release: $(docker exec "$host" qhost version 2>&1)"
	wait_for "the host service of $vault_release" 30 host_serving

	step "$vault_release sets up a vault in the normal mode and holds the signing value of a channel of the host"
	# The recovery key is in the answer on standard output; it is neither kept nor printed.
	out=$(ov_tty vault setup) ||
		fail "vault setup of $vault_release failed"
	printf '%s' "$out" | jq -e '.state == "open" and (.recovery_key | length) > 0' >/dev/null || fail 'vault setup of the old release shows no open state with a recovery key'
	docker exec "$host" test -s "$ov_key" || fail "vault setup of $vault_release stored no machine key"
	ov_state open || fail "the vault of $vault_release is not open: $(qd_stdout --output json vault status)"
	out=$(qd_in "$hook_url
$hook_signing_value
" notify add ovhost --type webhook --events failed) || fail "notify add of $vault_release failed: $out"
	out=$(qd_stdout --output json vault status) || fail 'vault status of the old release failed'
	printf '%s' "$out" | jq -e '.plain == 0' >/dev/null || fail "the old vault leaves credentials plain: $out"
	ov_send "of $vault_release"
	ov_sum=$(docker exec "$host" sha256sum "$ov_key") || fail 'cannot read the machine key'

	step "the self-update of $vault_release installs $ov_new; the vault opens with the machine key and keeps the signing value"
	release_publish "$ov_new"
	out=$(as_admin 'sudo qhost update --yes --confirm 2>&1') || fail "the update of $vault_release failed: $out"
	docker exec "$host" qhost version 2>&1 | grep -q "$ov_new" || fail "the installed version is not $ov_new: $(docker exec "$host" qhost version 2>&1)"
	wait_for 'the host service after the update' 60 host_serving
	wait_for 'the vault open after the update' 30 ov_state open
	[ "$(docker exec "$host" sha256sum "$ov_key")" = "$ov_sum" ] || fail 'the update changed the machine key'
	ov_send "after the update"
	[ "$(ov_renew_keys)" = true ] || fail "the status of the vault does not show renew_keys after the update: $(qd_stdout --output json vault status)"

	step 'sudo qhost vault renew-keys renews the keys; the vault opens with the new machine key after a restart'
	out=$(ov_tty vault renew-keys) ||
		fail 'vault renew-keys failed'
	printf '%s' "$out" | jq -e '(.recovery_key | length) > 0' >/dev/null || fail 'vault renew-keys shows no recovery key'
	[ "$(ov_renew_keys)" = false ] || fail "the status of the vault still shows renew_keys: $(qd_stdout --output json vault status)"
	[ "$(docker exec "$host" sha256sum "$ov_key")" != "$ov_sum" ] || fail 'vault renew-keys did not renew the machine key'
	ov_state open || fail "the vault is not open after the renewal: $(qd_stdout --output json vault status)"
	docker exec "$host" systemctl restart qhost || fail 'cannot restart the host service'
	wait_for 'the host service after its restart' 60 host_serving
	wait_for 'the vault open with the new machine key' 30 ov_state open
	[ "$(ov_renew_keys)" = false ] || fail 'renew_keys is back after the restart'
	ov_send 'after the restart'
	log "scenario: the vault of $vault_release opened after the update, kept its signing value, renewed its keys and opened with the new machine key"

	step 'qhost is uninstalled with --purge and the test releases are removed, so that the rest of the section finds the host as before'
	# The program is copied away first, because uninstall deletes it, as in the section uninstall.
	docker exec "$host" cp /usr/local/bin/qhost /root/qhost.vault.copy || fail 'cannot copy the program'
	out=$(as_admin 'sudo qhost uninstall --yes --confirm 2>&1') || fail "uninstall failed: $out"
	out=$(as_admin 'sudo /root/qhost.vault.copy uninstall --purge --yes --confirm 2>&1') || fail "uninstall --purge failed: $out"
	docker exec "$host" rm -f /root/qhost.vault.copy
	for p in /usr/local/bin/qhost /var/lib/qhost-host /etc/systemd/system/qhost.service.d/20-vault-machine-key.conf; do
		if docker exec "$host" test -e "$p"; then fail "uninstall --purge left $p: $out"; fi
	done
	docker exec "$host" systemctl daemon-reload || fail 'cannot reload systemd'
	# The newest stable release of the releases fake is the one of the installer in scenario_old_update.
	docker exec "$prefix-releases" rm -rf "/srv/releases/$vault_release" "/srv/releases/$ov_new" || fail 'cannot remove the test releases'
}

# or_failing_build builds the test release $or_fail of the sources, the way release_build does after it built
# $or_new, with a register of 'update migrate' whose last transition always fails.
or_failing_build() {
	dir=$work/releasebuild
	cat >"$dir/transitions-failing.go" <<'EOF'
package cli

import (
	"context"
	"errors"
)

var transitions = []transition{deployRootTransition, orphanIDsTransition, {
	name:  "e2e-failure",
	done:  func(context.Context, string) (bool, error) { return false, nil },
	apply: func(context.Context, string) error { return errors.New("invented failure of the e2e scenario") },
}}
EOF
	printf '{"Replace":{"%s":"%s","%s":"%s"}}' "$root/internal/release/release.go" "$dir/release.go" \
		"$root/internal/cli/selfmigrate_transitions.go" "$dir/transitions-failing.go" >"$dir/overlay-failing.json"
	release_make "$root" "$dir/release.json" "$dir/overlay-failing.json" "$or_fail"
}

# or_snapshot prints the tmpfiles rules and owner, group and mode of /etc/qhost-deploy and of the stack folder
# outside its data folder and .git, which a run that was taken back leaves as they were.
or_snapshot() {
	docker exec "$host" sh -c 'cat /etc/tmpfiles.d/qhost-deploy.conf /etc/tmpfiles.d/qhost-hook.conf &&
		find /etc/qhost-deploy "$1" -path "$1/.git" -prune -o -path "$1/old-demo/data" -prune -o -printf "%p %u %g %m\n" | sort' sh "$or_base"
}

# or_git_safe succeeds when source list shows no finding git-unsafe for the local source.
or_git_safe() {
	! git_unsafe_shown "$or_base"
}

# or_journal prints the log of the deploy service since the second $1 of the host clock.
or_journal() {
	docker exec "$host" journalctl -u qhost-deploy --no-pager -o cat --since "@$1"
}

# or_owner prints owner, group and mode of the path $1 on the host.
or_owner() {
	docker exec "$host" stat -c %U:%G:%a "$1"
}

# or_orphans prints the entries of /etc/qhost-deploy and of the stack folder outside its data folder that belong to
# the user or the group of the removed account, with the numbers $or_uid and $or_gid.
or_orphans() {
	docker exec "$host" find /etc/qhost-deploy "$or_base/old-demo" -path "$or_base/old-demo/data" -prune -o \
		\( -uid "$or_uid" -o -gid "$or_gid" \) -print
}

# or_moved checks what the move of the deploy service to root leaves, after the update and after a restart of the
# host: the service as root, the tmpfiles rule, the channel and the marker folder, no account or group qhost-deploy,
# the state of root and the run history with the run $or_run.
or_moved() {
	[ "$(docker exec "$host" stat -c %U "/proc/$(service_pid)")" = root ] ||
		fail "the deploy service does not run as root: $(docker exec "$host" stat -c %U "/proc/$(service_pid)")"
	[ "$(docker exec "$host" cat /etc/tmpfiles.d/qhost-deploy.conf)" = 'd /run/qhost-deploy 2750 root qhost -' ] ||
		fail "the tmpfiles rule of the channel does not name root: $(docker exec "$host" cat /etc/tmpfiles.d/qhost-deploy.conf)"
	[ "$(or_owner /run/qhost-deploy)" = root:qhost:2750 ] || fail "/run/qhost-deploy is $(or_owner /run/qhost-deploy), want root:qhost:2750"
	[ "$(or_owner /run/qhost-hook/system)" = qhost-hook:qhost-hook:770 ] ||
		fail "/run/qhost-hook/system is $(or_owner /run/qhost-hook/system), want qhost-hook:qhost-hook:770"
	if docker exec "$host" id qhost-deploy >/dev/null 2>&1; then fail 'the user qhost-deploy exists'; fi
	if docker exec "$host" getent group qhost-deploy >/dev/null; then fail 'the group qhost-deploy exists'; fi
	[ -z "$(docker exec "$host" find /var/lib/qhost-deploy -not -user root -o -not -group root)" ] ||
		fail 'the state of the deploy service does not all belong to root'
	out=$(qd stack runs old-demo) || fail "qhost stack runs fails: $out"
	printf '%s' "$out" | grep -q "$or_run" || fail "the run history of old-demo lost the run $or_run: $out"
	[ "$(stack_run_count old-demo)" -ge "$or_runs" ] || fail "the run history of old-demo is shorter than before the update: $out"
	out=$(as_admin 'qhost --output json status 2>&1') || fail "qhost status without sudo fails: $out"
	printf '%s' "$out" | grep -q '"deploy_service": *"running"' || fail "qhost status does not show the deploy service running: $out"
	if printf '%s' "$out" | grep -q 'format number'; then fail "qhost status refuses a format number: $out"; fi
}

# or_events checks the drop folders for events that the update of an older release makes without any other command:
# the root folder everybody may enter and the folder of the system instance, which only the group of the host service
# and root reach.
or_events() {
	[ "$(or_owner /var/spool/qhost-events)" = root:qhost:751 ] ||
		fail "/var/spool/qhost-events is $(or_owner /var/spool/qhost-events 2>&1), want root:qhost:751"
	[ "$(or_owner /var/spool/qhost-events/system)" = root:qhost:2770 ] ||
		fail "/var/spool/qhost-events/system is $(or_owner /var/spool/qhost-events/system 2>&1), want root:qhost:2770"
	docker exec "$host" grep -q '^d /var/spool/qhost-events/system 2770 root qhost -$' /etc/tmpfiles.d/qhost-events.conf ||
		fail "the tmpfiles rule of the drop folders is missing: $(docker exec "$host" cat /etc/tmpfiles.d/qhost-events.conf 2>&1)"
}

# scenario_old_update installs $old_release, sets up its deploy service as the user qhost-deploy with a run history,
# puts the engine state into format 1 and the numbers of qhost-deploy onto /etc/qhost-deploy and the stack folder,
# updates with the self-update of $old_release to $mid_release, with that of $mid_release to the test release $or_fail
# of the sources, whose run is taken back, and with that of $or_fail to the test release $or_new, and checks the host
# after each update without any other command.
scenario_old_update() {
	step "the releases $old_release and $mid_release are built from their tags and the test releases $or_new and $or_fail from the sources"
	if docker exec "$host" test -e /usr/local/bin/qhost; then
		fail 'qhost is installed; the section old-release needs a host without it, so run it alone or after uninstall'
	fi
	old_release_build "$old_release"
	old_release_build "$mid_release"
	release_build "$or_new"
	or_failing_build
	# The drop-in of the scenario that uninstall leaves names flags $old_release may not know.
	docker exec "$host" sh -ec 'rm -rf /etc/systemd/system/qhost-deploy.service.d && systemctl daemon-reload' ||
		fail 'cannot remove the drop-in of the deploy unit'

	step "$old_release is installed with its installer and sets up its deploy service as the user qhost-deploy, with the webhook receiver"
	release_publish "$old_release"
	as_admin 'curl -fsSL -o /tmp/install.sh https://github.com/castrowithcee/qatlas-host/releases/latest/download/install.sh &&
		sudo sh /tmp/install.sh && rm -f /tmp/install.sh' || fail "the installer of $old_release failed"
	docker exec "$host" qhost version 2>&1 | grep -q "$old_release" || fail "the installed version is not $old_release: $(docker exec "$host" qhost version 2>&1)"
	out=$(as_admin 'sudo qhost deploy-service setup --confirm --yes 2>&1') || fail "the setup of $old_release failed: $out"
	# As in setup_service, the backups use the local helper image.
	docker exec "$host" sh -ec '
		mkdir -p /etc/systemd/system/qhost-deploy.service.d
		printf "[Service]\nExecStart=\nExecStart=/usr/local/bin/qhost deploy-service run --backup-image '"$backup_image"'\n" >/etc/systemd/system/qhost-deploy.service.d/e2e.conf
		systemctl daemon-reload
		systemctl restart qhost-deploy' || fail 'cannot write the drop-in'
	wait_service
	out=$(as_admin 'sudo qhost hook-service setup --confirm --yes 2>&1') || fail "the receiver setup of $old_release failed: $out"
	wait_service
	[ "$(docker exec "$host" stat -c %U "/proc/$(service_pid)")" = qhost-deploy ] ||
		fail "the deploy service of $old_release does not run as qhost-deploy: $(docker exec "$host" stat -c %U "/proc/$(service_pid)")"
	[ "$(or_owner /run/qhost-deploy)" = qhost-deploy:qhost:2750 ] || fail "/run/qhost-deploy is $(or_owner /run/qhost-deploy), want qhost-deploy:qhost:2750"
	[ "$(or_owner /run/qhost-hook/system)" = qhost-hook:qhost-deploy:770 ] ||
		fail "/run/qhost-hook/system is $(or_owner /run/qhost-hook/system), want qhost-hook:qhost-deploy:770"
	docker exec "$host" grep -q ' qhost-deploy qhost -$' /etc/tmpfiles.d/qhost-deploy.conf ||
		fail "the tmpfiles rule of $old_release does not name qhost-deploy: $(docker exec "$host" cat /etc/tmpfiles.d/qhost-deploy.conf)"

	step "the deploy service of $old_release deploys old-demo of a local source, which gives a run history"
	docker exec "$host" sh -ec "rm -rf '$or_base' && mkdir -p '$or_base/old-demo'" || fail "cannot create $or_base"
	cat <<EOF | docker exec -i "$host" sh -ec "umask 022 && cat >'$or_base/old-demo/compose.yaml'"
name: old-demo

services:
  app:
    image: registry.$domain/demo/app:1.0.0
    restart: unless-stopped
    environment:
      DEMO_NAME: old-demo
      DEMO_VERSION: 1.0.0
      DEMO_HEALTH: ok
EOF
	# The data folder and secrets.env of the later steps stay out of the repository.
	printf 'data/\nsecrets.env\n' | docker exec -i "$host" sh -ec "umask 022 && cat >'$or_base/old-demo/.gitignore'"
	docker exec "$host" sh -ec "umask 022 && cd '$or_base' && git init -q -b main && git add -A &&
		git -c user.name='E2E Root' -c user.email=root.qhoste2e.test commit -q -m 'Add the old-demo stack'" ||
		fail "cannot create the repository $or_base"
	out=$(qd --output json source add "$or_base" --yes) || fail "source add of $old_release failed: $out"
	i=0
	until stack_settled old-demo succeeded; do
		i=$((i + 1))
		[ "$(stack_field old-demo last_run)" != failed ] || fail "the run of old-demo failed: $(qd stack log "$(newest_run old-demo)")"
		[ "$i" -lt 180 ] || fail "timeout waiting for the run of old-demo: $(qd --output json status | tr ',' '\n' | grep old-demo)"
		sleep 1
	done
	or_run=$(newest_run old-demo) or_runs=$(stack_run_count old-demo)
	[ -n "$or_run" ] && [ "$or_runs" -ge 1 ] || fail "old-demo has no recorded run: $(qd stack runs old-demo)"

	step 'the engine state is put into format 1, which the releases before format 2 wrote'
	docker exec "$host" systemctl stop qhost-deploy || fail 'cannot stop the deploy service'
	# Format 2 only added optional fields; without them the state is one as format 1 left it. The file is written
	# in place, so it keeps its owner and mode.
	state=$(docker exec "$host" cat "$or_state") || fail "cannot read $or_state"
	state=$(printf '%s' "$state" | jq '.schema = 1 | walk(if type == "object" then del(.failed_versions, .images) else . end)') ||
		fail "cannot change $or_state"
	printf '%s' "$state" | jq -e --arg run "$or_run" '.schema == 1 and ([.runs[].id] | index($run)) != null' >/dev/null ||
		fail "the state in format 1 lacks the run $or_run: $state"
	printf '%s\n' "$state" | docker exec -i "$host" sh -c 'cat >"$1"' sh "$or_state" || fail "cannot write $or_state"
	# $old_release keeps running with a state it cannot read; its polls fail until the update.
	docker exec "$host" systemctl start qhost-deploy || fail 'cannot start the deploy service'
	wait_for "the deploy service of $old_release" 20 docker exec "$host" sh -c 'systemctl is-active -q qhost-deploy && ls /run/qhost-deploy | grep -q sock'
	docker exec "$host" cp "$or_page" "$or_saved" || fail "cannot keep $or_page"
	log "scenario: $old_release runs the deploy service as qhost-deploy; old-demo has $or_runs runs, the newest is $or_run; state in format 1"

	step "$old_release gets a webhook channel for the event failed, which the update must extend"
	out=$(qd_in "$hook_url
$hook_signing_value
" notify add oldhook --type webhook --events failed) || fail "notify add of $old_release failed: $out"
	qd notify list | grep -q '^oldhook ' || fail "notify list of $old_release does not show the channel: $(qd notify list)"

	step "$old_release gets a webhook channel for the event update-available, which the update must extend"
	out=$(qd_in "$hook_url
$hook_signing_value
" notify add oldupdates --type webhook --events update-available) || fail "notify add oldupdates of $old_release failed: $out"
	qd notify list | grep -q '^oldupdates ' || fail "notify list of $old_release does not show oldupdates: $(qd notify list)"

	step "$old_release gets a webhook channel without events, which the update must give the events of the host, the backup and security events too"
	out=$(qd_in "$hook_url
$hook_signing_value
" notify add oldall --type webhook) || fail "notify add oldall of $old_release failed: $out"
	qd notify list | grep -q '^oldall ' || fail "notify list of $old_release does not show oldall: $(qd notify list)"

	step "$old_release gets a host window at 05:30, which no update may move; it is set while /etc/qhost-deploy still belongs to root"
	as_admin 'sudo qhost window set --days daily --zone UTC --start 05:30 --duration 5m' >/dev/null 2>&1 ||
		fail "window set of $old_release failed: $(as_admin 'sudo qhost window set --days daily --zone UTC --start 05:30 --duration 5m 2>&1' || true)"
	or_window=$(docker exec "$host" cat /etc/qhost-deploy/window.json) || fail 'cannot read the host window file'
	or_opening=$(window_field next_opening)
	[ "$(window_field start)" = 05:30 ] && [ -n "$or_opening" ] || fail "window show of $old_release does not show 05:30: $(qd --output json window show)"

	step 'the numbers of qhost-deploy are put onto /etc/qhost-deploy, secrets.env and a file in the data folder'
	or_uid=$(docker exec "$host" id -u qhost-deploy) or_gid=$(docker exec "$host" id -g qhost-deploy)
	[ -n "$or_uid" ] && [ -n "$or_gid" ] || fail 'cannot read the numbers of qhost-deploy'
	# A setup before v0.4.0 left /etc/qhost-deploy to the service user; a source add of $old_release gave the stack
	# folder a group, and secrets.env belonged to the account. The file in the data folder is the one of a container
	# with the same number, which no update may touch.
	docker exec "$host" sh -ec "
		chown $or_uid:$or_gid /etc/qhost-deploy
		cd '$or_base/old-demo'
		mkdir -p data
		printf 'DEMO_SECRET=%s\n' not-a-real-secret-e2e >secrets.env
		chown $or_uid:$or_gid secrets.env
		chmod 640 secrets.env
		echo kept >data/kept.txt
		chown -h $or_uid:$or_gid data data/kept.txt" || fail 'cannot set the numbers of qhost-deploy'
	[ "$(or_owner /etc/qhost-deploy)" = qhost-deploy:qhost-deploy:755 ] ||
		fail "/etc/qhost-deploy is $(or_owner /etc/qhost-deploy), want qhost-deploy:qhost-deploy:755"
	[ -n "$(or_orphans)" ] || fail 'nothing carries the numbers of qhost-deploy'

	step "sudo qhost update of $old_release installs $mid_release, which moves the deploy service to root without any other command"
	release_publish "$mid_release"
	since=$(docker exec "$host" date +%s)
	out=$(as_admin 'sudo qhost update --yes --confirm 2>&1') || fail "the update of $old_release failed: $out"
	wait_for 'the updated services' 60 service_serving
	docker exec "$host" qhost version 2>&1 | grep -q "$mid_release" || fail "the installed version is not $mid_release: $(docker exec "$host" qhost version 2>&1)"
	wait_for 'the webhook receiver after the update' 30 hook_listening
	if printf '%s' "$out" | grep -q -e 'was not renewed' -e 'were not all renewed'; then fail "the renewal by the new program failed: $out"; fi
	or_moved
	or_journal "$since" | grep -q 'transition deploy-service-as-root: applied' ||
		fail "the journal does not show the transition: $(or_journal "$since")"
	or_journal "$since" | grep -q 'deploy service to root: userdel qhost-deploy' ||
		fail "the journal does not show the steps of the transition: $(or_journal "$since")"
	log "scenario: updated from $old_release to $mid_release; start step: $(or_journal "$since" | grep -e '^transition ' -e '^manpages: ' | tr '\n' ';')"

	step 'the manpage of the setup is the one of the program, which the self-update left as it was'
	# Only the .TH line carries the date the page was made.
	pages=$(docker exec "$host" sh -c '
		d=$(mktemp -d) && qhost manpage --dir "$d" >/dev/null || exit 1
		grep -v "^\.TH " "$d/qhost-deploy-service-setup.1" >"$d/want"
		for f in "$1" "$2"; do
			if grep -v "^\.TH " "$f" | cmp -s - "$d/want"; then echo same; else echo differs; fi
		done
		rm -rf "$d"' sh "$or_saved" "$or_page" | tr '\n' ' ')
	[ "$pages" = 'differs same ' ] ||
		fail "want the page of $old_release to differ from the one of the program and the installed one to equal it, got: $pages"
	docker exec "$host" rm -f "$or_saved"

	step "the .git that $old_release made group-writable is root-only after the update without any other command, and a run succeeds"
	or_journal "$since" | grep -q 'transition stack-git-root-only: applied' ||
		fail "the journal does not show the transition stack-git-root-only: $(or_journal "$since")"
	or_journal "$since" | grep -qF "stack-git-root-only: made .git of \"$or_base\" root-only" ||
		fail "the journal does not name $or_base for the transition stack-git-root-only: $(or_journal "$since")"
	[ -z "$(docker exec "$host" find "$or_base/.git" \( ! -user root -o ! -group root -o -perm /022 \) -print)" ] ||
		fail ".git is not root-only after the update: $(docker exec "$host" find "$or_base/.git" \( ! -user root -o ! -group root -o -perm /022 \) -print | head -n 5)"
	[ -z "$(docker exec "$host" git -c safe.directory="$or_base" -C "$or_base" config --get core.sharedRepository || true)" ] ||
		fail 'the update left core.sharedRepository'
	wait_for 'old-demo without a run in progress' 60 stack_idle old-demo
	or_git_safe || fail "the folder $or_base shows the finding git-unsafe after the update: $(qd source list)"
	out=$(qd --output json stack deploy old-demo) || fail "a run after the update failed to start: $out"
	run=$(printf '%s\n' "$out" | sed -n 's/.*"run": *"\([^"]*\)".*/\1/p')
	[ -n "$run" ] || fail "deploy after the update reported no run: $out"
	wait_for "the run $run after the update" 240 run_finished old-demo "$run"
	qd stack log "$run" | grep -q ' result succeeded' || fail "the run after the update did not succeed: $(qd stack log "$run")"
	or_runs=$(stack_run_count old-demo)

	step "$mid_release is killed hard, and its socket and lock stay with the numbers of the removed account"
	# SIGKILL gives the service no chance to remove them; the stop only keeps systemd from restarting it meanwhile.
	# systemctl kill reports an error when the cgroup goes away before it reached every process, so the end of the main
	# process decides: code 2 is killed by a signal, a service that still runs has code 0.
	docker exec "$host" sh -ec 'systemctl kill --signal=SIGKILL qhost-deploy || true; systemctl stop qhost-deploy' ||
		fail "cannot stop the killed deploy service of $mid_release"
	out=$(docker exec "$host" systemctl show --property=ExecMainCode,ExecMainStatus qhost-deploy | sort | paste -sd ' ' -)
	[ "$out" = 'ExecMainCode=2 ExecMainStatus=9' ] || fail "the deploy service of $mid_release was not killed by SIGKILL: $out"
	docker exec "$host" chown "$or_uid:$or_gid" /run/qhost-deploy/control.sock /run/qhost-deploy/control.sock.lock ||
		fail "the killed service did not leave its socket and lock: $(docker exec "$host" ls -l /run/qhost-deploy 2>&1)"

	step "sudo qhost update of $mid_release installs $or_fail, whose failing transition takes the run back, and the deploy service does not start"
	before=$(or_snapshot) || fail "cannot read the state before the update to $or_fail"
	[ -n "$(or_orphans)" ] || fail 'nothing carries the numbers of qhost-deploy before the update'
	release_publish "$or_fail"
	since=$(docker exec "$host" date +%s)
	# $mid_release takes the failure of the transition step as a warning, restarts, and the start of the deploy service fails.
	out=$(as_admin 'sudo qhost update --yes --confirm 2>&1') && fail "the update to $or_fail succeeded: $out"
	for want in 'transition e2e-failure: failed: apply: invented failure of the e2e scenario' 'transition deploy-orphan-ids: taken back' \
		'the run was taken back' "Run 'sudo qhost doctor' for the cause and the next step." \
		'warning: the transitions of the new release did not all run: exit status 79' "systemctl restart qhost-deploy failed"; do
		printf '%s' "$out" | grep -qF "$want" || fail "the update to $or_fail does not report '$want': $out"
	done
	docker exec "$host" qhost version 2>&1 | grep -q "$or_fail" || fail "the installed version is not $or_fail: $(docker exec "$host" qhost version 2>&1)"
	[ "$(docker exec "$host" systemctl is-active qhost-deploy || true)" != active ] || fail 'the deploy service runs after the run was taken back'
	or_journal "$since" | grep -qF "the update to $or_fail took its transitions back, so the deploy service does not start" ||
		fail "the journal does not show the refused start: $(or_journal "$since")"
	or_journal "$since" | grep -qF "Run 'sudo qhost doctor' for the cause and the next step" ||
		fail "the refused start does not name the doctor: $(or_journal "$since")"
	if or_journal "$since" | grep -q '^transition '; then fail "the refused start ran transitions: $(or_journal "$since")"; fi
	[ "$(or_snapshot)" = "$before" ] || fail "the run that was taken back left changes: $(or_snapshot)"
	docker exec "$host" test -e "$or_transitions/taken-back-$or_fail" || fail "the mark taken-back-$or_fail is missing"
	if docker exec "$host" test -e "$or_transitions/log.json"; then fail 'the run that was taken back left a log of the transitions'; fi
	log "scenario: updated from $mid_release to $or_fail, taken back; start step: $(or_journal "$since" | grep '^qhost: ' | sort -u | tr '\n' ';')"
	# The unit keeps restarting the refused start until its start limit; an administrator stops it and clears that.
	docker exec "$host" sh -ec 'systemctl stop qhost-deploy && systemctl reset-failed qhost-deploy' ||
		fail 'cannot stop and reset the refused deploy service'

	step "sudo qhost update of $or_fail installs $or_new, which gives the numbers of the removed account to root"
	# An open order of v0.12.0-rc.1: its service file has the old text with PrivateNetwork=yes, its timer a deadline far
	# ahead. The timer is only a file and is not started, so nothing takes anything back.
	ro_id=20300101T000000.000000Z-0a1b2c ro_unit=/etc/systemd/system/qhost-revert-$ro_id
	docker exec "$host" sh -ec "printf '%s\n' '[Unit]' 'Description=qhost: take back change $ro_id after its deadline' '' '[Service]' 'Type=oneshot' \
		'ExecStart=/usr/local/bin/qhost root-helper revert $ro_id' 'TimeoutStartSec=15min' \
		'CapabilityBoundingSet=CAP_AUDIT_WRITE CAP_CHOWN CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_FSETID CAP_KILL CAP_SETPCAP' \
		'PrivateNetwork=yes' >$ro_unit.service
		printf '%s\n' '[Unit]' 'Description=qhost: deadline of change $ro_id' '' '[Timer]' 'OnCalendar=2030-01-01 00:00:00 UTC' 'Persistent=true' \
		'AccuracySec=1s' '' '[Install]' 'WantedBy=timers.target' >$ro_unit.timer" || fail 'cannot write the old order'
	ro_timer=$(docker exec "$host" cat "$ro_unit.timer")
	# The regular backup of v0.12.0-rc.1 to a folder: its weekly check takes the last snapshot of any host. The timers
	# are missing, so nothing starts it, except that of the check, whose absence would be another transition.
	ro_check=/etc/systemd/system/qhost-backup-check.service
	docker exec "$host" sh -ec "printf '%s\n' '{\"format\":1,\"targets\":{\"old\":{\"kind\":\"local\",\"path\":\"/srv/e2e-old-backup\"}}}' >/etc/qhost/backup.json
		printf '%s\n' '{\"format\":1,\"target\":\"old\",\"keep\":{\"daily\":7,\"weekly\":4,\"monthly\":12}}' >/etc/qhost/backup-regular.json
		printf '%s\n' '[Service]' 'Type=oneshot' 'ExecStart=/bin/true runtime.db' 'ExecStart=/bin/true' >/etc/systemd/system/qhost-backup.service
		printf '%s\n' '[Service]' 'Type=oneshot' 'ExecStart=/bin/true snapshots --tag qhost --latest 1' >$ro_check" || fail 'cannot write the old regular backup'
	release_publish "$or_new"
	since=$(docker exec "$host" date +%s)
	out=$(as_admin 'sudo qhost update --yes --confirm 2>&1') || fail "the update of $or_fail failed: $out; journal: $(or_journal "$since")"
	wait_for 'the updated services' 60 service_serving
	docker exec "$host" qhost version 2>&1 | grep -q "$or_new" || fail "the installed version is not $or_new: $(docker exec "$host" qhost version 2>&1)"
	[ "$(docker exec "$host" stat -c %u /run/qhost-deploy/control.sock.lock)" = 0 ] ||
		fail "the lock of the channel is not the one of the service: $(docker exec "$host" ls -ln /run/qhost-deploy 2>&1)"
	wait_for 'the webhook receiver after the update' 30 hook_listening
	if printf '%s' "$out" | grep -q -e 'was not renewed' -e 'were not all renewed'; then fail "the renewal by the new program failed: $out"; fi
	# or_moved sets out, so the check of the update output comes first.
	printf '%s\n%s\n' "$out" "$(or_journal "$since")" | grep -q 'transition deploy-orphan-ids: applied' ||
		fail "neither the update nor the journal shows the transition deploy-orphan-ids: $out $(or_journal "$since")"
	printf '%s\n%s\n' "$out" "$(or_journal "$since")" | grep -q 'transition revert-order-units: applied' ||
		fail "neither the update nor the journal shows the transition revert-order-units: $out $(or_journal "$since")"
	ro_have=$(docker exec "$host" cat "$ro_unit.service")
	printf '%s' "$ro_have" | grep -q '^RestrictAddressFamilies=AF_UNIX AF_NETLINK$' && ! printf '%s' "$ro_have" | grep -q 'PrivateNetwork' ||
		fail "the service of the open order does not have the new text: $ro_have"
	[ "$(docker exec "$host" cat "$ro_unit.timer")" = "$ro_timer" ] || fail 'the update changed the timer of the open order'
	printf '%s\n%s\n' "$out" "$(or_journal "$since")" | grep -q 'transition backup-own-host: applied' ||
		fail "neither the update nor the journal shows the transition backup-own-host: $out $(or_journal "$since")"
	docker exec "$host" grep -qF -- '--host "$$h" --latest 1' "$ro_check" || fail "the weekly check does not keep to this host: $(docker exec "$host" cat "$ro_check")"
	[ "$(docker exec "$host" grep -c '^ExecStart=' /etc/systemd/system/qhost-backup.service)" = 1 ] || fail 'the renewed backup reads the credentials of its target in more than one command'
	docker exec "$host" grep -qE '^ExecStartPre=-\+.* backup describe$' /etc/systemd/system/qhost-backup.service ||
		fail "the renewed backup has no step that describes the host: $(docker exec "$host" cat /etc/systemd/system/qhost-backup.service)"
	docker exec "$host" sh -ec "rm -f $ro_unit.service $ro_unit.timer $ro_check /etc/systemd/system/qhost-backup.service /etc/qhost/backup.json /etc/qhost/backup-regular.json
		systemctl daemon-reload" || fail 'cannot remove the old order and the old regular backup'
	or_moved
	or_events
	[ "$(or_owner /etc/qhost-deploy)" = root:root:755 ] || fail "/etc/qhost-deploy is $(or_owner /etc/qhost-deploy), want root:root:755"
	[ -z "$(or_orphans)" ] || fail "entries still carry the numbers of qhost-deploy: $(or_orphans)"
	[ "$(or_owner "$or_base/old-demo/secrets.env")" = root:root:640 ] ||
		fail "secrets.env is $(or_owner "$or_base/old-demo/secrets.env"), want root:root:640"
	[ "$(docker exec "$host" stat -c %u:%g "$or_base/old-demo/data/kept.txt")" = "$or_uid:$or_gid" ] ||
		fail "the file in the data folder changed its owner: $(docker exec "$host" stat -c %u:%g "$or_base/old-demo/data/kept.txt")"
	[ "$(docker exec "$host" cat "$or_base/old-demo/data/kept.txt")" = kept ] || fail 'the file in the data folder changed'
	out=$(as_admin 'qhost --output json status 2>&1') || fail "qhost status without sudo fails: $out"
	if printf '%s' "$out" | grep -q pending_transition; then fail "qhost status shows a pending transition: $out"; fi
	# The schedule of the new release is derived from the host window, which stays as the old release wrote it.
	[ "$(docker exec "$host" cat /etc/qhost-deploy/window.json)" = "$or_window" ] ||
		fail "the host window file changed in the updates: $(docker exec "$host" cat /etc/qhost-deploy/window.json)"
	if docker exec "$host" test -e /etc/qhost/schedule.json; then fail 'the update wrote a schedule file'; fi
	out=$(as_admin 'sudo qhost --output json schedule show 2>&1') || fail "schedule show fails after the update: $out"
	printf '%s' "$out" | jq -e '(map(select(.place == "deployment")) | .[0] | .start == "05:30" and .duration == "5m" and .zone == "UTC") and
		(map(select(.place == "backup")) | .[0] | .start == "03:30") and (map(select(.place == "host-updates")) | .[0] | .start == "07:30")' >/dev/null ||
		fail "the schedule is not derived from the host window 05:30: $out"
	[ "$(window_field start)" = 05:30 ] && [ "$(window_field next_opening | sed 's/^[^T]*T//')" = "${or_opening#*T}" ] ||
		fail "the deploy service reads another window than before ($or_opening): $(qd --output json window show)"
	as_admin 'sudo qhost window set --days daily --zone UTC --start 03:00 --duration 5m' >/dev/null 2>&1 ||
		fail "window set fails after the update: $(as_admin 'sudo qhost window set --days daily --zone UTC --start 03:00 --duration 5m 2>&1' || true)"
	# old-demo has no backup section but a data folder, so the default backup of the new release saves it.
	backup_origin_is old-demo default true || fail "stack check does not report the default backup of old-demo: $(qd --output json stack check old-demo)"
	log "scenario: updated from $or_fail to $or_new; start step: $(or_journal "$since" | grep -e '^transition ' -e '^deploy-orphan-ids: ' | tr '\n' ';')"
	# $or_new is built from the sources and knows the test gap between two runs, which $old_release did not.
	docker exec "$host" sh -ec '
		printf "[Service]\nExecStart=\nExecStart=/usr/local/bin/qhost deploy-service run --backup-image '"$backup_image"' --run-gap 2s,20s\n" >/etc/systemd/system/qhost-deploy.service.d/e2e.conf
		systemctl daemon-reload
		systemctl restart qhost-deploy' || fail 'cannot write the drop-in of the new release'
	wait_service

	step 'after the updates stack backup saves old-demo as before, and the host has no list of backup targets'
	out=$(qd --output json stack backup create old-demo) || fail "backup create of old-demo failed after the updates: $out"
	or_backup=$(printf '%s\n' "$out" | sed -n 's/.*"backup": *"\([^"]*\)".*/\1/p')
	[ -n "$or_backup" ] || fail "backup create reported no id: $out"
	backup_ids old-demo | grep -qx "$or_backup" || fail "backup list does not show $or_backup: $(qd stack backup list old-demo)"
	if docker exec "$host" test -e /etc/qhost/backup.json; then fail 'the updates wrote the list of backup targets'; fi

	step 'the terminal interface starts and shows the stacks of the deploy service'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area deployment/stacks
	tui_wait old-demo 30
	if tui_has 'qhost-exit='; then fail "the interface ended: $(tui_screen)"; fi
	tui_tmux kill-server >/dev/null 2>&1 || true

	or_heavy_turn
	or_station_channels
	or_notify_extended
	or_notify_logs_off
	or_notify_host
	or_vault_none
	or_not_ready
	or_state_format
}

# or_heavy_turn checks that the update installed the unit of the heavy turn, equal to the one of the sources, which
# the service manager knows and which runs as the user qhost.
or_heavy_turn() {
	heavy_kind=host-update
	step 'the update installed the unit of the heavy turn, which runs as qhost'
	docker exec -i "$host" cmp -s - /usr/local/lib/systemd/system/qhost-heavy-turn@.service <"$root/packaging/qhost-heavy-turn@.service" ||
		fail 'the unit of the heavy turn is missing or differs from the sources'
	heavy_user=$(docker exec "$host" systemctl show -p User --value "qhost-heavy-turn@$heavy_kind.service")
	[ "$heavy_user" = qhost ] || fail "the unit of the heavy turn does not run as qhost: $heavy_user"
}

# or_station_channels checks that the update gave the deploy service its channels for the control stations: the folders
# of both roles and an open socket in each.
or_station_channels() {
	step 'the update gave the deploy service its channels for the control stations'
	for or_role in read:qhost-control propose:qhost-control-propose; do
		or_dir=/run/qhost-stations/${or_role%%:*}/system
		[ "$(docker exec "$host" stat -c '%U:%G %a' "$or_dir")" = "root:${or_role#*:} 2750" ] ||
			fail "$or_dir is $(docker exec "$host" stat -c '%U:%G %a' "$or_dir" 2>&1)"
		wait_for "the channel in $or_dir" 30 docker exec "$host" test -S "$or_dir/control.sock"
	done
}

# or_vault_none checks that the update set up no vault, although the channels of $old_release carry credentials (those
# of a deploy service, which the vault of the host service does not hold), and that a channel of the host then makes
# the status name credentials without a vault. The host service of the new release answers without a terminal; the
# setup itself asks for a passphrase at a terminal and is not part of the scenario.
or_vault_none() {
	step 'the update set up no vault; the channels taken over from the system instance make the status name credentials without one'
	wait_for 'the host service of the new release answers the vault status' 30 docker exec "$host" sh -c 'qhost vault status >/dev/null 2>&1'
	out=$(qd_stdout --output json vault status) || fail "vault status failed after the update: $out"
	printf '%s' "$out" | jq -e '.state == "none" and .plain > 0 and .notice == "credentials without a vault"' >/dev/null ||
		fail "the status does not name the taken-over credentials without a vault after the update: $out"
	if docker exec "$host" sh -c 'test -e /var/lib/qhost-host/vault/machine-key || test -e /var/lib/qhost/vault/document'; then
		fail 'the update set up a vault or stored a machine key'
	fi
	out=$(qd_in "$hook_url
$hook_signing_value
" notify add oldhost --type webhook) || fail "notify add oldhost failed after the update: $out"
	printf '%s' "$out" | grep -q 'sudo qhost vault setup' || fail "notify add without a terminal does not point to the vault setup: $out"
	out=$(qd_stdout --output json vault status) || fail "vault status failed with a channel of the host: $out"
	printf '%s' "$out" | jq -e '.state == "none" and .plain > 0 and .notice == "credentials without a vault"' >/dev/null ||
		fail "the status does not name credentials without a vault: $out"
	if printf '%s' "$out" | grep -qF "$hook_signing_value"; then fail 'the vault status shows a secret part'; fi
	out=$(qd notify remove oldhost --yes) || fail "notify remove oldhost failed: $out"
	log 'scenario: after the update from the old release no vault is set up, and the channels of the host show the status credentials without a vault'
}

# or_state_format checks that the state put into format 1 before the update was read, and that the changes since
# wrote it in the current format with the run of old-demo kept.
or_state_format() {
	step 'the engine state of the old release was taken over and is written in format 6'
	state=$(docker exec "$host" cat "$or_state") || fail "cannot read $or_state"
	printf '%s' "$state" | jq -e --arg run "$or_run" '.schema == 6 and ([.runs[].id] | index($run)) != null' >/dev/null ||
		fail "the state is not in format 6 with the run $or_run: $(printf '%s' "$state" | jq -c '{schema, runs: [.runs[].id]}')"
}

# or_notify_extended checks that the channel of $old_release, which chose failed, now also has not-ready and ready,
# and that the one that chose update-available has check-failed and patch-available while the first has neither. The one that has
# every event also has resource-limit-near, recurring-failure, stopped-outside and stacks-held, and the two that chose neither of them nor container-failed have not.
or_notify_extended() {
	step 'the channel added by the old release for failed has not-ready and ready after the update'
	line=$(qd_stdout notify list --engine system | grep '^oldhook ') || fail "the channel oldhook is gone after the update: $(qd_stdout notify list --engine system)"
	printf '%s' "$line" | grep -q 'failed' || fail "the channel oldhook lost failed: $line"
	printf '%s' "$line" | grep -q 'not-ready' || fail "the channel oldhook has no not-ready after the update: $line"
	printf '%s' "$line" | grep -Eq '(^|[ ,])ready($|[ ,])' || fail "the channel oldhook has no ready after the update: $line"
	if printf '%s' "$line" | grep -q 'check-failed'; then fail "the channel oldhook, which has no update-available, got check-failed: $line"; fi
	step 'the channel added by the old release for update-available has check-failed after the update'
	line=$(qd_stdout notify list --engine system | grep '^oldupdates ') || fail "the channel oldupdates is gone after the update: $(qd_stdout notify list --engine system)"
	printf '%s' "$line" | grep -q 'update-available' || fail "the channel oldupdates lost update-available: $line"
	printf '%s' "$line" | grep -q 'check-failed' || fail "the channel oldupdates has no check-failed after the update: $line"
	step 'the channel added by the old release for update-available has patch-available after the update, the one for failed alone has not'
	printf '%s' "$line" | grep -q 'patch-available' || fail "the channel oldupdates has no patch-available after the update: $line"
	line=$(qd_stdout notify list --engine system | grep '^oldhook ') || fail "the channel oldhook is gone after the update: $(qd_stdout notify list --engine system)"
	if printf '%s' "$line" | grep -q 'patch-available'; then fail "the channel oldhook, which has no update-available, got patch-available: $line"; fi
	step 'the channel added by the old release for every event has resource-limit-near, recurring-failure, stopped-outside and stacks-held after the update, the ones that chose neither container-failed nor every event have not'
	line=$(qd_stdout notify list --engine system | grep '^oldall ') || fail "the channel oldall is gone after the update: $(qd_stdout notify list --engine system)"
	for ev in resource-limit-near recurring-failure stopped-outside stacks-held; do
		printf '%s' "$line" | grep -q "$ev" || fail "the channel oldall has no $ev after the update: $line"
	done
	for name in oldhook oldupdates; do
		line=$(qd_stdout notify list --engine system | grep "^$name ") || fail "the channel $name is gone after the update: $(qd_stdout notify list --engine system)"
		if printf '%s' "$line" | grep -qE 'resource-limit-near|recurring-failure|stopped-outside|stacks-held'; then fail "the channel $name, which has no container-failed, got its added events: $line"; fi
	done
}

# or_notify_logs_off checks that the channels of $old_release have the log-lines setting off after the update: list
# shows send_logs=on only for a channel that has it on, and that it shows no quiet time. $old_release cannot add a
# channel with one (no release has had it), so the unit tests cover the load of such a file.
or_notify_logs_off() {
	step 'the channels added by the old release have the container log lines off after the update'
	out=$(qd_stdout notify list --engine system) || fail "notify list failed after the update: $out"
	printf '%s\n' "$out" | grep -q '^oldhook ' || fail "the channel oldhook is gone after the update: $out"
	if printf '%s\n' "$out" | grep -q 'send_logs'; then fail "a channel of $old_release has send_logs on after the update: $out"; fi
	# The quiet time per channel is gone from the program; no channel shows one, whatever an earlier file held.
	if printf '%s\n' "$out" | grep -qi 'digest'; then fail "a channel shows a digest wait after the update: $out"; fi
}

# or_test_count prints how many test messages the webhook receiver recorded; or_test_more succeeds when it recorded
# more than $1.
or_test_count() {
	docker exec "$prefix-hooks" cat /data/requests.jsonl 2>/dev/null | grep -cF '"X-Qhost-Event":"test"' || true
}
or_test_more() {
	[ "$(or_test_count)" -gt "$1" ]
}

# or_notify_host checks that the channels the old release made for the system instance are channels of the host after
# the update, with their credentials, and that the system instance follows them while its own stay as they were.
or_notify_host() {
	step 'the channels of the old release are channels of the host after the update'
	out=$(qd_stdout notify list) || fail "notify list of the host failed after the update: $out"
	for name in oldhook oldupdates; do
		printf '%s\n' "$out" | grep -q "^$name " || fail "the host has no channel $name after the update: $out"
	done
	printf '%s\n' "$out" | grep '^oldhook ' | grep -q 'failed' || fail "the channel oldhook of the host lost failed: $out"
	for ev in backup-failed backup-done backup-check-failed resource-limit-near recurring-failure stopped-outside stacks-held security-alert security-finding; do
		printf '%s\n' "$out" | grep '^oldall ' | grep -q -- "$ev" || fail "the channel oldall of the host, which had every event, has no $ev after the update: $out"
		if printf '%s\n' "$out" | grep '^oldhook ' | grep -q -- "$ev"; then fail "the channel oldhook of the host, which chose failed, got $ev: $out"; fi
	done
	for name in oldhook oldall; do
		printf '%s\n' "$out" | grep "^$name " | grep -qw weekly || fail "the channel $name of the host has no weekly security report after the update: $out"
	done
	# oldall has the address of oldhook; it goes now, so the later not-ready check sees one delivery.
	qd notify remove oldall --yes >/dev/null || fail 'notify remove oldall of the host failed'
	qd notify remove --engine system oldall --yes >/dev/null || fail 'notify remove oldall of the system instance failed'
	# The receiver keeps the requests of earlier sections, so the test message shows as one more.
	tests=$(or_test_count)
	out=$(qd notify test oldhook) || fail "the channel oldhook of the host cannot send with the credentials it took over: $out"
	wait_for 'the test message through the channel oldhook of the host' 30 or_test_more "$tests"

	step 'the system instance follows the channels of the host, and its own channels stay as they were'
	out=$(qd --output json notify follow --engine system) || fail "notify follow failed after the update: $out"
	printf '%s' "$out" | jq -e '.follow_host == true' >/dev/null || fail "the system instance does not follow the host after the update: $out"
	out=$(qd notify list --engine system) || fail "notify list of the instance failed after the update: $out"
	printf '%s\n' "$out" | grep -q '^oldhook ' || fail "the instance lost its channel oldhook: $out"
	printf '%s' "$out" | grep -q 'follows the channels of the host' || fail "the list of the instance does not say that it follows the host: $out"
}

# or_not_ready adds the stack old-slow to the local source, deploys it without a check and then gives it an HTTP
# check nothing answers (ready within 5 s). The update that follows starts the containers and ends not-ready: exit code 4, the
# commit deployed without a revert, the observation running and the webhook told not-ready. About 40 s in all.
or_not_ready() {
	step 'the stack old-slow of the local source is deployed with an observation time'
	docker exec "$host" sh -ec "umask 022 && mkdir -p '$or_base/old-slow' && cd '$or_base' &&
		printf 'services:\n  app:\n    image: registry.$domain/demo/app:\${DEMO_APP_VERSION}\n    restart: unless-stopped\n    environment:\n      DEMO_NAME: old-slow\n      DEMO_VERSION: \${DEMO_APP_VERSION}\n      DEMO_HEALTH: ok\n' >old-slow/compose.yaml &&
		printf 'DEMO_APP_VERSION=1.0.0\n' >old-slow/.env &&
		mkdir -p .qatlas/qhost && printf 'version: 1\nupdate:\n  major: direct\n  observe: 5\n' >.qatlas/qhost/old-slow.yaml &&
		git add -A && git -c user.name='E2E Root' -c user.email=root.qhoste2e.test commit -q -m 'Add the old-slow stack'" ||
		fail 'cannot add old-slow to the local source'
	restart_service
	wait_for 'the first run of old-slow' 120 stack_settled old-slow succeeded

	step 'the HTTP check of old-slow gets an address nothing answers at, waiting 5 s for readiness'
	settings_set old-slow 'version: 2
update:
  major: direct
  observe: 5
check:
  http:
    url: http://127.0.0.1:9/
    ready_within: 5s
'
	runs_before=$(stack_run_count old-slow)

	step 'an update of old-slow starts the containers and ends not-ready, with exit code 4 and without a rollback'
	rc=0
	out=$(qd --output json stack update old-slow --version 1.0.1) || rc=$?
	[ "$rc" = 4 ] || fail "the update of old-slow exited $rc, not 4: $out"
	run=$(printf '%s\n' "$out" | sed -n 's/.*"run": *"\([^"]*\)".*/\1/p' | head -n 1)
	[ -n "$run" ] || fail "the update of old-slow reported no run: $out"
	wait_for "the run $run" 60 run_finished old-slow "$run"
	run_log=$(qd stack log "$run")
	printf '%s' "$run_log" | grep -q ' result not-ready' || fail "the run did not end not-ready: $run_log"
	if printf '%s' "$run_log" | grep -q -e 'rolled-back' -e ' step rollback' -e ' step revert'; then fail "the not-ready run rolled back: $run_log"; fi
	qd stack runs old-slow | grep -m 1 "$run" | grep -q 'not-ready' || fail "stack runs does not show not-ready: $(qd stack runs old-slow)"
	[ "$(stack_run_count old-slow)" = "$((runs_before + 1))" ] || fail "the update made other runs than $run: $(qd stack runs old-slow)"
	head=$(docker exec "$host" git -c safe.directory="$or_base" -C "$or_base" rev-parse HEAD)
	[ "$(stack_field old-slow deployed)" = "$head" ] || fail "old-slow is not recorded as deployed at $head: $(stack_field old-slow deployed)"
	if docker exec "$host" git -c safe.directory="$or_base" -C "$or_base" log --format=%s | grep -q '^Revert'; then
		fail "a revert commit was made: $(docker exec "$host" git -c safe.directory="$or_base" -C "$or_base" log --format=%s)"
	fi
	[ "$(stack_images old-slow)" = "registry.$domain/demo/app:1.0.1" ] || fail "old-slow does not run 1.0.1: $(stack_images old-slow)"
	[ -n "$(stack_field old-slow observe)" ] || fail "the observation of old-slow does not run: $(qd --output json status | tr ',' '\n' | grep old-slow)"
	[ -z "$(stack_field old-slow failed_versions)" ] || fail "a version of old-slow is locked: $(stack_field old-slow failed_versions)"
	wait_for 'the webhook for the not-ready run of old-slow' 60 hook_seen /notify not-ready old-slow

	step 'the not-ready event of the system instance reached the receiver exactly once, through the channel of the host'
	# The channel oldhook of the instance and its copy at the host have the same address, so an instance that sent
	# itself as well would show twice. The host service picks up every 5 seconds; wait out two rounds.
	sleep 12
	[ "$(hook_count /notify not-ready old-slow)" = 1 ] ||
		fail "the receiver recorded not-ready of old-slow $(hook_count /notify not-ready old-slow) times, not once"
}

# scenario_old_reboot restarts the host container of scenario_old_update, whose /run is a tmpfs: systemd boots,
# the tmpfiles rules make the channel and the marker folder afresh, and the services start; the start step of the
# deploy service reports all three transitions as already recorded in its log.
scenario_old_reboot() {
	step 'after a restart of the host the services start again and the start step reports the transitions as already recorded'
	since=$(docker exec "$host" date +%s)
	docker restart -t 60 "$host" >/dev/null || fail 'cannot restart the host'
	wait_for 'the host to boot' 90 host_booted
	wait_for 'the services after the restart' 90 service_serving
	wait_for 'the webhook receiver after the restart' 30 hook_listening
	or_moved
	or_events
	for t in deploy-service-as-root stack-git-root-only deploy-orphan-ids; do
		or_journal "$since" | grep -q "transition $t: already recorded" ||
			fail "the start step after the restart does not report the done transition $t: $(or_journal "$since")"
	done
	if or_journal "$since" | grep -q -e 'transition .*: applied' -e 'manpages: updated'; then
		fail "the start step after the restart changed something: $(or_journal "$since")"
	fi
	log "scenario: after the restart of the host: $(or_journal "$since" | grep '^transition ' | tr '\n' ';')"
}
