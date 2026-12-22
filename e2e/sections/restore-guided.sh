#!/bin/sh
# Section restore-guided: a whole server comes back on a second one through the page Backups > Restore a host alone, with
# the keys of the terminal interface. The first host has accounts, an own service and a timer with their programs, a
# package chosen by hand, the vault of the host service with a channel, a stack with a database, open ports with their
# reasons, SSH settings of its own and a coupled control station. It saves all of it to an SFTP target and is put back as
# it was. The second host is fresh after its first setup: an administrator with a key, who gives sudo a password, a
# firewall and hardened SSH. Every interface runs in an SSH login of that administrator from the control station.
# 'sudo qhost setup' offers the restore, which connects the target with its key and takes the snapshot. All further steps
# run in 'qhost' without root: the comparison with one part of the plan left out (the time zone), the old server off, the
# packages left out and done later, Docker, accounts and data. While the data comes back, the login and the interface
# are killed: a new login offers to go on and leads to the same step, which finishes. A wrong passphrase of the vault
# changes nothing, the right one opens it. The firewall and SSH are confirmed on the pages of their steps from a new
# login. The station, the regular backup, the doctor without an error and the restart end the restore.
# After the restart the restore is complete and no longer offered, the service, the timer, the account, the package, the
# vault, the stack with its row, the ports, SSH and the station work, 'qhost doctor' reports no error and the
# administrator is as before. An error of the doctor that the fresh second host or the first one had as well is named and
# does not fail the section. No key, passphrase or password is on a screen, in the progress, an output or a journal.
# A container cannot restart itself and shares the boot ID of its machine: the section checks that the interface ordered
# the restart, cancels that order, restarts the container and mounts another boot ID, as a real restart gives.
# Needs backups: restic and the regular backup of the first host. It uses the helpers of the sections backups (bt_*,
# br_*), restore-host (rs_*), restore-state (st_*), restore-access (ra_*), stack-move (sm_*), stack-handover (sh_on and
# the station) and control. It runs on Debian and on the Rocky Linux hosts.
# Sourced by run.sh; defines only functions and constants.

rg_progress=/var/lib/qhost-host/restore-host/progress.json
rg_marker=/var/lib/qhost-restore-pending
rg_stage=/var/lib/qhost-host/restore
rg_sudoers=/etc/sudoers.d/e2e-admin
rg_offer='A restore of this host is not finished'

# rg_ui runs a helper of tui.sh on the control station, where the terminal of the administrator is. $host stays the
# second host for everything else.
rg_ui() { sh_on "$sh_station" "$@"; }

rg_keys() { rg_ui tui_send "$@"; }

rg_has() { rg_ui tui_has "$1"; }

rg_match() { rg_ui tui_screen | grep -qE -- "$1"; }

# rg_asked succeeds while sudo asks for the password: its prompt is on the line of the cursor. A prompt that was answered
# stays above it.
rg_asked() {
	set -- $(rg_ui tui_tmux display-message -p -t qdtui '#{cursor_x} #{cursor_y}' 2>/dev/null)
	[ "${1:-0}" -gt 0 ] && rg_ui tui_screen | sed -n "$(($2 + 1))p" | grep -qF "[sudo] password for $admin"
}

# rg_until waits up to $2 seconds for the command $3..., which $1 names, and gives sudo the password whenever it asks.
rg_until() {
	rg_what=$1 rg_tries=$(($2 * 4)) rg_n=0
	shift 2
	until "$@"; do
		if rg_asked; then
			# sudo turns the echo off after its prompt shows.
			sleep 0.5
			rg_ui tui_type "$rg_login"
			rg_keys Enter
		fi
		rg_n=$((rg_n + 1))
		[ "$rg_n" -lt "$rg_tries" ] || fail "timeout waiting for $rg_what in the interface"
		sleep 0.25
	done
}

# rg_shows succeeds when the page of the step $1 is shown and enter does one of $2, labels of the footer as a pattern.
rg_shows() {
	rg_now=$(rg_ui tui_screen)
	printf '%s\n' "$rg_now" | grep -qF "Step $1 of 18: " &&
		printf '%s\n' "$rg_now" | grep -qE "(^|[^[:alnum:]])enter +($2)( |\$)"
}

# rg_yes answers the question that is about to show with yes. A sheet has a shorter word for it than a dialog.
rg_yes() {
	rg_until "the question of $1" 20 rg_match 'yes, (with sudo|do it)'
	rg_keys y
}

