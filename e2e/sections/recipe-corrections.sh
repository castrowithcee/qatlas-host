#!/bin/sh
# Section recipe-corrections: the release $recipe_release, built from its tag and signed with the test key, is installed
# with its own installer on a Rocky Linux host without qhost and installs fail2ban with a setting of its own, and restic, from
# the copy of EPEL that the section epel serves. Its fail2ban bans with an action that SELinux denies there, and its state
# file of the recipes records neither checksums nor a revision.
# The real self-update of $recipe_release installs $rcor_new, a test release of the sources. It changes neither the files
# nor the process of fail2ban nor the state file. software list and show without sudo then name a correction for fail2ban,
# with what it changes and what restarts, and none for restic. sudo qhost software correct shows the same and changes
# nothing without --confirm; with it the jail bans through the action of qhost, keeps the setting and is no longer offered.
# The undo brings the files of the old release back and the correction is offered again. A file changed by hand then
# refuses the correction with its difference until the shown content is given up.
# It runs on the Rocky Linux hosts only, because no recipe of $recipe_release needs a correction on Debian.
# Needs no other section, but a host without qhost: it runs alone or after uninstall. It uses the helpers of the sections
# software, epel, fail2ban and old-release and leaves the host without qhost, as it found it.
# Sourced by run.sh; defines only functions and constants.

# rcor_new is the version of the test release of the sources, newer than $recipe_release.
rcor_new=v0.13.0
rcor_jail=/etc/fail2ban/jail.d/qhost.local
rcor_action=/etc/fail2ban/action.d/qhost-nftables.conf

# rcor_show prints the field $2 that software show has for the recipe $1, read without sudo.
rcor_show() {
	out=$(as_admin "qhost --output json software show $1") || fail "qhost software show $1 failed: $out"
	printf '%s' "$out" | jq -r --arg f "$2" '.[$f] // [] | if type == "array" then join(" ") else . end'
}

# rcor_offered prints the recipes for which software list offers a correction, read without sudo.
rcor_offered() {
	out=$(as_admin 'qhost --output json software list') || fail "qhost software list failed: $out"
	printf '%s' "$out" | jq -r '[.[] | select(.correction != null and .correction != "") | .name + ":" + .correction] | join(" ")'
}

# rcor_pid prints the process of fail2ban.
rcor_pid() { docker exec "$host" systemctl show -p MainPID --value fail2ban; }

# rcor_corrected fails the section unless the jail bans through the action of qhost with the setting of the install.
rcor_corrected() {
	docker exec "$host" test -e "$rcor_action" || fail "$1 did not write $rcor_action"
	docker exec "$host" grep -qx 'banaction = qhost-nftables' "$rcor_jail" || fail "$1 left the old ban action in $rcor_jail"
	docker exec "$host" grep -qx 'maxretry = 3' "$rcor_jail" || fail "$1 lost the setting maxretry"
	wait_for 'the jail sshd' 30 docker exec "$host" fail2ban-client status sshd
	docker exec "$host" fail2ban-client get sshd actions | grep -qx qhost-nftables || fail "fail2ban does not ban with qhost-nftables after $1"
	[ -z "$(rcor_offered)" ] || fail "software list still offers a correction after $1: $(rcor_offered)"
}

