#!/bin/sh
# Section backups: the targets of the backups of the host. A host without a target has neither the list of targets
# nor an encrypted credential. restic comes from the package of the distribution through its recipe. The terminal
# interface started without sudo sets up a target in a folder in its area Backups: the key shows once, a wrong last
# group sets up nothing, the right one asks with the commands, sudo -v asks for the password and restic init creates
# the repository. The interface then checks the target, shows the same key again through sudo and removes the target,
# whose repository stays; with the key of that repository it sets the target up again and lists a snapshot of another
# host in it, while a wrong key sets up nothing. The command line in a terminal sets up an SFTP target on the git platform with an SSH key
# made for the scenario the same way; show-key needs sudo, check shows the free space and opens the repository, and
# remove keeps the repository. Neither the key nor the access stands in plain text in the list, below the encrypted
# credentials, in the system journal or in a log or the state of qhost. A backup with restic that was set up without
# qhost is found, taken over with its key, saved to by the regular backup and given back by host undo.
# Needs install: the host service and the administrator in the group qhost. The git platform of the environment serves
# SFTP as e2e-backup (git.Dockerfile).
# The section also proves borg as the tool of an SFTP target: the git platform runs borg serve (scenario_backup_borg).
# The section also proves the dumps of the databases: a PostgreSQL stack in a local source runs through a regular
# backup, whose snapshot holds its dump with a known row, while the container is neither stopped nor recreated. It
# puts the host back as it found it. A backup of a stack leaves a container off that was stopped before it
# (scenario_backup_stopped). On the Rocky Linux hosts restic and borg come from the copy of EPEL (section epel).
# The regular backup with restic and with borg saves what the scope adds to /etc: the description of the host
# (host.json in the saved data), a crontab, a file of /usr/local and the key files of the control stations, and not
# the files of qhost in /usr/local. With restic host.json is JSON of format 1 with the system, CPU, system engine,
# accounts, firewall and version of qhost, names the values it could not read (logged) and holds none of the secrets
# made up at run time in a unit, a crontab, a .env file and a password.
# Sourced by run.sh; defines only functions and constants.

# bt_list is the list of the targets, bt_creds the folder of their encrypted credentials; bt_local is the folder of the
# target the interface sets up, bt_sftp_path the folder on the git platform, bt_ssh_key the private key of root that
# reaches it.
bt_list=/etc/qhost/backup.json
bt_creds=/etc/credstore.encrypted
bt_local=/srv/e2e-backups/local
bt_sftp_path=/srv/git/e2e-backups
bt_ssh_key=/root/e2e-backup-target-key

# bt_source makes the packages of restic and borg available: the local package source on Debian, the copy of EPEL on
# Rocky.
bt_source() {
	case $host_os in rocky*) epel_serve ;; *) packages_provide_updates ;; esac
}

# bt_source_reset undoes bt_source. It keeps the state of the recipes, which epel_unserve removes: the host keeps restic.
bt_source_reset() {
	case $host_os in
	rocky*)
		docker exec "$host" cp -p /etc/qhost/recipes.json /etc/qhost/recipes.json.e2e && epel_unserve &&
			docker exec "$host" mv /etc/qhost/recipes.json.e2e /etc/qhost/recipes.json
		;;
	*) packages_reset_updates ;;
	esac
}

# bt_key_on_screen prints the key of the backups the screen shows: eight groups of four lowercase letters and digits.
bt_key_on_screen() {
	tui_screen | grep -oE '[a-z2-7]{4}(-[a-z2-7]{4}){7}' | head -n 1
}

# bt_attach_form leads the interface through the forms of a target e2e-local with the repository that exists in
# bt_local, types the key $1 and answers the question of the change with yes.
bt_attach_form() {
	tui_send n
	tui_wait 'New backup target' 10
	tui_type e2e-local
	tui_send Down Down Down Right
	tui_wait 'use an existing one' 10
	tui_send F2
	tui_wait 'Backup target e2e-local' 10
	tui_type "$bt_local"
	tui_send F2
	tui_wait 'Key of the repository of e2e-local' 10
	tui_type "$1"
	tui_has "$1" && fail "the form shows the key that was typed: $(tui_screen)"
	tui_send F2
	tui_wait 'the regular backup is' 15
	tui_has 'qhost-backup-e2e-local-adopt' || fail "the question does not show that the repository is opened: $(tui_screen)"
	tui_send y
}

# bt_listed prints the row of the target $1 as qhost backup target list shows it to the administrator without sudo,
# as compact JSON, or nothing when the list does not hold it.
bt_listed() {
	bt_out=$(as_admin 'qhost --output json backup target list 2>&1') || fail "qhost backup target list without sudo failed: $bt_out"
	printf '%s' "$bt_out" | jq -c --arg n "$1" '[.. | objects | select(.name? == $n)][0] // empty'
}

# bt_creds_of prints the encrypted credential files of the target $1.
bt_creds_of() {
	docker exec "$host" sh -c "ls $bt_creds/qhost-backup-$1.* 2>/dev/null" || true
}

# bt_nothing_set_up fails when the target $1 is listed or has a credential.
bt_nothing_set_up() {
	[ -z "$(bt_listed "$1")" ] || fail "the target $1 is listed although nothing was to be set up: $(bt_listed "$1")"
	[ -z "$(bt_creds_of "$1")" ] || fail "the target $1 has credentials although nothing was to be set up: $(bt_creds_of "$1")"
}

# bt_secret_absent fails when the value $1, which $2 names, stands in plain text in the list, below the encrypted
# credentials, in the system journal or in a log or the state of qhost.
bt_secret_absent() {
	if printf '%s\n' "$1" | docker exec -i "$host" sh -c "grep -rqF -f - $bt_list $bt_creds 2>/dev/null"; then
		fail "$2 stands in plain text in $bt_list or below $bt_creds"
	fi
	if docker exec "$host" sh -c 'journalctl --no-pager -q 2>/dev/null' | grep -qF -- "$1"; then fail "$2 reached the system journal"; fi
	if printf '%s\n' "$1" | docker exec -i "$host" sh -c 'grep -rqF -f - /var/log /var/lib/qhost-host /var/lib/qhost 2>/dev/null'; then
		fail "$2 reached a log or the state of qhost"
	fi
}

# bt_has_after_sudo tells whether the screen of the interface shows the text $1; while it does not, it types the
# password of $admin once if sudo asks for it.
bt_has_after_sudo() {
	tui_has "$1" && return 0
	if [ -z "$bt_typed" ] && tui_has "[sudo] password for $admin"; then
		# sudo turns the echo off after its prompt shows.
		sleep 0.5
		tui_type "$bt_login"
		tui_send Enter
		bt_typed=1
	fi
	return 1
}

# bt_tui_wait waits up to $2 seconds for the text $1 on the screen of the interface and types the password of $admin
# once if sudo asks for it on the way.
bt_tui_wait() {
	bt_typed=
	tui_wait "$1" "$2" bt_has_after_sudo
}

# bt_tui_target leads the focus of the interface into the list of the targets and waits for its cursor row, so the
# keys act on the marked target.
bt_tui_target() {
	tui_area backups/targets
	tui_cursor_shown
}

