#!/bin/sh
# Section selfupdate: the webhook receiver is set up with sudo qhost hook-service setup: it runs as qhost-hook
# without the groups docker and qhost, its marker folder has the owner and group of the contract, status shows it
# with its address and an unknown secret gets 404. sudo qhost hook add gives demo-stack a secret path that is shown
# once; a POST to it updates the stack within 30 seconds, a wrong or a removed secret gets 404. Then the installed
# program updates itself to a newer signed test release, which replaces and restarts the services, runs the transition
# of the new program once, renews the stale unit of the receiver and the changed template of the rootless instance,
# restarts the instance with the new program and warns about an instance unit an administrator overrides, refuses
# tampered ones, and updates once more with the deploy service put aside, which leaves its unit uninstalled. The
# move of a deploy service of earlier releases to root is proved by old-release with the real self-update of one.
# The update also installs the unit qhost-heavy-turn@.service of the sources. A test unit that wants and follows it
# starts only when no other heavy task holds the turn, at the latest at the deadline of the turn, and runs
# without qhost; the turn runs as the user qhost.
#
# After the first update it proves the root helper: socket, refused tasks, a login read through it, the log entries and
# the sandbox of its unit.
#
# After the repeated transitions the account of the control stations is proved (scenario_control_station), then the
# security watch: a login from an address that never logged in before is reported once, listed by host security
# show and on Security > Unusual activity, and the page marks its origin as known through sudo.
# The first update starts while a run of a stack waits for its HTTP check: it waits for the run, which ends succeeded.
# Needs deploy: the running rootless instance and the bound /opt/stacks with demo-stack for the webhook.
# Sourced by run.sh; defines only functions and constants.

# hook_listening succeeds when the webhook receiver is active and answers an HTTP request on its local address.
hook_listening() {
	[ "$(docker exec "$host" systemctl is-active qhost-hook)" = active ] &&
		docker exec "$host" curl -s -o /dev/null http://127.0.0.1:8480/
}

