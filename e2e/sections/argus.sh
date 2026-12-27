#!/bin/sh
# Section argus: the recipe Qatlas Argus, which installs the signed release of qargus in the home of one user, and the
# shipped profiles secure-base and test-server. The releases fake serves releases of castrowithcee/qatlas-argus that the
# section builds and signs with the test key of the build (release_test_recipe in lib/host.sh); the program in them is a
# stand-in that answers 'qargus version'. For a user who is not the caller and has a home of mode 0750, install changes
# nothing without --confirm, refuses a release with an invalid signature before anything is written, takes the newest
# stable release although there is a newer prerelease, and writes the program and the manpage as that user. remove is
# refused while the service of the user is there, keeps the data of the user, and the undo brings the same version back.
# A qargus that the administrator put in place is foreign, is not overwritten, is taken over and stays when the lead ends.
# A link at the place of the program, to a file of root, changes nothing of that file. Then the role test-server on the
# base secure-base installs git, make, argus and fail2ban with 'qhost profile apply recipes'. The section puts the
# packages, the files and the services of the host back as it found them.
# Needs install: the host service, the release and the journal of the host changes. It uses the helpers of the sections
# software, profiles, epel and fail2ban.
# Sourced by run.sh; defines only functions and constants.

ag_user=e2e-argus
ag_root_file=/var/tmp/e2e-argus-root
ag_state_save=/var/tmp/e2e-argus-recipes.json
# The folders of ~/.local that an install may create, each after the one it lies in.
ag_folders='.local .local/bin .local/share .local/share/man .local/share/man/man1'

# ag_publish builds the release $1 of the stand-in qargus, signed with the key $2, and publishes it on the releases fake.
ag_publish() {
	dir=$work/argus-releases/$1
	name=qargus_$1_linux_$(host_arch).tar.gz
	mkdir -p "$dir" "$dir.files/bin" "$dir.files/share/man/man1"
	printf '#!/bin/sh\n[ "$1" = version ] && echo qargus %s\n' "$1" >"$dir.files/bin/qargus"
	chmod 755 "$dir.files/bin/qargus"
	printf '.TH QARGUS 1 %s\n' "$1" >"$dir.files/share/man/man1/qargus.1"
	tar -C "$dir.files" -czf "$dir/$name" bin/qargus share/man/man1/qargus.1 || fail "cannot pack the release $1 of Argus"
	(cd "$dir" && sha256sum "$name" >checksums.txt && ssh-keygen -q -Y sign -f "$2" -n qargus-release checksums.txt) ||
		fail "cannot sign the release $1 of Argus"
	docker cp "$dir" "$prefix-releases:/srv/argus-releases/$1" || fail "cannot publish the release $1 of Argus"
}

ag_unpublish() {
	docker exec "$prefix-releases" rm -rf "/srv/argus-releases/$1" || fail "cannot remove the release $1 of Argus"
}

# ag_row prints the object that sudo qhost software list shows for argus, flat. With sudo, since only root may look into
# the home of another user.
ag_row() {
	flat=$(as_admin 'sudo qhost --output json software list 2>&1' | tr -d ' \n') || fail "qhost software list failed: $flat"
	printf '%s' "$flat" | tr '}' '\n' | grep '"name":"argus"' || true
}

# ag_shows succeeds when sudo qhost software list shows argus with the status $1 and, with $2, that version of qargus.
ag_shows() {
	row=$(ag_row)
	printf '%s' "$row" | grep -q "\"status\":\"$1\"" || return 1
	[ -z "${2:-}" ] || printf '%s' "$row" | grep -q "\"versions\":\\[\"qargus$2\"\\]"
}

ag_journal_count() {
	docker exec "$host" sh -c 'ls /var/lib/qhost-host/journal 2>/dev/null | wc -l'
}

# ag_admin_files makes the script on standard input the qargus of the administrator, the way a user puts it there.
ag_admin_files() {
	docker exec -i -u "$admin" "$host" sh -ec 'umask 022; mkdir -p ~/.local/bin; cat >~/.local/bin/qargus; chmod 755 ~/.local/bin/qargus'
}