# scenario_backup_target_tui proves the area Backups with a target in a folder; see the head of the section. The
# password of $admin is set for the scenario and locked again at the end.
scenario_backup_target_tui() {
	tui_log=$work/backup-targets-screens.log
	: >"$tui_log"
	bt_login=E2e-admin-Login-7243

	step 'a host without a target has no list of targets and no encrypted credential of a target'
	if docker exec "$host" test -e "$bt_list"; then fail "$bt_list exists before the first target"; fi
	[ -z "$(bt_creds_of '*')" ] || fail "credentials of a target exist before the first target: $(bt_creds_of '*')"

	step 'the recipe restic installs the restic of the distribution'
	bt_source || fail 'cannot refresh the local package source'
	out=$(as_admin 'sudo qhost --output json software install restic --confirm 2>&1') || fail "software install restic failed: $out"
	bt_source_reset || fail 'cannot reset the package source'
	out=$(docker exec "$host" restic version 2>&1) || fail "restic does not run on the host: $out"
	log "scenario: $out"

	step 'Backups in the interface without sudo: a new target in a folder shows its key once, and a wrong last group sets up nothing'
	printf '%s:%s\n' "$admin" "$bt_login" | docker exec -i "$host" chpasswd || fail "cannot give $admin a password"
	docker exec -u "$admin" "$host" sudo -K || fail "cannot remove the sudo timestamp of $admin"
	docker exec "$host" rm -rf "${bt_local%/*}"
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area backups/targets
	tui_wait 'No target yet. Add one to start.' 15
	tui_send n
	tui_wait 'New backup target' 10
	tui_type e2e-local
	tui_send F2
	tui_wait 'Backup target e2e-local' 10
	tui_type "$bt_local"
	tui_send F2
	tui_wait 'Key of the backups of e2e-local' 15
	tui_wait 'Last group' 10
	bt_key=$(bt_key_on_screen)
	[ -n "$bt_key" ] || fail "the form shows no key of the backups: $(tui_screen)"
	tui_type 0000
	tui_send F2
	tui_wait 'This is not the last group' 10
	bt_nothing_set_up e2e-local
	if docker exec "$host" test -e "$bt_list"; then fail 'a wrong last group wrote the list of targets'; fi
	if docker exec "$host" test -e "$bt_local"; then fail 'a wrong last group created the repository'; fi

	step 'the right last group asks with the commands, sudo -v asks for the password and the target is set up; the key leaves the screen'
	tui_clear
	tui_type "${bt_key##*-}"
	tui_send F2
	tui_wait 'Set up the backup target e2e-local' 15
	tui_has 'systemd-creds encrypt' || fail "the question does not show the commands: $(tui_screen)"
	tui_has "$bt_key" && fail "the question shows the key: $(tui_screen)"
	tui_excerpt 'Set up the backup target e2e-local' 14
	tui_send y
	tui_wait "[sudo] password for $admin" 30
	sleep 0.5
	tui_type "$bt_login"
	tui_send Enter
	tui_wait 'Done: Set up the backup target e2e-local' 120
	tui_send Enter
	tui_wait 'e2e-local' 15
	tui_has "$bt_key" && fail "the key stays on the screen after the setup: $(tui_screen)"

	step 'the list shows the target without a secret, the list file is root:qhost 0640 with its format, the key is encrypted and the repository exists'
	bt_row=$(bt_listed e2e-local)
	printf '%s' "$bt_row" | jq -e --arg r "$bt_local" '.kind == "local" and .repository == $r and .login == "none"' >/dev/null ||
		fail "backup target list does not show e2e-local as a folder without login: $bt_row"
	[ "$(docker exec "$host" stat -c %U:%G:%a "$bt_list")" = root:qhost:640 ] ||
		fail "$bt_list is $(docker exec "$host" stat -c %U:%G:%a "$bt_list"), want root:qhost:640"
	docker exec "$host" cat "$bt_list" | jq -e '.format == 1 and .targets["e2e-local"].kind == "local"' >/dev/null ||
		fail "$bt_list does not hold e2e-local with format 1: $(docker exec "$host" cat "$bt_list")"
	[ "$(docker exec "$host" stat -c %U:%a "$bt_creds")" = root:700 ] ||
		fail "$bt_creds is $(docker exec "$host" stat -c %U:%a "$bt_creds"), want root:700"
	[ "$(bt_creds_of e2e-local)" = "$bt_creds/qhost-backup-e2e-local.key" ] || fail "the credentials of e2e-local are not its key alone: $(bt_creds_of e2e-local)"
	docker exec "$host" test -f "$bt_local/config" || fail "restic init created no repository in $bt_local"
	bt_secret_absent "$bt_key" 'the key of e2e-local'

	step 'the interface checks the target through sudo: the repository opens with its key'
	bt_tui_target
	tui_send t
	tui_wait 'Check the backup target e2e-local' 15
	tui_send y
	bt_tui_wait 'Done: Check the backup target e2e-local' 120
	tui_send Enter

	step 'the interface shows the same key again through sudo, until the message is closed'
	bt_tui_target
	tui_send s
	tui_wait 'Show the key of the backups' 15
	tui_send y
	bt_tui_wait 'The key of the backups of the target' 60
	tui_has "$bt_key" || fail "the interface does not show the key of the setup again: $(tui_screen)"
	tui_send Enter
	sleep 0.5
	tui_has "$bt_key" && fail "the key stays on the screen after the message is closed: $(tui_screen)"

	step 'the interface removes the target: its encrypted key and its entry are gone, the repository stays'
	bt_tui_target
	tui_send d
	tui_wait 'Remove the backup target e2e-local' 15
	tui_send y
	bt_tui_wait 'Done: Remove the backup target e2e-local' 60
	tui_send Enter
	tui_wait 'No target yet. Add one to start.' 15
	bt_nothing_set_up e2e-local
	docker exec "$host" test -f "$bt_local/config" || fail "removing the target deleted the repository in $bt_local"

	step 'a wrong key of the repository that exists sets up nothing'
	docker exec -e RESTIC_PASSWORD="$bt_key" "$host" restic --no-cache -q -r "$bt_local" backup --host e2e-lost --tag qhost /etc/hostname >/dev/null 2>&1 ||
		fail 'cannot save a snapshot of another host to the repository'
	bt_attach_form "${bt_key%????}0000"
	bt_tui_wait 'Failed, previous state restored' 120
	tui_send Enter
	tui_wait 'No target yet. Add one to start.' 15
	bt_nothing_set_up e2e-local

	step 'with its key the interface sets the target up again without restic init and lists the snapshot of the other host'
	bt_attach_form "$bt_key"
	# The message covers the list below the panel until it is closed.
	bt_tui_wait 'Done: Set up the backup target e2e-local' 180
	tui_send Enter
	tui_wait 'Snapshots in the repository of the target e2e-local' 15
	tui_excerpt 'Snapshots in the repository of the target e2e-local' 20
	tui_wait 'snapshots of other hosts: e2e-lost' 15
	tui_has "$bt_key" && fail "the key is on the screen after the set-up: $(tui_screen)"
	bt_listed e2e-local | jq -e --arg r "$bt_local" '.repository == $r' >/dev/null || fail "backup target list does not show e2e-local: $(bt_listed e2e-local)"
	br_status | jq -e '.enabled == false' >/dev/null || fail "setting up the target switched the regular backup on: $(br_status)"
	out=$(as_admin 'sudo qhost backup target remove e2e-local --confirm 2>&1') || fail "backup target remove e2e-local failed: $out"
	bt_nothing_set_up e2e-local
	tui_send Escape
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true
	bt_secret_absent "$bt_key" 'the key of e2e-local'

	step 'the repository, the password and the sudo timestamp are put back'
	docker exec "$host" rm -rf "${bt_local%/*}"
	docker exec "$host" usermod -p '!' "$admin" || fail "cannot lock the password of $admin again"
	docker exec -u "$admin" "$host" sudo -K || fail "cannot remove the sudo timestamp of $admin"
	log "scenario: the interface set up, checked, showed and removed the target e2e-local and set it up again with its key"
}

# bt_sftp_add starts backup target add of the SFTP target with sudo in a fresh terminal of the administrator, which
# keeps the exit code on the screen.
bt_sftp_add() {
	bt_cmd="sudo qhost backup target add e2e-sftp sftp host=git.$domain user=e2e-backup auth=key path=$bt_sftp_path"
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c '$bt_cmd --ssh-key-file $bt_ssh_key --confirm; echo add-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for backup target add'
	tui_wait 'Type the last group of the key' 30
}

# bt_sftp_key_make makes the SSH key of root for the SFTP target on the git platform, adds its public key there and
# checks that e2e-backup reaches the platform over SFTP; the folder bt_sftp_path starts empty.
bt_sftp_key_make() {
	docker exec "$host" sh -ec "rm -f $bt_ssh_key $bt_ssh_key.pub; ssh-keygen -q -t ed25519 -N '' -C e2e-backup-target -f $bt_ssh_key" ||
		fail 'cannot make the SSH key of the SFTP target'
	docker exec "$host" cat "$bt_ssh_key.pub" | docker exec -i "$prefix-git" sh -c 'cat >>/srv/git/.ssh/authorized_keys' ||
		fail 'cannot add the SSH key to the git platform'
	docker exec "$prefix-git" rm -rf "$bt_sftp_path" "$bt_sftp_path.gone"
	out=$(printf 'pwd\n' | docker exec -i "$host" sftp -q -b - -i "$bt_ssh_key" -o BatchMode=yes -o StrictHostKeyChecking=no \
		-o UserKnownHostsFile=/dev/null "e2e-backup@git.$domain" 2>&1) || fail "the git platform does not serve SFTP to e2e-backup: $out"
}

# bt_sftp_key_drop takes the public key and the repository off the git platform and the key and the host key of the
# git platform off the host.
bt_sftp_key_drop() {
	docker exec "$prefix-git" sh -ec "k=/srv/git/.ssh/authorized_keys; grep -v ' e2e-backup-target\$' \$k >/tmp/k; cat /tmp/k >\$k; rm -f /tmp/k; rm -rf $bt_sftp_path $bt_sftp_path.gone" ||
		fail 'cannot take the SSH key off the git platform'
	docker exec "$host" sh -c "rm -f $bt_ssh_key $bt_ssh_key.pub; ssh-keygen -R git.$domain -f /root/.ssh/known_hosts >/dev/null 2>&1; true"
}

# scenario_backup_target_sftp proves the command line with an SFTP target on the git platform; see the head of the
# section. The SSH key is made for the scenario and its public key taken off the git platform again at the end.
scenario_backup_target_sftp() {
	tui_log=$work/backup-targets-sftp-screens.log
	: >"$tui_log"

	step 'an SSH key made for the scenario reaches the git platform as e2e-backup over SFTP'
	bt_sftp_key_make

	step 'backup target add in a terminal shows the key once, and a wrong last group sets up nothing'
	bt_sftp_add
	bt_key=$(bt_key_on_screen)
	[ -n "$bt_key" ] || fail "backup target add shows no key of the backups: $(tui_screen)"
	tui_type 0000
	tui_send Enter
	tui_wait 'add-exit=' 30
	tui_has 'add-exit=0' && fail "backup target add with a wrong last group succeeded: $(tui_screen)"
	tui_has 'the key was not confirmed' || fail "backup target add does not say that the key was not confirmed: $(tui_screen)"
	bt_nothing_set_up e2e-sftp
	if docker exec "$prefix-git" test -e "$bt_sftp_path"; then fail 'a wrong last group created the repository on the git platform'; fi

	step 'with the right last group of a new key, restic init creates the repository over SFTP and root keeps the host key of the server'
	bt_sftp_add
	bt_key2=$(bt_key_on_screen)
	[ -n "$bt_key2" ] || fail "backup target add shows no key of the backups: $(tui_screen)"
	[ "$bt_key2" != "$bt_key" ] || fail 'backup target add shows the key of the refused run again'
	tui_type "${bt_key2##*-}"
	tui_send Enter
	tui_wait 'add-exit=' 180
	tui_has 'add-exit=0' || fail "backup target add failed: $(tui_screen)"
	tui_tmux kill-server >/dev/null 2>&1 || true
	bt_row=$(bt_listed e2e-sftp)
	printf '%s' "$bt_row" | jq -e --arg r "sftp:e2e-backup@git.$domain:$bt_sftp_path" --arg a "$bt_creds/qhost-backup-e2e-sftp.access" \
		'.kind == "sftp" and .repository == $r and .login == "ssh-key" and .access_file == $a' >/dev/null ||
		fail "backup target list does not show e2e-sftp with its repository and key login: $bt_row"
	[ "$(bt_creds_of e2e-sftp | tr '\n' ' ')" = "$bt_creds/qhost-backup-e2e-sftp.access $bt_creds/qhost-backup-e2e-sftp.key " ] ||
		fail "the credentials of e2e-sftp are not its access and key: $(bt_creds_of e2e-sftp)"
	docker exec "$prefix-git" test -f "$bt_sftp_path/config" || fail "restic init created no repository at $bt_sftp_path on the git platform"
	docker exec "$host" ssh-keygen -F "git.$domain" -f /root/.ssh/known_hosts >/dev/null ||
		fail 'the known hosts of root do not hold the host key of the git platform'
	bt_secret_absent "$bt_key2" 'the key of e2e-sftp'
	bt_secret_absent "$(docker exec "$host" sed -n 2p "$bt_ssh_key")" 'the private SSH key of e2e-sftp'

	step 'show-key without sudo is refused without the key, with sudo it shows the key of the setup'
	if out=$(as_admin 'qhost --output json backup target show-key e2e-sftp --confirm 2>&1'); then fail "show-key without sudo succeeded: $out"; fi
	case $out in *"$bt_key2"*) fail 'show-key without sudo shows the key' ;; esac
	out=$(as_admin 'sudo qhost --output json backup target show-key e2e-sftp --confirm 2>/dev/null') || fail "show-key with sudo failed: $out"
	[ "$(printf '%s' "$out" | jq -r .key)" = "$bt_key2" ] || fail "show-key with sudo does not show the key of the setup: $out"

	step 'check shows the free space over SFTP and opens the repository with its key'
	out=$(as_admin 'sudo qhost backup target check e2e-sftp --confirm 2>&1') || fail "backup target check failed: $out"
	printf '%s' "$out" | grep -q Avail || fail "backup target check does not show the free space: $out"
	printf '%s' "$out" | grep -q chunker_polynomial || fail "backup target check does not show the configuration of the repository: $out"

	step 'remove deletes the encrypted key and access and the entry; the repository on the server stays'
	out=$(as_admin 'sudo qhost backup target remove e2e-sftp --confirm 2>&1') || fail "backup target remove failed: $out"
	bt_nothing_set_up e2e-sftp
	docker exec "$prefix-git" test -f "$bt_sftp_path/config" || fail 'removing the target deleted the repository on the git platform'
	bt_secret_absent "$bt_key2" 'the key of e2e-sftp'

	step 'the SSH key, the repository and the host key in the known hosts of root are put back'
	bt_sftp_key_drop
	log "scenario: the command line set up, checked, showed and removed the SFTP target e2e-sftp"
}

