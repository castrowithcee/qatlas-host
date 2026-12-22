#!/bin/sh
# Section software: the recipes. On a fresh host qhost software list and show only read: the state file of the
# recipes does not exist afterwards and no journal entry is written. The test recipe, which only the test release
# carries, for the dummy package qhost-e2e-recipe of the local package source (see base.Dockerfile) is installed
# with sudo, set up, set up again and removed, each as a journal entry with the person behind sudo, and the undo of
# a new setting and of the removal brings the previous state back. A package that is already there is read as
# foreign, stays unchanged until it is taken over, and removing a taken-over tool ends only the lead of qhost.
# The tmux recipe is taken over from the tmux of the image and imports a configuration for a user and for the system,
# undone each time. restic and borg install their package on Debian; on the Rocky hosts, where the packages are only
# in EPEL, the section epel covers them. So it does for fzf; here the work tool is mc on the Rocky hosts, whose
# distribution has it, and fzf on Debian, each a dummy package. It runs on Debian and on the Rocky Linux hosts, each with the package source of its family (lib/packages.sh).
# There the recipe wireguard installs the package of the distribution, and the hub of the VPN, which needs a running
# firewall, here firewalld, is refused before it installs anything; the section vpn covers the hub.
# Needs install: the host service, the release with the test recipe and the journal of the host changes.
# Sourced by run.sh; defines only functions and constants.

# software_row prints the object that qhost software list shows for the recipe $1, flat, read without sudo.
software_row() {
	flat=$(as_admin 'qhost --output json software list 2>&1' | tr -d ' \n') || fail "qhost software list failed: $flat"
	printf '%s' "$flat" | tr '}' '\n' | grep "\"name\":\"$1\"" || true
}

# software_status prints the status that qhost software list shows for the recipe $1 (default the test recipe),
# read without sudo.
software_status() {
	software_row "${1:-test-tool}" | grep -o '"status":"[^"]*"' | head -n 1 | cut -d '"' -f 4
}

# software_installed prints yes when the dummy package is installed on the host.
software_installed() {
	if [ -n "$(package_version "$test_recipe_package")" ]; then
		echo yes
	else
		echo no
	fi
}

# software_apply runs sudo qhost software $@ --confirm and prints its JSON report, flat; it fails the section when
# the change does not stand.
software_apply() {
	out=$(as_admin "sudo qhost --output json software $* --confirm 2>&1") || fail "qhost software $* failed: $out"
	printf '%s' "$out" | tr -d ' \n'
}

# software_refused runs sudo qhost software $@ --confirm, which has to refuse because a file of the recipe was changed
# by hand, and prints the JSON report of the refusal.
software_refused() {
	if out=$(as_admin "sudo qhost --output json software $* --confirm 2>/dev/null"); then
		fail "qhost software $* overwrote or removed a file changed by hand: $out"
	fi
	printf '%s' "$out"
}

# software_replace_option prints the option that gives up the first changed file of the refusal $1.
software_replace_option() {
	printf '%s' "$1" | jq -er '.changed_files[0] | "--replace-changed=" + .version + ":" + .path' ||
		fail "the refusal does not name a changed file: $1"
}

# software_journal_has checks that the journal of the host lists the entry $1 for the action $2.
software_journal_has() {
	out=$(as_admin 'sudo qhost --output json host journal 2>&1') || fail "sudo qhost host journal failed: $out"
	printf '%s' "$out" | tr -d ' \n' | grep -q "\"id\":\"$1\"[^}]*\"action\":\"$2\"" ||
		fail "the journal does not list $1 as $2: $out"
}

