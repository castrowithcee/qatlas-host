#!/bin/sh
# Section profiles: an admin assigns a profile to each of the layers base, role and deviation with sudo qhost profile
# assign. Without --confirm nothing is written (exit code 2), a profile with a password is refused, and the folder and
# the files get the owner of /etc/qhost and no rights for others. qhost profile show, which an administrator of the group
# qhost runs without sudo, lists each building block once with the wanted value as structure and the layer it comes
# from: a higher layer replaces a block as a whole. sudo qhost profile unassign removes a layer, and the block of the
# lower layer is the wanted state again. qhost profile compare names the automatic updates, which the host has off and the
# base wants on, as a difference with its step; sudo qhost profile apply sets them up only with --confirm, and the host then
# matches. A timer switched off by hand is a difference again: the Overview names it, and Platform > Profiles brings the
# host back after its question. The undo of both changes leaves the host as it was. A profile with the recipe tmux, which
# the image has without qhost, and the area deploy, switched off, is two differences with their steps; apply takes tmux
# over and switches the area on, and the undo of both brings the differences back. While the unit of the deploy service is
# set aside, the step names its setup too; the section does not run that one. The section sets the host without a profile folder as it started, with the
# folder and the files it found put back.
# scenario_profile_source proves the profile source: a Git repository as a folder on the host and one with a remote on
# the git server of the environment. The host service reads both, shows a new state as a deviation of the layer that took
# the file, changes no layer before a confirmation with the commit that was shown, and the change can be undone.
# Platform > Profiles shows the source and the new state. It leaves the state folder of the host service, the profile
# folder and the keys of the git server as it found them.
# scenario_profile_ssh is in profiles-ssh.sh, scenario_profile_firewall in profiles-firewall.sh.
# Needs install: the host service, the group qhost and the folder /etc/qhost of the installation. The git server is
# started by run.sh up with the environment and the admin reaches it from the first step, so the section needs no
# other one. No other section needs this one.
# Sourced by run.sh; defines only functions and constants.

pf_dir=/etc/qhost/profile pf_save=/var/tmp/e2e-profile-before
pf_state=/var/tmp/e2e-profile-state-before pf_unit=/usr/local/lib/systemd/system/qhost-deploy.service
pf_files='/etc/qhost/areas.json /etc/qhost/recipes.json'

# pf_prepare keeps the folder that was found, with its files, and leaves the host without an assignment.
pf_prepare() {
	docker exec "$host" sh -c "
		rm -rf '$pf_save' '$pf_save.absent'
		if [ -d '$pf_dir' ]; then cp -a '$pf_dir' '$pf_save'; else : >'$pf_save.absent'; fi
		rm -rf '$pf_dir'" || fail 'cannot keep the profile folder of the host'
}

# pf_restore puts the folder back as it was found: with its files, or missing; it is safe to run twice.
pf_restore() {
	pf_restore_state
	docker exec "$host" sh -c "
		rm -rf '$pf_dir'
		if [ -d '$pf_save' ]; then cp -a '$pf_save' '$pf_dir'; fi
		rm -rf '$pf_save' '$pf_save.absent'" || true
	as_admin 'rm -f ~/e2e-profile-*.yaml' || true
}

