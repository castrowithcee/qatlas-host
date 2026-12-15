#!/bin/sh
# Section profiles: an admin assigns a profile to each of the layers base, role and deviation with sudo qhost profile
# assign. Without --confirm nothing is written (exit code 2), a profile with a password is refused, and the folder and
# the files get the owner of /etc/qhost and no rights for others. qhost profile show, which an administrator of the group
# qhost runs without sudo, lists each building block once with the wanted value as structure and the layer it comes
# from: a higher layer replaces a block as a whole. sudo qhost profile unassign removes a layer, and the block of the
# lower layer is the wanted state again. qhost profile compare names the automatic updates, which the host has off and the
# base wants on, as a difference with its step; sudo qhost profile apply sets them up only with --confirm, and the host then
# matches. A timer switched off by hand is a difference again: the Overview names it, and Platform > Profiles brings the
# host back after its question. The undo of both changes leaves the host as it was. The section sets the host without a profile folder as it started, with the
# folder and the files it found put back.
# Needs install: the host service, the group qhost and the folder /etc/qhost of the installation. No other section needs
# this one.
# Sourced by run.sh; defines only functions and constants.

pf_dir=/etc/qhost/profile pf_save=/var/tmp/e2e-profile-before

# pf_prepare keeps the folder that was found, with its files, and leaves the host without an assignment.
pf_prepare() {
	docker exec "$host" sh -c "
		rm -rf '$pf_save' '$pf_save.absent'
		if [ -d '$pf_dir' ]; then cp -a '$pf_dir' '$pf_save'; else : >'$pf_save.absent'; fi
		rm -rf '$pf_dir'" || fail 'cannot keep the profile folder of the host'
}

# pf_restore puts the folder back as it was found: with its files, or missing; it is safe to run twice.
pf_restore() {
	docker exec "$host" sh -c "
		rm -rf '$pf_dir'
		if [ -d '$pf_save' ]; then cp -a '$pf_save' '$pf_dir'; fi
		rm -rf '$pf_save' '$pf_save.absent'" || true
	as_admin 'rm -f ~/e2e-profile-*.yaml' || true
}

# pf_show prints the rows of qhost profile show, as an administrator without sudo, one JSON row per line.
pf_show() {
	as_admin 'qhost --output json profile show 2>/dev/null' | jq -c '.[]'
}

# pf_layer_of prints the layer the block $1 comes from, empty when it has none.
pf_layer_of() {
	pf_show | jq -r --arg b "$1" 'select(.block == $b) | .layer'
}

# pf_status prints the status of the block $1 in the comparison with the host, read without sudo.
pf_status() {
	as_admin 'qhost --output json profile compare 2>/dev/null' | jq -r --arg b "$1" '.[] | select(.block == $b) | .status'
}

# pf_undo takes the newest change updates.auto-setup that still stands back.
pf_undo() {
	pf_id=$(as_admin 'sudo qhost --output json host journal 2>/dev/null' |
		jq -r '[.. | objects | select(.action? == "updates.auto-setup" and .result? == "applied" and .reversible? == true)][0].id')
	[ -n "$pf_id" ] && [ "$pf_id" != null ] || fail 'the journal lists no reversible updates.auto-setup'
	out=$(as_admin "sudo qhost host undo $pf_id --confirm 2>&1") || fail "undo of updates.auto-setup $pf_id failed: $out"
}

