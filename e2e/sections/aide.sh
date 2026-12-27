#!/bin/sh
# Section aide: the recipe aide with the packages of the local package source (see base.Dockerfile) and the daily look
# for changed system files with its unit under the real systemd. The first run, started with sudo qhost host security
# check-files, only makes the stored state. An update of a package and a change through qhost host apply lead to no
# message; two files changed by hand in one folder and a new one lead to exactly one message to a channel and to groups
# in qhost host security show, a second run sends nothing more, and sudo accepts a group and a file. Removing the recipe
# takes its configuration and database away and unmasks the timer of the package again. The section installs what it
# needs itself and purges every package it brought, so the host has the packages it had before. It needs install.
# Sourced by run.sh; defines only functions and constants.

aide_result=/var/lib/qhost-aide/result.json
aide_dir=/etc/e2e-aide
aide_own=/etc/e2e-aide-own

# aide_packages prints the packages the host knows, on Debian also those with configuration files left, sorted.
aide_packages() {
	case $host_os in
	rocky*) docker exec "$host" rpm -qa --queryformat '%{NAME}\n' | grep -vx gpg-pubkey | sort -u ;;
	*) docker exec "$host" dpkg-query -W -f '${db:Status-Abbrev} ${Package}\n' | awk '$1 != "un" { print $2 }' | sort ;;
	esac
}

# aide_purge removes every package that was not there at the start of the section and what AIDE leaves.
aide_purge() {
	aide_extra=$(aide_packages | comm -13 "$work/aide-packages" -)
	if [ -n "$aide_extra" ]; then
		# The names go unquoted on purpose: one argument per package.
		case $host_os in
		rocky*) docker exec "$host" rpm -e $aide_extra >/dev/null || return 1 ;;
		*) docker exec "$host" env DEBIAN_FRONTEND=noninteractive apt-get purge -y -q $aide_extra >/dev/null || return 1 ;;
		esac
	fi
	docker exec "$host" rm -rf /etc/aide /etc/aide.conf /etc/aide.conf.rpmsave /var/lib/aide /var/log/aide
}

# aide_idle succeeds when no look for changed system files runs or waits for its turn.
aide_idle() {
	! docker exec "$host" systemctl show -p ActiveState -p Job qhost-file-check.service |
		grep -qE '^(ActiveState=(activating|deactivating)|Job=[1-9])'
}

# aide_started prints when the last look that is over started, nothing without one.
aide_started() {
	docker exec "$host" cat "$aide_result" 2>/dev/null | jq -r 'select(.outcome != "started") | .started'
}

aide_newer() {
	aide_now=$(aide_started)
	[ -n "$aide_now" ] && [ "$aide_now" != "$1" ]
}

# aide_run looks now, requires a complete result and restarts the host service, which evaluates it when it starts.
aide_run() {
	wait_for 'no look for changed system files to be under way' 600 aide_idle
	aide_before=$(aide_started)
	sleep 1
	out=$(as_admin 'sudo qhost host security check-files 2>&1') || fail "host security check-files failed: $out"
	wait_for 'the look for changed system files' 900 aide_newer "$aide_before"
	docker exec "$host" cat "$aide_result" | jq -e '.outcome == "complete"' >/dev/null ||
		fail "the look for changed system files is not complete: $(docker exec "$host" cat "$aide_result"; docker exec "$host" journalctl -u qhost-file-check.service -n 30 --no-pager -o cat)"
	docker exec "$host" systemctl restart qhost || fail 'cannot restart the host service'
	wait_for 'host security show to answer' 60 as_admin 'qhost host security show'
}

# aide_open prints the number of open changes of the last result.
aide_open() { docker exec "$host" cat "$aide_result" | jq -r '.open'; }

# aide_shown prints the rows of the changed system files of host security show as JSON.
aide_shown() {
	as_admin 'qhost --output json host security show' | jq -c '[.[] | select(.kind == "system-files-changed")]'
}

# aide_messages prints how many messages of changed system files the webhook receiver got.
aide_messages() {
	docker exec "$prefix-hooks" cat /data/requests.jsonl 2>/dev/null | grep -F '"path":"/notify"' |
		grep -Fc '"X-Qhost-Event":"system-files-changed"' || true
}

aide_got_message() { [ "$(aide_messages)" = "$((aide_sent + 1))" ]; }

# aide_timer prints the state of the timer of the package, "none" without one.
aide_timer() {
	docker exec "$host" systemctl is-enabled "$aide_unit_timer" 2>/dev/null || true
}

