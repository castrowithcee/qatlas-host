#!/bin/sh
# Section packages: the updates of the host through the package manager of its family, with the dummy packages of the
# local package source (see base.Dockerfile and lib/packages.sh): qhost host updates without root lists qhost-e2e-security
# as a security update and qhost-e2e-regular as an ordinary one; sudo qhost host apply packages.upgrade-security installs
# only the named security update and refuses a package that is no security update; packages.upgrade installs the rest;
# no update is listed afterwards, and the journal and the action log name both changes and the person behind sudo. It runs
# on Debian (apt) and on the Rocky Linux hosts (dnf).
# On the Rocky Linux hosts the section also sets up the automatic updates through dnf-automatic with sudo qhost host
# apply: the files of qhost exist and the file of the package is unchanged, systemd reports the days and the time of
# the place Updates of the host for dnf-automatic.timer, the service reads the file of qhost, dnf-automatic with that
# file offers the security update only, a running dnf-automatic-install.timer of the host is switched off by the setup,
# and the undo removes the files, puts the timer back to off and switches that timer on again. The Debian
# host does this in the section host-tui.
# Needs install: the host service, the release and the journal of the host changes.
# Sourced by run.sh; defines only functions and constants.

# packages_listed prints the updates that qhost host updates reads without root, as JSON with every space and line break
# removed.
packages_listed() {
	out=$(as_admin 'qhost --output json host updates 2>&1') || fail "qhost host updates failed: $out"
	printf '%s' "$out" | tr -d ' \n'
}

# scenario_package_updates runs the section; see its head.
scenario_package_updates() {
	packages_provide_updates || fail 'cannot refresh the local package source'
	admin_uid=$(docker exec "$host" id -u "$admin")

	step 'host updates without root lists the security update as such and the regular one'
	flat=$(packages_listed)
	printf '%s' "$flat" | grep -q '"supported":true' || fail "host updates does not support this host: $flat"
	printf '%s' "$flat" | grep -q '"package":"qhost-e2e-security","installed":"[^"]*","available":"[^"]*","security":true' ||
		fail "host updates does not list qhost-e2e-security as a security update: $flat"
	printf '%s' "$flat" | grep -q '"package":"qhost-e2e-regular","installed":"[^"]*","available":"[^"]*","security":false' ||
		fail "host updates does not list qhost-e2e-regular as an ordinary update: $flat"

	step 'packages.upgrade-security installs only the named security update and refuses a package that is none'
	if out=$(as_admin 'sudo qhost host apply packages.upgrade-security qhost-e2e-regular --confirm 2>&1'); then
		fail "packages.upgrade-security took a package that is no security update: $out"
	fi
	[ "$(package_version qhost-e2e-regular)" = 1.0 ] || fail 'the refused security update changed qhost-e2e-regular'
	out=$(as_admin 'sudo qhost --output json host apply packages.upgrade-security qhost-e2e-security --confirm 2>&1') ||
		fail "packages.upgrade-security failed: $out"
	[ "$(package_version qhost-e2e-security)" = 1.1 ] || fail 'qhost-e2e-security was not updated'
	[ "$(package_version qhost-e2e-regular)" = 1.0 ] || fail 'the security update installed qhost-e2e-regular'
	flat=$(packages_listed)
	if printf '%s' "$flat" | grep -q 'qhost-e2e-security'; then fail "host updates still lists qhost-e2e-security: $flat"; fi
	printf '%s' "$flat" | grep -q 'qhost-e2e-regular' || fail "host updates lost qhost-e2e-regular: $flat"

	step 'packages.upgrade installs the rest and no update is listed afterwards'
	out=$(as_admin 'sudo qhost --output json host apply packages.upgrade --confirm 2>&1') || fail "packages.upgrade failed: $out"
	[ "$(package_version qhost-e2e-regular)" = 1.1 ] || fail 'qhost-e2e-regular was not updated'
	flat=$(packages_listed)
	if printf '%s' "$flat" | grep -q '"package":'; then fail "host updates still lists updates: $flat"; fi

	step 'the journal and the action log name both changes and the person behind sudo'
	out=$(as_admin 'sudo qhost --output json host journal 2>&1') || fail "sudo qhost host journal failed: $out"
	flat=$(printf '%s' "$out" | tr -d ' \n')
	for action in packages.upgrade-security packages.upgrade; do
		printf '%s' "$flat" | grep -q "\"action\":\"$action\"" || fail "the journal does not list $action: $out"
	done
	rows=$(host_audit_rows)
	for action in packages\\.upgrade-security packages\\.upgrade; do
		printf '%s' "$rows" | grep -q "\"client_uid\":$admin_uid,\"action\":\"host.change\",\"result\":\"success\"[^}]*\"change\":\"$action[0-9][^}]*\"sudo_uid\":$admin_uid" ||
			fail "the action log does not record $action for uid $admin_uid: $rows"
	done
	packages_reset_updates || fail 'cannot reset the package source'
	log 'scenario: the updates were listed, the security update and then the rest installed through sudo, and the log names the administrator'
}