# ag_prepare keeps what the section changes outside the releases fake and makes the user with a home of mode 0750.
ag_prepare() {
	ag_admin_home=$(docker exec "$host" getent passwd "$admin" | cut -d : -f 6)
	[ -n "$ag_admin_home" ] || fail "cannot read the home folder of $admin"
	ag_new_folders=
	for dir in $ag_folders; do
		docker exec "$host" test -e "$ag_admin_home/$dir" || ag_new_folders="$dir $ag_new_folders"
	done
	docker exec "$host" test ! -e "$ag_admin_home/.local/bin/qargus" || fail "$ag_admin_home/.local/bin/qargus exists before the section"
	docker exec "$host" sh -c "rm -f $ag_state_save; [ ! -e /etc/qhost/recipes.json ] || cp -a /etc/qhost/recipes.json $ag_state_save" ||
		fail 'cannot keep the state file of the recipes'
	ensure_user "$ag_user"
	ag_home=$(docker exec "$host" getent passwd "$ag_user" | cut -d : -f 6)
	docker exec "$host" chmod 0750 "$ag_home" || fail "cannot close the home of $ag_user"
	mkdir -p "$work/argus-releases"
}

# ag_restore removes the user, the folders the section made for the administrator and its releases, and puts the state
# file of the recipes back.
ag_restore() {
	for dir in $ag_new_folders; do
		docker exec "$host" rmdir "$ag_admin_home/$dir" 2>/dev/null || true
	done
	docker exec "$host" userdel -r "$ag_user" >/dev/null 2>&1 || fail "cannot remove the test user $ag_user"
	docker exec "$host" rm -f "$ag_root_file"
	docker exec "$host" sh -c "rm -f /etc/qhost/recipes.json; [ ! -e $ag_state_save ] || mv $ag_state_save /etc/qhost/recipes.json" ||
		fail 'cannot put the state file of the recipes back'
	docker exec "$prefix-releases" sh -c 'rm -rf /srv/argus-releases/*' || fail 'cannot remove the releases of Argus'
}

# ag_install proves the refusals before an install, the release that is taken and the files of the user.
ag_install() {
	step 'software install argus for another user shows its plan and changes nothing without --confirm'
	ag_publish v1.0.0 "$work/keys/argus"
	ag_publish v1.1.0 "$work/keys/argus"
	ag_publish v1.2.0-rc.1 "$work/keys/argus"
	entries=$(ag_journal_count)
	ag_shows missing || fail "software list does not show argus as missing: $(ag_row)"
	if out=$(as_admin "sudo qhost software install argus user=$ag_user 2>&1"); then
		fail "software install without --confirm succeeded: $out"
	else
		rc=$?
		[ "$rc" -eq 2 ] || fail "software install without --confirm ended with the code $rc, want 2: $out"
	fi
	printf '%s' "$out" | grep -q 'castrowithcee/qatlas-argus' || fail "the plan does not name the repository of the release: $out"
	docker exec "$host" test ! -e "$ag_home/.local" || fail 'software install without --confirm wrote into the home'
	[ "$(ag_journal_count)" = "$entries" ] || fail 'software install without --confirm wrote a journal entry'

	step 'a release with an invalid signature is refused: nothing in the home and no journal entry'
	ag_publish v1.3.0 "$work/keys/release"
	if out=$(as_admin "sudo qhost software install argus user=$ag_user --confirm 2>&1"); then
		fail "software install took a release with an invalid signature: $out"
	fi
	printf '%s' "$out" | grep -q 'qargus is not installed' || fail "the refusal does not say that qargus is not installed: $out"
	docker exec "$host" test ! -e "$ag_home/.local" || fail 'a refused release left files in the home'
	[ "$(ag_journal_count)" = "$entries" ] || fail 'a refused release wrote a journal entry'
	ag_shows missing || fail "software list does not show argus as missing after the refusal: $(ag_row)"
	ag_unpublish v1.3.0

	step 'software install takes the newest stable release, not the newer prerelease, and writes the files as the user'
	flat=$(software_apply install argus "user=$ag_user")
	ag_install_id=$(json_value "$flat" journal_id)
	[ -n "$ag_install_id" ] || fail "software install reports no journal entry: $flat"
	printf '%s' "$flat" | grep -q '"result":"applied"' || fail "software install does not report the result applied: $flat"
	group=$(docker exec "$host" id -gn "$ag_user")
	got=$(docker exec "$host" stat -c %U:%G:%a "$ag_home/.local/bin/qargus")
	[ "$got" = "$ag_user:$group:755" ] || fail "the program is $got, want $ag_user:$group:755"
	got=$(docker exec "$host" stat -c %U:%G:%a "$ag_home/.local/share/man/man1/qargus.1")
	[ "$got" = "$ag_user:$group:644" ] || fail "the manpage is $got, want $ag_user:$group:644"
	[ "$(as_user "$ag_user" '~/.local/bin/qargus version')" = 'qargus v1.1.0' ] || fail 'the installed program is not v1.1.0'
	ag_shows installed v1.1.0 || fail "software list does not show argus v1.1.0 as installed: $(ag_row)"
	software_journal_has "$ag_install_id" recipe.install
}