# ba_repo is the folder of the repository a timer of the administrator saves to and cron lists; ba_pass the file with its
# key; ba_unit the name of that timer without its suffix and ba_cron the cron file.
ba_repo=/mnt/e2e-backups-adopt
ba_pass=/etc/e2e-adopt-restic.pass
ba_unit=e2e-oldbackup
ba_cron=/etc/cron.d/e2e-oldbackup

# ba_found_id prints the id of the backup that backup found lists with the source $1, or nothing.
ba_found_id() {
	as_admin 'qhost --output json backup found 2>/dev/null' | jq -r --arg s "$1" '[.. | objects | select(.source? == $s)][0].id // empty'
}

# ba_drop puts the host back: the old timer and cron file, the key file and the repository.
ba_drop() {
	docker exec "$host" sh -c "systemctl disable --now $ba_unit.timer >/dev/null 2>&1; rm -f /etc/systemd/system/$ba_unit.service /etc/systemd/system/$ba_unit.timer $ba_cron $ba_pass; rm -rf $ba_repo; systemctl daemon-reload; true"
}

# scenario_backup_adopt proves taking over a backup that was set up without qhost: a timer of the administrator runs
# restic to a repository whose key was made for the scenario. backup found lists the timer and a cron file, backup adopt
# takes the timer over with the key typed at the terminal, the old timer is disabled, backup run saves to the same
# repository, and host undo starts the old timer again, switches the regular backup off and removes the target; the
# repository stays. It runs before scenario_backup_regular, which leaves the regular backup on: taking over needs it off.
scenario_backup_adopt() {
	tui_log=$work/backup-adopt-screens.log
	: >"$tui_log"

	step 'a timer of the administrator saves with restic to a repository, and a cron file does too'
	docker exec "$host" restic version >/dev/null 2>&1 || fail 'restic is not installed; scenario_backup_target_tui installs it'
	br_status | jq -e '.enabled == false' >/dev/null || fail "the regular backup is on before the scenario: $(br_status)"
	ba_key=$(docker exec "$host" sh -c 'head -c 16 /dev/urandom | od -An -tx1 | tr -d " \n"')
	[ "${#ba_key}" = 32 ] || fail 'cannot make a key for the repository'
	ba_drop
	ba_restic=$(docker exec "$host" sh -c 'command -v restic')
	printf '%s' "$ba_key" | docker exec -i "$host" sh -c "umask 077; cat >$ba_pass" || fail 'cannot write the key file'
	docker exec -e RESTIC_PASSWORD="$ba_key" "$host" restic init -q -r "$ba_repo" >/dev/null 2>&1 || fail 'restic init failed'
	docker exec "$host" sh -ec "printf '[Service]\nType=oneshot\nExecStart=$ba_restic -r $ba_repo --password-file $ba_pass backup /etc/hostname\n' >/etc/systemd/system/$ba_unit.service
		printf '[Timer]\nOnCalendar=yearly\nPersistent=true\n[Install]\nWantedBy=timers.target\n' >/etc/systemd/system/$ba_unit.timer
		printf '17 3 * * * root $ba_restic -r $ba_repo.cron --password-file $ba_pass backup /etc/hostname\n' >$ba_cron
		systemctl daemon-reload; systemctl enable --now $ba_unit.timer" >/dev/null 2>&1 || fail 'cannot set up the old timer'

	step 'backup found lists the timer and the cron file with their repositories and does not show the key'
	ba_id=$(ba_found_id "$ba_unit.timer")
	[ -n "$ba_id" ] || fail "backup found does not list $ba_unit.timer: $(as_admin 'qhost --output json backup found 2>&1')"
	[ -n "$(ba_found_id "$ba_cron")" ] || fail "backup found does not list $ba_cron"
	as_admin 'qhost --output json backup found 2>/dev/null' | jq -e --arg r "$ba_repo" '[.. | objects | select(.repository? == $r and .tool? == "restic")] | length == 1' >/dev/null ||
		fail 'backup found does not show the repository of the timer'
	as_admin 'qhost backup found 2>&1' | grep -qF -- "$ba_key" && fail 'backup found shows the key'

	step 'backup adopt takes the timer over with the key typed at the terminal: the old timer is off, the target and the regular backup are on'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'sudo qhost backup adopt $ba_id e2e-adopted local path=$ba_repo --confirm; echo adopt-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for backup adopt'
	tui_wait 'Key (password) of the repository' 30
	tui_type "$ba_key"
	tui_send Enter
	tui_wait 'adopt-exit=' 120
	tui_has 'adopt-exit=0' || fail "backup adopt failed: $(tui_screen)"
	tui_screen | grep -qF -- "$ba_key" && fail 'the key is on the screen of backup adopt'
	tui_tmux kill-server >/dev/null 2>&1 || true
	docker exec "$host" systemctl is-enabled --quiet "$ba_unit.timer" && fail 'the old timer is still enabled'
	[ "$(docker exec "$host" systemctl is-active "$ba_unit.timer")" != active ] || fail 'the old timer is still active'
	[ -n "$(bt_listed e2e-adopted)" ] || fail 'the taken-over backup is not a target'
	br_status | jq -e '.enabled == true and .target == "e2e-adopted"' >/dev/null || fail "backup status does not show the backup on for e2e-adopted: $(br_status)"

	step 'backup run saves the scope into the repository of the old backup'
	br_run ok 240
	docker exec -e RESTIC_PASSWORD="$ba_key" "$host" restic --no-cache -r "$ba_repo" ls --tag qhost latest 2>/dev/null | grep -qxF /etc/hostname ||
		fail 'the newest snapshot of the qhost backup in the old repository does not hold /etc/hostname'
	bt_secret_absent "$ba_key" 'the key of the old backup'
	grep -qF -- "$ba_key" "$tui_log" && fail 'the key is in the screens of the scenario'

	step 'host undo starts the old timer again, switches the regular backup off and removes the target; the repository stays'
	ba_jid=$(as_admin 'sudo qhost --output json host journal 2>/dev/null' | jq -r '[.. | objects | select(.action? == "backup.adopt")][0].id // empty')
	[ -n "$ba_jid" ] || fail 'the journal holds no backup.adopt entry'
	out=$(as_admin "sudo qhost host undo $ba_jid --confirm 2>&1") || fail "host undo failed: $out"
	docker exec "$host" systemctl is-enabled --quiet "$ba_unit.timer" || fail 'the old timer is not enabled after the undo'
	[ "$(docker exec "$host" systemctl is-active "$ba_unit.timer")" = active ] || fail 'the old timer is not active after the undo'
	br_status | jq -e '.enabled == false' >/dev/null || fail "the regular backup is still on after the undo: $(br_status)"
	bt_nothing_set_up e2e-adopted
	docker exec "$host" test -f "$ba_repo/config" || fail 'the undo removed the repository'

	step 'the old timer, the cron file, the key file and the repository are put back'
	ba_drop
	docker exec "$host" rm -rf "$ba_repo.cron"
	log 'scenario: backup found listed an old timer and a cron file, backup adopt took the timer over, backup run saved to its repository and host undo started the old timer again'
}

# br_repo is the folder of the local target of the regular backup, outside the scope of the backup, so the backup
# does not save its own repository.
br_repo=/mnt/e2e-backups-regular

# br_marker_etc and br_marker_stack are files the run of the regular backup must save and leave out: one in /etc and
# one in a folder backups of a deploy state, which stays local.
br_marker_etc=/etc/e2e-regular-backup-marker
br_marker_stack=/var/lib/qhost-deploy/backups/e2e-regular-backup-marker

# br_status prints the state of the regular backup as qhost backup status shows it to the administrator without sudo,
# as compact JSON.
br_status() {
	as_admin 'qhost --output json backup status 2>/dev/null' | jq -c '[.. | objects | select(has("last_result"))][0] // empty'
}

# br_result_is succeeds when the last result of the regular backup is $1 (ok or failed) and ended at another time than
# $2.
br_result_is() {
	br_st=$(br_status) && [ "$(printf '%s' "$br_st" | jq -r .last_result)" = "$1" ] &&
		[ "$(printf '%s' "$br_st" | jq -r .last_finished)" != "$2" ]
}

# br_finished prints when the last run of the regular backup ended, or nothing.
br_finished() {
	br_status | jq -r '.last_finished // empty'
}

# br_idle succeeds when neither the regular backup nor the weekly check runs or waits for its turn, which both show as a
# job of systemd.
br_idle() {
	br_jobs=$(docker exec "$host" systemctl list-jobs --no-legend --no-pager) || return 1
	case $br_jobs in *qhost-backup.service* | *qhost-backup-check.service*) return 1 ;; esac
}

# br_hold stops the timers of the regular backup and the weekly check, so that at their time of day no run starts amid
# the steps that count or damage the snapshots, and waits for a run they had started. They stay enabled; backup enable
# starts them again.
br_hold() {
	docker exec "$host" systemctl stop qhost-backup.timer qhost-backup-check.timer || fail 'cannot stop the timers of the regular backup'
	wait_for 'the runs of the timers of the regular backup to end' 300 br_idle
}