# rg_open logs the administrator in from the station and runs $2 there. The server has to show an SSH key that ra_know
# kept for $1. The terminal before it, if any, goes with its login.
rg_open() {
	rg_ui tui_tmux kill-server >/dev/null 2>&1 || true
	rg_ui tui_tmux new-session -d -s qdtui -x 140 -y 60 "env LANG=C.UTF-8 sh -c 'ssh -tt -o HostKeyAlias=$1 e2e-server \"env LANG=C.UTF-8 $2\"; echo session-exit=\$?; sleep 1800'" ||
		fail 'cannot start tmux for the login of the administrator'
}

rg_quit() {
	rg_keys q
	rg_until 'the interface to end' 20 rg_has 'session-exit='
	rg_ui tui_tmux kill-server >/dev/null 2>&1 || true
}

# rg_resume starts the interface in a new login to the server known as $1. The overview offers to go on, with the mark on
# that line, and enter leads to the step $2, where enter does one of $3.
rg_resume() {
	rg_open "$1" qhost
	rg_until 'the offer to go on' 60 rg_match "^> +$rg_offer"
	rg_keys Enter
	rg_until "the step $2 after a new login" 180 rg_shows "$2" "$3"
}

# rg_view prints the restore as the command line shows it to root, as JSON.
rg_view() { qd_stdout --output json backup restore-host; }

# rg_is fails unless the step $1 satisfies the jq filter $2; $3 names what is wrong otherwise.
rg_is() {
	rg_json=$(rg_view) || fail 'backup restore-host shows no progress'
	printf '%s' "$rg_json" | jq -e --arg id "$1" ".steps[] | select(.id == \$id) | $2" >/dev/null ||
		fail "$3: $(printf '%s' "$rg_json" | jq -c --arg id "$1" '.steps[] | select(.id == $id)')"
}

# rg_brought fails unless each entry $2... of the step $1 is restored, or was by the run before it.
rg_brought() {
	rg_id=$1
	shift
	for rg_entry in "$@"; do
		rg_is "$rg_id" "[.results[]? | select(.id == \"$rg_entry\")][0].status | . == \"applied\" or . == \"present\"" "the step $rg_id did not bring $rg_entry back"
	done
}

# rg_counts logs what the step $1 did and what it was to bring back and did not, with why.
rg_counts() {
	log "scenario: $1: $(rg_view | jq -r --arg id "$1" '.steps[] | select(.id == $id) | .state + " " + ((.counts // {}) | tostring) + " " +
		([.results[]? | select(.chosen and .status == "skipped") | .id + ": " + .reason] | join(" | "))')"
}

# rg_take restores the ticked entries of the step $1, which the page shows by then.
rg_take() {
	rg_until "the entries of the step $1" 180 rg_shows "$1" 'restore ticked'
	rg_keys Enter
	rg_yes "the step $1"
}

# rg_end waits up to $2 seconds for the end of the step $1, after which enter does $3, or the next step.
rg_end() {
	rg_until "the end of the step $1" "$2" rg_shows "$1" 'next step|confirm|try again|show entries'
	rg_shows "$1" "${3:-next step}" || fail "the step $1 did not end as it should, enter does not mean '${3:-next step}'"
}

# rg_mask takes the secrets of the section out of its standard input.
rg_mask() {
	RG_SECRETS=$rs_hashes awk 'BEGIN { n = split(ENVIRON["RG_SECRETS"], s, /[ \n]+/) }
		{ for (i = 1; i <= n; i++) while (s[i] != "" && (p = index($0, s[i]))) $0 = substr($0, 1, p - 1) "(secret)" substr($0, p + length(s[i])); print }'
}

# rg_diagnose logs what shows why the restore did not go on.
rg_diagnose() {
	{
		log 'scenario: the guided restore did not behave as expected; its diagnosis follows'
		log "scenario: the last screen: $(rg_ui tui_screen 2>&1)"
		log "scenario: the progress: $(docker exec "$prefix-move" cat "$rg_progress" 2>&1 | jq -c '.steps | map_values({state, cause, error, entries, counts})' 2>&1)"
		for rg_u in qhost qhost-deploy docker e2e-st-app; do
			log "scenario: journal of $rg_u: $(docker exec "$prefix-move" journalctl -u "$rg_u" -n 25 --no-pager -o short 2>&1)"
		done
		log "scenario: containers: $(docker exec "$prefix-move" docker ps -a --format '{{.Names}} {{.Image}} {{.Status}}' 2>&1)"
		ra_diagnose
	} | rg_mask
}