# scenario_hook_setup sets up the webhook receiver with sudo qhost hook-service setup, while the deploy service is
# set up, and checks what the contract says: no change without --confirm, the user qhost-hook in no other group, the
# process without the groups docker and qhost, the marker folder of the system engine, the restart of the running
# deploy service whose folder the setup creates and no restart on a repeated setup, the status without sudo and
# the answer 404 to an unknown secret. scenario_selfupdate and scenario_uninstall keep it in their checks.
# scenario_hook follows it and proves hook add, list and remove from a POST to the printed path to the update.
scenario_hook_setup() {
	step 'the setup of the webhook receiver needs root and --confirm and changes nothing without them'
	if out=$(as_admin 'qhost hook-service setup --confirm --yes 2>&1'); then fail "the receiver setup without root succeeded: $out"; fi
	if out=$(as_admin 'sudo qhost hook-service setup --yes 2>&1'); then fail "the receiver setup without --confirm succeeded: $out"; fi
	printf '%s' "$out" | grep -q 'systemctl enable --now qhost-hook' || fail "the receiver setup without --confirm does not show its commands: $out"
	printf '%s' "$out" | grep -q 'systemctl try-restart qhost-deploy$' || fail "the receiver setup without --confirm does not show the restart of the deploy service: $out"
	if docker exec "$host" test -e /usr/local/lib/systemd/system/qhost-hook.service; then fail 'a refused receiver setup installed the unit'; fi
	if docker exec "$host" id qhost-hook >/dev/null 2>&1; then fail 'a refused receiver setup created the user qhost-hook'; fi
	as_admin 'qhost --output json status' | grep -q '"hook_service": *"not set up"' ||
		fail "qhost status does not show the receiver as not set up: $(as_admin 'qhost --output json status 2>&1')"

	step 'sudo qhost hook-service setup --confirm --yes sets up the receiver, which runs as qhost-hook without the groups docker and qhost, and restarts the running deploy service'
	pid=$(service_pid)
	out=$(as_admin 'sudo qhost hook-service setup --confirm --yes 2>&1') || fail "the receiver setup failed: $out"
	[ "$(service_pid)" != "$pid" ] || fail 'the receiver setup did not restart the running deploy service, which cannot write its new marker folder'
	wait_service
	pid=$(service_pid)
	wait_for 'the webhook receiver to answer' 30 hook_listening
	hkpid=$(service_pid qhost-hook)
	[ -n "$hkpid" ] && [ "$hkpid" != 0 ] || fail 'the webhook receiver has no process'
	[ "$(docker exec "$host" stat -c %U "/proc/$hkpid")" = qhost-hook ] || fail "the receiver does not run as qhost-hook: $(docker exec "$host" stat -c %U "/proc/$hkpid")"
	if docker exec "$host" grep '^Uid:' "/proc/$hkpid/status" | grep -qw 0; then fail 'the receiver has a root user ID'; fi
	[ "$(docker exec "$host" id -nG qhost-hook)" = qhost-hook ] || fail "the user qhost-hook has other groups: $(docker exec "$host" id -nG qhost-hook)"
	for g in docker qhost; do
		gid=$(docker exec "$host" getent group "$g" | cut -d : -f 3)
		if docker exec "$host" grep '^Groups:' "/proc/$hkpid/status" | tr ' \t' '\n\n' | grep -qx "$gid"; then fail "the receiver process holds the group $g"; fi
		if docker exec "$host" grep '^Gid:' "/proc/$hkpid/status" | tr ' \t' '\n\n' | grep -qx "$gid"; then fail "the receiver process has the group $g as its own"; fi
	done
	log "scenario: qhost-hook runs as pid $hkpid: $(docker exec "$host" ps -o user=,group=,supgrp= -p "$hkpid" | tr -s ' ')"
	[ "$(docker exec "$host" stat -c %U:%G:%a /run/qhost-hook/system)" = qhost-hook:qhost-hook:770 ] ||
		fail "/run/qhost-hook/system is $(docker exec "$host" stat -c %U:%G:%a /run/qhost-hook/system), want qhost-hook:qhost-hook:770"
	[ "$(docker exec "$host" stat -c %U:%G:%a /etc/qhost-hook/config.json)" = root:qhost-hook:644 ] ||
		fail "config.json is $(docker exec "$host" stat -c %U:%G:%a /etc/qhost-hook/config.json), want root:qhost-hook:644"
	out=$(as_admin 'sudo qhost --output json hook-service setup --confirm --yes 2>&1') || fail "the repeated receiver setup failed: $out"
	printf '%s' "$out" | grep -q '"changed": *false' || fail "the repeated receiver setup reported a change: $out"
	[ "$(service_pid qhost-hook)" = "$hkpid" ] || fail 'the repeated receiver setup restarted the receiver'
	[ "$(service_pid)" = "$pid" ] || fail 'the repeated receiver setup restarted the deploy service'

	step 'status without sudo shows the receiver running with its address and its hooks, and an unknown secret gets 404'
	out=$(as_admin 'qhost --output json status 2>&1') || fail "qhost status failed: $out"
	for want in '"hook_service": *"running"' '"hook_listen": *"127.0.0.1:8480"' '"hook_count": *0'; do
		printf '%s' "$out" | grep -q "$want" || fail "qhost status does not show $want: $out"
	done
	out=$(docker exec "$host" curl -sS -o /dev/null -w '%{http_code}' -X POST http://127.0.0.1:8480/hook/invented-unknown-secret) || fail 'the receiver does not answer a POST'
	[ "$out" = 404 ] || fail "an unknown secret got the status $out, want 404"
	step 'a refresh proposed without sudo restarts the receiver when root approves it'
	hr_id=$(prop_admin_submit hook-service-refresh '{}') || fail "proposal submit --kind hook-service-refresh failed: $hr_id"
	[ "$(service_pid qhost-hook)" = "$hkpid" ] || fail 'submitting the proposal restarted the receiver'
	out=$(prop_approve "$hr_id") || fail "proposal approve of the refresh failed: $out"
	printf '%s' "$out" | jq -e --arg p "$hr_id" '.proposal == $p and .restarted == true' >/dev/null || fail "the result of the refresh is not a restart: $out"
	[ "$(service_pid qhost-hook)" != "$hkpid" ] || fail 'the approved refresh did not restart the receiver'
	prop_is "$hr_id" applied || fail "the proposal is $(prop_state "$hr_id"), want applied"
	out=$(qd_fails --agent hook-service refresh) || fail "hook-service refresh with --agent as root succeeded: $out"
	printf '%s' "$out" | grep -q -- '--kind hook-service-refresh' || fail "the refusal does not name the kind hook-service-refresh: $out"
	log "scenario: webhook receiver set up on 127.0.0.1:8480, status shows it, an unknown secret gets 404"
}

# hook_accepts succeeds when the receiver answers 202 to a POST without content on the path $1. The receiver reads
# its configuration every ten seconds, so a new hook is accepted only after the next reload.
hook_accepts() {
	[ "$(docker exec "$host" curl -sS -o /dev/null -w '%{http_code}' -X POST "http://127.0.0.1:8480$1")" = 202 ]
}

# hook_rejects succeeds when the receiver answers 404 to a POST without content on the path $1.
hook_rejects() {
	[ "$(docker exec "$host" curl -sS -o /dev/null -w '%{http_code}' -X POST "http://127.0.0.1:8480$1")" = 404 ]
}

# scenario_hook proves sudo qhost hook add, list and remove with the receiver of scenario_hook_setup. demo-stack is
# reset to 1.0.1 in automatic mode with the update trigger window, which makes hook add warn. With the trigger webhook
# a POST to the printed path makes the service update it to 1.1.0 within 30 seconds; a wrong secret gets 404 and starts
# no run; after hook remove the old secret gets 404. The secret is shown once and never stored.
scenario_hook() {
	image=registry.$domain/demo/app
	step 'demo-stack is at 1.0.1 in automatic mode with the update trigger window'
	if [ "$(stack_images demo-stack)" != "$image:1.0.1" ]; then
		# The fresh clone of scenario_tui_setup has no secrets.env for demo-stack, whose compose file reads DEMO_SECRET.
		docker exec "$host" sh -ec "test -e /opt/stacks/demo-stack/secrets.env ||
			{ umask 077 && printf 'DEMO_SECRET=not-a-real-secret-e2e\n' >/opt/stacks/demo-stack/secrets.env; }" ||
			fail 'cannot write secrets.env of demo-stack'
		prev=$(newest_run demo-stack)
		admin_commit demo-stack/.env 's/^DEMO_APP_VERSION=.*/DEMO_APP_VERSION=1.0.1/' 'Reset demo-stack to 1.0.1 for the webhook'
		restart_service
		run=$(next_run demo-stack "$prev") || fail 'no run of demo-stack started for the reset to 1.0.1'
		wait_for "the run $run" 240 run_finished demo-stack "$run"
		qd stack log "$run" | grep -q ' result succeeded' || fail "the reset of demo-stack to 1.0.1 did not succeed: $(qd stack log "$run")"
	fi
	settings_set demo-stack "$(demo_stack_settings 'update:\n  mode: automatic\n')"
	[ "$(stack_images demo-stack)" = "$image:1.0.1" ] || fail "demo-stack does not run 1.0.1: $(stack_images demo-stack)"

	step 'hook add needs root, the receiver and a known stack, and a failed call changes nothing'
	if out=$(as_admin 'qhost hook add demo-stack 2>&1'); then fail "hook add without root succeeded: $out"; fi
	printf '%s' "$out" | grep -q 'needs root' || fail "the refusal of hook add without root is unclear: $out"
	if out=$(qd hook add no-such-stack); then fail "hook add for an unknown stack succeeded: $out"; fi
	printf '%s' "$out" | grep -q 'no such stack' || fail "the refusal for an unknown stack is unclear: $out"
	as_admin 'qhost --output json status 2>&1' | grep -q '"hook_count": *0' || fail "the refusals added a hook: $(as_admin 'qhost --output json status 2>&1')"

	step 'with the trigger window, hook add stores the hook, shows the path once and warns that it does not act yet'
	out=$(qd --output json hook add demo-stack) || fail "hook add failed: $out"
	printf '%s' "$out" | grep -q 'warning: .*trigger window' || fail "hook add does not warn about the trigger window: $out"
	printf '%s' "$out" | grep -q 'shown only once' || fail "hook add does not say that the path is shown once: $out"
	hook_id=$(printf '%s' "$out" | sed -n 's/.*"id": *"\(h-[0-9a-f]\{8\}\)".*/\1/p')
	hook_path=$(printf '%s' "$out" | sed -n 's/.*"path": *"\(\/hook\/[A-Za-z0-9_-]\{43\}\)".*/\1/p')
	[ -n "$hook_id" ] && [ -n "$hook_path" ] || fail "hook add printed no id or path: $out"
	hook_secret=${hook_path#/hook/}
	printf '%s' "$out" | grep -q '"listen": *"127.0.0.1:8480"' || fail "hook add does not print the address of the receiver: $out"
	[ "$(docker exec "$host" stat -c %U:%G:%a /etc/qhost-hook/config.json)" = root:qhost-hook:644 ] ||
		fail "config.json is $(docker exec "$host" stat -c %U:%G:%a /etc/qhost-hook/config.json) after hook add, want root:qhost-hook:644"
	docker exec "$host" cat /etc/qhost-hook/config.json | grep -q "\"id\": *\"$hook_id\"" || fail 'the configuration does not hold the new hook'
	if docker exec "$host" grep -rqF -- "$hook_secret" /etc/qhost-hook; then fail 'the secret is stored in the configuration'; fi
	if docker exec "$host" journalctl --no-pager -u qhost -u qhost-deploy -u qhost-hook | grep -qF -- "$hook_secret"; then
		fail 'the secret shows in the logs of the services'
	fi

	step 'hook list shows the hook without sudo and never a hash or a secret'
	out=$(as_admin 'qhost hook list 2>&1') || fail "hook list without sudo failed: $out"
	printf '%s' "$out" | grep -q "$hook_id *demo-stack *system" || fail "hook list does not show the hook: $out"
	if printf '%s' "$out" | grep -qF -e "$hook_secret" -e sha256; then fail "hook list shows a hash or a secret: $out"; fi
	out=$(as_admin 'qhost --output json hook list 2>&1') || fail "hook list as JSON failed: $out"
	for want in "\"id\": *\"$hook_id\"" '"stack": *"demo-stack"' '"instance": *"system"' '"created": *"20'; do
		printf '%s' "$out" | grep -q "$want" || fail "hook list as JSON lacks $want: $out"
	done
	if printf '%s' "$out" | grep -qF -e "$hook_secret" -e sha256; then fail "hook list as JSON shows a hash or a secret: $out"; fi

	step 'with the trigger webhook, a POST to the printed path makes the service update demo-stack within 30 seconds'
	settings_set demo-stack "$(demo_stack_settings 'update:\n  mode: automatic\n  trigger: webhook\n')"
	runs_before=$(stack_run_count demo-stack)
	# The wrong secret is tried first; the first accepted call then also waits for the receiver to read the new hook.
	wrong=$(printf 'A%.0s' $(seq 43))
	hook_rejects "/hook/$wrong" || fail 'a wrong secret was not answered with 404'
	since=$(date +%s)
	wait_for 'the receiver to accept the new hook' 30 hook_accepts "$hook_path"
	wait_for 'the webhook to update demo-stack' 30 interval_updated 1.1.0
	took=$(($(date +%s) - since))
	[ "$(stack_run_count demo-stack)" = "$((runs_before + 1))" ] || fail 'the webhook did not make exactly one run of demo-stack'
	stack_healthy demo-stack || fail 'demo-stack is not healthy after the webhook update'
	log "scenario: a POST to the hook of demo-stack updated it to 1.1.0 in $took seconds"

	step 'a wrong secret gets 404 and starts no run'
	runs_before=$(stack_run_count demo-stack)
	hook_rejects "/hook/$wrong" || fail 'a wrong secret was not answered with 404'
	# The receiver leaves a marker only after the 404 branch, and the deploy service takes markers on every pass over
	# its folder (every two seconds), which also removes a foreign entry: once the probe is gone, a pass has run.
	docker exec "$host" touch /run/qhost-hook/system/Probe || fail 'cannot lay a probe in the marker folder'
	wait_for 'the service to pass over the marker folder' 30 docker exec "$host" test ! -e /run/qhost-hook/system/Probe
	[ "$(stack_run_count demo-stack)" = "$runs_before" ] || fail 'a wrong secret started a run'
	stack_free demo-stack || fail 'a wrong secret started a run or left the stack held'

	step 'a removal proposed without sudo deletes a second hook when root approves it, and the first one stays'
	out=$(qd --output json hook add demo-stack) || fail "the second hook add failed: $out"
	hook2_id=$(printf '%s' "$out" | sed -n 's/.*"id": *"\(h-[0-9a-f]\{8\}\)".*/\1/p')
	[ -n "$hook2_id" ] || fail "the second hook add printed no id: $out"
	hr_id=$(prop_admin_submit hook-remove "{\"id\":\"$hook2_id\"}") || fail "proposal submit --kind hook-remove failed: $hr_id"
	[ -n "$hr_id" ] || fail 'proposal submit printed no id for the hook removal'
	qd hook list | grep -q "$hook2_id" || fail 'submitting the removal removed the hook'
	out=$(prop_approve "$hr_id") || fail "proposal approve of the hook removal failed: $out"
	printf '%s' "$out" | jq -e --arg p "$hr_id" --arg i "$hook2_id" '.proposal == $p and .id == $i and .removed == true' >/dev/null ||
		fail "the result of proposal approve is not the removal of $hook2_id: $out"
	if qd hook list | grep -q "$hook2_id"; then fail 'the hook is listed after the approved removal'; fi
	qd hook list | grep -q "$hook_id" || fail 'the approved removal took the first hook with it'
	prop_is "$hr_id" applied || fail "the proposal is $(prop_state "$hr_id"), want applied"
	out=$(qd_fails --agent hook remove "$hook_id" --yes) || fail "hook remove with --agent as root succeeded: $out"
	printf '%s' "$out" | grep -q -- '--kind hook-remove' || fail "the refusal does not name the kind hook-remove: $out"

	step 'hook remove needs root, refuses an unknown id and then the old secret gets 404'
	if out=$(as_admin "qhost hook remove $hook_id --yes 2>&1"); then fail "hook remove without root succeeded: $out"; fi
	if out=$(qd hook remove h-00000000 --yes); then fail "hook remove of an unknown id succeeded: $out"; fi
	printf '%s' "$out" | grep -q 'no such webhook' || fail "the refusal of an unknown id is unclear: $out"
	out=$(qd hook remove "$hook_id" --yes) || fail "hook remove failed: $out"
	qd hook list | grep -q "$hook_id" && fail 'the removed hook is still listed'
	wait_for 'the removed secret to get 404' 30 hook_rejects "$hook_path"
	as_admin 'qhost --output json status 2>&1' | grep -q '"hook_count": *0' || fail "the hook count is not 0 after the removal: $(as_admin 'qhost --output json status 2>&1')"
	log 'scenario: hook add, list and remove proved; the removed secret gets 404'

	step 'demo-stack waits for the window again'
	settings_set demo-stack "$(demo_stack_settings)"
}

# selfupdate_field prints one top-level field of qhost update status, run without root.
selfupdate_field() {
	as_admin "qhost --output json update status 2>&1" | sed -n "s/.*\"$1\": *\"\{0,1\}\([^\",}]*\).*/\1/p"
}

# service_entered prints when the unit $1 (the deploy service without an argument) last became active.
service_entered() {
	docker exec "$host" systemctl show -p ActiveEnterTimestampMonotonic --value "${1:-qhost-deploy}"
}

# unit_is_release succeeds when the installed unit $1 equals the one in the archive of the release $2.
unit_is_release() {
	arch=$(host_arch)
	tar -xzOf "$work/releases/$2/qhost_${2}_linux_$arch.tar.gz" "lib/systemd/system/$1.service" |
		docker exec -i "$host" cmp -s - "/usr/local/lib/systemd/system/$1.service"
}

# hook_unit_is_current succeeds when the installed unit of the webhook receiver equals the one in the sources, which
# the program under test carries.
hook_unit_is_current() {
	docker exec -i "$host" cmp -s - /usr/local/lib/systemd/system/qhost-hook.service <"$root/packaging/qhost-hook.service"
}

# instance_version_is succeeds when qhost status, run without root, shows the version $1 for the instance $su_unit.
instance_version_is() {
	as_admin 'qhost --output json status 2>&1' | grep -q "\"instance\.$rootless_user\.version\": *\"$1\""
}

# instance_template_is succeeds when the installed template of the instances equals the file $1 on this machine.
instance_template_is() {
	docker exec -i "$host" cmp -s - "$su_template" <"$1"
}

# ht_unit is the unit of the turn the test unit of scenario_heavy_turn wants and follows, ht_after the test unit and
# ht_stamp the file it writes the time of its start to.
ht_kind=host-update
ht_unit="qhost-heavy-turn@$ht_kind.service"
ht_after=e2e-after-turn.service
ht_stamp=/root/e2e-after-turn

# ht_busy succeeds while some process holds the line of heavy tasks.
ht_busy() { docker exec "$host" grep -q '@qhost-heavy-tasks' /proc/net/unix; }

# ht_started succeeds once the test unit made its stamp.
ht_started() { docker exec "$host" test -e "$ht_stamp"; }

# ht_prepare gives the turn the deadline $1 seconds ahead, starts another holder of the line and waits until it holds it.
ht_prepare() {
	docker exec "$host" sh -ec "
		rm -f $ht_stamp
		systemctl stop $ht_after $ht_unit e2e-holder.service 2>/dev/null || true
		systemctl reset-failed e2e-holder.service 2>/dev/null || true
		mkdir -p /etc/systemd/system/$ht_unit.d
		printf '[Service]\nExecStart=\nExecStart=/usr/local/bin/qhost heavy hold host-update --until %s\n' \$(date -u -d '+$1 seconds' +%Y-%m-%dT%H:%M:%SZ) >/etc/systemd/system/$ht_unit.d/e2e.conf
		systemctl daemon-reload
		systemd-run -q --unit=e2e-holder /usr/local/bin/qhost heavy hold backup --until \$(date -u -d '+1 hour' +%Y-%m-%dT%H:%M:%SZ)" ||
		fail 'cannot start the other holder of the line'
	wait_for 'the other holder to hold the line' 15 ht_busy
	docker exec "$host" sh -ec "printf '[Unit]\nWants=$ht_unit\nAfter=$ht_unit\n[Service]\nType=oneshot\nExecStart=/usr/bin/touch $ht_stamp\n' >/etc/systemd/system/$ht_after && systemctl daemon-reload" ||
		fail 'cannot write the test unit'
}

# scenario_heavy_turn proves what the update installed: the unit of the heavy turn, which a test unit with Wants= and
# After= waits for while another holder has the line, but not past the deadline, which it does not wait for
# once the line is free, and which does not stop it from running when qhost is missing.
scenario_heavy_turn() {
	step 'the update installed the unit of the heavy turn'
	docker exec -i "$host" cmp -s - /usr/local/lib/systemd/system/qhost-heavy-turn@.service <"$root/packaging/qhost-heavy-turn@.service" ||
		fail 'the unit of the heavy turn is missing or differs from the sources'

	step 'a service that wants and follows the turn waits for another holder, but not past the deadline, and the turn runs as qhost'
	ht_prepare 12
	deadline=$(docker exec "$host" date -d "$(docker exec "$host" sed -n 's/.*--until \(.*\)$/\1/p' /etc/systemd/system/$ht_unit.d/e2e.conf)" +%s)
	docker exec "$host" systemctl start --no-block "$ht_after"
	sleep 3
	if ht_started; then fail 'the test unit started while another holder had the line'; fi
	pid=$(docker exec "$host" systemctl show -p MainPID --value "$ht_unit")
	[ "$pid" != 0 ] && [ "$(docker exec "$host" stat -c %U "/proc/$pid")" = qhost ] || fail "the turn does not run as qhost: pid $pid"
	wait_for 'the test unit to start at the deadline' 30 ht_started
	at=$(docker exec "$host" stat -c %Y "$ht_stamp")
	[ "$at" -ge $((deadline - 1)) ] && [ "$at" -le $((deadline + 10)) ] || fail "the test unit started at $at, the deadline was $deadline"

	step 'a service that wants and follows the turn starts when the other holder gives the line back, long before the deadline'
	ht_prepare 120
	began=$(docker exec "$host" date +%s)
	docker exec "$host" systemctl start --no-block "$ht_after"
	sleep 3
	if ht_started; then fail 'the test unit started while another holder had the line'; fi
	docker exec "$host" systemctl stop e2e-holder.service || fail 'cannot stop the other holder'
	wait_for 'the test unit to start after the other holder' 30 ht_started
	[ "$(docker exec "$host" stat -c %Y "$ht_stamp")" -lt $((began + 60)) ] || fail 'the test unit waited for the deadline'

	step 'without qhost the service that wants and follows the turn runs as before'
	ht_prepare 120
	docker exec "$host" sh -ec "mv /usr/local/bin/qhost /usr/local/bin/qhost.aside && rm -f $ht_stamp && systemctl start $ht_after" ||
		{ docker exec "$host" mv /usr/local/bin/qhost.aside /usr/local/bin/qhost 2>/dev/null; fail 'the test unit did not run without qhost'; }
	docker exec "$host" mv /usr/local/bin/qhost.aside /usr/local/bin/qhost || fail 'cannot put qhost back'
	ht_started || fail 'the test unit did not write its stamp without qhost'
	docker exec "$host" sh -ec "systemctl stop $ht_after $ht_unit e2e-holder.service 2>/dev/null || true
		rm -rf /etc/systemd/system/$ht_unit.d /etc/systemd/system/$ht_after $ht_stamp
		systemctl daemon-reload"
}

# scenario_update_run_start deploys update-wait with an HTTP check and updates it to 1.2.0, whose /ready turns green
# 75 seconds after its start, within a wait of 150 seconds. It returns once the run waits in its check step; the id of
# the run is in $uw_run. scenario_update_run_end follows the update that starts meanwhile.
scenario_update_run_start() {
	step 'update-wait is deployed with an HTTP check and its update waits for the check'
	ready_stack update-wait 18184 ''
	restart_service
	wait_for 'the first run of update-wait' 240 stack_settled update-wait succeeded
	uw_prev=$(newest_run update-wait)
	as_admin 'cd ~/stacks && sed -i "s/^DEMO_APP_VERSION=.*/DEMO_APP_VERSION=1.2.0/" update-wait/.env &&
		sed -i "s/ready_within: 5s/ready_within: 150s/" .qatlas/qhost/update-wait.yaml &&
		git -c user.name="E2E Admin" -c user.email=admin.qhoste2e.test commit -q -am "Update update-wait to a slow version" && git push -q origin main'
	restart_service
	uw_run=$(next_run update-wait "$uw_prev") || fail 'no run of update-wait started for the update commit'
	wait_for "the check step of the run $uw_run" 120 sh -c "docker exec $host qhost stack log $uw_run | grep -q ' step check\$'"
}

# scenario_update_run_end proves that the update, which began while the run of update-wait waited for its check,
# waited for the run: it said so, the run ended succeeded on 1.2.0 and was not cut off or paused, and the stack
# leaves the repository. $1 is the output of the update.
scenario_update_run_end() {
	step 'the update waited for the run of update-wait, which ended succeeded'
	printf '%s' "$1" | grep -q 'Waiting for the run of the stack update-wait' || fail "the update did not wait for the run of update-wait: $1"
	wait_for "the run $uw_run" 120 run_finished update-wait "$uw_run"
	uw_log=$(qd stack log "$uw_run")
	printf '%s' "$uw_log" | grep -q ' result succeeded' || fail "the run of update-wait did not end succeeded: $uw_log"
	if printf '%s' "$uw_log" | grep -q 'service stopped during the run'; then fail "the update cut the run of update-wait off: $uw_log"; fi
	[ "$(stack_images update-wait)" = "registry.$domain/demo/ready:1.2.0" ] || fail "update-wait does not run 1.2.0: $(stack_images update-wait)"
	as_admin 'cd ~/stacks && git pull -q --ff-only && git rm -r -q update-wait .qatlas/qhost/update-wait.yaml &&
		git -c user.name="E2E Admin" -c user.email=admin.qhoste2e.test commit -q -m "Remove the update-wait stack" && git push -q origin main'
	log 'scenario: the update waited for the run of update-wait, which ended succeeded'
}

# scenario_selfupdate updates the installed services to a newer signed test release and refuses tampered ones.
# The simulated host has the deploy service set up and the instance of scenario_rootless_instance running; every
# update renews its template from the new program and restarts it. At the end the update runs once more on the same
# host with the deploy service put aside, which is the host of an administrator who never set it up.
# scenario_uninstall follows; it puts the deploy service back.
scenario_selfupdate() {
	su_unit=$instance_service@$rootless_user.service
	su_template=/usr/local/lib/systemd/system/$release_template
	su_override=/etc/systemd/system/$su_unit
	docker exec "$host" systemctl start qhost qhost-deploy || fail 'cannot start the services'
	wait_for 'the services to answer' 30 service_serving
	[ "$(docker exec "$host" systemctl is-active "$su_unit")" = active ] || fail "the instance $su_unit does not run"

	scenario_hook_setup

	scenario_hook

	step 'update status reports the newer test release without root'
	release_publish v0.2.0
	[ "$(docker exec "$host" qhost version 2>&1 | grep -c v0.1.0)" -ge 1 ] || fail "the installed version is not v0.1.0: $(docker exec "$host" qhost version 2>&1)"
	[ "$(selfupdate_field installed)" = v0.1.0 ] || fail "update status: $(as_admin 'qhost --output json update status 2>&1')"
	[ "$(selfupdate_field latest)" = v0.2.0 ] || fail "update status latest: $(as_admin 'qhost --output json update status 2>&1')"
	[ "$(selfupdate_field update_available)" = true ] || fail "update status: $(as_admin 'qhost --output json update status 2>&1')"
	log "scenario: update status: $(as_admin 'qhost --output json update status 2>&1' | tr -d '\n ')"

	step 'update without root and without --confirm changes nothing'
	before=$(installed_sum)
	if out=$(as_admin 'qhost update --yes --confirm 2>&1'); then fail "update without root succeeded: $out"; fi
	if out=$(as_admin 'sudo qhost update --yes 2>&1'); then
		fail "update without --confirm succeeded: $out"
	else
		rc=$?
		[ "$rc" -eq 2 ] || fail "update without --confirm ended with the code $rc, want 2: $out"
	fi
	printf '%s' "$out" | grep -q 'Update qhost from v0.1.0' || fail "update without --confirm does not show its plan: $out"
	printf '%s' "$out" | grep -q 'qhost, qhost-deploy' || fail "update without --confirm does not name the services it restarts: $out"
	printf '%s' "$out" | grep -q 'qhost-hook.service is renewed' || fail "update without --confirm does not name the webhook receiver: $out"
	printf '%s' "$out" | grep -q -- '--confirm' || fail "update without --confirm does not name the flag: $out"
	[ "$(installed_sum)" = "$before" ] || fail 'a refused update changed the installation'

	scenario_update_run_start

	step 'sudo qhost update installs the newer release, replaces both units, restarts both services, renews the template of the instance, restarts the instance and warns about its overriding unit'
	# The units of v0.2.0 equal the installed ones, so both are made stale first; only a replacement removes the mark.
	docker exec "$host" sh -ec 'for u in qhost qhost-deploy; do printf "# stale\n" >>/usr/local/lib/systemd/system/$u.service; done; systemctl daemon-reload' ||
		fail 'cannot mark the installed units'
	if unit_is_release qhost v0.2.0 || unit_is_release qhost-deploy v0.2.0; then fail 'the installed units were not made stale'; fi
	# The unit of the webhook receiver is not in the archive: the new program replaces it from its own copy.
	docker exec "$host" sh -ec 'printf "# stale\n" >>/usr/local/lib/systemd/system/qhost-hook.service; systemctl daemon-reload' || fail 'cannot mark the unit of the receiver'
	if hook_unit_is_current; then fail 'the unit of the receiver was not made stale'; fi
	hkpid=$(service_pid qhost-hook) hkentered=$(service_entered qhost-hook)
	# The template v0.2.0 carries has one more line than the installed one. A copy of the installed template in
	# /etc/systemd/system overrides the unit of the instance, as an administrator may do.
	if instance_template_is "$work/releasebuild/$release_template"; then fail 'the installed template equals the one of v0.2.0'; fi
	docker exec "$host" sh -ec "cp $su_template $su_override && systemctl daemon-reload" || fail "cannot write $su_override"
	hpid=$(service_pid qhost) hentered=$(service_entered qhost) pid=$(service_pid) entered=$(service_entered)
	ipid=$(service_pid "$su_unit") ientered=$(service_entered "$su_unit")
	out=$(as_admin 'sudo qhost update --yes --confirm 2>&1') || fail "update failed: $out"
	scenario_update_run_end "$out"
	wait_for 'the updated services' 60 service_serving
	[ "$(service_pid qhost)" != "$hpid" ] && [ "$(service_entered qhost)" != "$hentered" ] || fail 'the host service was not restarted by the update'
	[ "$(service_pid)" != "$pid" ] && [ "$(service_entered)" != "$entered" ] || fail 'the deploy service was not restarted by the update'
	docker exec "$host" qhost version 2>&1 | grep -q v0.2.0 || fail "the installed version is not v0.2.0: $(docker exec "$host" qhost version 2>&1)"
	[ "$(selfupdate_field installed)" = v0.2.0 ] && [ "$(selfupdate_field update_available)" = false ] ||
		fail "update status after the update: $(as_admin 'qhost --output json update status 2>&1')"
	unit_is_release qhost v0.2.0 || fail 'the unit of the host service is not the one of v0.2.0'
	unit_is_release qhost-deploy v0.2.0 || fail 'the unit of the deploy service is not the one of v0.2.0'
	wait_for 'the webhook receiver after the update' 30 hook_listening
	hook_unit_is_current || fail 'the update did not replace the stale unit of the webhook receiver'
	[ "$(service_pid qhost-hook)" != "$hkpid" ] && [ "$(service_entered qhost-hook)" != "$hkentered" ] || fail 'the webhook receiver was not restarted by the update'
	if printf '%s' "$out" | grep -q 'webhook receiver was not renewed'; then fail "the renewal of the webhook receiver failed: $out"; fi
	[ "$(docker exec "$host" cat /etc/systemd/system/qhost-deploy.service.d/e2e.conf | grep -c backup-image)" = 1 ] || fail 'the update removed the drop-in'
	docker exec "$host" grep -qx 'ReadWritePaths=-/opt/stacks' /etc/systemd/system/qhost-deploy.service.d/10-stack-folders.conf ||
		fail 'the update removed the stack folder grant'
	docker exec "$host" systemctl show -p ReadWritePaths qhost-deploy | grep -qF /opt/stacks || fail 'the updated deploy service has no write access to /opt/stacks'
	instance_template_is "$work/releasebuild/$release_template" || fail "$su_template is not the template of v0.2.0"
	wait_for "the instance $su_unit to answer with v0.2.0" 30 instance_version_is v0.2.0
	[ "$(service_pid "$su_unit")" != "$ipid" ] && [ "$(service_entered "$su_unit")" != "$ientered" ] ||
		fail "the instance $su_unit was not restarted by the update"
	printf '%s' "$out" | grep -qF "overrides the installed unit of $su_unit" || fail "the update does not warn about $su_override: $out"
	if printf '%s' "$out" | grep -q 'instances were not all renewed'; then fail "the renewal of the instance failed: $out"; fi
	printf '%s' "$out" | grep -q 'transition e2e-marker: applied' || fail "the update did not run the transition of v0.2.0: $out"
	if printf '%s' "$out" | grep -q 'did not all run'; then fail "the transitions of v0.2.0 failed: $out"; fi
	[ "$(docker exec "$host" cat "$transition_marker")" = applied ] ||
		fail "the transition did not run exactly once: $(docker exec "$host" cat "$transition_marker" 2>&1)"
	printf '%s' "$out" | grep -q 'transition deploy-service-as-root: already recorded' || fail "the update does not report the done move of the deploy service: $out"
	as_admin 'qhost status >/dev/null 2>&1' || fail "qhost status fails after the update: $(as_admin 'qhost status 2>&1')"
	qd source list >/dev/null || fail "qhost source list fails after the update: $(qd source list)"
	log "scenario: updated to v0.2.0, host service pid $hpid -> $(service_pid qhost), deploy service pid $pid -> $(service_pid), instance pid $ipid -> $(service_pid "$su_unit"), services answering: $out"
	scenario_heavy_turn
	# Without the override the instance runs from the renewed template.
	docker exec "$host" sh -ec "rm $su_override && systemctl daemon-reload && systemctl restart $su_unit" || fail "cannot remove $su_override"
	[ "$(docker exec "$host" systemctl show -p FragmentPath --value "$su_unit")" = "$su_template" ] ||
		fail "$su_unit does not run from $su_template: $(docker exec "$host" systemctl show -p FragmentPath --value "$su_unit")"
	wait_for "the instance $su_unit to answer" 30 instance_version_is v0.2.0

	step 'sudo qhost update migrate repeats the transitions of the installed release without a second effect'
	out=$(as_admin 'sudo qhost update migrate 2>&1') || fail "the repeated transitions failed: $out"
	printf '%s' "$out" | grep -q 'transition e2e-marker: already recorded' || fail "the repeat does not report the done transition: $out"
	printf '%s' "$out" | grep -q 'transition deploy-service-as-root: already recorded' || fail "the repeat does not report the moved deploy service: $out"
	[ "$(docker exec "$host" cat "$transition_marker")" = applied ] || fail 'the repeated transitions ran the transition again'

	scenario_root_helper
	scenario_control_station
	scenario_security_watch

	step 'a release with a tampered checksums.txt is refused and changes nothing'
	release_build v0.3.0
	good=$work/releases/v0.3.0
	bad=$work/releases/v0.3.0-tampered
	rm -rf "$bad"
	cp -r "$good" "$bad"
	printf '# tampered\n' >>"$bad/checksums.txt"
	cmp -s "$good/checksums.txt" "$bad/checksums.txt" && fail 'the test did not tamper with checksums.txt'
	release_publish v0.3.0 "$bad"
	refuse_update v0.3.0

	step 'a release with a tampered archive is refused and changes nothing'
	rm -rf "$bad"
	cp -r "$good" "$bad"
	printf 'x' >>"$bad/qhost_v0.3.0_linux_$(host_arch).tar.gz"
	release_publish v0.3.0 "$bad"
	refuse_update v0.3.0

	step 'a release signed by an unknown key is refused and changes nothing'
	rm -rf "$bad"
	cp -r "$good" "$bad"
	ssh-keygen -q -t ed25519 -N '' -C "$prefix-unknown-key" -f "$work/keys/unknown"
	rm -f "$bad/$signature_asset"
	(cd "$bad" && ssh-keygen -q -Y sign -f "$work/keys/unknown" -n qhost-release checksums.txt)
	release_publish v0.3.0 "$bad"
	refuse_update v0.3.0

	step 'on a host without a deploy service the update replaces and restarts only the host service of the two, installs no deploy unit and still renews and restarts the instance'
	# The deploy service and its unit are put aside on the simulated host only; the drop-ins stay where they are.
	docker exec "$host" sh -ec '
		systemctl disable --now qhost-deploy
		mv /usr/local/lib/systemd/system/qhost-deploy.service /root/qhost-deploy.service.aside
		printf "# stale\n" >>/usr/local/lib/systemd/system/qhost.service
		systemctl daemon-reload' || fail 'cannot put the deploy service aside'
	if unit_is_release qhost v0.3.0; then fail 'the host unit was not made stale'; fi
	[ "$(docker exec "$host" systemctl is-active qhost-deploy || true)" != active ] || fail 'the deploy service still runs'
	as_admin 'qhost --output json status' | grep -q '"deploy_service": *"not set up"' ||
		fail "qhost status does not show the deploy service as not set up: $(as_admin 'qhost --output json status 2>&1')"
	release_publish v0.3.0
	hpid=$(service_pid qhost) hentered=$(service_entered qhost)
	hkpid=$(service_pid qhost-hook) hkentered=$(service_entered qhost-hook)
	ipid=$(service_pid "$su_unit") ientered=$(service_entered "$su_unit")
	out=$(as_admin 'sudo qhost update --yes --confirm 2>&1') || fail "update without a deploy service failed: $out"
	wait_for 'the updated host service' 60 host_serving
	# v0.3.0 carries the template of the sources again.
	instance_template_is "$root/packaging/$release_template" || fail "$su_template is not the template of v0.3.0"
	wait_for "the instance $su_unit to answer with v0.3.0" 30 instance_version_is v0.3.0
	[ "$(service_pid "$su_unit")" != "$ipid" ] && [ "$(service_entered "$su_unit")" != "$ientered" ] ||
		fail "the instance $su_unit was not restarted by the update"
	if printf '%s' "$out" | grep -qF "overrides the installed unit of $su_unit"; then fail "the update warns about an instance unit that is not overridden: $out"; fi
	if printf '%s' "$out" | grep -q 'instances were not all renewed'; then fail "the renewal of the instance failed: $out"; fi
	# v0.3.0 has only the transition of the sources, which has nothing to do without a deploy service.
	printf '%s' "$out" | grep -q 'transition deploy-service-as-root: already recorded' || fail "the update to v0.3.0 does not report the done transition: $out"
	if printf '%s' "$out" | grep -q -e 'transition .*applied' -e 'transition e2e-marker' -e 'did not all run'; then fail "v0.3.0 applies no transition, but the update reports one: $out"; fi
	[ "$(docker exec "$host" cat "$transition_marker")" = applied ] || fail 'the update to v0.3.0 touched the marker of the transition'
	[ "$(service_pid qhost)" != "$hpid" ] && [ "$(service_entered qhost)" != "$hentered" ] || fail 'the host service was not restarted by the update'
	docker exec "$host" qhost version 2>&1 | grep -q v0.3.0 || fail "the installed version is not v0.3.0: $(docker exec "$host" qhost version 2>&1)"
	unit_is_release qhost v0.3.0 || fail 'the unit of the host service is not the one of v0.3.0'
	wait_for 'the webhook receiver after the second update' 30 hook_listening
	[ "$(service_pid qhost-hook)" != "$hkpid" ] && [ "$(service_entered qhost-hook)" != "$hkentered" ] ||
		fail 'the webhook receiver was not restarted by the update without a deploy service'
	if docker exec "$host" test -e /usr/local/lib/systemd/system/qhost-deploy.service; then fail 'the update installed the unit of the deploy service'; fi
	[ "$(docker exec "$host" systemctl is-active qhost-deploy || true)" != active ] || fail 'the update started the deploy service'
	as_admin 'qhost --output json status' | grep -q '"deploy_service": *"not set up"' ||
		fail "qhost status does not show the deploy service as not set up after the update: $(as_admin 'qhost --output json status 2>&1')"
	log "scenario: updated to v0.3.0 without a deploy service: host service pid $hpid -> $(service_pid qhost), no deploy unit: $out"

	docker exec "$host" systemctl stop qhost
}

# control_ssh runs ssh as the test admin with the key of the invented control station, to the host itself; the
# options come first and the destination $cs_target and a command are the caller's. A pseudo terminal is never
# allowed for the account, so -tt only makes the attempt.
control_ssh() {
	docker exec -i -u "$admin" "$host" ssh -i "$cs_key" -o BatchMode=yes -o IdentitiesOnly=yes -o StrictHostKeyChecking=no \
		-o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=10 "$@"
}

# control_asks sends one question $1 of the invented station over SSH and prints what comes back.
control_asks() {
	printf '{"v":1,"question":"%s"}\n' "$1" | control_ssh "$cs_target" 2>&1
}

# control_answers succeeds when the question $1 is answered with ok and the text $2.
control_answers() {
	control_asks "$1" | tr -d ' \n' | grep -q "\"ok\":true.*$2"
}

# scenario_control_station proves the access of control stations over SSH on the host that scenario_selfupdate has
# just updated: the account made by the transition has no shell and no group of qhost, a station added by hand to
# its key file reads status and usage and is refused every other question and every shell, the list shows it with
# the fingerprint and the latest access, never the key, the log names it, and sudo qhost control remove locks it
# out at once and keeps the other lines of the file. scenario_uninstall proves that the uninstall removes the
# account. The host service was restarted after the transition, so it serves the channel of the stations.
scenario_control_station() {
	cs_key=/tmp/e2e-station-key cs_target=qhost-control@127.0.0.1 cs_file=/var/lib/qhost-control/.ssh/authorized_keys
	step 'the account of the control stations has the entry as its shell, no group of qhost and a key file of root'
	[ "$(docker exec "$host" getent passwd qhost-control | cut -d: -f7)" = /usr/local/bin/qhost-control-shell ] ||
		fail "the shell of qhost-control: $(docker exec "$host" getent passwd qhost-control 2>&1)"
	[ "$(docker exec "$host" readlink -f /usr/local/bin/qhost-control-shell)" = "$(docker exec "$host" readlink -f /usr/local/bin/qhost)" ] ||
		fail 'the login shell of qhost-control is not a link to qhost'
	if docker exec "$host" id -nG qhost-control | tr ' ' '\n' | grep -qx qhost; then fail 'qhost-control is in the group qhost'; fi
	[ "$(docker exec "$host" stat -c '%U:%G %a' "$cs_file")" = 'root:root 644' ] || fail "the key file: $(docker exec "$host" stat -c '%U:%G %a' "$cs_file" 2>&1)"
	docker exec "$host" test -f /etc/tmpfiles.d/qhost-control.conf || fail 'the rule of the channel of the control stations is missing'
	wait_for 'the channel of the control stations' 20 docker exec "$host" sh -c 'ls /run/qhost-control | grep -q sock'
	step 'the account of the control stations that propose is made alike, with a key file of its own and a channel of its own'
	[ "$(docker exec "$host" getent passwd qhost-control-propose | cut -d: -f7)" = /usr/local/bin/qhost-control-shell ] ||
		fail "the shell of qhost-control-propose: $(docker exec "$host" getent passwd qhost-control-propose 2>&1)"
	if docker exec "$host" id -nG qhost-control-propose | tr ' ' '\n' | grep -qxE 'qhost|docker|qhost-control'; then fail 'qhost-control-propose is in a group of another account'; fi
	[ "$(docker exec "$host" stat -c '%U:%G %a' /var/lib/qhost-control-propose/.ssh/authorized_keys)" = 'root:root 644' ] ||
		fail "the key file of the control stations that propose: $(docker exec "$host" stat -c '%U:%G %a' /var/lib/qhost-control-propose/.ssh/authorized_keys 2>&1)"
	docker exec "$host" test -f /etc/tmpfiles.d/qhost-control-propose.conf || fail 'the rule of the channel of the control stations that propose is missing'
	wait_for 'the channel of the control stations that propose' 20 docker exec "$host" sh -c 'ls /run/qhost-control-propose | grep -q sock'
	docker exec "$host" systemctl start "$(ssh_unit)" || fail 'cannot start sshd'

	step 'a station added by hand reads status and usage over SSH'
	docker exec -u "$admin" "$host" sh -ec "rm -f $cs_key $cs_key.pub && ssh-keygen -q -t ed25519 -N '' -C e2e-station -f $cs_key" || fail 'cannot make the key of the station'
	cs_pub=$(docker exec "$host" cut -d' ' -f1,2 "$cs_key.pub")
	cs_body=${cs_pub#* }
	printf '%s\n%s\n' '# kept by the administrator' \
		"restrict,command=\"/usr/local/bin/qhost control serve e2e-station\" $cs_pub e2e probe" |
		docker exec -i "$host" sh -c "cat >>$cs_file" || fail 'cannot add the line of the station'
	wait_for 'the station to read the status over SSH' 20 control_answers status '"version":"[^"]*0.2.0'
	control_answers usage '"result"' || fail "usage over SSH: $(control_asks usage)"

	step 'a question that changes something or lies outside the list is refused as not-allowed'
	for q in notify.add log.list host.record; do
		control_asks "$q" | tr -d ' \n' | grep -q '"ok":false.*"code":"not-allowed"' || fail "the question $q was not refused: $(control_asks "$q")"
	done

	step 'the station that was there before keeps the role read: it may not propose, and the list says read'
	out=$(printf '{"v":1,"question":"station.propose","args":{"action":"group.create","args":["e2e-nogroup"]}}\n' | control_ssh "$cs_target" 2>&1)
	printf '%s' "$out" | tr -d ' \n' | grep -q '"ok":false.*"code":"not-allowed"' || fail "the station of the role read was not refused a proposal: $out"
	as_admin 'qhost --output json control list' | jq -e '.[] | select(.id == "e2e-station") | .role == "read"' >/dev/null ||
		fail "the list does not show the station as role read: $(as_admin 'qhost --output json control list')"

	step 'no shell opens, with or without a command'
	for cmd in '' id sh; do
		out=$(printf 'echo SHELL-REACHED\nid\n' | control_ssh -tt "$cs_target" $cmd 2>&1) || true
		if printf '%s' "$out" | grep -q -e 'uid=' -e 'SHELL-REACHED'; then fail "a command ran for the station with '$cmd': $out"; fi
	done

	step 'qhost control list shows the station with fingerprint and latest access without sudo and never the key'
	out=$(as_admin 'qhost --output json control list' | tr -d ' \n') || fail 'qhost control list failed'
	fp=$(docker exec "$host" ssh-keygen -lf "$cs_key.pub" | cut -d' ' -f2)
	printf '%s' "$out" | grep -q '"id":"e2e-station"' || fail "the list lacks the station: $out"
	printf '%s' "$out" | grep -qF "\"fingerprint\":\"$fp\"" || fail "the list lacks the fingerprint $fp: $out"
	printf '%s' "$out" | grep -q '"last_access":"20' || fail "the list lacks the latest access: $out"
	if printf '%s' "$out" | grep -qF "$cs_body"; then fail "the list shows the key: $out"; fi
	as_admin 'qhost --output json audit --action control.status --limit 100' | tr -d ' \n' | grep -q '"station":"e2e-station"' ||
		fail 'the action log does not name the station'

	step 'sudo qhost control remove needs root and --confirm, ignores an unknown id and locks the station out at once'
	sum=$(docker exec "$host" sha256sum "$cs_file")
	if out=$(as_admin 'qhost control remove e2e-station --confirm 2>&1'); then fail "remove without root succeeded: $out"; fi
	if out=$(as_admin 'sudo qhost control remove e2e-station 2>&1'); then fail "remove without --confirm succeeded: $out"; else
		rc=$?
		[ "$rc" -eq 2 ] || fail "remove without --confirm ended with the code $rc, want 2: $out"
	fi
	printf '%s' "$out" | grep -qF 'station-remove e2e-station' || fail "remove without --confirm does not show its command: $out"
	if out=$(as_admin 'sudo qhost control remove no-such-station --confirm 2>&1'); then fail "an unknown id was removed: $out"; fi
	[ "$(docker exec "$host" sha256sum "$cs_file")" = "$sum" ] || fail 'a refused or empty removal changed the key file'
	control_answers status '"version"' || fail 'the station lost access before the removal'
	out=$(as_admin 'sudo qhost control remove e2e-station --confirm 2>&1') || fail "remove failed: $out"
	if control_asks status | grep -q '"ok":true'; then fail 'the removed station still reads the status'; fi
	if control_ssh "$cs_target" </dev/null >/dev/null 2>&1; then fail 'the key of the removed station is still accepted'; fi
	docker exec "$host" grep -qx '# kept by the administrator' "$cs_file" || fail 'the removal changed a line of the administrator'
	if docker exec "$host" grep -q 'e2e-station' "$cs_file"; then fail 'a line of the station is left'; fi
	[ "$(docker exec "$host" stat -c '%U:%G %a' "$cs_file")" = 'root:root 644' ] || fail 'the removal changed owner or mode of the key file'
	if as_admin 'qhost --output json control list' | grep -q e2e-station; then fail 'the list still shows the removed station'; fi
	host_audit_rows | grep -q 'control.remove' || fail 'the action log lacks the removal'
	docker exec "$host" rm -f "$cs_key" "$cs_key.pub"
	log "scenario: the control station read over SSH, was refused the rest and shells, and was locked out by remove: $out"
}

# helper_raw sends the request $2 to the socket of the root helper as the user $1 and prints the answer.
helper_raw() {
	printf '%s' "$2" | docker exec -i -u "$1" "$host" perl -MIO::Socket::UNIX -e '
		my $s = IO::Socket::UNIX->new(Peer => "/run/qhost-helper.sock") or die "connect: $!\n";
		local $/; my $req = <STDIN>; print $s $req; $s->shutdown(1); print <$s>;'
}

# login_listed succeeds when host auth-events, run without root, lists a successful login of $1 with the key
# fingerprint $2 that was not for root.
login_listed() {
	as_admin 'qhost --output json host auth-events --since 10m' |
		jq -e --arg u "$1" --arg fp "$2" '[.[] | select(.user == $u and .success == true and .root == false and .fingerprint == $fp)] | length >= 1' >/dev/null
}

# sw_event_listed succeeds when host security show, run without root, lists a login-new-origin of the user $1 from the
# address $2 whose origin is known now when $3 is true, else not known.
sw_event_listed() {
	as_admin 'qhost --output json host security show' |
		jq -e --arg u "$1" --arg a "$2" --argjson k "${3:-false}" \
			'[.[] | select(.kind == "login-new-origin" and .user == $u and .address == $a and .known == $k)] | length == 1' >/dev/null
}

# bi_suspected succeeds when host security show lists an open suspicion of a break-in of the user $1 from the address $2.
bi_suspected() {
	as_admin 'qhost --output json host security show' |
		jq -e --arg u "$1" --arg a "$2" '[.[] | select(.kind == "break-in-suspicion" and .user == $u and .address == $a)] | length == 1' >/dev/null
}

# scenario_security_watch proves the security watch of the host service after the update. The watch looks once a
# minute, and its first look only learns the logins there are, so a login that falls into that look raises nothing:
# each try logs in from another address of the loopback range, bound with -b since the kernel would pick 127.0.0.1 as
# the source (a login from loopback is no reason to leave it out), and
# waits for the report, and the third try without one fails. The report shows in host security show without root and
# on the page Unusual activity, whose key marks the origin as known after the question with the exact sudo command.
scenario_security_watch() {
	sw_user=e2e-watchprobe
	step 'host security show answers without root'
	wait_for 'host security show to answer' 60 as_admin 'qhost host security show'

	step 'a login from an address that never logged in before is reported by the watch'
	ensure_user "$sw_user"
	docker exec "$host" usermod -p '*' "$sw_user" || fail "cannot unlock the account $sw_user for a key login"
	pub=$(as_admin "ssh-keygen -y -f /home/$admin/.ssh/id_ed25519") || fail "cannot read the public key of $admin: $pub"
	printf '%s\n' "$pub" | docker exec -i "$host" sh -ec "
		install -d -m 700 -o $sw_user -g $sw_user /home/$sw_user/.ssh
		cat >/home/$sw_user/.ssh/authorized_keys
		chown $sw_user:$sw_user /home/$sw_user/.ssh/authorized_keys
		chmod 600 /home/$sw_user/.ssh/authorized_keys" || fail "cannot write authorized_keys of $sw_user"
	sw_try=1 sw_addr=
	while :; do
		sw_addr=127.0.0.$((sw_try + 1))
		as_admin "ssh -o BatchMode=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o IdentitiesOnly=yes -b $sw_addr -i /home/$admin/.ssh/id_ed25519 $sw_user@$sw_addr true" ||
			fail "the SSH login of $sw_user from $sw_addr failed"
		# A subshell: wait_for ends the shell it runs in when the report stays away.
		if (wait_for "the report of the login from $sw_addr" 75 sw_event_listed "$sw_user" "$sw_addr") 2>/dev/null; then
			break
		fi
		[ "$sw_try" -lt 3 ] || fail "the watch did not report the login of $sw_user from $sw_addr: $(as_admin 'qhost --output json host security show 2>&1')"
		sw_try=$((sw_try + 1))
	done
	out=$(as_admin 'qhost --output json host security show 2>&1') || fail "host security show failed: $out"
	printf '%s' "$out" | jq -e --arg a "$sw_addr" '[.[] | select(.kind == "login-new-origin" and .address == $a)] | length == 1' >/dev/null ||
		fail "the login from $sw_addr is not reported exactly once: $out"
	if as_admin "qhost host security known $sw_addr 2>&1"; then fail 'host security known worked without sudo'; fi

	step 'the page Unusual activity lists the login, and its key marks the origin as known after the question with the command'
	tui_log=$work/tui-security-watch-screens.log
	: >"$tui_log"
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area security/anomalies
	tui_wait 'WHAT HAPPENED' 15
	tui_send /
	tui_type "$sw_addr"
	tui_send Enter
	tui_wait 'login from a new place' 15
	tui_wait_action 'mark known' 10
	tui_send M
	tui_wait 'Mark as known' 10
	tui_has "sudo qhost host security known $sw_addr --output json" || fail "the question does not show the command: $(tui_screen)"
	tui_send y
	tui_wait "$sw_addr is a known place now." 30
	wait_for "host security show to list $sw_addr as known" 30 sw_event_listed "$sw_user" "$sw_addr" true
	out=$(as_admin 'qhost --output json audit --action security.change --limit 20 2>&1') || fail "qhost audit for security.change failed: $out"
	printf '%s' "$out" | jq -e '[.[] | select(.result == "success")] | length >= 1' >/dev/null || fail "the action log lacks the marking of the origin: $out"
	tui_send Escape
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true

	step 'failed logins and then a successful one from the same address are exactly one suspicion of a break-in'
	bi_addr=127.0.0.20
	bi_ssh="ssh -o BatchMode=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o IdentitiesOnly=yes -b $bi_addr -i /home/$admin/.ssh/id_ed25519"
	# Only a refused password is a failed login to sshd; a refused key of an unknown account leaves no such line. Two
	# connections with five tries each stay below the penalty with which a newer sshd refuses an address.
	docker exec "$host" sh -ec "printf '#!/bin/sh\necho wrong\n' >/usr/local/bin/e2e-askpass; chmod 755 /usr/local/bin/e2e-askpass"
	for _ in 1 2; do
		if as_admin "SSH_ASKPASS=/usr/local/bin/e2e-askpass SSH_ASKPASS_REQUIRE=force ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o PubkeyAuthentication=no -o PreferredAuthentications=password -o NumberOfPasswordPrompts=5 -b $bi_addr $sw_user@$bi_addr true 2>/dev/null"; then
			fail 'a login with a wrong password succeeded'
		fi
	done
	docker exec "$host" rm -f /usr/local/bin/e2e-askpass
	as_admin "$bi_ssh $sw_user@$bi_addr true" || fail "the SSH login of $sw_user from $bi_addr failed"
	wait_for "the suspicion of a break-in from $bi_addr" 150 bi_suspected "$sw_user" "$bi_addr"
	out=$(as_admin 'qhost --output json host security show 2>&1') || fail "host security show failed: $out"
	printf '%s' "$out" | jq -e --arg a "$bi_addr" '[.[] | select(.kind == "break-in-suspicion" and .address == $a)] | length == 1' >/dev/null ||
		fail "the login from $bi_addr is not one suspicion: $out"
	bi_id=$(printf '%s' "$out" | jq -r --arg a "$bi_addr" '.[] | select(.kind == "break-in-suspicion" and .address == $a) | .id')
	if as_admin "qhost host security clear $bi_id 'e2e test' 2>&1"; then fail 'host security clear worked without sudo'; fi
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area security/anomalies
	tui_wait 'BREAK-IN SUSPECTED' 15
	tui_send /
	tui_type "$bi_addr"
	tui_send Enter
	tui_wait_action 'clear suspicion' 10
	tui_send x
	tui_wait 'Clear suspicion' 10
	tui_type 'e2e test'
	tui_send C-s
	tui_wait 'sudo qhost host security clear --output json' 10
	tui_send y
	tui_wait 'is cleared.' 30
	tui_send Escape
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true
	if bi_suspected "$sw_user" "$bi_addr"; then fail 'the suspicion is still listed after it was cleared'; fi
	docker exec "$host" userdel -r "$sw_user" >/dev/null 2>&1 || true
	scenario_security_traces
	scenario_program_check
	log "scenario: the watch reported the login of $sw_user from $sw_addr (try $sw_try), the page listed it and marked its origin as known through sudo"
}

# pt_found prints how many open findings host security show lists for the file $1.
pt_found() {
	as_admin 'qhost --output json host security show' |
		jq -r --arg p "$1" '[.[] | select(.kind == "autostart-added" and .detail == $p)] | length'
}

pt_reported() { [ "$(pt_found "$1")" = 1 ]; }

# scenario_security_traces proves that the watch reports a service somebody set up by hand, once, and nothing that a
# package or qhost brought. A look at the traces runs when the host service starts and every few minutes, so a restart
# saves the wait.
scenario_security_traces() {
	pt_unit=/etc/systemd/system/e2e-by-hand.service
	case $host_os in rocky*) pt_install='rpm -i /var/lib/qhost-e2e/traces/e2e-packaged.rpm' pt_remove='rpm -e e2e-packaged' ;;
	*) pt_install='dpkg -i /var/lib/qhost-e2e/traces/e2e-packaged.deb' pt_remove='dpkg -P e2e-packaged' ;;
	esac

	step 'a service set up by hand is exactly one finding; a package and an action of qhost are none'
	docker exec "$host" sh -ec "$pt_install >/dev/null" || fail 'cannot install the package with a unit and a cron job'
	out=$(as_admin "sudo qhost --output json host apply updates.auto-setup security no-reboot mon 03:00 local --confirm 2>&1") ||
		fail "updates.auto-setup failed: $out"
	pt_change=$(json_value "$(printf '%s' "$out" | tr -d ' \n')" journal_id)
	docker exec "$host" sh -ec "printf '[Unit]\nDescription=e2e by hand\n[Service]\nExecStart=/bin/true\n' >$pt_unit" || fail "cannot write $pt_unit"
	docker exec "$host" systemctl restart qhost || fail 'cannot restart the host service'
	wait_for "the finding of $pt_unit" 90 pt_reported "$pt_unit"
	out=$(as_admin 'qhost --output json host security show 2>&1') || fail "host security show failed: $out"
	printf '%s' "$out" | jq -e '[.[] | select((.kind == "autostart-added" or .kind == "root-access-added") and
		(.detail | test("e2e-packaged|apt-daily|dnf-automatic|unattended")))] | length == 0' >/dev/null ||
		fail "a package or an action of qhost is a finding: $out"
	pt_id=$(printf '%s' "$out" | jq -r --arg p "$pt_unit" '.[] | select(.kind == "autostart-added" and .detail == $p) | .id')

	step 'after a restart the finding is still one, and only sudo marks it as known'
	docker exec "$host" systemctl restart qhost || fail 'cannot restart the host service'
	wait_for 'host security show to answer' 60 as_admin 'qhost host security show'
	pt_reported "$pt_unit" || fail "the finding of $pt_unit is not listed exactly once after a restart"
	if as_admin "qhost host security accept $pt_id 2>&1"; then fail 'host security accept worked without sudo'; fi
	as_admin "sudo qhost host security accept $pt_id" || fail 'host security accept failed'
	[ "$(pt_found "$pt_unit")" = 0 ] || fail 'the finding is still listed after it was accepted'

	out=$(as_admin "sudo qhost --output json host undo $pt_change --confirm 2>&1") || fail "host undo of updates.auto-setup failed: $out"
	docker exec "$host" sh -ec "$pt_remove >/dev/null; rm -f $pt_unit /etc/cron.d/e2e-packaged; systemctl daemon-reload" || fail 'cannot remove the unit and the package'
}

pc_result=/var/lib/qhost-program-check/result.json

# pc_idle succeeds when no comparison of the installed programs runs or waits for its turn.
pc_idle() {
	! docker exec "$host" systemctl show -p ActiveState -p Job qhost-program-check.service |
		grep -qE '^(ActiveState=(activating|deactivating)|Job=[1-9])'
}

# pc_started prints when the last comparison that is over started, nothing without one.
pc_started() {
	docker exec "$host" cat "$pc_result" 2>/dev/null | jq -r 'select(.outcome != "started") | .started'
}

pc_newer() {
	pc_now=$(pc_started)
	[ -n "$pc_now" ] && [ "$pc_now" != "$1" ]
}

# pc_run compares the installed programs now and restarts the host service, which evaluates the result when it starts.
pc_run() {
	wait_for 'no comparison to be under way' 600 pc_idle
	pc_before=$(pc_started)
	sleep 1
	as_admin 'sudo qhost host security check >/dev/null' || fail 'host security check failed'
	wait_for 'the comparison of the installed programs' 900 pc_newer "$pc_before"
	docker exec "$host" cat "$pc_result" | jq -e '.outcome == "complete" or .outcome == "incomplete"' >/dev/null ||
		fail "the comparison did not get through: $(docker exec "$host" cat "$pc_result")"
	docker exec "$host" systemctl restart qhost || fail 'cannot restart the host service'
	wait_for 'host security show to answer' 60 as_admin 'qhost host security show'
}

# pc_ids prints the IDs of the open findings of the program of the test package.
pc_ids() {
	as_admin 'qhost --output json host security show' |
		jq -r '.[] | select(.kind == "program-changed" and (.detail | startswith("/usr/bin/e2e-program "))) | .id'
}

pc_found() { [ "$(pc_ids | grep -c .)" = "$1" ]; }

# scenario_program_check proves that the daily comparison finds a changed program of a package once, that a package
# update is no finding and that only sudo marks a finding as known. The host of the test may hold other programs that
# differ from their packages already; only the own test package counts here.
scenario_program_check() {
	case $host_os in rocky*) pc_v1='rpm -i /var/lib/qhost-e2e/traces/e2e-program_1.0.rpm' pc_v2='rpm -U /var/lib/qhost-e2e/traces/e2e-program_2.0.rpm' pc_remove='rpm -e e2e-program' ;;
	*) pc_v1='dpkg -i /var/lib/qhost-e2e/traces/e2e-program_1.0.deb' pc_v2='dpkg -i /var/lib/qhost-e2e/traces/e2e-program_2.0.deb' pc_remove='dpkg -P e2e-program' ;;
	esac
	pc_tamper="printf '#!/bin/sh\necho tampered\n' >/usr/bin/e2e-program"

	step 'the first comparison learns, and an update of a package is no finding'
	docker exec "$host" sh -ec "$pc_v1 >/dev/null" || fail 'cannot install the package with a program'
	pc_run
	docker exec "$host" sh -ec "$pc_v2 >/dev/null" || fail 'cannot update the package with a program'
	pc_run
	pc_found 0 || fail 'an installed or updated package is a finding'

	step 'a changed program is one finding with its package, also after another comparison, and only sudo marks it as known'
	docker exec "$host" sh -ec "$pc_tamper" || fail 'cannot change the program'
	pc_run
	wait_for 'the finding of the changed program' 90 pc_found 1
	pc_run
	pc_found 1 || fail 'the changed program is not listed exactly once after another comparison'
	out=$(as_admin 'qhost --output json host security show 2>&1') || fail "host security show failed: $out"
	printf '%s' "$out" | jq -e '([.[] | select(.kind == "program-changed" and .detail == "/usr/bin/e2e-program (package e2e-program)")] | length == 1)
		and ([.[] | select(.kind == "program-check")] | length == 1)' >/dev/null ||
		fail "show does not list the program with its package and the last comparison: $out"
	pc_id=$(pc_ids)
	if as_admin "qhost host security accept $pc_id 2>&1"; then fail 'host security accept worked without sudo'; fi
	as_admin "sudo qhost host security accept $pc_id" || fail 'host security accept failed'
	pc_run
	pc_found 0 || fail 'the accepted program is listed again'

	docker exec "$host" sh -ec "$pc_remove >/dev/null" || fail 'cannot remove the package with a program'
}

