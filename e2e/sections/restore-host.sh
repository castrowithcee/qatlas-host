#!/bin/sh
# Section restore-host: the packages, recipes and accounts of one server come back on a second one from a snapshot of
# the regular backup. The first host has a foreign package source with its key (the signed copy of CrowdSec that the
# fakes serve) and a package of it, a package that no source of the second host offers, fail2ban with a setting of its
# own, the daemon.json of its Docker and accounts with passwords, keys and ranges of subordinate numbers, and saves to
# an SFTP target on the git platform. The second host has only the installed qhost, an administrator of the first setup
# that holds the number of one of the old accounts, an account of the same name as one of them and no daemon.json; it
# attaches the target and runs restore-packages, restore-recipes and restore-accounts. Each shows its entries and changes
# nothing without --confirm (exit code 2), names every entry with its result and changes nothing when run again. Old SSH
# keys come only with --add. The administrator of the second host is as before and no password hash is in any output or
# journal. The first host is put back as it was and the second one removed.
# Needs backups: restic and the regular backup of the first host. It uses the helpers of the sections backups (br_*, bt_*),
# crowdsec (cs_*), fail2ban (f2b_*), epel and stack-move (the second host). It runs on Debian and on the Rocky Linux
# hosts, since the programs of the accounts and of the package managers differ there.
# Sourced by run.sh; defines only functions and constants.

rs_target=e2e-sftp
rs_accounts='e2e-rs-free e2e-rs-taken e2e-rs-shared e2e-rs-locked'
rs_off=/var/lib/qhost-e2e/repos-off-restore
rs_numbers=/var/lib/qhost-host/restore-accounts

# rs_new_key prints the public half of a new SSH key with the comment $1; the private half is thrown away.
rs_new_key() {
	docker exec "$host" sh -ec "rm -f /tmp/rs-key /tmp/rs-key.pub; ssh-keygen -q -t ed25519 -N '' -C $1 -f /tmp/rs-key; cat /tmp/rs-key.pub; rm -f /tmp/rs-key /tmp/rs-key.pub" ||
		fail 'cannot make an SSH key'
}

# rs_authorize adds the public key $2 to the authorized_keys of the account $1.
rs_authorize() {
	printf '%s\n' "$2" | docker exec -i "$host" sh -ec "install -d -m 700 -o $1 -g $1 /home/$1/.ssh && cat >>/home/$1/.ssh/authorized_keys &&
		chown $1:$1 /home/$1/.ssh/authorized_keys && chmod 600 /home/$1/.ssh/authorized_keys" || fail "cannot give $1 a key"
}

# rs_password gives the account $1 a password made for this run.
rs_password() {
	printf '%s:%s\n' "$1" "$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')" | docker exec -i "$host" chpasswd || fail "cannot give $1 a password"
}

# rs_account creates the account $1 with the number $2 for it and its group and without subordinate numbers.
rs_account() {
	docker exec "$host" sh -ec "groupadd -g $2 $1 && useradd -u $2 -g $1 -m -s /bin/bash -K SUB_UID_COUNT=0 -K SUB_GID_COUNT=0 $1" ||
		fail "cannot create the account $1"
}

# rs_hash prints the password hash of the account $1 without its lock. It is never logged.
rs_hash() {
	docker exec "$host" getent shadow "$1" | cut -d : -f 2 | sed 's/^!*//'
}

# rs_run runs sudo qhost backup $@ and sets rs_rc, rs_json (standard output) and rs_err; both go to the output log.
rs_run() {
	rs_rc=0
	rs_json=$(as_admin "sudo qhost --output json backup $* 2>/tmp/e2e-restore.err") || rs_rc=$?
	rs_err=$(docker exec "$host" cat /tmp/e2e-restore.err)
	printf '%s\n%s\n' "$rs_json" "$rs_err" >>"$work/restore-host-output.log"
}