# pf_drift proves the comparison of the base profile, which wants automatic updates, with the host, which has them off.
pf_drift() {
	step 'qhost profile compare names the automatic updates as a difference with the change that fixes it'
	pf_timer=apt-daily-upgrade.timer
	pf_conf=/etc/apt/apt.conf.d/52qhost-unattended-upgrades
	docker exec "$host" test ! -e "$pf_conf" || fail "$pf_conf exists before the section"
	out=$(as_admin 'qhost --output json profile compare 2>&1') || fail "qhost profile compare failed: $out"
	printf '%s' "$out" | jq -e '.[] | select(.block == "updates") | .status == "differs" and .layer == "base" and .steps[0].action == "updates.auto-setup"' >/dev/null ||
		fail "qhost profile compare does not name the updates as a difference with its step: $out"

	step 'sudo qhost profile apply changes nothing without --confirm and then brings the host to the profile'
	if out=$(as_admin 'sudo qhost profile apply updates 2>&1'); then fail "profile apply without --confirm succeeded: $out"; fi
	printf '%s' "$out" | grep -q 'These commands run as root' || fail "profile apply without --confirm does not show its commands: $out"
	docker exec "$host" test ! -e "$pf_conf" || fail 'profile apply without --confirm set the updates up'
	out=$(as_admin 'sudo qhost --output json profile apply updates --confirm 2>&1') || fail "profile apply failed: $out"
	docker exec "$host" test -f "$pf_conf" || fail "profile apply wrote no $pf_conf: $out"
	[ "$(pf_status updates)" = fits ] || fail "updates are '$(pf_status updates)' after profile apply, want fits"

	step 'a timer switched off by hand is named on the Overview, and Platform > Profiles brings the host back after its question'
	docker exec "$host" systemctl disable --now "$pf_timer" >/dev/null 2>&1 || fail "cannot switch $pf_timer off"
	[ "$(pf_status updates)" = differs ] || fail "updates are '$(pf_status updates)' with the timer off, want differs"
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_wait 'the host differs: updates' 30
	tui_area platform/profiles
	tui_wait 'The host differs: automatic updates are off' 20
	tui_send e
	tui_wait 'Bring updates on this host' 10
	tui_send y
	tui_wait 'Done: Bring updates on this host' 120
	tui_send Enter
	tui_wait 'The host matches.' 20
	[ "$(docker exec "$host" systemctl is-active "$pf_timer")" = active ] || fail "$pf_timer does not run after the change"
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true

	step 'the undo of both changes leaves the host without the files of qhost'
	pf_undo
	# The first change left the timer on; the undo checks that the host is as that change left it.
	docker exec "$host" systemctl enable --now "$pf_timer" >/dev/null 2>&1 || fail "cannot switch $pf_timer on"
	pf_undo
	docker exec "$host" test ! -e "$pf_conf" || fail "the undo left $pf_conf"
}