# scenario_package_auto_updates sets up the automatic updates on a Rocky Linux host (the image has dnf-automatic
# installed with its timer off, so nothing is installed) at the time of the place Updates of the host, with security
# updates only and no restart, and undoes the setup. It does not start the service, which would wait for its turn in
# the line of heavy tasks; dnf-automatic runs once by hand with the file of qhost and without install instead.
scenario_package_auto_updates() {
	[ "$host_os" != debian ] || return 0
	au_timer=dnf-automatic.timer
	au_conf=/etc/dnf/qhost-automatic.conf
	au_package_conf=/etc/dnf/automatic.conf
	au_dropin=/etc/systemd/system/$au_timer.d/50-qhost.conf
	au_service_dropin=/etc/systemd/system/dnf-automatic.service.d/50-qhost.conf
	packages_provide_updates || fail 'cannot refresh the local package source'
	au_place=$(as_admin 'qhost --output json schedule show 2>&1') || fail "qhost schedule show failed: $au_place"
	au_row='[.. | objects | select(.place? == "host-updates")][0]'
	au_start=$(printf '%s' "$au_place" | jq -r "$au_row.start")
	au_days=$(printf '%s' "$au_place" | jq -r "$au_row.days | if type == \"array\" then join(\",\") else . end")
	au_zone=$(printf '%s' "$au_place" | jq -r "$au_row.zone")
	[ -n "$au_start" ] && [ "$au_start" != null ] && [ -n "$au_days" ] && [ "$au_days" != null ] && [ -n "$au_zone" ] ||
		fail "the schedule has no place for the updates of the host: $au_place"
	docker exec "$host" rpm -q dnf-automatic >/dev/null || fail 'dnf-automatic is not installed on the host'
	docker exec "$host" test ! -e "$au_conf" || fail "$au_conf exists before the setup"
	au_sum=$(docker exec "$host" sha256sum "$au_package_conf") || fail "$au_package_conf is missing"
	au_before=$(docker exec "$host" systemctl is-enabled "$au_timer" 2>&1 || true)
	# A variant of the system's service that already runs: the setup must stop and disable it, the undo restore it.
	au_variant=dnf-automatic-install.timer
	docker exec "$host" systemctl enable --now "$au_variant" >/dev/null 2>&1 || fail "cannot switch on $au_variant"

	step 'sudo qhost host apply updates.auto-setup writes the three files of qhost and leaves the file of the package'
	out=$(as_admin "sudo qhost --output json host apply updates.auto-setup security no-reboot '$au_days' '$au_start' '$au_zone' --confirm 2>&1") ||
		fail "updates.auto-setup failed: $out"
	au_id=$(json_value "$(printf '%s' "$out" | tr -d ' \n')" journal_id)
	[ -n "$au_id" ] || fail "updates.auto-setup reports no journal entry: $out"
	for au_file in "$au_conf" "$au_dropin" "$au_service_dropin"; do
		docker exec "$host" test -f "$au_file" || fail "the setup wrote no $au_file"
	done
	au_text=$(docker exec "$host" cat "$au_conf")
	for au_line in 'upgrade_type = security' 'apply_updates = yes' 'reboot = never'; do
		printf '%s\n' "$au_text" | grep -qx "$au_line" || fail "$au_conf lacks '$au_line': $au_text"
	done
	[ "$(docker exec "$host" sha256sum "$au_package_conf")" = "$au_sum" ] || fail "the setup changed $au_package_conf"

	step 'systemd reports the time of the place for dnf-automatic.timer, and the service reads the file of qhost'
	au_cal=$(docker exec "$host" systemctl show -p TimersCalendar "$au_timer") || fail "systemctl show failed: $au_cal"
	printf '%s' "$au_cal" | grep -qF "$au_start:00" || fail "the timer does not run at $au_start: $au_cal"
	[ "$(docker exec "$host" systemctl is-active "$au_timer")" = active ] || fail "$au_timer does not run after the setup"
	[ "$(docker exec "$host" systemctl is-enabled "$au_timer")" = enabled ] || fail "$au_timer is not enabled after the setup"
	[ "$(docker exec "$host" systemctl is-active "$au_variant" 2>&1 || true)" != active ] || fail "$au_variant still runs after the setup"
	[ "$(docker exec "$host" systemctl is-enabled "$au_variant" 2>&1 || true)" = disabled ] || fail "$au_variant is not disabled after the setup"
	au_exec=$(docker exec "$host" systemctl show -p ExecStart dnf-automatic.service)
	printf '%s' "$au_exec" | grep -qF "argv[]=/usr/bin/dnf-automatic $au_conf --timer" ||
		fail "dnf-automatic.service does not read $au_conf: $au_exec"
	if printf '%s' "$au_exec" | grep -qF "$au_package_conf"; then fail "dnf-automatic.service still reads $au_package_conf: $au_exec"; fi

	step 'dnf-automatic with the file of qhost offers the security update only'
	au_run=$(docker exec "$host" dnf-automatic "$au_conf" --timer --no-installupdates --no-downloadupdates 2>&1) ||
		fail "dnf-automatic with $au_conf failed: $au_run"
	printf '%s' "$au_run" | grep -q 'qhost-e2e-security' || fail "dnf-automatic does not offer the security update: $au_run"
	if printf '%s' "$au_run" | grep -q 'qhost-e2e-regular'; then fail "dnf-automatic offers the regular update: $au_run"; fi

	step 'the journal lists the setup, and the undo removes the files and puts the timer back'
	out=$(as_admin 'sudo qhost --output json host journal 2>&1') || fail "sudo qhost host journal failed: $out"
	printf '%s' "$out" | tr -d ' \n' | grep -q "\"action\":\"updates.auto-setup\"" || fail "the journal does not list updates.auto-setup: $out"
	out=$(as_admin "sudo qhost --output json host undo $au_id --confirm 2>&1") || fail "host undo of updates.auto-setup failed: $out"
	for au_file in "$au_conf" "$au_dropin" "$au_service_dropin" "$(dirname "$au_dropin")" "$(dirname "$au_service_dropin")"; do
		docker exec "$host" test ! -e "$au_file" || fail "the undo left $au_file"
	done
	[ "$(docker exec "$host" sha256sum "$au_package_conf")" = "$au_sum" ] || fail "the undo changed $au_package_conf"
	au_after=$(docker exec "$host" systemctl is-enabled "$au_timer" 2>&1 || true)
	[ "$au_after" = "$au_before" ] || fail "the undo left $au_timer as $au_after, not $au_before"
	[ "$(docker exec "$host" systemctl is-active "$au_timer" 2>&1 || true)" != active ] || fail "$au_timer still runs after the undo"
	[ "$(docker exec "$host" systemctl is-active "$au_variant" 2>&1 || true)" = active ] || fail "the undo did not restart $au_variant"
	[ "$(docker exec "$host" systemctl is-enabled "$au_variant" 2>&1 || true)" = enabled ] || fail "the undo did not enable $au_variant again"
	docker exec "$host" systemctl disable --now "$au_variant" >/dev/null 2>&1 || fail "cannot switch off $au_variant again"
	packages_reset_updates || fail 'cannot reset the package source'
	log "scenario: the automatic updates ran through dnf-automatic at $au_start for the place Updates of the host, offered the security update only, switched off the running variant timer, and the undo restored the host"
}