# br_run starts the regular backup out of its place with sudo and waits up to $2 seconds for a new result $1. From then on
# only the scenario starts a run (br_hold).
br_run() {
	br_hold
	br_before=$(br_finished)
	out=$(as_admin 'sudo qhost backup run --confirm 2>&1') || fail "backup run failed: $out"
	wait_for "a new $1 result of the regular backup" "$2" br_result_is "$1" "$br_before"
}

# bc_status prints the last result of the weekly check as backup status shows it, as compact JSON.
bc_status() {
	br_status | jq -c 'select(.check_result != null)'
}

# bc_result_is succeeds when the last result of the weekly check is $1 (ok or failed) and ended at another time than $2.
bc_result_is() {
	bc_st=$(bc_status) && [ "$(printf '%s' "$bc_st" | jq -r .check_result)" = "$1" ] &&
		[ "$(printf '%s' "$bc_st" | jq -r '.check_finished // ""')" != "$2" ]
}

# bc_run starts the unit of the weekly check, as its timer would, and waits up to $2 seconds for a new result $1. The
# unit waits for its turn among the heavy tasks, so the start does not block.
bc_run() {
	bc_before=$(bc_status | jq -r '.check_finished // ""')
	docker exec "$host" systemctl start --no-block qhost-backup-check.service || fail 'cannot start the unit of the weekly check'
	wait_for "a new $1 result of the weekly check" "$2" bc_result_is "$1" "$bc_before"
}

# br_in_snapshot succeeds when the newest snapshot of the regular backup holds the path $1. restic runs as root on the
# host with the key $br_key, which the scenario saved when it set the target up.
br_in_snapshot() {
	docker exec -e RESTIC_PASSWORD="$br_key" "$host" restic --no-cache -r "$br_repo" ls --tag qhost latest 2>/dev/null | grep -qxF -- "$1"
}

# The files the regular backup must save beyond /etc: br_fx_cron is a crontab (Debian keeps them below
# /var/spool/cron/crontabs, Rocky directly below /var/spool/cron), br_fx_local a file of /usr/local, br_fx_keys the key
# files of the accounts of the control stations, br_fx_user an account with a password, br_fx_unit an own unit that is
# switched on and br_fx_env a .env file. The made-up secrets in the unit, crontab, .env and password must not reach
# host.json. br_fx_staged is the description in the saved data.
br_fx_user=e2e-scope-user
br_fx_unit=/etc/systemd/system/e2e-scope-unit.service
br_fx_env_dir=/srv/e2e-scope-stack
br_fx_local=/usr/local/share/e2e-scope-marker
br_fx_staged=/var/cache/qhost-backup/host/host.json
br_fx_key_paths='/var/lib/qhost-control/.ssh/authorized_keys /var/lib/qhost-control-propose/.ssh/authorized_keys'