# rg_doctor sets rg_errors to the findings of 'qhost doctor' on $host with the severity error, one ID a line.
rg_doctor() {
	rg_report=$(qd_stdout --output json doctor) || [ $? = 3 ] || fail "qhost doctor does not run on $host"
	rg_errors=$(printf '%s' "$rg_report" | jq -r 'if length > 0 then .[] | select(.severity == "error") | .id else error("no finding") end' | sort -u) ||
		fail "qhost doctor on $host prints no report"
}

# rg_doctor_known fails when the doctor of the second host reports an error that neither it before the restore nor the
# first host had; $1 says when. It names the ones they had.
rg_doctor_known() {
	rg_doctor
	rg_new=$(printf '%s\n' "$rg_errors" | grep -vxF -e "$rg_known_errors" || true)
	[ -z "$rg_new" ] || fail "qhost doctor reports errors $1: $(printf '%s' "$rg_report" | jq -c '[.[] | select(.severity == "error") | {id, subject, cause}]')"
	if [ -n "$rg_errors" ]; then
		log "scenario: qhost doctor reports $1 only errors of the simulated host that were there without a restore: $(echo $rg_errors)"
	fi
}

# rg_package installs the dummy package of the test recipe on the first host as a person does. The local source stays on,
# since the package manager of Rocky Linux tells the chosen packages only with a source it can read.
rg_package() {
	packages_provide_updates || fail 'cannot refresh the local package source'
	case $host_os in
	rocky*) docker exec "$host" dnf install -y -q --disablerepo='*' "/srv/e2e-rpm/${test_recipe_package}-1.0-1.noarch.rpm" >/dev/null ;;
	*) package_install_by_hand ;;
	esac || fail "cannot install $test_recipe_package"
}

# rg_first_setup gives the first host all that comes back and saves it. The file ballast makes the restore of its folder
# last long enough to be cut off in the middle.
rg_first_setup() {
	br_fx_dirs=
	for rg_dir in "${st_crontab%/*}" /etc/cron.d /etc/sysctl.d /etc/modprobe.d /etc/sudoers.d; do br_fx_mkdir "$rg_dir"; done
	rs_account e2e-st-app 4201
	rs_account e2e-st-peer 4202
	rs_password e2e-st-app
	sm_make_stack
	st_files
	docker exec "$host" sh -ec "head -c 64M /dev/urandom >$st_dir/ballast; chown e2e-st-app:e2e-st-app $st_dir/ballast" || fail 'cannot write the large file'
	rg_ballast=$(docker exec "$host" sha256sum "$st_dir/ballast")
	rg_package

	step 'its host service gets a vault with a channel, and the host a firewall, SSH settings and a control station'
	st_vault
	rs_hashes="$rs_hashes $st_recovery $(rs_hash e2e-st-app)"
	sh_start_station
	ra_client
	ra_point "$rs_first"
	ra_first_setup
	ra_old_prints=$(ra_prints)
	ra_know e2e-old
	ra_secrets >>"$work/restore-access-secrets"
	rg_doctor
	rg_known_errors=$rg_errors

	step 'the first host saves all of it to an SFTP target'
	rs_backup
	rs_hashes="$rs_hashes $rs_repo_key"
	# The first lines of every such key are the same, so only those with the private half are looked for.
	docker exec "$rs_first" sed -n '4,5p' "$bt_ssh_key" >>"$work/restore-access-secrets" || fail 'cannot read the SSH key of the target'
}

# rg_restic is what the second host has beyond its first setup before the restore: the tool of the backups. It stands in
# for rs_attach in ra_second_setup.
rg_restic() {
	bt_source || fail 'cannot refresh the local package source'
	software_apply install restic >/dev/null
	bt_source_reset || fail 'cannot reset the package source'
}