# pf_keep_state keeps the files the recipe and the area change, as they were found.
pf_keep_state() {
	docker exec "$host" sh -c "
		rm -rf '$pf_state'; mkdir -p '$pf_state'
		for p in $pf_files; do
			if [ -e \"\$p\" ]; then cp -a \"\$p\" '$pf_state/'; fi
		done" || fail 'cannot keep the files of the areas and the recipes'
}

# pf_restore_state puts those files back, or removes them when they were not there, and the unit of the deploy service
# when it is set aside; it does nothing without a kept state.
pf_restore_state() {
	docker exec "$host" sh -c "
		[ -d '$pf_state' ] || exit 0
		for p in $pf_files; do
			rm -f \"\$p\"
			if [ -e \"$pf_state/\${p##*/}\" ]; then cp -a \"$pf_state/\${p##*/}\" \"\$p\"; fi
		done
		if [ -e '$pf_state/unit' ]; then mv '$pf_state/unit' '$pf_unit'; fi
		rm -rf '$pf_state'" || true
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

# pf_undo takes the newest change of the action $1 (default updates.auto-setup) that still stands back.
pf_undo() {
	pf_action=${1:-updates.auto-setup}
	pf_id=$(as_admin 'sudo qhost --output json host journal 2>/dev/null' |
		jq -r --arg a "$pf_action" '[.. | objects | select(.action? == $a and .result? == "applied" and .reversible? == true)][0].id')
	[ -n "$pf_id" ] && [ "$pf_id" != null ] || fail "the journal lists no reversible $pf_action"
	out=$(as_admin "sudo qhost host undo $pf_id --confirm 2>&1") || fail "undo of $pf_action $pf_id failed: $out"
}

# pf_drift proves the comparison of the base profile, which wants automatic updates, with the host, which has them off.
pf_drift() {
	step 'qhost profile compare names the automatic updates as a difference with the change that fixes it'
	case $host_os in
	rocky*) pf_timer=dnf-automatic.timer pf_conf=/etc/dnf/qhost-automatic.conf ;;
	*) pf_timer=apt-daily-upgrade.timer pf_conf=/etc/apt/apt.conf.d/52qhost-unattended-upgrades ;;
	esac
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

# pf_recipes_areas proves the comparison of a profile with a recipe and a purpose area and the changes that match it.
pf_recipes_areas() {
	step 'a profile with a recipe that is there without qhost and an area that is off names both differences with their steps'
	pf_keep_state
	as_admin "printf 'format: 1\nrecipes:\n  - tmux\nareas:\n  - deploy\n' >~/e2e-profile-host.yaml" || fail 'cannot write the invented profile'
	as_admin 'sudo qhost area off deploy' >/dev/null || fail 'cannot turn the area deploy off'
	out=$(as_admin 'sudo qhost profile assign base ~/e2e-profile-host.yaml --confirm 2>&1') || fail "profile assign failed: $out"
	docker exec "$host" mv "$pf_unit" "$pf_state/unit" || fail 'cannot set the unit of the deploy service aside'
	out=$(as_admin 'qhost --output json profile compare 2>&1') || fail "qhost profile compare failed: $out"
	docker exec "$host" mv "$pf_state/unit" "$pf_unit" || fail 'cannot put the unit of the deploy service back'
	printf '%s' "$out" | jq -e '.[] | select(.block == "areas") | .steps[0].args == ["deploy", "--enable-deploy"]' >/dev/null ||
		fail "the area on a host without a deploy service is not planned with its setup: $out"
	out=$(as_admin 'qhost --output json profile compare 2>&1') || fail "qhost profile compare failed: $out"
	printf '%s' "$out" | jq -e '.[] | select(.block == "recipes") | .status == "differs" and .steps[0].action == "recipe.take-over" and .steps[0].args == ["tmux"]' >/dev/null ||
		fail "qhost profile compare does not name tmux as a difference with its step: $out"
	printf '%s' "$out" | jq -e '.[] | select(.block == "areas") | .status == "differs" and .steps[0].action == "area.on" and .steps[0].args == ["deploy"]' >/dev/null ||
		fail "qhost profile compare does not name the area as a difference with its step: $out"

	step 'sudo qhost profile apply takes the tool over and switches the area on'
	out=$(as_admin 'sudo qhost profile apply --confirm 2>&1') || fail "profile apply failed: $out"
	[ "$(pf_status recipes)" = fits ] || fail "recipes are '$(pf_status recipes)' after profile apply, want fits"
	[ "$(pf_status areas)" = fits ] || fail "areas are '$(pf_status areas)' after profile apply, want fits"
	docker exec "$host" grep -q '"deploy": *true' /etc/qhost/areas.json || fail 'profile apply did not switch the area deploy on'

	step 'the undo of both changes brings both differences back and keeps the tool'
	pf_undo area.on
	pf_undo recipe.take-over
	docker exec "$host" grep -q '"deploy": *false' /etc/qhost/areas.json || fail 'the undo did not put the choice of the area back'
	[ "$(pf_status areas)" = differs ] || fail "areas are '$(pf_status areas)' after the undo, want differs"
	[ "$(pf_status recipes)" = differs ] || fail "recipes are '$(pf_status recipes)' after the undo, want differs"
	[ -n "$(docker exec "$host" tmux -V 2>/dev/null)" ] || fail 'the undo of the take-over removed tmux'
	out=$(as_admin 'sudo qhost profile unassign base --confirm 2>&1') || fail "profile unassign base failed: $out"
	pf_restore_state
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
	pf_recipes_areas

	pf_restore
	log 'scenario: a profile was assigned to each layer, show named the layer of each block, and unassign took them away'
}

# The profile source. The repository folder lies under /srv, which the user qhost of the host service passes and reads;
# the service has a temporary folder of its own, so /tmp would be empty for it.
ps_dir=/srv/e2e-profile-source ps_save=/var/tmp/e2e-profile-source-before ps_clone=e2e-profiles
ps_state='/var/lib/qhost/profile-source.json /var/lib/qhost/profile-source /var/lib/qhost/credentials/profile-source-key'
ps_role_v1='format: 1\nrecipes:\n  - demo-role-tool\n'
ps_role_v2='format: 1\nrecipes:\n  - demo-role-tool\n  - demo-new-tool\n'

# ps_prepare keeps the state of the host service about the profile source and the keys of the git server as found.
ps_prepare() {
	docker exec "$host" sh -c "
		rm -rf '$ps_save'; mkdir -p '$ps_save'
		for p in $ps_state; do
			if [ -e \"\$p\" ]; then mkdir -p \"$ps_save\$(dirname \"\$p\")\"; cp -a \"\$p\" \"$ps_save\$p\"; fi
		done" || fail 'cannot keep the state of the profile source'
	docker exec "$prefix-git" cat /srv/git/.ssh/authorized_keys >"$work/e2e-profile-source-keys" || fail 'cannot keep the keys of the git server'
}

# ps_restore removes what the section made and puts the state back as it was found; it is safe to run twice. The source
# is ended through qhost first, so the host service does not hold a state the files no longer have.
ps_restore() {
	as_admin 'sudo qhost profile source remove --confirm' >/dev/null 2>&1 || true
	docker exec "$host" sh -c "
		rm -rf '$ps_dir'
		for p in $ps_state; do
			rm -rf \"\$p\"
			if [ -e \"$ps_save\$p\" ]; then cp -a \"$ps_save\$p\" \"\$p\"; fi
		done
		rm -rf '$ps_save'" || true
	if [ -f "$work/e2e-profile-source-keys" ]; then
		docker exec -i "$prefix-git" sh -c 'cat >/srv/git/.ssh/authorized_keys' <"$work/e2e-profile-source-keys" || true
		rm -f "$work/e2e-profile-source-keys"
	fi
	docker exec "$prefix-git" rm -rf /srv/git/profiles.git || true
	as_admin "rm -rf ~/$ps_clone" || true
}

# ps_git runs git on the repository folder as root, marked safe, with an identity; stderr is merged.
ps_git() {
	docker exec "$host" sh -c 'umask 022; exec git "$@"' git -c "safe.directory=$ps_dir" -c user.name='E2E Root' -c user.email=root.qhoste2e.test -C "$ps_dir" "$@" 2>&1
}

# ps_commit writes the text $2 (printf %b) to the file $1 of the repository folder and commits it with the message $3.
ps_commit() {
	printf '%b' "$2" | docker exec -i "$host" sh -c 'umask 022; cat >"$1"' sh "$ps_dir/$1" || fail "cannot write $1"
	ps_git add -A >/dev/null && ps_git commit -q -m "$3" >/dev/null || fail "cannot commit $1"
}

ps_status() { as_admin 'qhost --output json profile source status 2>/dev/null'; }

# ps_layer prints the field $2 of the layer $1 of the status, empty when the layer has no record.
ps_layer() {
	ps_status | jq -r --arg l "$1" --arg f "$2" '.layers[]? | select(.layer == $l) | .[$f]'
}

# ps_pushed pushes a commit with the text $2 (printf %b) for the file $1 to profiles.git as the admin.
ps_pushed() {
	as_admin "cd ~/$ps_clone && printf '$2' >$1 && git add -A && git -c user.name='E2E Admin' -c user.email=admin.qhoste2e.test commit -q -m '$3' &&
		git push -q origin HEAD:main" || fail "cannot push the commit '$3' to profiles.git"
}

# ps_tui_open shows Platform > Profiles in the terminal interface of the admin; ps_tui_close leaves it.
ps_tui_open() {
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 50 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area platform/profiles
	tui_wait 'Profile source' 10
}

ps_tui_close() {
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true
}

# scenario_profile_source proves a repository on the host and one with a remote as the source of profiles.
scenario_profile_source() {
	pf_restore
	if docker exec "$host" test -d "$ps_save"; then ps_restore; fi
	pf_prepare
	ps_prepare
	ps_url=git@git.$domain:profiles.git

	step 'a host without a profile source says so and changes nothing'
	[ "$(ps_status | jq -r .set)" = false ] || fail "a host without a source reports one: $(ps_status)"
	ps_tui_open
	tui_has 'No profile source is set' || fail "the Profiles page does not say that there is no source: $(tui_screen)"
	ps_tui_close

	step 'a folder with a repository is read by the host service: set needs --confirm, fetch reads, a file with a password is not shown'
	docker exec "$host" sh -c "rm -rf '$ps_dir'; mkdir -p '$ps_dir' && chmod 755 '$ps_dir'" || fail 'cannot make the repository folder'
	ps_git init -q --initial-branch=main >/dev/null || fail 'cannot make the repository'
	ps_commit role.yaml "$ps_role_v1" 'Add the role profile'
	ps_commit broken.yaml 'format: 1\nadmin:\n  user: demo-admin\n  keys: [demo-key]\n  password: demo-secret-value\n' 'Add a file with a password'
	ps_commit notes.txt 'notes\n' 'Add notes'
	c1=$(ps_git rev-parse HEAD)
	if out=$(as_admin "sudo qhost profile source set $ps_dir 2>&1"); then fail "set without --confirm succeeded: $out"; else
		rc=$?
		[ "$rc" -eq 2 ] || fail "set without --confirm ended with the code $rc, want 2: $out"
	fi
	[ "$(ps_status | jq -r .set)" = false ] || fail 'set without --confirm set the source'
	out=$(as_admin "sudo qhost profile source set $ps_dir --confirm 2>&1") || fail "set failed: $out"
	out=$(as_admin 'sudo qhost profile source fetch 2>&1') || fail "fetch failed: $out"
	ps_status | jq -e --arg c "$c1" '.set == true and .commit == $c and (.error // "") == ""' >/dev/null || fail "the status does not show the commit $c1: $(ps_status)"
	ps_status | jq -e '(.files | map(select(.path == "role.yaml" and .fits == true)) | length) == 1 and (.files | map(select(.path == "broken.yaml" and .fits == false)) | length) == 1' >/dev/null ||
		fail "the status does not tell the file that fits from the one that does not: $(ps_status)"
	out=$(as_admin 'qhost profile source show broken.yaml 2>&1') && fail "show printed a file that does not fit: $out"
	if printf '%s' "$out" | grep -q 'demo-secret-value'; then fail "show printed the password: $out"; fi
	docker exec "$host" test ! -e "$pf_dir/role.yaml" || fail 'a profile was taken without a request'

	step 'take without --confirm shows the difference and the commit and writes nothing, and --confirm without the commit is refused'
	if out=$(as_admin 'sudo qhost profile source take role role.yaml 2>&1'); then fail "take without --confirm succeeded: $out"; else
		rc=$?
		[ "$rc" -eq 2 ] || fail "take without --confirm ended with the code $rc, want 2: $out"
	fi
	printf '%s' "$out" | grep -q -- "--commit $c1" || fail "take does not name the commit that was shown: $out"
	printf '%s' "$out" | grep -q '+  - demo-role-tool' || fail "take does not show the difference: $out"
	if as_admin 'sudo qhost profile source take role role.yaml --confirm' >/dev/null 2>&1; then fail 'take --confirm without --commit succeeded'; fi
	docker exec "$host" test ! -e "$pf_dir/role.yaml" || fail 'take without confirmation wrote the profile'

	step 'take with the commit that was shown gives the layer exactly that file and records where it came from'
	out=$(as_admin "sudo qhost --output json profile source take role role.yaml --commit $c1 --confirm 2>/dev/null") || fail "take failed: $out"
	take_id=$(json_value "$(printf '%s' "$out" | tr -d ' \n')" journal_id)
	[ -n "$take_id" ] || fail "take reports no journal entry: $out"
	[ "$(docker exec "$host" cat "$pf_dir/role.yaml")" = "$(printf '%b' "$ps_role_v1")" ] || fail 'the layer does not hold the file of the commit'
	[ "$(ps_layer role state)" = unchanged ] && [ "$(ps_layer role commit)" = "$c1" ] || fail "the layer is not unchanged at $c1: $(ps_status)"

	step 'a new commit in the repository shows as a new state, and the layer stays as it was until it is confirmed'
	ps_commit role.yaml "$ps_role_v2" 'Add a recipe'
	c2=$(ps_git rev-parse HEAD)
	as_admin 'sudo qhost profile source fetch' >/dev/null 2>&1 || fail 'fetch of the new commit failed'
	[ "$(ps_layer role state)" = new-state-available ] || fail "the layer does not show the new state: $(ps_status)"
	[ "$(ps_layer role commit)" = "$c1" ] || fail "the layer record moved without a confirmation: $(ps_status)"
	[ "$(docker exec "$host" cat "$pf_dir/role.yaml")" = "$(printf '%b' "$ps_role_v1")" ] || fail 'the layer changed without a confirmation'
	out=$(as_admin 'qhost profile source show role.yaml --layer role 2>&1') || fail "show --layer failed: $out"
	printf '%s' "$out" | grep -q '+  - demo-new-tool' || fail "show does not name the new recipe: $out"

	step 'Platform > Profiles shows the folder, the commit and the new state, and offers to take it'
	ps_tui_open
	tui_wait 'a new state is available' 10
	tui_has "Source: $ps_dir (a folder on this host)" || fail "the Profiles page does not show the source: $(tui_screen)"
	tui_has "commit $(printf '%s' "$c2" | cut -c1-12)" || fail "the Profiles page does not show the commit $c2: $(tui_screen)"
	tui_has "File role.yaml from the source, commit $(printf '%s' "$c1" | cut -c1-12)" || fail "the Profiles page does not show the file and commit of the layer: $(tui_screen)"
	tui_has_action 'E take' || fail "the Profiles page does not offer to take: $(tui_screen)"
	ps_tui_close

	step 'a commit that was not shown is refused and the one that was shown is taken'
	if out=$(as_admin "sudo qhost profile source take role role.yaml --commit $(printf '%s' "$c1" | cut -c1-12) --confirm 2>&1"); then
		fail "take of a commit that was not shown succeeded: $out"
	fi
	[ "$(ps_layer role commit)" = "$c1" ] || fail "take of an old commit moved the record: $(ps_status)"
	[ "$(docker exec "$host" cat "$pf_dir/role.yaml")" = "$(printf '%b' "$ps_role_v1")" ] || fail 'the layer changed by a take of the old commit'
	out=$(as_admin "sudo qhost --output json profile source take role role.yaml --commit $c2 --confirm 2>/dev/null") || fail "take of $c2 failed: $out"
	take2_id=$(json_value "$(printf '%s' "$out" | tr -d ' \n')" journal_id)
	[ "$(docker exec "$host" cat "$pf_dir/role.yaml")" = "$(printf '%b' "$ps_role_v2")" ] || fail 'the layer does not hold the new file'
	[ "$(ps_layer role state)" = unchanged ] && [ "$(ps_layer role commit)" = "$c2" ] || fail "the layer is not unchanged at $c2: $(ps_status)"

	step 'undo puts the profile and its record back'
	as_admin "sudo qhost host undo $take2_id --confirm" >/dev/null 2>&1 || fail "undo of $take2_id failed"
	[ "$(docker exec "$host" cat "$pf_dir/role.yaml")" = "$(printf '%b' "$ps_role_v1")" ] || fail 'undo did not put the old profile back'
	[ "$(ps_layer role commit)" = "$c1" ] && [ "$(ps_layer role state)" = new-state-available ] || fail "undo did not put the record back: $(ps_status)"

	step 'ending the source keeps the repository and the profile of the layer and deletes what the service kept'
	as_admin 'sudo qhost profile source remove' >/dev/null 2>&1 && fail 'remove without --confirm succeeded'
	out=$(as_admin 'sudo qhost profile source remove --confirm 2>&1') || fail "remove failed: $out"
	[ "$(ps_status | jq -r .set)" = false ] || fail 'the source is still set after remove'
	docker exec "$host" test -d "$ps_dir/.git" || fail 'remove touched the repository'
	docker exec "$host" test -e "$pf_dir/role.yaml" || fail 'remove took the profile of the layer'
	docker exec "$host" sh -c 'ls /var/lib/qhost/profile-source* >/dev/null 2>&1' && fail 'remove left the state of the source'

	step 'a repository with a remote: the host key is shown, an unconfirmed or wrong fingerprint stores nothing, the deploy key has to be entered'
	docker exec "$prefix-git" su git -s /bin/sh -c 'git init -q --bare --initial-branch=main /srv/git/profiles.git' || fail 'cannot make profiles.git'
	as_admin "rm -rf ~/$ps_clone && git clone -q $ps_url ~/$ps_clone 2>/dev/null" || fail 'cannot clone profiles.git'
	ps_pushed role.yaml "$ps_role_v1" 'Add the role profile'
	fp=$(git_ed25519_fingerprint)
	out=$(as_admin "sudo qhost --output json profile source probe $ps_url 2>&1") || fail "probe failed: $out"
	printf '%s' "$out" | jq -e --arg f "$fp" '.fingerprint == $f and .pinned == false' >/dev/null || fail "probe does not show the host key $fp as new: $out"
	if out=$(as_admin "sudo qhost profile source set $ps_url 2>&1"); then fail "set without --confirm succeeded: $out"; fi
	printf '%s' "$out" | grep -q -- "--fingerprint $fp" || fail "set does not show the fingerprint to confirm: $out"
	if out=$(as_admin "sudo qhost profile source set $ps_url --confirm 2>&1"); then fail "set without a terminal and a fingerprint succeeded: $out"; fi
	printf '%s' "$out" | grep -q -- '--fingerprint' || fail "the refusal does not name --fingerprint: $out"
	if out=$(as_admin "sudo qhost profile source set $ps_url --fingerprint SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA --confirm 2>&1"); then
		fail "set with a wrong fingerprint succeeded: $out"
	fi
	[ "$(ps_status | jq -r .set)" = false ] || fail 'a source was set without the confirmed host key'
	out=$(as_admin "sudo qhost --output json profile source set $ps_url --fingerprint $fp --confirm 2>&1") || fail "set with the fingerprint failed: $out"
	ps_pub=$(printf '%s' "$out" | jq -r .public_key)
	case $ps_pub in ssh-ed25519\ *) ;; *) fail "set shows no public key: $out" ;; esac
	[ "$(ps_status | jq -r .host_key)" = "$fp" ] || fail "the status does not show the confirmed host key: $(ps_status)"
	if as_admin 'sudo qhost profile source fetch' >/dev/null 2>&1; then fail 'fetch worked before the deploy key was entered'; fi
	[ -n "$(ps_status | jq -r '.error // empty')" ] && [ -z "$(ps_status | jq -r '.commit // empty')" ] || fail "the status does not name the failed attempt: $(ps_status)"
	printf '%s\n' "$ps_pub" | docker exec -i "$prefix-git" sh -c 'cat >>/srv/git/.ssh/authorized_keys'

	step 'with the deploy key entered fetch reads the repository, take gives the layer the file at the shown commit'
	r1=$(remote_head "$ps_url")
	out=$(as_admin 'sudo qhost profile source fetch 2>&1') || fail "fetch failed with the deploy key: $out"
	ps_status | jq -e --arg c "$r1" '.commit == $c and (.error // "") == ""' >/dev/null || fail "the status does not show the commit $r1: $(ps_status)"
	out=$(as_admin "sudo qhost profile source take base role.yaml --commit $r1 --confirm 2>&1") || fail "take from the remote failed: $out"
	[ "$(ps_layer base commit)" = "$r1" ] && [ "$(ps_layer base state)" = unchanged ] || fail "the base is not unchanged at $r1: $(ps_status)"

	step 'a new commit at the remote shows as a new state, the layer stays, and Platform > Profiles shows the server, its keys and the new state'
	ps_pushed role.yaml "$ps_role_v2" 'Add a recipe'
	r2=$(remote_head "$ps_url")
	[ "$r2" != "$r1" ] || fail 'the push made no new commit'
	as_admin 'sudo qhost profile source fetch' >/dev/null 2>&1 || fail 'fetch of the new commit failed'
	[ "$(ps_layer base state)" = new-state-available ] && [ "$(ps_layer base commit)" = "$r1" ] || fail "the base does not show the new state: $(ps_status)"
	[ "$(docker exec "$host" cat "$pf_dir/base.yaml")" = "$(printf '%b' "$ps_role_v1")" ] || fail 'the base changed without a confirmation'
	ps_tui_open
	tui_wait 'a new state is available' 10
	tui_has "Source: $ps_url (a Git server, reached over SSH)" || fail "the Profiles page does not show the server: $(tui_screen)"
	tui_has "commit $(printf '%s' "$r2" | cut -c1-12)" || fail "the Profiles page does not show the commit $r2: $(tui_screen)"
	tui_has 'ssh-ed25519' || fail "the Profiles page does not show the deploy key: $(tui_screen)"
	tui_has "$fp" || fail "the Profiles page does not show the confirmed host key: $(tui_screen)"
	ps_tui_close
	out=$(as_admin "sudo qhost profile source take base role.yaml --commit $r2 --confirm 2>&1") || fail "take of the new state failed: $out"
	[ "$(ps_layer base state)" = unchanged ] && [ "$(ps_layer base commit)" = "$r2" ] || fail "the base is not unchanged at $r2: $(ps_status)"

	step 'the section leaves the host as it found it'
	ps_restore
	pf_restore
	docker exec "$host" sh -c 'ls /var/lib/qhost/profile-source* >/dev/null 2>&1' && fail 'the state of the source is left'
	log 'scenario: a repository on the host and one with a remote were the source of profiles, a new state showed as a deviation and was taken at the shown commit'
}