# rs_preview runs the step $@ without --confirm, which has to end with the code 2.
rs_preview() {
	rs_run "$@"
	[ "$rs_rc" = 2 ] || fail "$1 without --confirm ended with the code $rs_rc, want 2: $rs_json $rs_err"
}

# rs_apply runs the step $@ with --confirm.
rs_apply() {
	rs_run "$@" --confirm
	[ "$rs_rc" = 0 ] || fail "$1 failed with the code $rs_rc: $rs_json $rs_err"
}

# rs_entry fails unless the entry with the id $1 of the last output satisfies the jq filter $2.
rs_entry() {
	printf '%s' "$rs_json" | jq -es --arg id "$1" "[.. | objects | select(.id? == \$id)][0] | $2" >/dev/null ||
		fail "the entry $1 is not as expected ($2): $rs_json"
}

# rs_nothing_applied fails when the last run applied anything; $1 names it.
rs_nothing_applied() {
	printf '%s' "$rs_json" | jq -es '[.. | objects | select(.status? == "applied")] | length == 0' >/dev/null ||
		fail "the second run of $1 changed something: $rs_json"
}

# rs_admin prints everything about the administrator of the first setup of the host that a restore must leave alone.
# It holds the password hash, so it is compared and never logged.
rs_admin() {
	docker exec "$host" sh -ec "getent passwd $admin; getent shadow $admin; getent group $admin; id -G $admin
		find /home/$admin -printf '%p %U %G %m\n' | sort
		find /home/$admin -type f -exec sha256sum {} + | sort"
}