# br_fx_mkdir makes the folder $1 and notes the folders it had to make, newest first, in $br_fx_dirs.
br_fx_mkdir() {
	br_d=$1
	br_made=
	while ! docker exec "$host" test -d "$br_d"; do
		br_made="$br_made $br_d"
		br_d=${br_d%/*}
	done
	docker exec "$host" mkdir -p "$1" || fail "cannot make $1"
	br_fx_dirs="$br_made $br_fx_dirs"
}

# br_fx_make writes the files and the account of the section and the secrets of the description, before a run.
br_fx_make() {
	br_fx_dirs=
	br_fx_made_keys=
	br_fx_secrets=
	for br_n in unit cron env password; do
		br_fx_secrets="$br_fx_secrets e2e-fx-$br_n-$(od -An -N8 -tx1 /dev/urandom | tr -d ' \n')"
	done
	set -- $br_fx_secrets
	br_fx_s_unit=$1 br_fx_s_cron=$2 br_fx_s_env=$3 br_fx_s_pass=$4
	case $host_os in rocky*) br_fx_cron=/var/spool/cron/$br_fx_user ;; *) br_fx_cron=/var/spool/cron/crontabs/$br_fx_user ;; esac
	br_fx_mkdir "${br_fx_cron%/*}"
	br_fx_mkdir "$br_fx_env_dir"
	docker exec "$host" useradd -m -s /usr/sbin/nologin "$br_fx_user" || fail 'cannot make the account of the section'
	printf '%s:%s\n' "$br_fx_user" "$br_fx_s_pass" | docker exec -i "$host" chpasswd || fail 'cannot give the account a password'
	br_fx_hash=$(docker exec "$host" getent shadow "$br_fx_user" | cut -d: -f2)
	[ ${#br_fx_hash} -gt 8 ] || fail 'the account of the section has no password hash'
	docker exec "$host" sh -ec "
		printf '%s\n' '0 0 1 1 * true # $br_fx_s_cron' >$br_fx_cron
		chmod 600 $br_fx_cron
		printf 'TOKEN=%s\n' '$br_fx_s_env' >$br_fx_env_dir/.env
		printf '%s\n' 'saved' >$br_fx_local
		printf '%s\n' '[Unit]' 'Description=scope fixture' '[Service]' 'Type=oneshot' 'RemainAfterExit=yes' \
			'Environment=E2E_TOKEN=$br_fx_s_unit' 'ExecStart=/bin/true $br_fx_s_unit' '[Install]' 'WantedBy=multi-user.target' >$br_fx_unit
		systemctl daemon-reload
		systemctl enable $br_fx_unit" >/dev/null 2>&1 || fail 'cannot make the files of the scope proof'
	br_fx_expect="$br_fx_staged $br_fx_cron $br_fx_local"
	for br_k in $br_fx_key_paths; do
		docker exec "$host" test -f "$br_k" && br_fx_expect="$br_fx_expect $br_k"
	done
	case $br_fx_expect in *authorized_keys*) return 0 ;; esac
	br_k=${br_fx_key_paths%% *}
	br_fx_mkdir "${br_k%/*}"
	docker exec "$host" sh -c "printf '%s\n' 'ssh-ed25519 AAAAE2eFixtureNotAKey e2e-scope-fixture' >$br_k" || fail "cannot make $br_k"
	br_fx_made_keys=$br_k
	br_fx_expect="$br_fx_expect $br_k"
}

# br_fx_remove puts the host back as it was before br_fx_make.
br_fx_remove() {
	docker exec "$host" sh -c "systemctl disable $br_fx_unit >/dev/null 2>&1; rm -f $br_fx_unit $br_fx_cron $br_fx_local $br_fx_env_dir/.env $br_fx_made_keys
		systemctl daemon-reload; userdel -r $br_fx_user >/dev/null 2>&1; true"
	for br_d in $br_fx_dirs; do docker exec "$host" rmdir "$br_d" 2>/dev/null || true; done
}

# br_fx_check_list fails unless the listing $1 of the newest snapshot, one absolute path per line, holds what the scope
# adds and leaves out the files of qhost in /usr/local.
br_fx_check_list() {
	for br_p in $br_fx_expect; do
		printf '%s\n' "$1" | grep -qxF -- "$br_p" || fail "the snapshot does not hold $br_p"
	done
	if printf '%s\n' "$1" | grep -qxF /usr/local/bin/qhost; then fail 'the snapshot holds /usr/local/bin/qhost'; fi
	if printf '%s\n' "$1" | grep -q '^/usr/local/lib/systemd/system/qhost'; then fail 'the snapshot holds a unit of qhost from /usr/local'; fi
}

# br_fx_check_json fails unless the description $1 is JSON of format 1 with the values the section needs, and holds none
# of the secrets of br_fx_make. It logs the values it could not read.
br_fx_check_json() {
	printf '%s' "$1" | jq -e '.format == 1 and (.system.distribution.id | length > 0) and (.hardware.cpu.cores > 0) and
		(.software.docker_engines | map(select(.id == "system")) | length == 1) and (.access.accounts | length > 0) and
		(.network.firewall.tool | length > 0) and (.qhost.version | length > 0)' >/dev/null ||
		fail "host.json lacks a required value: $(printf '%s' "$1" | jq -c '{format, system: .system.distribution, cpu: .hardware.cpu.cores, engines: .software.docker_engines, firewall: .network.firewall.tool, qhost: .qhost.version, unavailable}' 2>&1)"
	br_fx_un=$(printf '%s' "$1" | jq -c '.unavailable')
	log "scenario: host.json lists as unavailable: $br_fx_un"
	for br_n in system.distribution hardware.cpu software.docker_engines.system access.accounts network.firewall qhost.version; do
		printf '%s' "$1" | jq -e --arg n "$br_n" '[.unavailable[] | select(.name == $n)] | length == 0' >/dev/null ||
			fail "host.json names $br_n as unavailable: $br_fx_un"
	done
	for br_s in $br_fx_secrets "$br_fx_hash"; do
		if printf '%s' "$1" | grep -qF -- "$br_s"; then fail 'host.json holds a secret of the scope proof'; fi
	done
}

# br_fx_restic_list prints the paths of the newest snapshot of the regular backup, br_fx_restic_json the description in it.
br_fx_restic_list() {
	docker exec -e RESTIC_PASSWORD="$br_key" "$host" restic --no-cache -r "$br_repo" ls --tag qhost latest 2>/dev/null
}
br_fx_restic_json() {
	docker exec -e RESTIC_PASSWORD="$br_key" "$host" restic --no-cache -r "$br_repo" dump --tag qhost latest "$br_fx_staged" 2>/dev/null
}

# scenario_backup_regular proves the regular backup with a folder on the host as target. backup enable writes the timer
# and the unit, backup run starts the unit, and its result shows as a snapshot with a file of /etc in it and without the
# machine key of the vault and the files below a folder backups of a deploy state. A repository that is gone fails the
# next run, whose result the webhook receiver hears of at once as backup-failed. With the repository back a run ends
# well again, so the state the sections after this one see is a regular backup that works and no warning. The backup
# stays switched on and its target stays: the section uninstall proves that the removal takes the timer and keeps the
# repository, and puts the rest of this back.
scenario_backup_regular() {
	tui_log=$work/backup-regular-screens.log
	: >"$tui_log"

	step 'a target in a folder on the host is set up in a terminal with its key'
	docker exec "$host" restic version >/dev/null 2>&1 || fail 'restic is not installed; scenario_backup_target_tui installs it'
	docker exec "$host" rm -rf "$br_repo" "$br_repo.gone"
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'sudo qhost backup target add e2e-regular local path=$br_repo --confirm; echo add-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for backup target add'
	tui_wait 'Type the last group of the key' 30
	br_key=$(bt_key_on_screen)
	[ -n "$br_key" ] || fail "backup target add shows no key of the backups: $(tui_screen)"
	tui_type "${br_key##*-}"
	tui_send Enter
	tui_wait 'add-exit=' 120
	tui_has 'add-exit=0' || fail "backup target add failed: $(tui_screen)"
	tui_tmux kill-server >/dev/null 2>&1 || true
	docker exec "$host" test -f "$br_repo/config" || fail "restic init created no repository in $br_repo"

	step 'without sudo or --confirm backup enable changes nothing, with both it writes the timer and the unit'
	if as_admin 'qhost backup enable e2e-regular --confirm 2>&1'; then fail 'backup enable without sudo succeeded'; fi
	out=$(as_admin 'sudo qhost backup enable e2e-regular 2>&1') && fail "backup enable without --confirm succeeded: $out"
	docker exec "$host" test ! -e /etc/systemd/system/qhost-backup.timer || fail 'a refused backup enable wrote the timer'
	out=$(as_admin 'sudo qhost backup enable e2e-regular --confirm 2>&1') || fail "backup enable failed: $out"
	for f in qhost-backup.service qhost-backup.timer; do
		docker exec "$host" test -f "/etc/systemd/system/$f" || fail "backup enable wrote no $f: $out"
	done
	docker exec "$host" grep -qx "ReadWritePaths=-$br_repo" /etc/systemd/system/qhost-backup.service || fail "the unit does not let the run write $br_repo"
	docker exec "$host" systemctl is-enabled --quiet qhost-backup.timer || fail 'the timer of the regular backup is not enabled'
	[ "$(docker exec "$host" systemctl is-active qhost-backup.timer)" = active ] || fail 'the timer of the regular backup is not active'
	[ "$(docker exec "$host" stat -c %U:%G:%a /etc/qhost/backup-regular.json)" = root:qhost:640 ] || fail 'the settings of the regular backup are not root:qhost 640'
	br_status | jq -e '.enabled == true and .target == "e2e-regular"' >/dev/null || fail "backup status does not show the backup on for e2e-regular: $(br_status)"

	step 'a channel of the host hears of both events of the backup'
	out=$(qd_in "$hook_url
$hook_signing_value
" notify add br-hook --type webhook --events backup-failed,backup-done,backup-check-failed) || fail "notify add br-hook failed: $out"

	step 'backup run saves the scope: the result and a snapshot show, a file of /etc is in it, the excluded paths are not'
	docker exec "$host" sh -ec "printf 'saved\n' >$br_marker_etc; mkdir -p ${br_marker_stack%/*}; printf 'left out\n' >$br_marker_stack" ||
		fail 'cannot make the files of the scenario'
	br_fx_make
	br_run ok 240
	br_fx_list=$(br_fx_restic_list)
	br_fx_json=$(br_fx_restic_json)
	br_fx_remove
	br_fx_check_list "$br_fx_list"
	br_fx_check_json "$br_fx_json"
	br_status | jq -e '.last_result == "ok" and .last_failed_step == ""' >/dev/null || fail "backup status does not show a run that ended well: $(br_status)"
	out=$(as_admin 'qhost --output json backup snapshots 2>/dev/null') || fail "backup snapshots failed: $out"
	[ "$(printf '%s' "$out" | jq '[.. | objects | select(has("id"))] | length')" -ge 1 ] || fail "backup snapshots shows no snapshot: $out"
	br_in_snapshot "$br_marker_etc" || fail "the snapshot does not hold $br_marker_etc"
	br_in_snapshot /etc/hostname || fail 'the snapshot does not hold /etc/hostname'
	br_in_snapshot /var/lib/qhost-host/vault/machine-key && fail 'the snapshot holds the machine key of the vault'
	br_in_snapshot "$br_marker_stack" && fail "the snapshot holds $br_marker_stack, below a folder backups"
	br_in_snapshot /var/lib/qhost/metrics.db && fail 'the snapshot holds the live history database'
	br_in_snapshot /var/lib/qhost-deploy/runtime.db && fail 'the snapshot holds the live runtime database'
	br_in_snapshot /var/cache/qhost-backup/host/runtime/qhost-deploy.db || fail 'the snapshot holds no copy of the runtime database'
	docker exec "$host" sh -c "rm -f $br_marker_etc $br_marker_stack; rmdir ${br_marker_stack%/*} ${br_marker_stack%/*/*} 2>/dev/null; true"

	step 'a repository that is gone fails the next run, which the receiver hears of at once as backup-failed'
	docker exec "$host" mv "$br_repo" "$br_repo.gone" || fail 'cannot move the repository away'
	br_run failed 180
	br_status | jq -e '.last_result == "failed" and .last_failed_step == "backup"' >/dev/null || fail "backup status does not show the failed step backup: $(br_status)"
	wait_for 'the webhook for the failed backup' 150 hook_has /notify backup-failed '\"target\":\"e2e-regular\"'

	step 'with the repository back a run ends well again and the Overview has no warning left'
	docker exec "$host" sh -c "test ! -e $br_repo && mv $br_repo.gone $br_repo" || fail 'cannot move the repository back'
	br_run ok 240
	br_status | jq -e '.notice == ""' >/dev/null || fail "backup status warns after a good run: $(br_status)"

	step 'a second target with the same repository lists the snapshots of this and of another host, and a restore from it works'
	# The snapshots of the other host are the newest and hold no file, so a weekly check that took one would choose none.
	# They are of the same day, so a retention that touched them would keep only one.
	docker exec -e RESTIC_PASSWORD="$br_key" "$host" sh -ec "mkdir -p /mnt/e2e-empty
		for i in 1 2; do restic --no-cache -q -r $br_repo backup --host e2e-other --tag qhost /mnt/e2e-empty; done" >/dev/null 2>&1 ||
		fail 'cannot save a snapshot of another host to the repository'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'sudo qhost backup target add e2e-second local path=$br_repo --existing --confirm; echo add-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for backup target add --existing'
	tui_wait 'Key of the backups in the repository' 30
	tui_type "$br_key"
	tui_send Enter
	tui_wait 'add-exit=' 180
	tui_has 'add-exit=0' || fail "backup target add --existing failed: $(tui_screen)"
	tui_has 'also holds snapshots of e2e-other' || fail "backup target add --existing does not name the other host: $(tui_screen)"
	tui_has "$br_key" && fail 'the key is on the screen of backup target add --existing'
	tui_tmux kill-server >/dev/null 2>&1 || true
	out=$(as_admin 'sudo qhost --output json backup target snapshots e2e-second --confirm 2>/dev/null') || fail "backup target snapshots failed: $out"
	printf '%s' "$out" | jq -e '.other_hosts == ["e2e-other"] and (.snapshots | length >= 2) and .snapshots[0].host == "e2e-other"' >/dev/null ||
		fail "backup target snapshots does not list both hosts: $out"
	br_snap=$(printf '%s' "$out" | jq -r '[.snapshots[] | select(.host != "e2e-other")][0].id')
	out=$(as_admin "sudo qhost backup restore e2e-second $br_snap /etc/hostname --to /mnt/e2e-second --confirm 2>&1") || fail "backup restore from e2e-second failed: $out"
	docker exec "$host" sh -c 'cmp -s /etc/hostname /mnt/e2e-second/etc/hostname && rm -rf /mnt/e2e-second' || fail 'the restore from e2e-second did not bring the file back'
	out=$(as_admin 'sudo qhost backup target remove e2e-second --confirm 2>&1') || fail "backup target remove e2e-second failed: $out"

	step 'the weekly check reads the healthy repository and restores random files of this host: the result is green and shows in the status'
	docker exec "$host" test -f /etc/systemd/system/qhost-backup-check.timer || fail 'backup enable wrote no timer of the weekly check'
	bc_run ok 240
	bc_status | jq -e '.check_failed_step == "" and .check_target == "e2e-regular" and .check_data_percent > 0 and .check_files_chosen > 0 and .check_files_restored == .check_files_chosen' >/dev/null ||
		fail "backup status does not show a weekly check that read and restored well: $(bc_status)"
	[ "$(docker exec "$host" find /var/cache/qhost-backup-check -mindepth 1 -maxdepth 1 -name 'restore*' | wc -l)" = 0 ] || fail 'the weekly check left restored files behind'


	step 'the retention of this host leaves the snapshots of the other host alone'
	br_run ok 240
	br_other=$(docker exec -e RESTIC_PASSWORD="$br_key" "$host" restic --no-cache -r "$br_repo" snapshots --host e2e-other --json 2>/dev/null | jq -r '.[].short_id')
	[ "$(printf '%s\n' "$br_other" | grep -c .)" = 2 ] || fail "the retention touched the snapshots of the other host, which had 2: $br_other"
	# shellcheck disable=SC2086 # one word per snapshot
	docker exec -e RESTIC_PASSWORD="$br_key" "$host" restic --no-cache -q -r "$br_repo" forget $br_other >/dev/null 2>&1 ||
		fail "cannot remove the snapshots $br_other of the other host"
	docker exec "$host" rmdir /mnt/e2e-empty

	step 'an index lost from the repository fails the next weekly check, which the receiver hears of at once as backup-check-failed'
	# The index, not a pack: restic before 0.17 retries a missing pack for up to 15 minutes when check reads data.
	docker exec "$host" sh -ec "test -d $br_repo/index && mv $br_repo/index $br_repo.lost" || fail 'cannot move the index of the repository away'
	bc_run failed 240
	bc_status | jq -e '.check_failed_step == "check" and .check_error != ""' >/dev/null || fail "backup status does not show the failed step check: $(bc_status)"
	wait_for 'the webhook for the failed check' 150 hook_has /notify backup-check-failed '\"target\":\"e2e-regular\"'

	step 'with the index back the weekly check ends well again'
	docker exec "$host" sh -ec "test ! -e $br_repo/index && mv $br_repo.lost $br_repo/index" || fail 'cannot move the index back into the repository'
	bc_run ok 240
	out=$(qd notify remove br-hook --yes) || fail "notify remove br-hook failed: $out"
	log 'scenario: the regular backup saved the scope to e2e-regular without the excluded paths, a lost repository made backup-failed, the weekly check restored files and a lost index made backup-check-failed, and it works and stays switched on'
}

# bb_path is the folder of the borg repository on the git platform, bb_name the target. bb_key is the key of the
# backups the scenario saved when it set the target up.
bb_path=/srv/git/e2e-backups-borg
bb_name=e2e-borg