# ag_remove proves the refusal beside the service of the user, what a removal keeps and its undo.
ag_remove() {
	step 'software remove is refused while the service of the user is set up, then keeps the data of the user'
	as_user "$ag_user" 'umask 022; mkdir -p ~/.config/systemd/user ~/.config/qargus ~/.local/share/qargus &&
		: >~/.config/systemd/user/qargus.service && echo invented >~/.config/qargus/config && echo invented >~/.local/share/qargus/data' ||
		fail 'cannot write the invented files of the user'
	if out=$(as_admin 'sudo qhost software remove argus --confirm 2>&1'); then
		fail "software remove succeeded beside the service of the user: $out"
	fi
	printf '%s' "$out" | grep -q 'is still set up' || fail "the refusal does not name the service: $out"
	docker exec "$host" test -x "$ag_home/.local/bin/qargus" || fail 'the refused removal removed the program'
	ag_shows installed v1.1.0 || fail "software list does not show argus as installed after the refusal: $(ag_row)"
	as_user "$ag_user" 'rm ~/.config/systemd/user/qargus.service' || fail 'cannot remove the invented service'
	flat=$(software_apply remove argus)
	ag_remove_id=$(json_value "$flat" journal_id)
	[ -n "$ag_remove_id" ] || fail "software remove reports no journal entry: $flat"
	docker exec "$host" test ! -e "$ag_home/.local/bin/qargus" || fail 'software remove left the program'
	docker exec "$host" test ! -e "$ag_home/.local/share/man/man1/qargus.1" || fail 'software remove left the manpage'
	docker exec "$host" test -f "$ag_home/.config/qargus/config" || fail 'software remove removed the settings of the user'
	docker exec "$host" test -f "$ag_home/.local/share/qargus/data" || fail 'software remove removed the data of the user'
	ag_shows missing || fail "software list does not show argus as missing after the removal: $(ag_row)"
	software_journal_has "$ag_remove_id" recipe.remove

	step 'the undo of the removal brings the same version back although there is a newer release'
	ag_publish v1.4.0 "$work/keys/argus"
	out=$(as_admin "sudo qhost --output json host undo $ag_remove_id --confirm 2>&1") || fail "undo of software remove failed: $out"
	ag_shows installed v1.1.0 || fail "software list does not show argus v1.1.0 after the undo: $(ag_row)"
	software_apply remove argus >/dev/null
	ag_unpublish v1.4.0
}

# ag_foreign proves a qargus that the administrator put in place and a link to a file of root.
ag_foreign() {
	step 'a qargus that a user put there is foreign: install refuses it, take-over leads it and remove keeps it'
	printf '#!/bin/sh\n[ "$1" = version ] && echo qargus v0.9.0\n' | ag_admin_files || fail 'cannot write the qargus of the user'
	sum=$(docker exec "$host" sha256sum "$ag_admin_home/.local/bin/qargus")
	ag_shows foreign v0.9.0 || fail "software list does not show the qargus of the user as foreign: $(ag_row)"
	if out=$(as_admin 'sudo qhost software install argus --confirm 2>&1'); then fail "software install overwrote a foreign qargus: $out"; fi
	printf '%s' "$out" | grep -q 'take it over' || fail "the refused software install does not point to take-over: $out"
	[ "$(docker exec "$host" sha256sum "$ag_admin_home/.local/bin/qargus")" = "$sum" ] || fail 'the refused install changed the program'
	software_apply take-over argus >/dev/null
	ag_shows taken-over v0.9.0 || fail "software list does not show argus as taken over: $(ag_row)"
	software_apply remove argus >/dev/null
	[ "$(docker exec "$host" sha256sum "$ag_admin_home/.local/bin/qargus")" = "$sum" ] ||
		fail 'software remove of a taken-over qargus changed the program'
	ag_shows foreign || fail "software list does not show argus as foreign after the removal: $(ag_row)"
	docker exec "$host" rm -f "$ag_admin_home/.local/bin/qargus"

	step 'a link at the place of the program to a file of root changes nothing of that file'
	docker exec "$host" sh -c "printf 'invented root file\n' >$ag_root_file && chmod 0644 $ag_root_file" || fail 'cannot write the file of root'
	root_before=$(docker exec "$host" sh -c "stat -c %U:%G:%a $ag_root_file && sha256sum $ag_root_file")
	as_user "$ag_user" "ln -s $ag_root_file ~/.local/bin/qargus" || fail 'cannot make the link'
	if out=$(as_admin "sudo qhost software install argus user=$ag_user --confirm 2>&1"); then
		fail "software install wrote over a link: $out"
	fi
	if out=$(as_admin "sudo qhost software take-over argus user=$ag_user --confirm 2>&1"); then
		fail "software take-over took a link: $out"
	fi
	printf '%s' "$out" | grep -q 'does not answer as qargus' || fail "the refused take-over does not say why: $out"
	[ "$(docker exec "$host" sh -c "stat -c %U:%G:%a $ag_root_file && sha256sum $ag_root_file")" = "$root_before" ] ||
		fail 'the file of root changed through the link'
	docker exec "$host" test -L "$ag_home/.local/bin/qargus" || fail 'the link of the user is gone'
	as_user "$ag_user" 'rm ~/.local/bin/qargus' || fail 'cannot remove the link'
}