# rs_first_setup makes the data of the first host: accounts, fail2ban, packages and the foreign source.
rs_first_setup() {
	docker exec "$host" sh -c "for u in $rs_accounts; do ! id \$u >/dev/null 2>&1 || exit 1; done" || fail 'an account of the section is there already'
	for spec in 'e2e-rs-free 4002' 'e2e-rs-taken 4001' 'e2e-rs-shared 4003' 'e2e-rs-locked 4004'; do
		rs_account ${spec% *} ${spec#* }
		rs_password ${spec% *}
	done
	docker exec "$host" sh -ec 'groupadd -g 4010 e2e-rs-crew && usermod -a -G e2e-rs-crew e2e-rs-free &&
		usermod --add-subuids 3000000-3065535 --add-subgids 3000000-3065535 e2e-rs-free &&
		usermod --add-subuids 3200000-3265535 --add-subgids 3200000-3265535 e2e-rs-locked && usermod -L e2e-rs-locked' ||
		fail 'cannot set the groups and ranges of the accounts'
	rs_key_free=$(rs_new_key e2e-rs-free)
	rs_key_shared=$(rs_new_key e2e-rs-shared-old)
	rs_authorize e2e-rs-free "$rs_key_free"
	rs_authorize e2e-rs-shared "$rs_key_shared"
	rs_admin_keys=/home/$admin/.ssh/authorized_keys
	rs_had_keys=
	if docker exec "$host" test -e "$rs_admin_keys"; then
		docker exec "$host" cp -p "$rs_admin_keys" /var/lib/qhost-e2e/rs-admin-keys || fail 'cannot keep the keys of the administrator'
		rs_had_keys=1
	fi
	rs_authorize "$admin" "$(rs_new_key e2e-rs-admin)"

	bt_source || fail 'cannot refresh the local package source'
	software_apply install fail2ban maxretry=7 >/dev/null
	bt_source_reset || fail 'cannot reset the package source'
	case $host_os in
	rocky*)
		docker exec "$host" dnf install -y -q --disablerepo='*' "/srv/e2e-rpm/${test_recipe_package}-1.0-1.noarch.rpm" >/dev/null ||
			fail "cannot install $test_recipe_package"
		# The package manager reads the chosen packages from its cache only; the unreachable sources have none.
		docker exec "$host" sh -ec "mkdir -p $rs_off && mv /etc/yum.repos.d/*.repo $rs_off/" || fail 'cannot put the package sources aside'
		rs_source=/etc/yum.repos.d/e2e-foreign.repo
		rs_key=/etc/pki/rpm-gpg/RPM-GPG-KEY-e2e-foreign
		docker cp "$root/internal/software/recipes/keys/crowdsec-rpm.asc" "$host:$rs_key" || fail 'cannot write the key of the source'
		printf '[e2e-foreign]\nname=e2e foreign\nbaseurl=https://packagecloud.io/crowdsec/crowdsec/rpm_any/rpm_any/$basearch\nenabled=1\ngpgcheck=1\nrepo_gpgcheck=0\ngpgkey=file://%s\n' "$rs_key" |
			docker exec -i "$host" sh -c "cat >$rs_source" || fail 'cannot write the source'
		;;
	*)
		package_install_by_hand || fail "cannot install $test_recipe_package"
		rs_source=/etc/apt/sources.list.d/e2e-foreign.list
		rs_key=/etc/apt/keyrings/e2e-foreign.asc
		docker cp "$root/internal/software/recipes/keys/crowdsec.asc" "$host:$rs_key" || fail 'cannot write the key of the source'
		echo "deb [signed-by=$rs_key] https://packagecloud.io/crowdsec/crowdsec/debian bookworm main" |
			docker exec -i "$host" sh -c "cat >$rs_source" || fail 'cannot write the source'
		;;
	esac
	docker exec "$host" chmod 644 "$rs_key" "$rs_source"
	cs_serve
	cs_no_capi
	case $host_os in
	rocky*) docker exec "$host" dnf install -y -q --disablerepo='*' --enablerepo=e2e-foreign crowdsec >/dev/null || fail 'cannot install crowdsec from the foreign source' ;;
	*) docker exec "$host" sh -ec "apt-get update -qq -o Dir::Etc::sourcelist=$rs_source -o Dir::Etc::sourceparts=- -o APT::Get::List-Cleanup=0
		DEBIAN_FRONTEND=noninteractive apt-get install -y -q crowdsec >/dev/null" || fail 'cannot install crowdsec from the foreign source' ;;
	esac
	cs_unserve
	rs_daemon=$(docker exec "$host" cat /etc/docker/daemon.json) || fail 'the first host has no daemon.json'
	rs_source_text=$(docker exec "$host" cat "$rs_source")
}

# rs_first_reset puts the first host back as rs_first_setup found it.
rs_first_reset() {
	case $host_os in
	rocky*) docker exec "$host" sh -ec "rm -f $rs_source; mv $rs_off/*.repo /etc/yum.repos.d/; rmdir $rs_off" || fail 'cannot put the package sources back' ;;
	*) docker exec "$host" rm -f "$rs_source" || fail 'cannot remove the source' ;;
	esac
	bt_source || fail 'cannot refresh the local package source'
	software_apply remove fail2ban >/dev/null
	bt_source_reset || fail 'cannot reset the package source'
	cs_purge || fail 'cannot purge CrowdSec'
	f2b_purge || fail 'cannot purge the packages of the section'
	cs_source_drop || fail 'cannot remove the cache and key of the source'
	docker exec "$host" sh -c "rm -rf $rs_key /var/cache/dnf/e2e-foreign*"
	docker exec "$host" sh -ec "for u in $rs_accounts; do userdel -r \$u >/dev/null 2>&1; ! getent group \$u >/dev/null || groupdel \$u; done; groupdel e2e-rs-crew" || fail 'cannot remove the accounts'
	if [ -n "$rs_had_keys" ]; then
		docker exec "$host" mv /var/lib/qhost-e2e/rs-admin-keys "$rs_admin_keys" || fail 'cannot put the keys of the administrator back'
	else
		docker exec "$host" rm -f "$rs_admin_keys"
	fi
}