# bb_run runs the command $@ as root on the host with the environment borg needs for the repository of the target
# bb_name; bb_borg runs borg with the arguments $@ that way.
bb_run() {
	docker exec -e BORG_PASSPHRASE="$bb_key" -e BORG_RELOCATED_REPO_ACCESS_IS_OK=yes \
		-e BORG_RSH="ssh -i $bt_ssh_key -o BatchMode=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null" \
		-e BORG_REPO="ssh://e2e-backup@git.$domain:22$bb_path" "$host" "$@"
}
bb_borg() {
	bb_run borg "$@"
}

# bba_repo is a local borg repository of an old backup that the timer bba_unit of the administrator runs, with its
# passphrase in the file bba_pass.
bba_repo=/mnt/e2e-backups-adopt-borg
bba_pass=/etc/e2e-adopt-borg.pass
bba_unit=e2e-oldborg

# bba_drop puts the old borg backup away: its timer, the passphrase file and the repository.
bba_drop() {
	docker exec "$host" sh -c "systemctl disable --now $bba_unit.timer >/dev/null 2>&1; rm -f /etc/systemd/system/$bba_unit.service /etc/systemd/system/$bba_unit.timer $bba_pass; rm -rf $bba_repo; systemctl daemon-reload; true"
}

# bb_adopt proves taking over a backup with borg: a timer of the administrator saves with borg to a local repository
# that keeps its key inside (repokey), with a passphrase made for the scenario. backup adopt takes it over with that
# passphrase as a borg target, backup run adds an archive of qhost and leaves the old archive, and host undo gives the
# timer back. The regular backup is off afterwards; scenario_backup_borg switches it on to its borg target next.
bb_adopt() {
	step 'a timer saves with borg to a local repokey repository, and backup adopt takes it over with its passphrase'
	out=$(as_admin 'sudo qhost backup disable --confirm 2>&1') || fail "backup disable failed: $out"
	bba_key=$(docker exec "$host" sh -c 'head -c 16 /dev/urandom | od -An -tx1 | tr -d " \n"')
	[ "${#bba_key}" = 32 ] || fail 'cannot make a passphrase for the old borg repository'
	bba_drop
	bba_borg=$(docker exec "$host" sh -c 'command -v borg')
	printf '%s' "$bba_key" | docker exec -i "$host" sh -c "umask 077; cat >$bba_pass" || fail 'cannot write the passphrase file'
	# borg has no -q; its notes on init go to the output, which a failure shows without the passphrase.
	out=$(docker exec -e BORG_PASSPHRASE="$bba_key" "$host" sh -ec "borg init --encryption=repokey $bba_repo; borg create $bba_repo::old-1 /etc/hostname" 2>&1) ||
		fail "cannot make the old borg repository with an archive: $(printf '%s' "$out" | sed "s/$bba_key/<passphrase>/g")"
	docker exec "$host" sh -ec "printf '[Service]\nType=oneshot\nEnvironment=BORG_PASSCOMMAND=\"cat $bba_pass\"\nExecStart=$bba_borg create $bba_repo::old-{now} /etc/hostname\n' >/etc/systemd/system/$bba_unit.service
		printf '[Timer]\nOnCalendar=yearly\n[Install]\nWantedBy=timers.target\n' >/etc/systemd/system/$bba_unit.timer
		systemctl daemon-reload; systemctl enable --now $bba_unit.timer" >/dev/null 2>&1 || fail 'cannot set up the old borg timer'
	bba_id=$(ba_found_id "$bba_unit.timer")
	[ -n "$bba_id" ] || fail "backup found does not list $bba_unit.timer: $(as_admin 'qhost --output json backup found 2>&1')"
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'sudo qhost backup adopt $bba_id e2e-adopted-borg local path=$bba_repo --confirm; echo adopt-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for backup adopt of borg'
	tui_wait 'Key (password) of the repository' 30
	tui_type "$bba_key"
	tui_send Enter
	tui_wait 'adopt-exit=' 120
	tui_has 'adopt-exit=0' || fail "backup adopt of the borg backup failed: $(tui_screen)"
	tui_screen | grep -qF -- "$bba_key" && fail 'the passphrase is on the screen of backup adopt'
	tui_tmux kill-server >/dev/null 2>&1 || true
	docker exec "$host" systemctl is-enabled --quiet "$bba_unit.timer" && fail 'the old borg timer is still enabled'
	bt_listed e2e-adopted-borg | jq -e '.kind == "local" and .tool == "borg"' >/dev/null ||
		fail "backup target list does not show e2e-adopted-borg as a local borg target: $(bt_listed e2e-adopted-borg)"
	br_status | jq -e '.enabled == true and .target == "e2e-adopted-borg" and .tool == "borg"' >/dev/null ||
		fail "backup status does not show the backup on for e2e-adopted-borg with borg: $(br_status)"

	step 'backup run adds an archive of qhost and keeps the old one, and host undo gives the old timer back'
	br_run ok 300
	bba_list=$(docker exec -e BORG_PASSPHRASE="$bba_key" "$host" borg list --short "$bba_repo" 2>&1) || fail "borg list of the old repository failed: $bba_list"
	printf '%s\n' "$bba_list" | grep -qx 'old-1' || fail "the old archive is gone: $bba_list"
	printf '%s\n' "$bba_list" | grep -q '^qhost-' || fail "the run of qhost made no archive in the old repository: $bba_list"
	bt_secret_absent "$bba_key" 'the passphrase of the old borg backup'
	grep -qF -- "$bba_key" "$tui_log" && fail 'the passphrase is in the screens of the scenario'
	bba_jid=$(as_admin 'sudo qhost --output json host journal 2>/dev/null' | jq -r '[.. | objects | select(.action? == "backup.adopt" and .reversible? == true)][0].id // empty')
	[ -n "$bba_jid" ] || fail 'the journal holds no backup.adopt entry to undo'
	out=$(as_admin "sudo qhost host undo $bba_jid --confirm 2>&1") || fail "host undo failed: $out"
	docker exec "$host" systemctl is-enabled --quiet "$bba_unit.timer" || fail 'the old borg timer is not enabled after the undo'
	br_status | jq -e '.enabled == false' >/dev/null || fail "the regular backup is still on after the undo: $(br_status)"
	bt_nothing_set_up e2e-adopted-borg
	bba_drop
}