# rg_second_setup starts the second host, fresh after its first setup. Docker has no settings of its own yet, cron is
# there as on a server, and the deploy service that is to come gets the image of its backup helper by name.
rg_second_setup() {
	ra_attach=rg_restic
	ra_second_setup
	unset ra_attach
	st_own_hosts
	docker exec "$host" sh -ec 'usermod -L root; rm /etc/docker/daemon.json' || fail 'cannot prepare the second host'
	packages_provide_updates || fail 'cannot refresh the local package source'
	case $host_os in
	rocky*) rg_cron=crond ;;
	*)
		rg_cron=cron
		docker exec "$host" env DEBIAN_FRONTEND=noninteractive apt-get install -y -q --no-install-recommends cron >/dev/null || fail 'cannot install cron'
		;;
	esac
	docker exec "$host" systemctl enable --now "$rg_cron" >/dev/null 2>&1 || fail 'cannot start cron on the second host'
	docker exec "$rs_first" cat $st_units/qhost-deploy.service.d/e2e.conf | docker exec -i "$host" sh -ec "umask 022; mkdir -p $st_units/qhost-deploy.service.d
		cat >$st_units/qhost-deploy.service.d/e2e.conf" || fail 'cannot name the image of the backup helper on the second host'
	printf '%s:%s\n' "$admin" "$rg_login" | docker exec -i "$host" chpasswd || fail "cannot give $admin a password"
	rs_hashes="$rs_hashes $(rs_hash "$admin")"
	rs_admin_before=$(rs_admin)
	rg_doctor
	rg_known_errors=$(printf '%s\n%s\n' "$rg_known_errors" "$rg_errors" | sort -u)
	rg_sudo_asks
}

# rg_sudo_asks lets sudo ask the administrator for the password, as on a real server; rg_sudo_free puts the rule of the
# image back, which the helpers of the other sections need.
rg_sudo_asks() { docker exec "$host" mv "$rg_sudoers" /root/e2e-admin.sudoers || fail 'cannot take the rule of sudo away'; }
rg_sudo_free() { docker exec "$host" mv /root/e2e-admin.sudoers "$rg_sudoers" || fail 'cannot put the rule of sudo back'; }

# rg_offered succeeds when the first setup offers the restore. It leaves out the optional steps before that one.
rg_offered() {
	rg_has 'Does this server replace another one?' && return 0
	if rg_has 'Optional: move SSH' || rg_has 'Docker opens the ports of containers'; then
		rg_keys s
		sleep 1
	fi
	return 1
}

# rg_attach goes from the offer of the first setup to the snapshot: the target with its key, then the snapshot.
rg_attach() {
	rg_open e2e-own 'sudo qhost setup'
	rg_until 'the offer of the first setup' 90 rg_offered
	rg_keys Enter
	rg_until 'the list of the steps' 60 rg_match '^> +1 +Connect the backup target'
	rg_keys Enter
	rg_until 'the step of the target' 20 rg_shows 1 'connect target'
	rg_keys Enter
	rg_until 'the form of the target' 15 rg_has 'New backup target'
	rg_ui tui_type "$rs_target"
	# The second kind is SFTP with a key; the form is set to a repository that exists.
	rg_keys Down Right
	rg_has 'use an existing one' || fail 'the form of the target is not set to an existing repository'
	rg_keys F2
	rg_until 'the access of the target' 15 rg_has "Backup target $rs_target"
	rg_ui tui_type "git.$domain"
	rg_keys Down Down
	rg_ui tui_type e2e-backup
	rg_keys Down
	rg_ui tui_type "$bt_sftp_path"
	rg_keys Down
	docker exec "$rs_first" cat "$bt_ssh_key" | docker exec -i -u "$admin" "$sh_station" tmux -L qdtui load-buffer - || fail 'cannot load the SSH key into tmux'
	rg_ui tui_tmux paste-buffer -p -d -t qdtui || fail 'cannot paste the SSH key'
	sleep 0.5
	rg_keys F2
	rg_until 'the key of the repository' 15 rg_has "Key of the repository of $rs_target"
	rg_ui tui_type "$rs_repo_key"
	rg_keys F2
	rg_yes 'the target'
	rg_until 'the target to be set up' 180 rg_has 'Done: '
	rg_keys Enter

	rg_until 'the snapshots of the target' 120 rg_shows 2 'use snapshot'
	rg_keys Enter
	rg_yes 'the snapshot'
	rg_until 'the step after the snapshot' 60 rg_shows 3 compare
	docker exec "$host" test -e "$rg_marker" || fail 'the start of the restore leaves no mark that everyone can read'
	rg_quit
}