# rs_backup saves the first host to the SFTP target and switches the regular backup back to what it was.
rs_backup() {
	tui_log=$work/restore-host-screens.log
	: >"$tui_log"
	rs_prev=$(br_status | jq -r 'select(.enabled).target // empty')
	[ -n "$rs_prev" ] || fail "the regular backup is off before the section: $(br_status)"
	rs_timer=$(docker exec "$host" systemctl is-active qhost-backup.timer 2>&1 || true)
	bt_sftp_key_make
	bt_sftp_add
	rs_repo_key=$(bt_key_on_screen)
	[ -n "$rs_repo_key" ] || fail "backup target add shows no key: $(tui_screen)"
	tui_type "${rs_repo_key##*-}"
	tui_send Enter
	tui_wait 'add-exit=' 180
	tui_has 'add-exit=0' || fail "backup target add failed: $(tui_screen)"
	tui_tmux kill-server >/dev/null 2>&1 || true
	out=$(as_admin "sudo qhost backup enable $rs_target --confirm 2>&1") || fail "backup enable $rs_target failed: $out"
	br_run ok 300
	out=$(as_admin "sudo qhost backup enable $rs_prev --confirm 2>&1") || fail "backup enable $rs_prev failed: $out"
	out=$(as_admin "sudo qhost backup target remove $rs_target --confirm 2>&1") || fail "backup target remove $rs_target failed: $out"
}

# rs_backup_reset leaves a run of the previous target as the last result and its timer as it was.
rs_backup_reset() {
	br_run ok 300
	case $rs_timer in
	active) docker exec "$host" systemctl start qhost-backup.timer qhost-backup-check.timer || fail 'cannot start the timers of the regular backup' ;;
	esac
}

# rs_second_admin makes the administrator of the second host a complete one of the first setup, with a password and a key,
# and gives it the number $1.
rs_second_admin() {
	docker exec "$host" sh -ec "usermod -u $1 $admin && groupmod -g $1 $admin && chown -R $admin:$admin /home/$admin" ||
		fail 'cannot give the administrator of the second host another number'
	rs_password "$admin"
	rs_authorize "$admin" "$(rs_new_key e2e-rs-second-admin)"
}

# rs_second_setup prepares the second host and attaches the target of the first.
rs_second_setup() {
	sm_second_host
	# The number of e2e-rs-taken.
	rs_second_admin 4001
	rs_account e2e-rs-shared 4103
	rs_password e2e-rs-shared
	rs_key_second=$(rs_new_key e2e-rs-shared-new)
	rs_authorize e2e-rs-shared "$rs_key_second"
	docker exec "$host" usermod --add-subuids 3200000-3265535 --add-subgids 3200000-3265535 e2e-rs-shared || fail 'cannot set the ranges of e2e-rs-shared'

	rs_attach
}

# rs_attach installs restic on the second host, attaches the target of the first and sets rs_snap to its newest snapshot.
rs_attach() {
	bt_source || fail 'cannot refresh the local package source'
	software_apply install restic >/dev/null
	bt_source_reset || fail 'cannot reset the package source'
	docker exec "$rs_first" cat "$bt_ssh_key" | docker exec -i "$host" sh -c 'umask 077; cat >/root/rs-key' || fail 'cannot bring the SSH key to the second host'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'sudo qhost backup target add $rs_target sftp host=git.$domain user=e2e-backup auth=key path=$bt_sftp_path --ssh-key-file /root/rs-key --existing --confirm; echo add-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for backup target add --existing'
	tui_wait 'Key of the backups in the repository' 30
	tui_type "$rs_repo_key"
	tui_send Enter
	tui_wait 'add-exit=' 180
	tui_has 'add-exit=0' || fail "backup target add --existing failed: $(tui_screen)"
	tui_tmux kill-server >/dev/null 2>&1 || true
	rs_snap=$(as_admin "sudo qhost --output json backup target snapshots $rs_target --confirm 2>/dev/null" | jq -r '.snapshots[0].id // empty')
	[ -n "$rs_snap" ] || fail 'the target shows no snapshot on the second host'
}