# scenario_software runs the section; see its head.
scenario_software() {
	step 'on a fresh host software list and show only read: no state file, no journal entry'
	entries_before=$(docker exec "$host" sh -c 'ls /var/lib/qhost-host/journal 2>/dev/null | wc -l')
	[ "$(software_status)" = missing ] || fail 'the test recipe is not missing on a fresh host'
	out=$(as_admin 'qhost --output json software show test-tool 2>&1') || fail "qhost software show failed: $out"
	flat=$(printf '%s' "$out" | tr -d ' \n')
	printf '%s' "$flat" | grep -q "\"packages\":\\[\"$test_recipe_package\"\\]" || fail "software show does not name the package: $out"
	printf '%s' "$flat" | grep -q 'token(masked):secret,keptinthevault' || fail "software show does not mark the token as secret: $out"
	docker exec "$host" test ! -e /etc/qhost/recipes.json || fail 'software list or show created the state file'
	[ "$(docker exec "$host" sh -c 'ls /var/lib/qhost-host/journal 2>/dev/null | wc -l')" = "$entries_before" ] ||
		fail 'software list or show wrote a journal entry'
	[ "$(software_installed)" = no ] || fail "$test_recipe_package is installed on a fresh host"
	reader=$(as_user e2e-hostreader 'qhost software list 2>&1 || true')
	printf '%s' "$reader" | grep -q 'qhost is reserved for administrators (sudo)' || fail "e2e-hostreader reads the recipes: $reader"
	if out=$(as_admin 'qhost software install test-tool --confirm 2>&1'); then fail "software install without root succeeded: $out"; fi
	printf '%s' "$out" | grep -q 'must run as root' || fail "software install without root does not say that it needs root: $out"

	step 'software install shows the sentence and the commands and changes nothing without --confirm'
	packages_provide_updates || fail 'cannot refresh the local package source'
	if out=$(as_admin 'sudo qhost software install test-tool greeting=howdy 2>&1'); then
		fail "software install without --confirm succeeded: $out"
	else
		rc=$?
		[ "$rc" -eq 2 ] || fail "software install without --confirm ended with the code $rc, want 2: $out"
	fi
	printf '%s' "$out" | grep -q 'These commands run as root' || fail "software install without --confirm does not show its plan: $out"
	printf '%s' "$out" | grep -q "$(package_tool)" || fail "software install without --confirm does not show the package command: $out"
	[ "$(software_installed)" = no ] || fail 'software install without --confirm installed the package'
	docker exec "$host" test ! -e /etc/qhost/recipes.json || fail 'software install without --confirm wrote the state file'

	step 'sudo qhost software install installs the package, writes the settings and records the state'
	admin_uid=$(docker exec "$host" id -u "$admin")
	flat=$(software_apply install test-tool greeting=howdy)
	install_id=$(json_value "$flat" journal_id)
	[ -n "$install_id" ] || fail "software install reports no journal entry: $flat"
	printf '%s' "$flat" | grep -q '"action":"recipe.install"' || fail "software install does not name its action: $flat"
	printf '%s' "$flat" | grep -q '"result":"applied"' || fail "software install does not report the result applied: $flat"
	[ "$(software_installed)" = yes ] || fail "$test_recipe_package is not installed after software install"
	conf=$(docker exec "$host" cat /etc/default/qhost-test-tool)
	printf '%s' "$conf" | grep -qx 'greeting = howdy' || fail "the settings file lacks the greeting: $conf"
	printf '%s' "$conf" | grep -qx 'mode = quiet' || fail "the settings file lacks the default mode: $conf"
	[ "$(docker exec "$host" stat -c %U:%G:%a /etc/qhost/recipes.json)" = root:qhost:640 ] ||
		fail "/etc/qhost/recipes.json is $(docker exec "$host" stat -c %U:%G:%a /etc/qhost/recipes.json), want root:qhost:640"
	docker exec "$host" grep -q '"origin": *"installed"' /etc/qhost/recipes.json || fail 'the state file does not record the recipe as installed'
	[ "$(software_status)" = installed ] || fail "software list shows $(software_status), want installed"
	software_journal_has "$install_id" recipe.install

	step 'sudo qhost software configure writes the settings again and the undo brings the previous ones back'
	flat=$(software_apply configure test-tool mode=loud)
	configure_id=$(json_value "$flat" journal_id)
	[ -n "$configure_id" ] || fail "software configure reports no journal entry: $flat"
	docker exec "$host" grep -qx 'mode = loud' /etc/default/qhost-test-tool || fail 'software configure did not write the new mode'
	software_journal_has "$configure_id" recipe.configure
	out=$(as_admin "sudo qhost --output json host undo $configure_id --confirm 2>&1") || fail "undo of software configure failed: $out"
	docker exec "$host" grep -qx 'mode = quiet' /etc/default/qhost-test-tool || fail 'the undo did not bring the mode back'
	docker exec "$host" grep -qx 'greeting = howdy' /etc/default/qhost-test-tool || fail 'the undo lost the greeting'

	step 'a settings file changed by hand stays unless the change that shows it is chosen, and the undo brings it back'
	written=$(docker exec "$host" cat /etc/default/qhost-test-tool)
	docker exec "$host" sed -i 's/^mode = quiet$/mode = by-hand/' /etc/default/qhost-test-tool || fail 'cannot change the settings file'
	if out=$(as_admin 'sudo qhost software configure test-tool mode=loud --confirm 2>&1'); then fail "configure overwrote a change by hand: $out"; fi
	printf '%s' "$out" | grep -qF /etc/default/qhost-test-tool || fail "the refusal does not name the file: $out"
	printf '%s' "$out" | grep -qF -- '-mode = by-hand' || fail "the refusal does not show the difference: $out"
	docker exec "$host" grep -qx 'mode = by-hand' /etc/default/qhost-test-tool || fail 'the refused configure changed the file'
	option=$(software_replace_option "$(software_refused configure test-tool mode=loud)")
	flat=$(software_apply configure test-tool mode=loud "$option")
	replace_id=$(json_value "$flat" journal_id)
	docker exec "$host" grep -qx 'mode = loud' /etc/default/qhost-test-tool || fail 'configure with the choice did not replace the file'
	out=$(as_admin "sudo qhost --output json host undo $replace_id --confirm 2>&1") || fail "undo of the replacement failed: $out"
	docker exec "$host" grep -qx 'mode = by-hand' /etc/default/qhost-test-tool || fail 'the undo did not bring the change by hand back'
	printf '%s\n' "$written" | docker exec -i "$host" sh -c 'cat >/etc/default/qhost-test-tool' || fail 'cannot put the settings file back'
	if out=$(as_admin 'qhost software configure test-tool token=x --confirm 2>&1'); then fail "a secret setting was accepted as an argument: $out"; fi
	if docker exec "$host" grep -rq 'token' /etc/qhost/recipes.json /var/lib/qhost-host/journal 2>/dev/null; then
		fail 'a secret setting reached the state file or the journal'
	fi

	step 'sudo qhost software remove removes the package and the undo installs it again'
	flat=$(software_apply remove test-tool)
	remove_id=$(json_value "$flat" journal_id)
	[ -n "$remove_id" ] || fail "software remove reports no journal entry: $flat"
	[ "$(software_installed)" = no ] || fail "$test_recipe_package is still installed after software remove"
	[ "$(software_status)" = missing ] || fail "software list shows $(software_status) after software remove, want missing"
	software_journal_has "$remove_id" recipe.remove
	out=$(as_admin "sudo qhost --output json host undo $remove_id --confirm 2>&1") || fail "undo of software remove failed: $out"
	[ "$(software_installed)" = yes ] || fail 'the undo of software remove did not install the package'
	[ "$(software_status)" = installed ] || fail "software list shows $(software_status) after the undo, want installed"
	flat=$(software_apply remove test-tool)
	[ "$(software_installed)" = no ] || fail "$test_recipe_package is still installed after the second software remove"
	docker exec "$host" rm -f /etc/default/qhost-test-tool

	step 'a package that is already there is foreign, stays unchanged until it is taken over, and removing it ends only the lead'
	package_install_by_hand || fail "cannot install $test_recipe_package by hand"
	[ "$(software_status)" = foreign ] || fail "software list shows $(software_status) for a package that qhost did not install, want foreign"
	if out=$(as_admin 'sudo qhost software install test-tool --confirm 2>&1'); then fail "software install took over a foreign tool: $out"; fi
	docker exec "$host" test ! -e /etc/default/qhost-test-tool || fail 'a refused software install wrote the settings file'
	flat=$(software_apply take-over test-tool mode=loud)
	takeover_id=$(json_value "$flat" journal_id)
	[ -n "$takeover_id" ] || fail "software take-over reports no journal entry: $flat"
	printf '%s' "$flat" | grep -q '"action":"recipe.take-over"' || fail "software take-over does not name its action: $flat"
	[ "$(software_status)" = taken-over ] || fail "software list shows $(software_status) after take-over, want taken-over"
	docker exec "$host" test ! -e /etc/default/qhost-test-tool || fail 'software take-over wrote a file of the tool'
	software_journal_has "$takeover_id" recipe.take-over
	flat=$(software_apply remove test-tool)
	[ "$(software_installed)" = yes ] || fail 'software remove of a taken-over tool removed its package'
	[ "$(software_status)" = foreign ] || fail "software list shows $(software_status) after removing a taken-over tool, want foreign"
	package_remove_by_hand || fail "cannot remove $test_recipe_package"

	step 'the recipes restic and borg install their package and show its version, and removing ends it again'
	for pair in restic:restic borg:borgbackup; do
		recipe=${pair%%:*}
		pkg=${pair#*:}
		[ -z "$(package_version "$pkg")" ] || fail "$pkg is installed on a fresh host"
		row=$(software_row "$recipe")
		printf '%s' "$row" | grep -q '"status":"missing"' || fail "software list does not show $recipe as missing: $row"
		case $host_os in
		rocky*)
			# only in EPEL, which the section epel serves and sets up
			continue
			;;
		esac
		flat=$(software_apply install "$recipe")
		printf '%s' "$flat" | grep -q '"result":"applied"' || fail "software install $recipe does not report the result applied: $flat"
		version=$(package_version "$pkg")
		[ -n "$version" ] || fail "$pkg is not installed after software install $recipe"
		row=$(software_row "$recipe")
		printf '%s' "$row" | grep -q '"status":"installed"' || fail "software list does not show $recipe as installed: $row"
		printf '%s' "$row" | grep -q "\"versions\":\\[\"$pkg$version\"\\]" || fail "software list does not show the version $version of $pkg: $row"
		software_apply remove "$recipe" >/dev/null
		[ -z "$(package_version "$pkg")" ] || fail "$pkg is still installed after software remove $recipe"
	done

	step 'the tmux recipe: tmux is on the host, so it is foreign and is taken over, a configuration is imported for a user and for the system, and the undo restores the old files'
	# The package source of the test host has no tmux, which the image carries for the interface sections, so the
	# step starts from the foreign tool and leaves it installed.
	out=$(as_admin 'qhost --output json software list 2>&1') || fail "qhost software list failed: $out"
	printf '%s' "$out" | tr -d ' \n' | grep -q '"name":"tmux"[^}]*"status":"foreign"' || fail "software list does not show tmux as foreign: $out"
	flat=$(software_apply take-over tmux)
	printf '%s' "$flat" | grep -q '"action":"recipe.take-over"' || fail "software take-over tmux does not name its action: $flat"
	admin_home=$(docker exec "$host" getent passwd "$admin" | cut -d: -f6)
	[ -n "$admin_home" ] || fail "cannot read the home folder of $admin"
	as_admin "printf 'set -g mouse off\n' >~/.tmux.conf && chmod 0600 ~/.tmux.conf" || fail 'cannot write the old .tmux.conf'
	if out=$(printf 'set -g mouse on\n' | as_admin "sudo qhost host apply recipe.tmux-config user no-such-user-e2e --confirm 2>&1"); then
		fail "recipe.tmux-config for a user that does not exist succeeded: $out"
	fi
	if out=$(printf 'set -g mouse on\n' | as_admin "qhost host apply recipe.tmux-config user $admin --confirm 2>&1"); then
		fail "recipe.tmux-config without root succeeded: $out"
	fi
	printf '%s' "$out" | grep -q 'must run as root' || fail "recipe.tmux-config without root does not say that it needs root: $out"
	out=$(printf 'set -g mouse on\n' | as_admin "sudo qhost --output json host apply recipe.tmux-config user $admin --confirm 2>&1") ||
		fail "recipe.tmux-config for a user failed: $out"
	flat=$(printf '%s' "$out" | tr -d ' \n')
	import_id=$(json_value "$flat" journal_id)
	[ -n "$import_id" ] || fail "recipe.tmux-config reports no journal entry: $out"
	printf '%s' "$flat" | grep -q '"result":"applied"' || fail "recipe.tmux-config does not report the result applied: $out"
	[ "$(docker exec "$host" cat "$admin_home/.tmux.conf")" = 'set -g mouse on' ] || fail 'the imported configuration is not in ~/.tmux.conf'
	[ "$(docker exec "$host" stat -c %U:%a "$admin_home/.tmux.conf")" = "$admin:600" ] ||
		fail "~/.tmux.conf is $(docker exec "$host" stat -c %U:%a "$admin_home/.tmux.conf"), want $admin:600"
	software_journal_has "$import_id" recipe.tmux-config
	out=$(as_admin "sudo qhost --output json host undo $import_id --confirm 2>&1") || fail "undo of recipe.tmux-config failed: $out"
	[ "$(docker exec "$host" cat "$admin_home/.tmux.conf")" = 'set -g mouse off' ] || fail 'the undo did not bring the old ~/.tmux.conf back'
	as_admin "rm -f ~/.tmux.conf"
	out=$(as_admin "sudo qhost --output json host apply recipe.tmux-config user $admin base --confirm 2>&1 </dev/null") ||
		fail "recipe.tmux-config with the base configuration failed: $out"
	docker exec "$host" grep -q '^set -g mouse on' "$admin_home/.tmux.conf" || fail 'the base configuration is not in ~/.tmux.conf'
	as_admin "rm -f ~/.tmux.conf"
	docker exec "$host" test ! -e /etc/tmux.conf || fail '/etc/tmux.conf exists before the import'
	out=$(printf 'set -g mouse on\n' | as_admin "sudo qhost --output json host apply recipe.tmux-config system --confirm 2>&1") ||
		fail "recipe.tmux-config for the system failed: $out"
	system_id=$(json_value "$(printf '%s' "$out" | tr -d ' \n')" journal_id)
	docker exec "$host" grep -qx 'set -g mouse on' /etc/tmux.conf || fail 'the imported configuration is not in /etc/tmux.conf'
	as_admin "sudo qhost --output json host undo $system_id --confirm 2>&1" >/dev/null || fail 'undo of the system import failed'
	docker exec "$host" test ! -e /etc/tmux.conf || fail 'the undo did not remove the new /etc/tmux.conf'
	software_apply remove tmux >/dev/null
	[ -n "$(docker exec "$host" tmux -V 2>/dev/null)" ] || fail 'software remove of a taken-over tmux removed tmux'

	case $host_os in rocky*) work_tool=mc ;; *) work_tool=fzf ;; esac
	step "a work tool recipe ($work_tool) installs its package from the local source and removes it again"
	software_apply install "$work_tool" >/dev/null
	[ -n "$(package_version "$work_tool")" ] || fail "$work_tool is not installed after software install $work_tool"
	[ "$(software_status "$work_tool")" = installed ] || fail "software list shows $(software_status "$work_tool") for $work_tool, want installed"
	software_apply remove "$work_tool" >/dev/null
	[ -z "$(package_version "$work_tool")" ] || fail "$work_tool is still installed after software remove $work_tool"

	case $host_os in
	rocky*)
		step 'the recipe wireguard installs wireguard-tools of the distribution, takes over one that is there and removes it; the hub names firewalld'
		out=$(as_admin 'sudo qhost vpn hub setup vpn.example.org --confirm 2>&1') && fail "vpn hub setup succeeded on a host without a firewall: $out"
		printf '%s' "$out" | grep -q 'needs firewalld' || fail "the refused vpn hub setup does not name firewalld: $out"
		[ -z "$(package_version wireguard-tools)" ] || fail 'the refused vpn hub setup installed wireguard-tools'
		software_apply install wireguard >/dev/null
		docker exec "$host" wg --version >/dev/null || fail 'wg does not run after software install wireguard'
		[ "$(software_status wireguard)" = installed ] || fail "software list shows $(software_status wireguard) for wireguard, want installed"
		software_apply remove wireguard >/dev/null
		[ -z "$(package_version wireguard-tools)" ] || fail 'wireguard-tools is still installed after software remove wireguard'
		docker exec "$host" dnf install -y -q wireguard-tools >/dev/null || fail 'cannot install wireguard-tools by hand'
		software_apply take-over wireguard >/dev/null
		[ "$(software_status wireguard)" = taken-over ] || fail "software list shows $(software_status wireguard) for wireguard, want taken-over"
		software_apply remove wireguard >/dev/null
		[ -n "$(package_version wireguard-tools)" ] || fail 'software remove of a taken-over wireguard removed its package'
		docker exec "$host" rpm -e wireguard-tools || fail 'cannot remove wireguard-tools'
		;;
	esac

	step 'the action log names the person behind sudo for every recipe change'
	rows=$(host_audit_rows)
	for action in recipe.install recipe.configure recipe.remove recipe.take-over; do
		printf '%s' "$rows" | grep -q "\"client_uid\":$admin_uid,\"action\":\"host.change\",\"result\":\"success\"[^}]*\"change\":\"$action[0-9]" ||
			fail "the action log does not record $action for uid $admin_uid: $rows"
	done
	docker exec "$host" rm -f /etc/qhost/recipes.json
	packages_reset_updates || fail 'cannot reset the package source'
	log "scenario: recipe changes $install_id $configure_id $remove_id $takeover_id journaled"
}