# rg_plan compares the servers, leaves the time zone out of the plan and says that the old server is off.
rg_plan() {
	rg_resume e2e-own 3 compare
	rg_keys Enter
	rg_until 'the comparison' 180 rg_has 'take this plan'
	rg_keys c
	rg_until 'the parts of the plan' 15 rg_match '>\[[x ]\] '
	rg_n=0
	until rg_match '>\[x\] Time zone'; do
		rg_n=$((rg_n + 1))
		[ "$rg_n" -le 60 ] || fail 'the plan offers no time zone to leave out'
		rg_keys Right
		sleep 0.1
	done
	rg_keys Space
	rg_until 'the time zone to be left out' 10 rg_match '>\[ \] Time zone'
	rg_keys F2
	rg_until 'the comparison with the choice' 15 rg_has 'take this plan'
	rg_keys y
	rg_until 'the step of the old server' 60 rg_shows 4 'it is off'
	rg_is compare '.state == "done" and .choice.skip == ["timezone"]' 'the choice in the plan is not kept'
	rg_keys Enter
	rg_yes 'the old server'
}

# rg_base leaves the packages out, then brings the settings of Docker and the accounts. The stack to come needs an
# external network and the image of the backup helper, which no backup holds.
rg_base() {
	rg_until 'the entries of the packages' 120 rg_shows 5 'restore ticked'
	rg_keys s
	rg_take 6
	rg_end 6 240
	rg_is packages '.state == "skipped"' 'the packages are not left out'
	[ -z "$(package_version "$test_recipe_package")" ] || fail 'the step that was left out installed the package'
	rg_brought recipes docker:daemon.json
	wait_docker_boot 'the engine of the second host with the old settings'
	docker exec "$host" docker network create "$sm_net" >/dev/null || fail 'cannot create the external network'
	load_backup_helper

	rg_keys Enter
	rg_take 7
	rg_end 7 120
	rg_brought accounts user:e2e-st-app user:e2e-st-peer
	rg_counts accounts
	rg_keys Enter
}

# rg_untick_here takes the tick off every folder that this server has already, but for the programs in /usr/local/bin and
# the homes, which the step of the accounts made empty.
rg_untick_here() {
	for rg_n in $(seq 60); do
		rg_row=$(rg_ui tui_screen | sed -n 's/^.*\[x\] \(\/[^ ]*\) .*here already.*$/\1/p' | grep -vxE '/usr/local/bin|/home/e2e-st-(app|peer)' | head -n 1)
		[ -n "$rg_row" ] || return 0
		rg_ui tui_walk_down "$rg_row" grep -Eq "^> .*\[[x ]\] $rg_row "
		rg_keys Space
		rg_until "$rg_row to be left out" 5 rg_match "\[ \] $rg_row "
	done
	fail 'the ticks of the folders that are here do not go'
}

rg_data_runs() { docker exec "$host" cat "$rg_progress" | jq -e '.steps.data.state == "running"' >/dev/null; }

rg_data_over() { ! docker exec "$host" pgrep -f 'backup restore-data' >/dev/null; }

# rg_cut kills every process of the administrator, the interface and its login among them, while the folder with the large
# file comes out of the snapshot. The command that runs as root loses its terminal, as when a connection breaks.
rg_cut() {
	rg_until 'the entries of the data' 180 rg_shows 8 'restore ticked'
	rg_untick_here
	rg_take 8
	rg_until 'the data to come back' 60 rg_data_runs
	docker exec "$host" sh -c "i=0; until test -e $rg_stage$st_dir; do i=\$((i + 1)); [ \$i -lt 3000 ] || exit 1; sleep 0.02; done; pkill -KILL -u $admin" ||
		fail "the step does not reach $st_dir"
	wait_for 'the interface to be gone' 20 rg_has 'session-exit='
	wait_for 'the command of the step to be over' 120 rg_data_over
}

# rg_after_cut goes on in a new login, at the step that was cut off, or behind it when it still finished.
rg_after_cut() {
	rg_next=$(rg_view | jq -r '.next')
	case $rg_next in
	data)
		rg_is data '.state == "open" and .cause == "interrupted"' 'the step that was cut off is not open again'
		rg_resume e2e-own 8 'restore ticked'
		rg_has 'The last run was cut off' || fail 'the page does not say that the step was cut off'
		rg_take 8
		rg_end 8 300
		rg_keys Enter
		;;
	services)
		log 'scenario: the step finished although its login was gone'
		rg_resume e2e-own 9 'restore ticked'
		;;
	*) fail "the restore goes on with '$rg_next' after the abort" ;;
	esac
	rg_brought data /home/e2e-st-app "$st_opt" "$st_dir" "$sm_source" /usr/local/bin
	rg_counts data
	[ "$(docker exec "$host" sha256sum "$st_dir/ballast")" = "$rg_ballast" ] || fail 'the file whose restore was cut off is not whole'
	docker exec "$host" test ! -e "$rg_stage" || fail 'the private folder of the restore is still there'
}