# rs_packages restores the package source and the packages; the other package sources of the second host are put aside,
# as it has no internet.
rs_packages() {
	case $host_os in
	rocky*) docker exec "$host" sh -ec "mkdir -p $rs_off && mv /etc/yum.repos.d/*.repo $rs_off/" ;;
	*) docker exec "$host" sh -ec "mkdir -p $rs_off; for f in /etc/apt/sources.list /etc/apt/sources.list.d/*; do [ ! -e \$f ] || mv \$f $rs_off/; done" ;;
	esac || fail 'cannot put the package sources of the second host aside'
	rs_list=$(rs_installed)

	rs_preview restore-packages "$rs_target" "$rs_snap"
	rs_entry "source:$rs_source" '.state == "new" and .selected == "yes"'
	rs_entry package:crowdsec '.state == "new" and .selected == "yes"'
	rs_entry "package:$test_recipe_package" '.state == "new" and .selected == "yes"'
	rs_entry package:restic '.state == "present"'
	docker exec "$host" test ! -e "$rs_source" || fail 'the preview wrote the source'
	[ "$(rs_installed)" = "$rs_list" ] || fail 'the preview changed the packages'
	rs_skip=$(printf '%s' "$rs_json" | jq -rs --arg own "source:$rs_source" '[.. | objects | select(.kind? == "source" and .id != $own and .selected == "yes") | "--skip " + .id] | join(" ")')

	cs_serve
	cs_no_capi
	rs_apply restore-packages "$rs_target" "$rs_snap" $rs_skip
	rs_entry "source:$rs_source" '.status == "applied"'
	rs_entry package:crowdsec '.status == "applied"'
	rs_entry "package:$test_recipe_package" '.status == "skipped" and (.reason | contains("no package source of this server offers it"))'
	rs_entry package:restic '.status == "present"'
	[ "$(docker exec "$host" cat "$rs_source")" = "$rs_source_text" ] || fail 'the source differs from that of the first host'
	docker exec "$host" test -s "$rs_key" || fail 'the key of the source is missing'
	[ -n "$(package_version crowdsec)" ] || fail 'crowdsec is not installed'
	[ -z "$(package_version "$test_recipe_package")" ] || fail "$test_recipe_package is installed"
	printf '%s\n' "$rs_list" >"$work/restore-host-packages"
	rs_list=$(rs_installed)
	rs_gone=$(printf '%s\n' "$rs_list" | LC_ALL=C comm -13 - "$work/restore-host-packages")
	[ -z "$rs_gone" ] || fail "a package of the second host changed or went: $rs_gone"

	rs_apply restore-packages "$rs_target" "$rs_snap" $rs_skip
	rs_nothing_applied restore-packages
	rs_entry "source:$rs_source" '.status == "present"'
	rs_entry package:crowdsec '.status == "present"'
	[ "$(rs_installed)" = "$rs_list" ] || fail 'the second run changed the packages'
	cs_unserve
}

# rs_installed prints the installed packages of the host with their versions.
rs_installed() {
	case $host_os in
	rocky*) docker exec "$host" rpm -qa --queryformat '%{NAME} %{VERSION}-%{RELEASE}\n' | grep -v '^gpg-pubkey' | LC_ALL=C sort ;;
	*) docker exec "$host" dpkg-query -W -f '${Package} ${Version}\n' | LC_ALL=C sort ;;
	esac
}