# scenario_backup_borg proves the tool borg: first taking over an old backup with borg (bb_adopt), then a target over
# SFTP: the git platform runs borg serve, the target is set up with --tool borg and its key shown once, the regular
# backup moves to it and saves a file of /etc, and the weekly check reads the repository and restores files from the
# last archive. Then the backup goes back to e2e-regular, the target and its repository, the SSH key and borg are taken
# away again, so the sections after this one see the state scenario_backup_regular left.
scenario_backup_borg() {
	tui_log=$work/backup-borg-screens.log
	: >"$tui_log"

	step 'the recipe borg installs the borg of the distribution, and the git platform has borg for borg serve'
	bt_source || fail 'cannot refresh the local package source'
	out=$(as_admin 'sudo qhost --output json software install borg --confirm 2>&1') || fail "software install borg failed: $out"
	bt_source_reset || fail 'cannot reset the package source'
	docker exec "$host" borg --version >/dev/null 2>&1 || fail 'borg does not run on the host'
	docker exec "$prefix-git" borg --version >/dev/null 2>&1 || fail 'borg is not on the git platform, which must run borg serve'
	bb_adopt
	bt_sftp_key_make

	step 'backup target add --tool borg shows the key once and creates the repository over SFTP'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'sudo qhost backup target add $bb_name sftp host=git.$domain user=e2e-backup auth=key path=$bb_path --tool borg --ssh-key-file $bt_ssh_key --confirm; echo add-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for backup target add'
	tui_wait 'Type the last group of the key' 30
	bb_key=$(bt_key_on_screen)
	[ -n "$bb_key" ] || fail "backup target add shows no key of the backups: $(tui_screen)"
	tui_type "${bb_key##*-}"
	tui_send Enter
	tui_wait 'add-exit=' 180
	tui_has 'add-exit=0' || fail "backup target add --tool borg failed: $(tui_screen)"
	tui_tmux kill-server >/dev/null 2>&1 || true
	bt_listed "$bb_name" | jq -e '.kind == "sftp" and .tool == "borg" and .login == "ssh-key"' >/dev/null ||
		fail "backup target list does not show $bb_name as borg over SFTP: $(bt_listed "$bb_name")"
	docker exec "$prefix-git" test -f "$bb_path/config" || fail "borg init created no repository at $bb_path on the git platform"
	bt_secret_absent "$bb_key" "the key of $bb_name"

	step 'the regular backup moves to the borg target and saves a file of /etc as an archive'
	out=$(as_admin "sudo qhost backup enable $bb_name --confirm 2>&1") || fail "backup enable $bb_name failed: $out"
	br_status | jq -e --arg n "$bb_name" '.enabled == true and .target == $n and .tool == "borg"' >/dev/null ||
		fail "backup status does not show the backup on for $bb_name with borg: $(br_status)"
	docker exec "$host" sh -ec "printf 'saved by borg\n' >$br_marker_etc" || fail 'cannot make the file of the scenario'
	br_fx_make
	br_run ok 300
	br_status | jq -e '.last_result == "ok" and .last_failed_step == ""' >/dev/null || fail "backup status does not show a run with borg that ended well: $(br_status)"
	out=$(as_admin 'qhost --output json backup snapshots 2>/dev/null') || fail "backup snapshots failed: $out"
	[ "$(printf '%s' "$out" | jq '[.. | objects | select(has("id"))] | length')" -ge 1 ] || fail "backup snapshots shows no archive of borg: $out"
	bb_last=$(bb_borg list --short --last 1) || fail "borg list failed: $bb_last"
	br_fx_list=$(bb_borg list --short "::$bb_last" | sed 's|^|/|')
	br_fx_remove
	br_fx_check_list "$br_fx_list"
	bb_borg list --short "::$bb_last" | grep -qxF "${br_marker_etc#/}" || fail "the archive $bb_last does not hold $br_marker_etc"
	if bb_borg list --short "::$bb_last" | grep -qxF var/lib/qhost-host/vault/machine-key; then fail 'the archive holds the machine key of the vault'; fi
	docker exec "$host" rm -f "$br_marker_etc"

	step 'the weekly check reads the borg repository and restores files from the last archive: green, with the files restored'
	bc_run ok 300
	bc_status | jq -e --arg n "$bb_name" '.check_failed_step == "" and .check_target == $n and .check_data_percent == 100 and .check_files_chosen > 0 and .check_files_restored == .check_files_chosen' >/dev/null ||
		fail "backup status does not show a weekly check with borg that read and restored well: $(bc_status)"
	[ "$(docker exec "$host" find /var/cache/qhost-backup-check -mindepth 1 -maxdepth 1 -name 'restore*' | wc -l)" = 0 ] || fail 'the weekly check left restored files behind'
	bt_secret_absent "$bb_key" "the key of $bb_name"

	step 'an archive without /etc/machine-id counts as another server: a part of /etc comes back with the notice, a locked part is refused with its reason'
	bb_locked=/etc/default/grub
	bb_keep=/etc/default/e2e-borg-keep
	docker exec "$host" test ! -e "$bb_locked" || fail "the simulated host has $bb_locked already"
	docker exec "$host" sh -ec "mkdir -p /etc/default && printf 'locked\n' >$bb_locked && printf 'keep\n' >$bb_keep" || fail "cannot write $bb_locked"
	bb_nomid=qhost-e2e-nomid-$(date +%s)
	bb_run borg create "::$bb_nomid" /etc/default || fail 'cannot save an archive without /etc/machine-id'
	bb_borg list --short "::$bb_nomid" | grep -qxF etc/machine-id && fail "the archive $bb_nomid holds /etc/machine-id"
	docker exec "$host" rm -f "$bb_locked" "$bb_keep"
	out=$(as_admin "sudo qhost backup restore $bb_name $bb_nomid /etc/default --confirm 2>&1") || fail "the restore of /etc/default from an archive without /etc/machine-id failed: $out"
	printf '%s' "$out" | grep -qF "left out $bb_locked" || fail "the restore does not name $bb_locked as left out: $out"
	[ "$(docker exec "$host" cat "$bb_keep")" = keep ] || fail "$bb_keep is not back after the restore"
	docker exec "$host" test ! -e "$bb_locked" || fail "$bb_locked came back to its old place from an archive of another server"
	out=$(as_admin "sudo qhost backup restore $bb_name $bb_nomid $bb_locked --confirm 2>&1") && fail "the restore of $bb_locked by itself from another server succeeded: $out"
	printf '%s' "$out" | grep -qF 'not restored to its old place' || fail "the refusal of $bb_locked has no reason: $out"
	docker exec "$host" test ! -e "$bb_locked" || fail "$bb_locked came back by itself from another server"
	docker exec "$host" test ! -e /var/lib/qhost-host/restore || fail 'the refused restore left the private folder behind'
	docker exec "$host" rm -rf "$bb_locked" "$bb_keep"
	bb_borg delete "::$bb_nomid" || fail "cannot delete the archive $bb_nomid"

	step 'another host saves to the borg repository: the retention keeps its archive and gives an old archive of this host the host in its name'
	bb_own=$(docker exec "$host" hostname -s) || fail 'cannot read the name of the host'
	case $bb_last in "qhost-$bb_own-"*) ;; *) fail "the archive $bb_last does not name the host $bb_own" ;; esac
	bb_old=qhost-${bb_last#"qhost-$bb_own-"}
	bb_borg rename "::$bb_last" "$bb_old" || fail "cannot give $bb_last the name of an earlier release"
	bb_run unshare --uts sh -c 'hostname e2e-other && exec borg create "::qhost-e2e-other-{now}" /etc/hostname' ||
		fail 'cannot save an archive of another host'
	br_run ok 300
	bb_list=$(bb_borg list --short) || fail "borg list failed: $bb_list"
	printf '%s\n' "$bb_list" | grep -q '^qhost-e2e-other-' || fail "the retention removed the archive of the other host: $bb_list"
	printf '%s\n' "$bb_list" | grep -qxF "$bb_old" && fail "the old archive of this host has no host in its name: $bb_list"
	printf '%s\n' "$bb_list" | grep -q "^qhost-$bb_own-" || fail "no archive of this host is left: $bb_list"
	as_admin 'qhost --output json backup snapshots 2>/dev/null' | jq -e '[.. | objects | select(has("id")) | .host] | index("e2e-other") != null' >/dev/null ||
		fail "backup snapshots does not name the other host: $(as_admin 'qhost --output json backup snapshots 2>&1')"

	step 'the backup goes back to e2e-regular, and the borg target, its repository, the SSH key and borg are put away'
	out=$(as_admin 'sudo qhost backup enable e2e-regular --confirm 2>&1') || fail "backup enable e2e-regular failed: $out"
	br_status | jq -e '.target == "e2e-regular" and .tool == "restic"' >/dev/null || fail "backup status does not show e2e-regular with restic again: $(br_status)"
	out=$(as_admin "sudo qhost backup target remove $bb_name --confirm 2>&1") || fail "backup target remove $bb_name failed: $out"
	bt_nothing_set_up "$bb_name"
	bt_sftp_key_drop
	docker exec "$prefix-git" rm -rf "$bb_path"
	docker exec "$host" rm -rf /root/.config/borg /root/.cache/borg
	bt_source || fail 'cannot refresh the local package source'
	out=$(as_admin 'sudo qhost --output json software remove borg --confirm 2>&1') || fail "software remove borg failed: $out"
	bt_source_reset || fail 'cannot reset the package source'
	br_run ok 300
	bc_run ok 300
	log 'scenario: the regular backup with borg over SFTP saved the scope, the weekly check restored files from the archive, and the host is back to e2e-regular with restic'
}

# bd_dir is the local repository with the PostgreSQL stack of scenario_backup_dumps, bd_stack the stack, bd_dump the dump
# of its service db in the state of the deploy service, and bd_dropin the drop-in that binding a folder writes.
bd_dir=/srv/qd-backup-dumps
bd_stack=e2e-pgdump
bd_dump=/var/lib/qhost-deploy/dumps/$bd_stack/db.sql
bd_dropin=/etc/systemd/system/qhost-deploy.service.d/10-stack-folders.conf
# bd_marker is a file of /etc the scenario deletes and restores from the snapshot.
bd_marker=/etc/e2e-restore-marker
# bd_locked is a part of /etc that never comes back to its old place from another server, bd_keep a file next to it. Both
# come back from a snapshot of this server; another server is proved in backup-archive, because a changed machine-id here
# would also lock the encrypted key of the target. /etc/default stands for /etc, whose hosts and hostname are mounts here.
bd_locked=/etc/default/grub
bd_keep=/etc/default/e2e-origin-keep

# bd_container prints the id and the start time of the running containers of the stack.
bd_container() {
	docker exec "$host" sh -c "docker ps -q --filter label=com.docker.compose.project=$bd_stack | xargs -r docker inspect -f '{{.Id}} {{.State.StartedAt}}'"
}

# bd_sql runs the SQL statement $1 as the superuser in the container of the stack and prints the plain result.
bd_sql() {
	docker exec "$host" sh -c "docker exec \$(docker ps -q --filter label=com.docker.compose.project=$bd_stack) psql -U postgres -tAc \"\$1\"" sh "$1"
}