# rg_services brings the own service, its timer and the jobs, without the time zone that the plan leaves out.
rg_services() {
	rg_take 9
	rg_end 9 180
	rg_brought services $st_units/e2e-st-app.service $st_units/e2e-st-tick.timer
	rg_is services '[.results[] | select(.id == "/etc/localtime")][0].status == "skipped"' 'the time zone came back'
	rg_counts services
	rg_keys Enter
}

# rg_vault restores qhost with the passphrase $1 for its vault.
rg_vault() {
	rg_until 'the entries of qhost' 120 rg_shows 10 'restore ticked'
	rg_keys Enter
	rg_until 'the form of the vault' 15 rg_has 'Open the vault of the old server'
	rg_keys Down
	rg_ui tui_type "$1"
	rg_keys F2
	rg_yes 'the step 10'
}

rg_qhost() {
	rg_before=$(st_qhost_sum)
	rg_vault "$st_wrong_passphrase"
	rg_end 10 180 'try again'
	rg_has 'The step failed' || fail 'the page does not say that the passphrase is wrong'
	rg_is qhost '.state == "failed"' 'a wrong passphrase of the vault did not fail the step'
	[ "$(st_qhost_sum)" = "$rg_before" ] || fail "a wrong passphrase changed something: before $rg_before, now $(st_qhost_sum)"
	rg_keys Enter
	rg_vault "$st_passphrase"
	rg_end 10 240
	rg_brought qhost /var/lib/qhost /var/lib/qhost/vault
	rs_hashes="$rs_hashes $(docker exec "$host" cat "$ov_key" | tail -n 1)"
	st_vault_open 'after the restore'
	rg_keys Enter
}

# rg_stacks binds the source, brings the stack back and then does the step that was left out.
rg_stacks() {
	rg_take 11
	rg_end 11 180
	rg_brought deploy engine:system "source:system:$sm_source"
	rg_keys Enter
	rg_take 12
	rg_end 12 420
	rg_brought stacks "stack:system/$sm_stack"
	wait_for 'the database of the second host to answer' 60 sm_sql 'select 1'
	sm_data "$sm_source/$sm_stack"
	rg_counts stacks

	step 'the step that was left out is done later from the list of the steps'
	rg_keys Escape
	rg_until 'the list of the steps with the mark on the next one' 15 rg_match '^> +13 '
	rg_keys Home
	sleep 0.3
	rg_ui tui_walk_down 'the step of the packages' grep -Eq '^> +5 '
	rg_keys Enter
	rg_until 'the step that was left out' 120 rg_shows 5 'restore ticked'
	rg_has 'You left this step out' || fail 'the page does not say that the step was left out'
	rg_take 5
	rg_end 5 300
	rg_brought packages "package:$test_recipe_package"
	[ -n "$(package_version "$test_recipe_package")" ] || fail 'the package of the first host is not installed'
	rg_counts packages
	rg_keys Enter
}

# rg_confirm_page confirms the change of the step $1, whose page is shown.
rg_confirm_page() {
	rg_keys Enter
	rg_yes "the confirmation of the step $1"
	rg_until "the step $1 to be confirmed" 60 rg_shows "$1" 'next step'
}

# rg_access opens the ports and brings SSH, then confirms both on the pages of their steps in one new login.
rg_access() {
	rg_take 13
	rg_end 13 120 confirm
	ra_reach yes
	rg_keys N
	rg_take 14
	rg_end 14 120 confirm
	[ "$(ra_prints)" = "$ra_old_prints" ] || fail 'the second host does not show the SSH keys of the first'

	# The start of a login is known to the second.
	ra_from=$(($(docker exec "$host" date +%s) + 3))
	wait_for 'the time of the changes to pass' 10 ra_clock_past "$ra_from"
	rg_resume e2e-old 13 confirm
	rg_confirm_page 13
	rg_keys Escape
	rg_until 'the list of the steps with the mark on the other change' 15 rg_match '^> +14 '
	rg_keys Enter
	rg_until 'the step of SSH' 15 rg_shows 14 confirm
	rg_confirm_page 14
	ra_no_orders || fail 'a confirmed change still has its deadline'
	rg_is firewall '.state == "done"' 'the firewall is not done after its confirmation'
	rg_is ssh '.state == "done"' 'SSH is not done after its confirmation'
	rg_keys Enter
}