# rs_recipes restores fail2ban with its setting and the daemon.json of Docker, which the second host does not have.
rs_recipes() {
	docker exec "$host" rm /etc/docker/daemon.json || fail 'cannot remove the daemon.json of the second host'
	case $host_os in
	rocky*) epel_serve ;;
	*) packages_provide_updates || fail 'cannot refresh the local package source' ;;
	esac

	rs_preview restore-recipes "$rs_target" "$rs_snap"
	rs_entry recipe:fail2ban '.state == "new" and .selected == "yes" and (.detail | contains("maxretry=7"))'
	rs_entry recipe:restic '.state == "present"'
	rs_entry docker:daemon.json '.state == "new" and .selected == "yes"'
	[ -z "$(package_version "$(rs_f2b_package)")" ] || fail 'the preview installed fail2ban'
	docker exec "$host" test ! -e /etc/docker/daemon.json || fail 'the preview wrote the daemon.json'

	rs_apply restore-recipes "$rs_target" "$rs_snap"
	rs_entry recipe:fail2ban '.status == "applied"'
	rs_entry docker:daemon.json '.status == "applied"'
	rs_entry recipe:restic '.status == "present"'
	docker exec "$host" grep -qx 'maxretry = 7' /etc/fail2ban/jail.d/qhost.local || fail 'fail2ban came without its setting'
	wait_for 'the jail sshd' 60 docker exec "$host" fail2ban-client status sshd
	[ "$(docker exec "$host" cat /etc/docker/daemon.json | jq -S .)" = "$(printf '%s' "$rs_daemon" | jq -S .)" ] || fail 'the daemon.json differs from that of the first host'
	wait_docker_boot 'the engine of the second host'
	docker exec "$host" docker info --format '{{.RegistryConfig.Mirrors}}' | grep -qF "registry.$domain" || fail 'Docker does not run with the restored daemon.json'
	as_admin 'sudo qhost --output json host journal 2>/dev/null' | jq -e '[.. | objects | select(.action? == "recipe.install" and .result? == "applied" and (.sentence | contains("fail2ban")))] | length > 0' >/dev/null ||
		fail 'the journal has no entry of the installation of fail2ban'

	rs_apply restore-recipes "$rs_target" "$rs_snap"
	rs_nothing_applied restore-recipes
	rs_entry recipe:fail2ban '.status == "present"'
	rs_entry docker:daemon.json '.status == "present"'
}

# rs_f2b_package prints the package of fail2ban on the host.
rs_f2b_package() {
	case $host_os in rocky*) echo fail2ban-server ;; *) echo fail2ban ;; esac
}