# scenario_aide runs the section; see its head.
scenario_aide() {
	case $host_os in
	rocky*) aide_unit_timer=aide-check.timer aide_v1='rpm -i /var/lib/qhost-e2e/traces/e2e-program_1.0.rpm'
		aide_v2='rpm -U /var/lib/qhost-e2e/traces/e2e-program_2.0.rpm' aide_remove_program='rpm -e e2e-program' ;;
	*) aide_unit_timer=dailyaidecheck.timer aide_v1='dpkg -i /var/lib/qhost-e2e/traces/e2e-program_1.0.deb'
		aide_v2='dpkg -i /var/lib/qhost-e2e/traces/e2e-program_2.0.deb' aide_remove_program='dpkg -P e2e-program' ;;
	esac
	aide_packages >"$work/aide-packages"
	aide_masked_before=$(aide_timer)
	packages_provide_updates || fail 'cannot provide the package source of AIDE'
	docker exec "$host" sh -ec "$aide_v1 >/dev/null
		mkdir -p $aide_dir $aide_own
		echo one >$aide_dir/one
		echo two >$aide_dir/two
		echo old >$aide_own/conf" || fail 'cannot prepare the files of the section'
	aide_sent=$(aide_messages)
	out=$(qd_in "$hook_url
$hook_signing_value
" notify add aide-hook --type webhook --events system-files-changed) || fail "notify add aide-hook failed: $out"

	step 'sudo qhost software install aide switches the timer of the package off'
	flat=$(software_apply install aide "exclude='/usr/share /usr/lib'")
	aide_install_id=$(json_value "$flat" journal_id)
	[ -n "$aide_install_id" ] || fail "software install reports no journal entry: $flat"
	[ "$(aide_timer)" = masked ] || fail "the timer $aide_unit_timer is $(aide_timer) after software install, want masked"
	docker exec "$host" test ! -x /etc/cron.daily/aide || fail 'the cron script of AIDE can still run'

	step 'the first look makes the stored state and reports nothing'
	aide_run
	docker exec "$host" test -e /var/lib/qhost-aide/aide.db || fail 'the first look left no stored state'
	[ "$(docker exec "$host" systemctl show -p Result --value qhost-file-check.service)" = success ] ||
		fail 'the unit of the look for changed system files did not succeed'
	[ "$(aide_open)" = 0 ] || fail "the first look has open changes: $(aide_shown)"

	step 'an update of a package is no finding, and neither is a change through qhost host apply'
	docker exec "$host" sh -ec "$aide_v2 >/dev/null" || fail 'cannot update the package with a program'
	aide_run
	[ "$(aide_open)" = 0 ] || fail "the update of a package is a finding: $(aide_shown)"
	out=$(printf 'new' | as_admin "sudo qhost --output json host apply file.write '$aide_own/conf' system-path --confirm 2>&1") ||
		fail "host apply file.write failed: $out"
	aide_run
	[ "$(aide_open)" = 0 ] || fail "a change through qhost is a finding: $(aide_shown)"
	[ "$(aide_messages)" = "$aide_sent" ] || fail 'a message went out without an unexplained change'

	step 'two files changed by hand in one folder and a new one are one message and two groups'
	docker exec "$host" sh -ec "echo changed >$aide_dir/one; echo changed >$aide_dir/two; echo new >$aide_dir/three" ||
		fail 'cannot change the files by hand'
	aide_run
	wait_for 'the message of the changed system files' 90 aide_got_message
	hook_has /notify system-files-changed "$aide_dir: 2 changed" "$aide_dir: 1 new" ||
		fail "the message does not name the groups: $(docker exec "$prefix-hooks" cat /data/requests.jsonl 2>&1 | tail -n 3)"
	aide_rows=$(aide_shown)
	printf '%s' "$aide_rows" | jq -e --arg d "$aide_dir" '
		([.[] | select(.detail == $d + ": 2 changed")] | length == 1) and ([.[] | select(.detail == $d + ": 1 new")] | length == 1)
		and ([.[] | select(.detail == $d + "/one (changed)" or .detail == $d + "/two (changed)")] | length == 2)' >/dev/null ||
		fail "show does not list the groups and their files: $aide_rows"

	step 'another look sends nothing more, and only sudo accepts a group and a file'
	aide_run
	[ "$(aide_messages)" = "$((aide_sent + 1))" ] || fail 'the second look sent the changes again'
	aide_group=$(aide_shown | jq -r --arg d "$aide_dir: 2 changed" '.[] | select(.detail == $d) | .id')
	aide_file=$(aide_shown | jq -r --arg d "$aide_dir/three (new)" '.[] | select(.detail == $d) | .id')
	if as_admin "qhost host security accept $aide_group 2>&1"; then fail 'host security accept worked without sudo'; fi
	out=$(as_admin "sudo qhost host security accept $aide_group 2>&1") || fail "accepting the group failed: $out"
	out=$(as_admin "sudo qhost host security accept $aide_file 2>&1") || fail "accepting the file failed: $out"
	aide_run
	[ "$(aide_open)" = 0 ] || fail "accepted changes are still open: $(aide_shown)"
	[ "$(aide_shown)" = '[]' ] || fail "show still lists accepted changes: $(aide_shown)"
	[ "$(aide_messages)" = "$((aide_sent + 1))" ] || fail 'a message went out after the changes were accepted'

	step 'sudo qhost software remove takes the configuration and the database away and unmasks the timer'
	software_apply remove aide >/dev/null
	docker exec "$host" test ! -e /etc/qhost-aide.conf || fail 'the configuration of the recipe is left'
	docker exec "$host" test ! -e /var/lib/qhost-aide || fail 'the stored state is left'
	[ "$(aide_timer)" != masked ] || fail "the timer $aide_unit_timer is still masked after software remove, before it was '$aide_masked_before'"
	out=$(qd notify remove aide-hook --yes) || fail "notify remove aide-hook failed: $out"
	aide_purge || fail 'cannot purge what AIDE brought'
	docker exec "$host" sh -ec "$aide_remove_program >/dev/null; rm -rf $aide_dir $aide_own; rm -f /etc/qhost/recipes.json" ||
		fail 'cannot clean up the files of the section'
	packages_reset_updates || fail 'cannot reset the package source'
	log "scenario: aide reported the hand changes once; $aide_install_id and its removal are journaled"
}