# rg_finish couples the station, switches the regular backup on and runs the doctor.
rg_finish() {
	rg_take 15
	rg_end 15 120
	rg_brought stations "station:$ra_station_id"
	sh_on "$sh_station" wait_for 'the station to read the second host' 60 hosts_reachable
	rg_keys Enter

	rg_until 'the step of the regular backup' 30 rg_shows 16 'switch on'
	rg_keys Enter
	rg_until 'the choice of the target' 15 rg_has 'Choose the target the backups go to'
	rg_keys F2
	rg_yes 'the regular backup'
	rg_until 'the regular backup to be on' 90 rg_has 'Done: '
	rg_keys Enter
	rg_end 16 60
	br_status | jq -e --arg t "$rs_target" '.enabled == true and .target == $t' >/dev/null || fail "the regular backup is not on: $(br_status)"
	rg_keys Enter

	step 'the doctor finds no error, which ends its step'
	rg_until 'the step of the doctor' 30 rg_shows 17 'run doctor'
	rg_keys Enter
	rg_until 'the findings of the doctor' 180 rg_doctor_ran
	rg_keys Escape
	rg_until 'the end of the doctor' 30 rg_shows 17 'run doctor|mark as done'
	rg_doctor_known 'after the restore'
	if rg_shows 17 'mark as done'; then
		rg_keys Enter
	else
		[ -n "$rg_errors" ] || fail 'the page reports an error of the doctor that the command does not have'
		log 'scenario: the step of the doctor is left out, since the simulated host has errors without a restore'
		rg_keys s
	fi
}

# rg_doctor_ran succeeds when the view of the findings counts them by severity and no check runs any more.
rg_doctor_ran() { rg_match 'error [0-9]+ .*warning [0-9]+' && ! rg_has 'Running the checks'; }

rg_restart_ordered() { docker exec "$host" grep -qx 'MODE=reboot' /run/systemd/shutdown/scheduled; }

# rg_restart orders the restart on the page of the last step and restarts the container in its place.
rg_restart() {
	rg_until 'the step of the restart' 60 rg_shows 18 'restart host'
	rg_keys Enter
	rg_yes 'the restart'
	rg_until 'the restart to be ordered' 60 rg_restart_ordered
	docker exec "$host" shutdown -c >/dev/null 2>&1 || fail 'cannot cancel the restart that was ordered'
	rg_secrets
	rg_ui tui_tmux kill-server >/dev/null 2>&1 || true

	docker restart -t 60 "$host" >/dev/null || fail 'cannot restart the second host'
	wait_for 'the second host to boot' 90 host_booted
	wait_docker_boot 'the engine of the second host after its restart'
	wait_for 'the services after the restart' 90 service_serving
	docker exec "$host" sh -ec 'cat /proc/sys/kernel/random/uuid >/run/e2e-boot-id; mount --bind /run/e2e-boot-id /proc/sys/kernel/random/boot_id' ||
		fail 'cannot give the second host another boot ID'
	# The container may have another address now.
	ra_point "$host"
	ra_listen
}

# rg_complete reads the restore in a new login after the restart, after which no login is offered to go on.
rg_complete() {
	rg_open e2e-old qhost
	rg_until 'the offer to go on after the restart' 60 rg_match "^> +$rg_offer"
	rg_keys Enter
	rg_until 'the complete restore' 60 rg_has 'The restore is complete.'
	rg_quit
	rg_is reboot '.state == "done"' 'the restart did not end the restore'
	[ -z "$(rg_view | jq -r '.next // empty')" ] || fail "a step is left after the restore: $(rg_view | jq -r .next)"
	docker exec "$host" test ! -e "$rg_marker" || fail 'the mark of the restore is still there'
	rg_open e2e-old qhost
	rg_until 'the overview' 60 rg_has 'Host service'
	if rg_has "$rg_offer"; then fail 'the overview still offers to go on'; fi
	rg_quit
}

# rg_works fails unless all of the first host works on the second one, which nobody touched since its restart.
rg_works() {
	st_since=$(docker exec "$host" date +%s)
	wait_for 'the own service to write after the restart' 30 st_newer $st_dir/heartbeat
	wait_for 'the own timer to run after the restart' 60 st_newer $st_dir/tick-timer
	st_is 'the owner of the own files' e2e-st-app:e2e-st-app stat -c %U:%G $st_dir/heartbeat
	[ "$(docker exec "$host" readlink /etc/localtime 2>/dev/null || true)" != /usr/share/zoneinfo/Europe/Berlin ] || fail 'the time zone that was left out came along'
	st_vault_open 'after the restart of the host'
	wait_for 'the stack to be healthy after the restart' 180 stack_healthy "$sm_stack"
	sm_data "$sm_source/$sm_stack"
	ra_reach yes
	docker exec "$host" sshd -T | grep -qx 'maxsessions 12' || fail 'SSH does not run with the setting of the first host'
	sh_on "$sh_station" wait_for 'the station to read the second host after the restart' 60 hosts_reachable
	br_status | jq -e '.enabled == true' >/dev/null || fail "the regular backup is off after the restart: $(br_status)"
	rg_doctor_known 'after the restart'
}