# ag_source makes the packages of make and fail2ban available: the local package source on Debian; on the Rocky hosts the
# copy of EPEL for fail2ban and beside it the local source, which has make.
ag_source() {
	case $host_os in
	rocky*)
		epel_serve
		docker exec "$host" sh -ec '
			printf "[qhost-e2e]\nname=qhost e2e\nbaseurl=file:///srv/e2e-rpm\nenabled=1\ngpgcheck=0\nrepo_gpgcheck=0\n" \
				>/etc/yum.repos.d/qhost-e2e.repo
			dnf -y --refresh makecache >/dev/null'
		;;
	*) packages_provide_updates ;;
	esac
}

ag_source_reset() {
	case $host_os in
	rocky*)
		docker exec "$host" sh -c 'rm -rf /etc/yum.repos.d/qhost-e2e.repo /var/cache/dnf/qhost-e2e-*'
		epel_unserve
		;;
	*) packages_reset_updates ;;
	esac
}

# ag_profile proves that the base secure-base with the role test-server sets up a test server.
ag_profile() {
	step 'the base secure-base with the role test-server installs git, make, argus and fail2ban'
	# The list of fail2ban.sh, so that f2b_purge takes away every package that comes with this step.
	f2b_known >"$work/fail2ban-packages"
	ag_source || fail 'cannot provide the package sources'
	pf_prepare
	as_admin 'qhost profile show secure-base >~/e2e-profile-base.yaml && qhost profile show test-server >~/e2e-profile-role.yaml' ||
		fail 'cannot print the shipped profiles'
	for layer in base role; do
		out=$(as_admin "sudo qhost profile assign $layer ~/e2e-profile-$layer.yaml --confirm 2>&1") || fail "profile assign $layer failed: $out"
	done
	out=$(as_admin 'qhost --output json profile compare 2>&1') || fail "qhost profile compare failed: $out"
	printf '%s' "$out" | jq -e '[.[] | select(.block == "recipes") | .steps[].args[0]] == ["git", "make", "argus", "fail2ban"]' >/dev/null ||
		fail "qhost profile compare does not plan git, make, argus and fail2ban: $out"
	out=$(as_admin 'sudo qhost --output json profile apply recipes --confirm 2>&1') || fail "profile apply recipes failed: $out"
	[ "$(pf_status recipes)" = fits ] || fail "recipes are '$(pf_status recipes)' after profile apply, want fits: $out"
	for recipe in git make argus fail2ban; do
		case $(software_status "$recipe") in
		installed | taken-over) ;;
		*) fail "software list shows $(software_status "$recipe") for $recipe after profile apply" ;;
		esac
	done
	[ -n "$(package_version git)" ] && [ -n "$(package_version make)" ] || fail 'git or make is not installed after profile apply'
	[ "$(docker exec "$host" systemctl is-active fail2ban)" = active ] || fail 'fail2ban does not run after profile apply'
	# Without a user setting argus goes to the administrator who confirms the change.
	ag_shows installed v1.1.0 || fail "software list does not show argus v1.1.0 after profile apply: $(ag_row)"
	got=$(docker exec "$host" stat -c %U:%a "$ag_admin_home/.local/bin/qargus")
	[ "$got" = "$admin:755" ] || fail "the program of the administrator is $got, want $admin:755"

	for recipe in argus fail2ban make git; do
		software_apply remove "$recipe" >/dev/null
	done
	docker exec "$host" test ! -e "$ag_admin_home/.local/bin/qargus" || fail 'software remove left the program of the administrator'
	f2b_purge || fail 'cannot purge what the recipes left'
	pf_restore
	ag_source_reset || fail 'cannot reset the package sources'
}

scenario_argus() {
	ag_prepare
	ag_install
	ag_remove
	ag_foreign
	ag_profile
	ag_restore
	log "scenario: argus installed as $ag_install_id for $ag_user, removed as $ag_remove_id, a foreign qargus taken over and the role test-server applied"
}