# scenario_backup_dumps proves that the regular backup holds a dump of a database without stopping it: a stack with
# PostgreSQL is deployed from a local source, a row is written, and a run of the regular backup leaves the container
# as it was, shows the stack as dumped and saves a dump in the snapshot that holds the row. Then the stack, the source,
# the dump and the drop-in of the source are taken away. The password of the database is made for the run. The
# snapshot also proves the restore: a deleted file of /etc comes back with content and mode, and a stack whose table
# was dropped comes back with the table and runs, both with sudo and --confirm and both in the journal.
scenario_backup_dumps() {
	step 'a PostgreSQL stack with a password made for this run is committed in a local repository'
	bd_password=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
	bd_row=row-$(date +%s)
	docker exec "$host" sh -ec "rm -rf '$bd_dir' && mkdir -p '$bd_dir/$bd_stack' && chmod 0755 '$bd_dir'" || fail 'cannot create the local folder'
	cat <<EOF | docker exec -i "$host" sh -ec "cat >'$bd_dir/$bd_stack/compose.yaml'"
name: $bd_stack

services:
  db:
    image: $test_postgres_image
    restart: unless-stopped
    environment:
      POSTGRES_PASSWORD: \${PG_PASSWORD}
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -h 127.0.0.1 -U postgres"]
      interval: 2s
      timeout: 3s
      retries: 60
EOF
	printf 'secrets.env\n' | docker exec -i "$host" sh -ec "cat >'$bd_dir/$bd_stack/.gitignore'"
	docker exec "$host" sh -ec "umask 022 && cd '$bd_dir' && git init -q -b main && git add -A &&
		git -c user.name='E2E Root' -c user.email=root.qhoste2e.test commit -q -m 'Add the $bd_stack stack' &&
		printf 'PG_PASSWORD=$bd_password\n' >$bd_stack/secrets.env && chmod 0600 $bd_stack/secrets.env" || fail 'cannot create the local repository'

	step 'the repository is bound as a source and the stack runs'
	bd_dropin_saved=$work/backup-dumps-stack-folders.conf
	rm -f "$bd_dropin_saved"
	if docker exec "$host" test -e "$bd_dropin"; then docker exec "$host" cat "$bd_dropin" >"$bd_dropin_saved" || fail 'cannot keep the stack folders drop-in'; fi
	out=$(qd --output json source add "$bd_dir" --yes) || fail "source add of $bd_dir failed: $out"
	wait_for 'the deploy service to answer' 30 qd status
	wait_for "the first run of $bd_stack" 300 stack_settled "$bd_stack" succeeded
	[ -n "$(bd_container)" ] || fail "$bd_stack has no running container"
	wait_for 'the database to answer' 60 bd_sql 'select 1'
	bd_sql "create table e2e_dump (note text); insert into e2e_dump values ('$bd_row')" >/dev/null || fail 'cannot write the row'
	bd_before=$(bd_container)
	docker exec "$host" sh -ec "printf 'restore me\n' >$bd_marker && chown 0:0 $bd_marker && chmod 0640 $bd_marker" || fail "cannot write $bd_marker"
	bd_marker_state=$(docker exec "$host" stat -c '%a %u:%g' "$bd_marker")
	docker exec "$host" test ! -e "$bd_locked" || fail "the simulated host has $bd_locked already"
	docker exec "$host" sh -ec "mkdir -p /etc/default && printf 'locked\n' >$bd_locked && printf 'keep\n' >$bd_keep" || fail "cannot write $bd_locked"

	step 'a run of the regular backup ends well and shows the stack as dumped, and the container ran on throughout'
	br_run ok 300
	br_status | jq -e '.last_result == "ok" and ((.last_dumps_failed // "") == "")' >/dev/null || fail "backup status shows a failed dump: $(br_status)"
	qd_stdout --output json backup dumps --last | jq -e --arg s "$bd_stack" '[.. | objects | select(.stack? == $s)][0] | .way == "dump" and .state == "saved"' >/dev/null ||
		fail "backup dumps --last does not show $bd_stack as dumped: $(qd_stdout --output json backup dumps --last)"
	[ "$(bd_container)" = "$bd_before" ] || fail "the container of $bd_stack was stopped or recreated by the backup: before $bd_before, now $(bd_container)"

	step 'the snapshot holds the dump and it holds the row'
	br_in_snapshot "$bd_dump" || fail "the snapshot does not hold $bd_dump"
	out=$(docker exec -e RESTIC_PASSWORD="$br_key" "$host" restic --no-cache -r "$br_repo" dump --tag qhost latest "$bd_dump") || fail "restic dump of $bd_dump failed"
	printf '%s' "$out" | grep -qF "$bd_row" || fail 'the dump in the snapshot does not hold the row'
	printf '%s' "$out" | grep -qF "$bd_password" && fail 'the dump in the snapshot holds the password of the database'

	snapshot=$(as_admin 'qhost --output json backup snapshots 2>/dev/null' | jq -r '[.. | objects | select(has("id"))][0].id') && [ -n "$snapshot" ] || fail 'backup snapshots shows no snapshot'

	step 'a file of /etc is deleted and restored from the snapshot of the target with its content and mode'
	docker exec "$host" rm -f "$bd_marker"
	out=$(as_admin "sudo qhost backup restore e2e-regular $snapshot $bd_marker 2>&1") && fail "backup restore without --confirm succeeded: $out"
	docker exec "$host" test ! -e "$bd_marker" || fail 'backup restore without --confirm restored the file'
	out=$(as_admin "sudo qhost backup restore e2e-regular $snapshot $bd_marker --confirm 2>&1") || fail "backup restore failed: $out"
	[ "$(docker exec "$host" cat "$bd_marker")" = 'restore me' ] || fail "$bd_marker has another content after the restore"
	[ "$(docker exec "$host" stat -c '%a %u:%g' "$bd_marker")" = "$bd_marker_state" ] || fail "$bd_marker has another mode or owner after the restore"
	docker exec "$host" test ! -e /var/lib/qhost-host/restore || fail 'the private folder of the restore is still there'
	as_admin 'sudo qhost --output json host journal 2>/dev/null' | jq -e --arg p "$bd_marker" '[.. | objects | select(.action? == "backup.restore-files" and .result? == "applied" and (.sentence | contains($p)))] | length > 0' >/dev/null ||
		fail 'the restore is not in the journal with its path'

	step 'a locked part of /etc comes back to its old place from a snapshot of this server, also when it is named by itself'
	docker exec "$host" rm -f "$bd_locked"
	out=$(as_admin "sudo qhost backup restore e2e-regular $snapshot $bd_locked --confirm 2>&1") || fail "the restore of $bd_locked from this server failed: $out"
	[ "$(docker exec "$host" cat "$bd_locked")" = locked ] || fail "$bd_locked is not back after the restore from this server"

	step 'a folder of /etc that holds a locked part comes back whole from a snapshot of this server'
	docker exec "$host" rm -f "$bd_locked" "$bd_keep"
	out=$(as_admin "sudo qhost backup restore e2e-regular $snapshot /etc/default --confirm 2>&1") || fail "the restore of /etc/default from this server failed: $out"
	[ "$(docker exec "$host" cat "$bd_locked")" = locked ] && [ "$(docker exec "$host" cat "$bd_keep")" = keep ] || fail "/etc/default is not back whole after the restore from this server"
	printf '%s' "$out" | grep -q 'left out /' && fail "the restore from this server left something out: $out"
	docker exec "$host" rm -f "$bd_locked" "$bd_keep"

	step 'the table is dropped and the stack is restored from the snapshot: it runs and the table is back'
	bd_sql 'drop table e2e_dump' >/dev/null || fail 'cannot drop the table'
	out=$(as_admin "sudo qhost backup restore-stack e2e-regular $snapshot $bd_stack --confirm 2>&1") || {
		log 'scenario: the journal of the engine and the deploy service during the failed restore follows'
		docker exec "$host" journalctl --no-pager -o short-precise --since '-3 min' -u docker -u containerd -u qhost-deploy | tail -n 80
		fail "backup restore-stack failed: $out"
	}
	wait_for 'the stack to run again' 120 bd_sql 'select 1'
	[ "$(bd_sql 'select note from e2e_dump')" = "$bd_row" ] || fail 'the row is not back after restore-stack'
	as_admin 'sudo qhost --output json host journal 2>/dev/null' | jq -e --arg s "$bd_stack" '[.. | objects | select(.action? == "backup.restore-stack" and .result? == "applied" and (.sentence | contains($s)))] | length > 0' >/dev/null ||
		fail 'the restore of the stack is not in the journal'

	step 'the stack, the source, the dump and the drop-in are taken away'
	docker exec "$host" rm -f "$bd_marker"
	docker exec "$host" docker compose -p "$bd_stack" down --remove-orphans -v >/dev/null 2>&1 || true
	out=$(qd --output json source remove "$bd_dir" --yes) || fail "source remove of $bd_dir failed: $out"
	docker exec "$host" rm -rf "$bd_dir"
	# a run without the stack removes its dump and its line in the result
	out=$(qd backup dumps) || fail "backup dumps failed: $out"
	docker exec "$host" test ! -e "${bd_dump%/*}" || fail 'the dump of the removed stack is still there'
	if [ -e "$bd_dropin_saved" ]; then
		docker exec -i "$host" sh -c "cat >'$bd_dropin'" <"$bd_dropin_saved" || fail 'cannot put the stack folders drop-in back'
	else
		docker exec "$host" rm -f "$bd_dropin" || fail 'cannot remove the stack folders drop-in'
	fi
	docker exec "$host" systemctl daemon-reload || fail 'systemctl daemon-reload failed'
	log 'scenario: a PostgreSQL stack was dumped by the regular backup without a stop, and its dump with the known row is in the snapshot'
}

# bs_state prints whether the container of the service $1 of the stack e2e-stopped runs, its id and its start time.
bs_state() {
	docker exec "$host" sh -c "docker ps -aq --filter label=com.docker.compose.project=e2e-stopped --filter label=com.docker.compose.service=$1 |
		xargs -r docker inspect -f '{{.State.Running}} {{.Id}} {{.State.StartedAt}}'"
}

# scenario_backup_stopped proves that the backup of a stack starts only what ran: one of two containers, on which the
# other depends, is stopped outside qhost and stays off, while the other is stopped for the backup and started again.
# The stack, its backup, the source and the drop-in of the source are taken away afterwards.
scenario_backup_stopped() {
	step 'a stack with a backup volume and two services is committed in a local repository and runs'
	docker exec "$host" sh -ec 'mkdir -p /srv/qd-backup-stopped/e2e-stopped /srv/qd-backup-stopped/.qatlas/qhost &&
		chmod 0755 /srv/qd-backup-stopped' || fail 'cannot create the local folder'
	cat <<EOF | docker exec -i "$host" sh -ec 'cat >/srv/qd-backup-stopped/e2e-stopped/compose.yaml'
name: e2e-stopped

services:
  side:
    image: $test_stack_image
  web:
    image: $test_stack_image
    depends_on: [side]
    volumes: [keep:/keep]

volumes:
  keep:
EOF
	printf 'version: 2\nbackup:\n  volumes: [keep]\n' |
		docker exec -i "$host" sh -ec 'cat >/srv/qd-backup-stopped/.qatlas/qhost/e2e-stopped.yaml' || fail 'cannot write the settings'
	docker exec "$host" sh -ec "umask 022 && cd /srv/qd-backup-stopped && git init -q -b main && git add -A &&
		git -c user.name='E2E Root' -c user.email=root.qhoste2e.test commit -q -m 'Add the e2e-stopped stack'" || fail 'cannot create the local repository'
	bs_dropin_saved=$work/backup-stopped-stack-folders.conf
	bs_had_dropin=
	if docker exec "$host" test -e "$bd_dropin"; then
		docker exec "$host" cat "$bd_dropin" >"$bs_dropin_saved" || fail 'cannot keep the stack folders drop-in'
		bs_had_dropin=1
	fi
	out=$(qd --output json source add /srv/qd-backup-stopped --yes) || fail "source add of the local folder failed: $out"
	wait_for 'the deploy service to answer' 30 qd status
	wait_for 'the first run of e2e-stopped' 300 stack_settled e2e-stopped succeeded

	step 'one container is stopped and stays off through the backup, the other runs again'
	docker exec "$host" sh -c 'docker stop $(docker ps -q --filter label=com.docker.compose.project=e2e-stopped --filter label=com.docker.compose.service=side)' >/dev/null ||
		fail 'cannot stop the container of side'
	bs_side=$(bs_state side)
	bs_web=$(bs_state web)
	out=$(qd --output json stack backup create e2e-stopped) || fail "backup create of e2e-stopped failed: $out"
	[ "$(bs_state side)" = "$bs_side" ] || fail "the stopped container was started by the backup: before $bs_side, now $(bs_state side)"
	bs_now=$(bs_state web)
	case $bs_now in
	"true "*) [ "$bs_now" != "$bs_web" ] || fail 'web was not stopped for the backup' ;;
	*) fail "web does not run after the backup: $bs_now" ;;
	esac

	step 'the stack, its backup, the source and the drop-in are taken away'
	docker exec "$host" docker compose -p e2e-stopped down --remove-orphans -v >/dev/null 2>&1 || true
	out=$(qd --output json source remove /srv/qd-backup-stopped --yes) || fail "source remove of the local folder failed: $out"
	docker exec "$host" rm -rf /srv/qd-backup-stopped /var/lib/qhost-deploy/backups/e2e-stopped
	if [ -n "$bs_had_dropin" ]; then
		docker exec -i "$host" sh -c "cat >'$bd_dropin'" <"$bs_dropin_saved" || fail 'cannot put the stack folders drop-in back'
	else
		docker exec "$host" rm -f /etc/systemd/system/qhost-deploy.service.d/10-stack-folders.conf || fail 'cannot remove the stack folders drop-in'
	fi
	docker exec "$host" systemctl daemon-reload || fail 'systemctl daemon-reload failed'
	log 'scenario: a backup of a stack left a stopped container off and started the other one again'
}