# probe_unit is the temporary probe instance of the helper unit.
probe_instance=probe
probe_unit="qhost-helper@${probe_instance}.service"

# probe_denied succeeds when the journal of the probe instance of the helper unit shows the denied write $1.
probe_denied() {
	docker exec "$host" journalctl --no-pager -o cat -u "$probe_unit" | grep -qx "denied $1"
}

# scenario_root_helper proves the root helper after the update: its socket listens for root and the user qhost only,
# an unknown task and input outside a schema are refused at the socket, an SSH login on the host shows in
# host auth-events with its user, success and key fingerprint, host ssh-keys lists the fingerprint of the key and
# no key text, each run is an entry of the action log of the host service without the answer, and the sandbox of the
# helper unit refuses writes below /etc, /var/lib and the homes. The probe is a temporary instance of the unit whose
# program a drop-in replaces; the drop-in goes before the checks.
scenario_root_helper() {
	step 'the update set up the root helper: its socket listens and only root and the user qhost may connect'
	[ "$(docker exec "$host" systemctl is-active qhost-helper.socket)" = active ] || fail 'the socket of the root helper is not active after the update'
	[ "$(docker exec "$host" systemctl is-enabled qhost-helper.socket)" = enabled ] || fail 'the socket of the root helper is not enabled'
	[ "$(docker exec "$host" systemctl is-active qhost-program-check.timer)" = active ] || fail 'the timer of the comparison of the installed programs is not active after the update'
	[ "$(docker exec "$host" systemctl is-enabled qhost-program-check.timer)" = enabled ] || fail 'the timer of the comparison of the installed programs is not enabled'
	[ "$(docker exec "$host" stat -c %U:%G:%a /run/qhost-helper.sock)" = qhost:qhost:600 ] ||
		fail "the helper socket is $(docker exec "$host" stat -c %U:%G:%a /run/qhost-helper.sock), want qhost:qhost:600"
	[ "$(docker exec "$host" systemctl is-active qhost-station-runner.socket)" = active ] || fail 'the socket of the station runner is not active after the update'
	[ "$(docker exec "$host" systemctl is-enabled qhost-station-runner.socket)" = enabled ] || fail 'the socket of the station runner is not enabled'
	[ "$(docker exec "$host" stat -c %U:%G:%a /run/qhost-station-runner.sock)" = qhost:qhost:600 ] || fail 'the socket of the station runner is not of qhost alone'
	[ "$(docker exec "$host" systemctl is-active qhost-station-runner-net.socket)" = active ] || fail 'the socket of the station runner with network is not active after the update'
	[ "$(docker exec "$host" systemctl is-enabled qhost-station-runner-net.socket)" = enabled ] || fail 'the socket of the station runner with network is not enabled'
	[ "$(docker exec "$host" stat -c %U:%G:%a /run/qhost-station-runner-net.sock)" = qhost:qhost:600 ] || fail 'the socket of the station runner with network is not of qhost alone'
	[ "$(docker exec "$host" systemctl is-active qhost-break-in-reaction.socket)" = active ] || fail 'the socket of the reaction to a break-in is not active after the update'
	[ "$(docker exec "$host" systemctl is-enabled qhost-break-in-reaction.socket)" = enabled ] || fail 'the socket of the reaction to a break-in is not enabled'
	[ "$(docker exec "$host" stat -c %U:%G:%a /run/qhost-break-in-reaction.sock)" = qhost:qhost:600 ] || fail 'the socket of the reaction to a break-in is not of qhost alone'
	out=$(as_admin 'qhost --output json host security reaction show 2>&1') || fail "host security reaction show failed: $out"
	[ "$(printf '%s' "$out" | jq -r '.reaction')" = off ] || fail "the automatic reaction is not off after the update: $out"
	if docker exec "$host" test -e /etc/qhost/station-permissions.json; then fail 'the update permits a control station something'; fi
	if helper_raw "$admin" '{"task":"ssh-keys"}' >/dev/null 2>&1; then fail 'a user outside root and qhost reached the root helper'; fi

	step 'the helper refuses an unknown task and input outside the schema of its task'
	out=$(helper_raw root '{"task":"invented-task"}') || fail "no answer to an unknown task: $out"
	printf '%s' "$out" | grep -q '"error":"unknown-task"' || fail "an unknown task was not refused as unknown-task: $out"
	out=$(helper_raw root '{"task":"ssh-keys","args":{"path":"/etc/shadow"}}') || fail "no answer to a foreign input: $out"
	printf '%s' "$out" | grep -q '"error":"invalid-request"' || fail "an input outside the schema was not refused: $out"
	out=$(helper_raw root '{"task":"auth-events","args":{"since":1}}') || fail "no answer to a time out of range: $out"
	printf '%s' "$out" | grep -q '"error":"invalid-request"' || fail "a time beyond 31 days was not refused: $out"

	step 'an SSH login on the host shows in host auth-events with user, success and key fingerprint, and host ssh-keys lists the key without its text'
	ensure_user e2e-sshprobe
	docker exec "$host" usermod -p '*' e2e-sshprobe || fail 'cannot unlock the account e2e-sshprobe for a key login'
	pub=$(as_admin "ssh-keygen -y -f /home/$admin/.ssh/id_ed25519") || fail "cannot read the public key of $admin: $pub"
	keyfp=$(printf '%s\n' "$pub" | as_admin 'ssh-keygen -lf -' | cut -d ' ' -f 2)
	keybody=$(printf '%s' "$pub" | cut -d ' ' -f 2)
	case $keyfp in SHA256:*) ;; *) fail "no fingerprint of the test key: $keyfp" ;; esac
	printf '%s\n' "$pub" | docker exec -i "$host" sh -ec '
		install -d -m 700 -o e2e-sshprobe -g e2e-sshprobe /home/e2e-sshprobe/.ssh
		cat >/home/e2e-sshprobe/.ssh/authorized_keys
		chown e2e-sshprobe:e2e-sshprobe /home/e2e-sshprobe/.ssh/authorized_keys
		chmod 600 /home/e2e-sshprobe/.ssh/authorized_keys' || fail 'cannot write authorized_keys of e2e-sshprobe'
	wait_for 'sshd to run' 30 docker exec "$host" systemctl is-active --quiet "$(ssh_unit)"
	as_admin "ssh -o BatchMode=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o IdentitiesOnly=yes -i /home/$admin/.ssh/id_ed25519 e2e-sshprobe@127.0.0.1 true" ||
		fail 'the SSH login of e2e-sshprobe on the host failed'
	wait_for 'the login to show in host auth-events' 30 login_listed e2e-sshprobe "$keyfp"
	out=$(as_admin 'qhost host auth-events --since 10m 2>&1') || fail "host auth-events failed: $out"
	if printf '%s' "$out" | grep -qF -- "$keybody"; then fail "host auth-events shows the key: $out"; fi
	out=$(as_admin 'qhost --output json host ssh-keys 2>&1') || fail "host ssh-keys without sudo failed: $out"
	printf '%s' "$out" | jq -e --arg fp "$keyfp" '[.[] | select(.user == "e2e-sshprobe" and .fingerprint == $fp)] | length == 1' >/dev/null ||
		fail "host ssh-keys does not list the fingerprint of the key of e2e-sshprobe: $out"
	if printf '%s' "$out" | grep -qF -- "$keybody"; then fail "host ssh-keys shows the key text: $out"; fi
	docker exec "$host" userdel -r e2e-sshprobe >/dev/null 2>&1 || true

	step 'each run is an entry of the action log of the host service with its task and result, and neither the log nor the helper unit holds the answer'
	for task in auth-events ssh-keys; do
		out=$(as_admin "qhost --output json audit --action helper.$task --limit 50 2>&1") || fail "qhost audit for helper.$task failed: $out"
		printf '%s' "$out" | jq -e '[.[] | select(.result == "success")] | length >= 1' >/dev/null || fail "the action log has no successful helper.$task entry: $out"
	done
	if docker exec "$host" grep -rqF -e e2e-sshprobe -e "$keyfp" /var/lib/qhost/logs; then fail 'the action log of the host service holds the user or the fingerprint'; fi
	out=$(docker exec "$host" journalctl --no-pager -o cat -u 'qhost-helper@*') || fail 'cannot read the journal of the helper units'
	printf '%s' "$out" | grep -qx 'task auth-events: ok' || fail "the journal of the helper does not report the task auth-events: $out"
	if printf '%s' "$out" | grep -qF -e e2e-sshprobe -e "$keyfp"; then fail "the journal of the helper units holds the user or the fingerprint: $out"; fi

	step 'the sandbox of the helper unit refuses a write below /etc, /var/lib and the homes'
	dropin="/run/systemd/system/$probe_unit.d"
	docker exec "$host" sh -ec 'touch /etc/qhost-probe /var/lib/qhost-probe && rm /etc/qhost-probe /var/lib/qhost-probe' ||
		fail 'root cannot write below /etc and /var/lib outside the sandbox, so the probe proves nothing'
	docker exec -i "$host" sh -ec "mkdir -p $dropin && cat >$dropin/probe.conf" <<'EOF' || fail 'cannot write the probe drop-in'