scenario_recipe_corrections() {
	case $host_os in
	rocky*) ;;
	*)
		log 'scenario: no recipe of the previous release needs a correction on this host'
		return 0
		;;
	esac
	step "$recipe_release is built from its tag and installed with its installer, and installs fail2ban and restic"
	if docker exec "$host" test -e /usr/local/bin/qhost; then
		fail 'qhost is installed; the section recipe-corrections needs a host without it, so run it alone or after uninstall'
	fi
	old_release_build "$recipe_release"
	release_build "$rcor_new"
	release_publish "$recipe_release"
	# The newest stable release is the one of the installer, so the prerelease is named.
	as_admin "curl -fsSL -o /tmp/install.sh https://github.com/castrowithcee/qatlas-host/releases/download/$recipe_release/install.sh &&
		sudo sh /tmp/install.sh $recipe_release && rm -f /tmp/install.sh" || fail "the installer of $recipe_release failed"
	docker exec "$host" qhost version 2>&1 | grep -q "$recipe_release" || fail "the installed version is not $recipe_release: $(docker exec "$host" qhost version 2>&1)"
	wait_for "the host service of $recipe_release" 30 host_serving
	f2b_known >"$work/fail2ban-packages"
	epel_serve
	software_apply install fail2ban maxretry=3 >/dev/null
	software_apply install restic >/dev/null
	docker exec "$host" jq -e '.format == 1' /etc/qhost/recipes.json >/dev/null 2>&1 || docker exec "$host" grep -q '"format": 1' /etc/qhost/recipes.json ||
		fail "the state file of $recipe_release is not in format 1: $(docker exec "$host" cat /etc/qhost/recipes.json)"
	docker exec "$host" test ! -e "$rcor_action" || fail "$recipe_release has the correction already, so the section proves nothing"

	step "the self-update of $recipe_release installs $rcor_new and changes no recipe; list and show offer the correction of fail2ban only"
	rcor_before=$(f2b_etc_sum) rcor_was=$(rcor_pid) rcor_state=$(docker exec "$host" sha256sum /etc/qhost/recipes.json)
	release_publish "$rcor_new"
	out=$(as_admin 'sudo qhost update --yes --confirm 2>&1') || fail "the update of $recipe_release failed: $out"
	docker exec "$host" qhost version 2>&1 | grep -q "$rcor_new" || fail "the installed version is not $rcor_new: $(docker exec "$host" qhost version 2>&1)"
	wait_for 'the host service after the update' 60 host_serving
	[ "$(rcor_offered)" = fail2ban:available ] || fail "software list offers '$(rcor_offered)', want fail2ban:available"
	rcor_show fail2ban correction_changes | grep -q 'grep -P' || fail "software show does not say what changes: $(rcor_show fail2ban correction_changes)"
	[ "$(rcor_show fail2ban correction_restarts)" = fail2ban.service ] || fail "software show names '$(rcor_show fail2ban correction_restarts)' as what restarts"
	[ "$(f2b_etc_sum)" = "$rcor_before" ] && [ "$(rcor_pid)" = "$rcor_was" ] && [ "$(docker exec "$host" sha256sum /etc/qhost/recipes.json)" = "$rcor_state" ] ||
		fail 'the update or a look at the recipes changed fail2ban or the state of the recipes'

	step 'sudo qhost software correct changes nothing without --confirm, and with it corrects fail2ban with the stored settings'
	if out=$(as_admin 'sudo qhost software correct fail2ban 2>&1'); then
		fail "software correct without --confirm succeeded: $out"
	else
		rc=$?
		[ "$rc" -eq 2 ] || fail "software correct without --confirm ended with the code $rc, want 2: $out"
	fi
	printf '%s' "$out" | grep -q 'Restart fail2ban.service' || fail "software correct without --confirm does not say what restarts: $out"
	printf '%s' "$out" | grep -q 'maxretry=3' || fail "software correct without --confirm does not show the stored setting: $out"
	[ "$(f2b_etc_sum)" = "$rcor_before" ] && [ "$(rcor_pid)" = "$rcor_was" ] || fail 'software correct without --confirm changed fail2ban'
	flat=$(software_apply correct fail2ban)
	rcor_id=$(json_value "$flat" journal_id)
	[ -n "$rcor_id" ] || fail "software correct reports no journal entry: $flat"
	software_journal_has "$rcor_id" recipe.correct
	rcor_corrected 'software correct'
	if out=$(as_admin 'sudo qhost software correct fail2ban --confirm 2>&1'); then fail "a second correction ran: $out"; fi
	printf '%s' "$out" | grep -q 'nothing to correct' || fail "the refused second correction does not say why: $out"

	step 'the undo offers the correction again, and a file changed by hand is replaced only by the choice of what was shown'
	out=$(as_admin "sudo qhost --output json host undo $rcor_id --confirm 2>&1") || fail "undo of software correct failed: $out"
	[ "$(f2b_etc_sum)" = "$rcor_before" ] || fail 'the undo did not bring the files of the old release back'
	[ "$(rcor_offered)" = fail2ban:available ] || fail "software list offers '$(rcor_offered)' after the undo, want fail2ban:available"
	docker exec "$host" sh -c "echo '# by hand' >>$rcor_jail" || fail "cannot change $rcor_jail"
	rcor_refusal=$(software_refused correct fail2ban)
	printf '%s' "$rcor_refusal" | jq -e '.changed_files[0].diff | index("-# by hand") != null' >/dev/null || fail "the refusal does not show the change by hand: $rcor_refusal"
	docker exec "$host" grep -qx '# by hand' "$rcor_jail" || fail 'the refused correction changed the file'
	software_apply correct fail2ban "$(software_replace_option "$rcor_refusal")" >/dev/null
	rcor_corrected 'the correction with the choice'

	step 'the tools and qhost are removed, so that the host is as before'
	software_apply remove fail2ban >/dev/null
	software_apply remove restic >/dev/null
	f2b_purge || fail 'cannot purge what the packages of fail2ban left'
	epel_unserve
	docker exec "$host" cp /usr/local/bin/qhost /root/qhost.rcor.copy || fail 'cannot copy the program'
	out=$(as_admin 'sudo qhost uninstall --yes --confirm 2>&1') || fail "uninstall failed: $out"
	out=$(as_admin 'sudo /root/qhost.rcor.copy uninstall --purge --yes --confirm 2>&1') || fail "uninstall --purge failed: $out"
	docker exec "$host" rm -f /root/qhost.rcor.copy
	docker exec "$prefix-releases" rm -rf "/srv/releases/$recipe_release" "/srv/releases/$rcor_new" || fail 'cannot remove the test releases'
	log "scenario: the fail2ban of $recipe_release was corrected as $rcor_id after the update, with its setting kept"
}