# scenario_profiles proves the assignment per layer, the merge per block with its origin and the removal.
scenario_profiles() {
	pf_restore
	pf_prepare
	as_admin "printf 'format: 1\nupdates:\n  automatic: true\nrecipes:\n  - demo-tool\n' >~/e2e-profile-base.yaml
		printf 'format: 1\nrecipes:\n  - demo-role-tool\n  - demo-other-tool\n' >~/e2e-profile-role.yaml
		printf 'format: 1\nupdates:\n  automatic: false\n' >~/e2e-profile-deviation.yaml
		printf 'format: 1\nadmin:\n  user: demo-admin\n  keys: [demo-key]\n  password: demo-secret-value\n' >~/e2e-profile-password.yaml" ||
		fail 'cannot write the invented profiles'

	step 'a host without an assignment has no wanted state'
	[ -z "$(pf_show)" ] || fail "qhost profile show lists blocks without an assignment: $(pf_show)"

	step 'assign without --confirm shows the plan and writes nothing, and a profile with a password is refused'
	if out=$(as_admin 'sudo qhost profile assign base ~/e2e-profile-base.yaml 2>&1'); then
		fail "profile assign without --confirm succeeded: $out"
	else
		rc=$?
		[ "$rc" -eq 2 ] || fail "profile assign without --confirm ended with the code $rc, want 2: $out"
	fi
	printf '%s' "$out" | grep -q -- '--confirm' || fail "profile assign without --confirm does not name the flag: $out"
	docker exec "$host" test ! -e "$pf_dir" || fail 'profile assign without --confirm made the profile folder'
	if out=$(as_admin 'sudo qhost profile assign base ~/e2e-profile-password.yaml --confirm 2>&1'); then
		fail "profile assign took a profile with a password: $out"
	fi
	if printf '%s' "$out" | grep -q 'demo-secret-value'; then fail "profile assign shows the password: $out"; fi
	docker exec "$host" test ! -e "$pf_dir/base.yaml" || fail 'a profile with a password was written'

	step 'sudo qhost profile assign gives each layer its profile, and the folder and files have the owner of /etc/qhost and no rights for others'
	for layer in base role deviation; do
		out=$(as_admin "sudo qhost profile assign $layer ~/e2e-profile-$layer.yaml --confirm 2>&1") || fail "profile assign $layer failed: $out"
	done
	owner=$(docker exec "$host" stat -c %U:%G /etc/qhost)
	[ "$(docker exec "$host" stat -c %U:%G "$pf_dir")" = "$owner" ] || fail "the profile folder is not owned by $owner"
	[ "$(docker exec "$host" stat -c %a "$pf_dir" | cut -c3)" = 0 ] || fail 'the profile folder has rights for others'
	for layer in base role deviation; do
		[ "$(docker exec "$host" stat -c %U:%G "$pf_dir/$layer.yaml")" = "$owner" ] || fail "$layer.yaml is not owned by $owner"
		[ "$(docker exec "$host" stat -c %a "$pf_dir/$layer.yaml" | cut -c3)" = 0 ] || fail "$layer.yaml has rights for others"
	done

	step 'qhost profile show lists each block once with the layer it comes from and the value as structure'
	[ "$(pf_layer_of recipes)" = role ] || fail "recipes come from '$(pf_layer_of recipes)', want role: $(pf_show)"
	[ "$(pf_layer_of updates)" = deviation ] || fail "updates come from '$(pf_layer_of updates)', want deviation: $(pf_show)"
	[ "$(pf_show | wc -l)" -eq 2 ] || fail "qhost profile show does not list exactly two blocks: $(pf_show)"
	pf_show | jq -e 'select(.block == "recipes") | .value == ["demo-role-tool", "demo-other-tool"]' >/dev/null ||
		fail "the value of recipes is not the list of the role: $(pf_show)"
	pf_show | jq -e 'select(.block == "updates") | .value == {"automatic": false}' >/dev/null ||
		fail "the value of updates is not the structure of the deviation: $(pf_show)"
	if pf_show | grep -q 'demo-tool'; then fail "the replaced list of the base is shown: $(pf_show)"; fi

	step 'Platform > Profiles shows the layers with their profile and each block with the layer it comes from'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area platform/profiles
	tui_wait 'recipes, from the layer Role' 10
	tui_has 'updates, from the layer Deviation' || fail "the Profiles page does not name the layer of updates: $(tui_screen)"
	tui_has 'Base: profile assigned' || fail "the Profiles page does not show the profile of the base: $(tui_screen)"
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true

	step 'sudo qhost profile unassign removes a layer and the block of the lower layer is the wanted state again'
	out=$(as_admin 'sudo qhost profile unassign role --confirm 2>&1') || fail "profile unassign role failed: $out"
	docker exec "$host" test ! -e "$pf_dir/role.yaml" || fail 'unassign left role.yaml'
	[ "$(pf_layer_of recipes)" = base ] || fail "recipes come from '$(pf_layer_of recipes)' after the removal, want base: $(pf_show)"
	out=$(as_admin 'sudo qhost profile unassign deviation --confirm 2>&1') || fail "profile unassign deviation failed: $out"
	[ "$(pf_layer_of updates)" = base ] || fail "updates come from '$(pf_layer_of updates)' after the removal, want base: $(pf_show)"
	pf_drift
	out=$(as_admin 'sudo qhost profile unassign base --confirm 2>&1') || fail "profile unassign base failed: $out"
	[ -z "$(pf_show)" ] || fail "qhost profile show lists blocks without an assignment: $(pf_show)"

	pf_restore
	log 'scenario: a profile was assigned to each layer, show named the layer of each block, and unassign took them away'
}