[Service]
Type=oneshot
RuntimeMaxSec=infinity
StandardInput=null
StandardOutput=journal
ExecStart=
ExecStart=/bin/sh -c 'for p in /etc/qhost-probe /var/lib/qhost-probe /root/qhost-probe; do if touch "$$p" 2>/dev/null; then echo "wrote $$p"; else echo "denied $$p"; fi; done'
EOF
	started=0
	docker exec "$host" sh -ec "systemctl daemon-reload && systemctl start $probe_unit" || started=1
	for p in /etc /var/lib /root; do wait_for "the probe to report the write below $p" 30 probe_denied "$p/qhost-probe"; done
	out=$(docker exec "$host" journalctl --no-pager -o cat -u "$probe_unit")
	docker exec "$host" sh -ec "rm -rf $dropin && systemctl daemon-reload && systemctl reset-failed $probe_unit" >/dev/null 2>&1 || true
	[ "$started" = 0 ] || fail "the probe instance did not run: $out"
	if printf '%s' "$out" | grep -q '^wrote '; then fail "the sandbox of the helper unit let a write through: $out"; fi
	for f in /etc/qhost-probe /var/lib/qhost-probe /root/qhost-probe; do
		if docker exec "$host" test -e "$f"; then fail "the probe left $f"; fi
	done
	if docker exec "$host" test -e "$dropin"; then fail 'the probe drop-in is still there'; fi
	log "scenario: root helper: socket qhost:qhost 0600, unknown task refused, login and key fingerprint read, sandbox refused the writes: $(printf '%s' "$out" | tr '\n' ' ')"
}

# refuse_update requires that sudo qhost update fails for the release $1 and that program, units, version and
# both service processes stay as they were.
refuse_update() {
	before=$(installed_sum) hpid=$(service_pid qhost) hentered=$(service_entered qhost) pid=$(service_pid) entered=$(service_entered)
	if out=$(as_admin 'sudo qhost update --yes --confirm 2>&1'); then fail "update accepted a tampered release: $out"; fi
	[ "$(installed_sum)" = "$before" ] || fail 'a refused update changed the installation'
	[ "$(service_pid qhost)" = "$hpid" ] && [ "$(service_entered qhost)" = "$hentered" ] || fail 'a refused update restarted the host service'
	[ "$(service_pid)" = "$pid" ] && [ "$(service_entered)" = "$entered" ] || fail 'a refused update restarted the deploy service'
	docker exec "$host" qhost version 2>&1 | grep -q v0.2.0 || fail 'a refused update changed the version'
	service_serving || fail 'the services do not answer after a refused update'
	log "scenario: tampered release $1 refused, installation unchanged: $out"
}