# rg_secrets fails when a secret of either host is on a captured screen, in the progress, in an output or in a journal.
rg_secrets() {
	rg_sudo_free
	{
		cat "$tui_log"
		docker exec "$host" cat "$rg_progress"
		rg_view
	} >>"$work/restore-host-output.log" || fail 'cannot read the screens and the progress'
	[ -s "$tui_log" ] || fail 'no screen was captured'
	ra_no_private_keys
	rg_sudo_asks
}

scenario_restore_guided() {
	rs_first=$host
	sh_station=$prefix-control-station
	cp_station=$sh_station
	ra_name=old-server.$domain
	: >"$work/restore-host-output.log"
	(umask 077 && : >"$work/restore-access-secrets")
	f2b_known >"$work/fail2ban-packages" # st_first_reset takes away what came after it
	sm_secret=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
	sm_row=row-$(date +%s)
	st_passphrase=e2e-$(od -An -N12 -tx1 /dev/urandom | tr -d ' \n')
	st_wrong_passphrase=e2e-$(od -An -N12 -tx1 /dev/urandom | tr -d ' \n')
	st_signing=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
	rg_login=e2e-$(od -An -N12 -tx1 /dev/urandom | tr -d ' \n')
	st_anchor=$(date -u -d '+12 hours' +%H:%M)
	rs_hashes="$st_passphrase $st_wrong_passphrase $st_signing $sm_secret $rg_login"
	case $host_os in rocky*) st_crontab=/var/spool/cron/e2e-st-app ;; *) st_crontab=/var/spool/cron/crontabs/e2e-st-app ;; esac
	trap 'rg_diagnose' EXIT

	step 'the first host gets accounts, an own service with a timer, a package and a stack with a database'
	rg_first_setup
	step 'the first host is put back as it was'
	st_first_reset
	ra_first_reset
	packages_reset_updates || fail 'cannot reset the package source'
	rs_backup_reset

	step 'a second host with an administrator, a firewall and a hardened SSH of its own takes the address of the first'
	rg_second_setup
	tui_log=$work/restore-guided-screens.log
	: >"$tui_log"

	step 'the first setup offers the restore, which connects the target with its key and takes the snapshot'
	rg_attach
	step 'a login without root goes on with the comparison, leaves the time zone out of the plan and says that the old server is off'
	rg_plan
	step 'the packages are left out, the settings of Docker and the accounts come back'
	rg_base
	step 'the login is killed while the data comes back, and a new one goes on at the same step'
	rg_cut
	rg_after_cut
	step 'the own service and its timer come back, the time zone does not'
	rg_services
	step 'a wrong passphrase of the vault changes nothing, the right one brings qhost back with its vault open'
	rg_qhost
	step 'the deploy service, its source and the stack with its database come back'
	rg_stacks
	step 'the ports and SSH come back, confirmed on their pages from a new login'
	rg_access
	step 'the control station reads the second host, and the regular backup is on'
	rg_finish
	step 'the restart is ordered as the last step, and no secret is on a screen, in the progress, an output or a journal'
	rg_restart
	step 'after the restart the restore is complete and no longer offered'
	rg_complete
	step 'the service, the vault, the stack, the ports, SSH and the station of the first host work on the second, and the administrator is as before'
	rg_works
	[ "$(rs_admin)" = "$rs_admin_before" ] || fail 'the restore changed the administrator of the first setup'
	rg_secrets

	step 'the second host and the station go'
	trap - EXIT
	docker rm -f -v "$host" "$sh_station" >/dev/null
	docker volume rm "$host-docker" "$host-containerd" >/dev/null
	host=$rs_first
	bt_sftp_key_drop
	rm -f "$work/restore-host-journals.log" "$work/restore-host-output.log" "$work/restore-access-secrets" "$work/restore-access-now" "$tui_log"
	log 'scenario: the first host came back on a second one through the interface alone, across an abort and a restart, and works there'
}