# rs_restore_accounts restores the accounts and then, with --add, the old keys. rs_old_* hold the lines of the first host.
rs_restore_accounts() {
	rs_shared_before=$(docker exec "$host" sh -c 'getent passwd e2e-rs-shared; getent shadow e2e-rs-shared; cat /home/e2e-rs-shared/.ssh/authorized_keys')

	rs_preview restore-accounts "$rs_target" "$rs_snap"
	rs_entry group:e2e-rs-crew '.state == "new" and .selected == "yes"'
	rs_entry user:e2e-rs-free '.state == "new" and .selected == "yes" and (.detail | contains("number 4002") and contains("e2e-rs-crew"))'
	rs_entry user:e2e-rs-taken '.state == "new" and (.reason | contains("which '"$admin"' has here"))'
	rs_entry user:e2e-rs-locked '.state == "new" and (.detail | contains("locked")) and (.reason | contains("without its subordinate numbers"))'
	rs_entry user:e2e-rs-shared '.state == "present"'
	rs_entry "user:$admin" '.state == "present"'
	rs_entry keys:e2e-rs-free '.state == "new" and .selected == "no"'
	rs_entry keys:e2e-rs-shared '.state == "new" and .selected == "no"'
	rs_entry "keys:$admin" '.state == "unusable"'
	docker exec "$host" sh -c "! id e2e-rs-free >/dev/null 2>&1 && test ! -e $rs_numbers" || fail 'the preview changed something'

	rs_apply restore-accounts "$rs_target" "$rs_snap"
	for id in group:e2e-rs-crew user:e2e-rs-free user:e2e-rs-taken user:e2e-rs-locked numbers:old-to-new; do
		rs_entry "$id" '.status == "applied"'
	done
	rs_entry user:e2e-rs-shared '.status == "present"'
	rs_entry keys:e2e-rs-shared '.status == "skipped"'

	for u in e2e-rs-free e2e-rs-locked; do
		[ "$(docker exec "$host" getent passwd "$u")" = "$(printf '%s\n' "$rs_old_passwd" | grep "^$u:")" ] || fail "the passwd line of $u differs from that of the first host"
		[ "$(docker exec "$host" getent shadow "$u")" = "$(printf '%s\n' "$rs_old_shadow" | grep "^$u:")" ] || fail "the shadow line of $u differs from that of the first host"
	done
	case $(docker exec "$host" getent shadow e2e-rs-locked | cut -d : -f 2) in '!'?*) ;; *) fail 'the locked account is not locked' ;; esac
	[ "$(docker exec "$host" getent shadow e2e-rs-taken)" = "$(printf '%s\n' "$rs_old_shadow" | grep '^e2e-rs-taken:')" ] || fail 'the password of e2e-rs-taken differs'
	[ "$(docker exec "$host" id -u e2e-rs-free)" = 4002 ] || fail 'the free number of e2e-rs-free did not stay'
	docker exec "$host" id -nG e2e-rs-free | tr ' ' '\n' | grep -qx e2e-rs-crew || fail 'e2e-rs-free is not in e2e-rs-crew'
	docker exec "$host" test ! -e /home/e2e-rs-free/.ssh/authorized_keys || fail 'the old key of e2e-rs-free came without --add'
	for f in subuid subgid; do
		[ "$(docker exec "$host" grep '^e2e-rs-free:' /etc/$f)" = e2e-rs-free:3000000:65536 ] || fail "e2e-rs-free does not have its old range in /etc/$f"
		docker exec "$host" sh -c "! grep -q '^e2e-rs-locked:' /etc/$f" || fail "e2e-rs-locked has a range in /etc/$f although it conflicts"
	done

	rs_taken=$(docker exec "$host" id -u e2e-rs-taken)
	[ "$rs_taken" != 4001 ] || fail 'e2e-rs-taken got the number of the administrator'
	[ "$(docker exec "$host" stat -c %U:%a "$rs_numbers")" = root:700 ] || fail 'the folder of the numbers is not open to root alone'
	[ "$(docker exec "$host" sh -c "stat -c %U:%a $rs_numbers/*.json")" = root:600 ] || fail 'the numbers are not readable by root alone'
	if as_admin "cat $rs_numbers/*.json" >/dev/null 2>&1; then fail 'the administrator reads the numbers without sudo'; fi
	docker exec "$host" sh -c "cat $rs_numbers/*.json" | jq -e --argjson taken "$rs_taken" \
		'([.users[] | select(.name == "e2e-rs-taken")][0] | .old == 4001 and .new == $taken) and
		([.users[] | select(.name == "e2e-rs-free")][0] | .old == 4002 and .new == 4002) and
		([.users[] | select(.name == "e2e-rs-shared")][0] | .old == 4003 and .new == 4103)' >/dev/null || fail 'the numbers of both servers are wrong'
	[ "$(docker exec "$host" sh -c 'getent passwd e2e-rs-shared; getent shadow e2e-rs-shared; cat /home/e2e-rs-shared/.ssh/authorized_keys')" = "$rs_shared_before" ] ||
		fail 'the account that was there changed'

	rs_apply restore-accounts "$rs_target" "$rs_snap"
	rs_nothing_applied restore-accounts
	rs_entry user:e2e-rs-free '.status == "present"'
	rs_entry numbers:old-to-new '.status == "present"'

	rs_apply restore-accounts "$rs_target" "$rs_snap" --add keys:e2e-rs-shared --add keys:e2e-rs-free
	rs_entry keys:e2e-rs-shared '.status == "applied"'
	rs_entry keys:e2e-rs-free '.status == "applied"'
	docker exec "$host" grep -qxF -- "$rs_key_free" /home/e2e-rs-free/.ssh/authorized_keys || fail 'the old key of e2e-rs-free is not there after --add'
	[ "$(docker exec "$host" stat -c %U:%G:%a /home/e2e-rs-free/.ssh/authorized_keys)" = e2e-rs-free:e2e-rs-free:600 ] || fail 'the keys of e2e-rs-free have the wrong owner'
	for key in "$rs_key_shared" "$rs_key_second"; do
		docker exec "$host" grep -qxF -- "$key" /home/e2e-rs-shared/.ssh/authorized_keys || fail 'e2e-rs-shared lacks a key after --add'
	done
	rs_apply restore-accounts "$rs_target" "$rs_snap" --add keys:e2e-rs-shared --add keys:e2e-rs-free
	rs_nothing_applied 'restore-accounts --add'
}

# rs_no_secrets fails when one of the values $rs_hashes is in an output or a journal of the second host.
rs_no_secrets() {
	{
		cat "$work/restore-host-output.log"
		docker exec "$host" journalctl --no-pager -q
		as_admin 'sudo qhost --output json host journal 2>&1'
	} >"$work/restore-host-journals.log" || fail 'cannot read the journals of the second host'
	for h in $rs_hashes; do
		if grep -qF -- "$h" "$work/restore-host-journals.log"; then fail 'a password hash or another secret is in an output or a journal'; fi
	done
}

scenario_restore_host() {
	rs_first=$host
	: >"$work/restore-host-output.log"
	case $host_os in
	rocky*) cs_index=rpm_any/rpm_any/$(docker exec "$host" uname -m)/repodata/repomd.xml ;;
	*) cs_index=debian/dists/bookworm/InRelease ;;
	esac
	f2b_known >"$work/fail2ban-packages"
	cp "$work/fail2ban-packages" "$work/crowdsec-packages"

	step 'the first host gets accounts, fail2ban with a setting, packages and a foreign source, and saves them to an SFTP target'
	rs_first_setup
	rs_old_passwd=$(docker exec "$host" getent passwd $rs_accounts) || fail 'cannot read the accounts'
	rs_old_shadow=$(docker exec "$host" getent shadow $rs_accounts) || fail 'cannot read the passwords'
	rs_hashes=
	for u in $rs_accounts; do rs_hashes="$rs_hashes $(rs_hash "$u")"; done
	rs_backup

	step 'the first host is put back as it was'
	rs_first_reset
	rs_backup_reset

	step 'a second host with an administrator of its own and an account of the same name attaches the target'
	rs_second_setup
	rs_hashes="$rs_hashes $(rs_hash "$admin") $(rs_hash e2e-rs-shared)"
	rs_admin_before=$(rs_admin)

	step 'restore-packages brings the source and the packages, names the one no source offers and changes nothing twice'
	rs_packages
	step 'restore-recipes installs fail2ban with its setting and gives Docker the old daemon.json, once'
	rs_recipes
	step 'restore-accounts creates the accounts with their passwords, gives a taken number a new one and adds old keys only with --add'
	rs_restore_accounts

	step 'the administrator of the second host is as before and no password hash is in an output or journal'
	[ "$(rs_admin)" = "$rs_admin_before" ] || fail 'the restore changed the administrator of the first setup'
	rs_no_secrets

	step 'the second host goes'
	docker rm -f -v "$host" >/dev/null
	docker volume rm "$host-docker" "$host-containerd" >/dev/null
	host=$rs_first
	bt_sftp_key_drop
	rm -f "$work/restore-host-journals.log" "$work/restore-host-output.log" "$work/restore-host-packages"
	log 'scenario: the packages, the recipes and the accounts of the first host came back on a second one without replacing anything'
}
