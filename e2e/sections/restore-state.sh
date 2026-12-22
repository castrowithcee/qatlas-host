#!/bin/sh
# Section restore-state: the files, services, jobs, qhost with its vault, the deploy service and a stack of one
# server run on a second one from a snapshot of the regular backup, also after a restart. The first host has accounts
# whose numbers are taken on the second one, files of theirs with an ACL, a default ACL, a file capability and an
# owner that has no account, an own service with its program in /opt, a timer with its program in /usr/local, a file
# in /etc/cron.d and a crontab, a unit whose program no backup holds, a sudo rule, a kernel value, a time zone, a
# line in /etc/hosts, changed settings of the package fail2ban, a vault with a channel, a schedule and the stack of
# the section stack-move (PostgreSQL in a volume, a bound folder). It saves them to an SFTP target on the git
# platform and is put back as it was. The second host has an administrator and a channel of its own. There
# restore-accounts, restore-data, restore-services, restore-qhost, restore-deploy and restore-stacks run in this
# order. Each previews with the exit code 2, names its entries and applies nothing in a second run. A wrong
# passphrase of the vault changes nothing. No password hash, passphrase, signing value, recovery key or password of
# the database is in an output or a journal, the changes of the first host are not in 'host journal', the regular
# backup is off, the administrator is as before, and so is every file of the parts of /etc that belong to the old
# server (foreignLocks in internal/host/hostchange), but those of the accounts, which restore-accounts adds to. The
# checks that no later step needs are counted and fail the section at its end. Needs backups: restic and the regular
# backup of the first host. It uses the helpers of the sections backups (br_*, bt_*), restore-host (rs_*), stack-move
# (sm_*), fail2ban (f2b_*), old-release (ov_state, or_test_*) and epel. It runs on Debian and on the Rocky Linux
# hosts. A container cannot show the SELinux labels (selinux-vm.sh does that for the restore of a stack), and the
# image of Rocky Linux has no systemd-sysctl, so sysctl reads its files after the restart there. Docker mounts
# /etc/hosts and /etc/hostname into a host, so the section makes them files of the second one, as they are on a
# server, and a restart brings the mounts back: both are checked before it.
# Sourced by run.sh; defines only functions and constants.

st_dir=/srv/e2e-st
st_opt=/opt/e2e-st-app
st_tick=/usr/local/bin/e2e-st-tick
st_cap=/usr/local/bin/e2e-st-cap
st_gone=/usr/lib/e2e-st-gone
st_units=/etc/systemd/system
st_channel=e2e-st-old
st_own_channel=e2e-st-own
st_keep=/var/lib/qhost-e2e/restore-state
# What the vault and the channels of the host service are made of.
st_vault_parts='vault credentials notify-channels.json'
st_host_line='192.0.2.15 db.e2e-st.example.test'

# st_try runs the check $@ on its own and counts it when it fails, so that one run shows every one that does.
st_try() { ("$@") || st_wrong=$((st_wrong + 1)); }

# st_is fails unless the output of the command $3.. on $host is $2; $1 names it.
st_is() {
	st_what=$1 st_want=$2
	shift 2
	st_got=$(docker exec "$host" "$@" 2>&1) || true
	[ "$st_got" = "$st_want" ] || fail "$st_what is '$st_got', want '$st_want'"
}

# st_tty runs sudo qhost --output json $1 in a terminal of the administrator, types the secret $3 at the prompt $2 and,
# with $4, again at that one. It sets rs_rc, rs_json (standard output) and rs_err (the screen) and logs none of them.
st_tty() {
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'umask 077; sudo qhost --output json $1 >/tmp/e2e-st.out; echo st-exit=\$?; sleep 900'" ||
		fail "cannot start tmux for $1"
	tui_wait "$2" 180
	# The prompt shows before the echo is off.
	sleep 1
	tui_type "$3"
	tui_send Enter
	if [ -n "${4:-}" ]; then
		tui_wait "$4" 30
		sleep 1
		tui_type "$3"
		tui_send Enter
	fi
	tui_wait 'st-exit=' 300
	rs_err=$(tui_screen)
	rs_rc=$(printf '%s\n' "$rs_err" | sed -n 's/^.*st-exit=\([0-9]*\).*$/\1/p' | head -n 1)
	rs_json=$(docker exec "$host" cat /tmp/e2e-st.out)
	docker exec "$host" rm -f /tmp/e2e-st.out
	tui_tmux kill-server >/dev/null 2>&1 || true
}

# st_log_output adds the last output to the one rs_no_secrets searches.
st_log_output() { printf '%s\n%s\n' "$rs_json" "$rs_err" >>"$work/restore-host-output.log"; }

# st_only prints --skip for each entry of the last preview that is taken over and is not one of the section or a folder of
# /usr/local, which comes back as one entry.
st_only() {
	printf '%s' "$rs_json" | jq -rs '[.. | objects | select(.selected? == "yes" and (.id | test("e2e-st|e2e-move|^/usr/local/") | not)) | "--skip " + .id] | join(" ")'
}

# st_twice runs the step $@ once more, which must apply nothing.
st_twice() {
	rs_apply "$@"
	st_try rs_nothing_applied "$1"
}

# st_skipped logs what the last run of the step $1 left out, with why.
st_skipped() {
	log "scenario: $1 left out: $(printf '%s' "$rs_json" | jq -rs '[.. | objects | select(.status? == "skipped") | .id + ": " + .reason] | join(" | ")')"
}

# st_files writes the files, the units and the jobs of the first host.
st_files() {
	docker exec -i "$host" sh -s <<EOF || fail 'cannot make the files of the section'
set -eu
umask 022
mkdir -p $st_keep $st_dir/inbox $st_opt/bin $st_gone $st_units/e2e-st-app.service.d
cat >$st_opt/bin/serve <<'PROGRAM'
#!/bin/sh
while :; do
	date +%s >$st_dir/heartbeat
	sleep 1
done
PROGRAM
cat >$st_tick <<'PROGRAM'
#!/bin/sh
date +%s >"$st_dir/tick-\$1"
PROGRAM
cp $st_opt/bin/serve $st_gone/serve
chmod 755 $st_opt/bin/serve $st_tick $st_gone/serve
echo 'E2E_ST_ENV=here' >$st_opt/env
chown -R e2e-st-app:e2e-st-app $st_opt $st_dir
cp /bin/true $st_cap
setcap cap_net_bind_service=ep $st_cap
echo shared >$st_dir/shared.txt
chown e2e-st-app:e2e-st-app $st_dir/shared.txt
chmod 640 $st_dir/shared.txt
setfacl -m u:e2e-st-peer:r $st_dir/shared.txt
setfacl -m u:e2e-st-peer:rx $st_dir
setfacl -d -m u:e2e-st-peer:rwx $st_dir/inbox
echo container >$st_dir/container.txt
chown 54321:54322 $st_dir/container.txt
echo '# changed on the first host' >>/home/e2e-st-app/.bashrc
install -m 600 -o e2e-st-app -g e2e-st-app /dev/null /home/e2e-st-app/notes.txt
echo notes >/home/e2e-st-app/notes.txt

unit() { printf '[Unit]\nDescription=%s\n[Service]\n' "\$1"; }
{
	unit 'e2e own service'
	printf 'User=e2e-st-app\nEnvironmentFile=$st_opt/env\nExecStart=$st_opt/bin/serve\nRestart=on-failure\n[Install]\nWantedBy=multi-user.target\n'
} >$st_units/e2e-st-app.service
printf '[Service]\nEnvironment=E2E_ST_DROPIN=here\n' >$st_units/e2e-st-app.service.d/10-own.conf
{
	unit 'e2e own job'
	printf 'Type=oneshot\nUser=e2e-st-app\nExecStart=$st_tick timer\n'
} >$st_units/e2e-st-tick.service
printf '[Unit]\nDescription=e2e own timer\n[Timer]\nOnCalendar=*:*:0/10\nAccuracySec=1s\n[Install]\nWantedBy=timers.target\n' >$st_units/e2e-st-tick.timer
{
	unit 'e2e service without its program'
	printf 'ExecStart=$st_gone/serve\n[Install]\nWantedBy=multi-user.target\n'
} >$st_units/e2e-st-gone.service
printf '* * * * * e2e-st-app $st_tick cron\n' >/etc/cron.d/e2e-st-cron
printf '* * * * * $st_tick crontab\n' >$st_crontab
chmod 600 $st_crontab
printf 'e2e-st-app ALL=(ALL) NOPASSWD: /usr/bin/id\n' >/etc/sudoers.d/e2e-st-app
chmod 440 /etc/sudoers.d/e2e-st-app
printf 'net.ipv4.ip_default_ttl = 61\n' >/etc/sysctl.d/90-e2e-st.conf
printf '# of the old server\n' >/etc/modprobe.d/e2e-st.conf
[ ! -e /etc/fstab ] || cp -p /etc/fstab $st_keep/fstab
printf 'LABEL=e2e-st-old /mnt/e2e-st-old ext4 noauto 0 0\n' >>/etc/fstab
cp -a /etc/localtime $st_keep/localtime
ln -sfn /usr/share/zoneinfo/Europe/Berlin /etc/localtime
echo '$st_host_line' >>/etc/hosts
systemctl daemon-reload
systemctl enable --now e2e-st-app.service e2e-st-tick.timer e2e-st-gone.service
EOF
}

# st_fail2ban changes a file of the package fail2ban on the first host and adds one.
st_fail2ban() {
	bt_source || fail 'cannot refresh the local package source'
	f2b_by_hand >/dev/null || fail 'cannot install fail2ban'
	bt_source_reset || fail 'cannot reset the package source'
	docker exec "$host" sh -ec 'umask 022; sed -i "s/^loglevel = .*/loglevel = NOTICE/" /etc/fail2ban/fail2ban.conf && grep -qx "loglevel = NOTICE" /etc/fail2ban/fail2ban.conf
		printf "[DEFAULT]\nbackend = systemd\n" >/etc/fail2ban/jail.d/e2e-st.local' || fail 'cannot change the settings of fail2ban'
}

# st_vault gives the host service of the first host a vault, a channel whose signing value lies in it, and a schedule.
st_vault() {
	docker exec "$host" sh -ec "systemctl stop qhost; cd /var/lib/qhost; for p in $st_vault_parts; do [ ! -e \$p ] || cp -a \$p $st_keep/; done
		systemctl start qhost" || fail 'cannot keep the credentials of the host service'
	wait_for 'the host service' 60 host_serving
	ov_state none || fail "the first host has a vault: $(qd_stdout --output json vault status)"
	st_tty 'vault setup' 'New vault passphrase' "$st_passphrase" 'Repeat it'
	[ "$rs_rc" = 0 ] || fail "vault setup failed: $rs_err"
	st_recovery=$(printf '%s' "$rs_json" | jq -r .recovery_key)
	[ "${#st_recovery}" -gt 8 ] || fail 'vault setup shows no recovery key'
	ov_state open || fail "the vault is not open: $(qd_stdout --output json vault status)"
	out=$(qd_in "$hook_url
$st_signing
" notify add $st_channel --type webhook --events backup-failed) || fail "notify add $st_channel failed: $out"
	st_schedule=0
	if docker exec "$host" test -e /etc/qhost/schedule.json; then st_schedule=1; fi
	st_anchor_before=$(st_anchor_now)
	out=$(qd schedule set --anchor "$st_anchor") || fail "schedule set failed: $out"
	st_first_key=$(docker exec "$host" sha256sum "$ov_key" | cut -d ' ' -f 1)
	st_first_changes=$(as_admin 'sudo qhost --output json host journal 2>/dev/null' | jq -r '[.. | objects | select(has("action")) | .id] | unique | .[]')
	[ -n "$st_first_changes" ] || fail 'the journal of the first host is empty'
}

st_anchor_now() { qd_stdout --output json schedule show | jq -r '.[] | select(.place == "backup") | .start'; }

# st_first_reset puts the first host back as it was.
st_first_reset() {
	out=$(qd schedule set --anchor "$st_anchor_before") || fail "schedule set cannot put the anchor back: $out"
	if [ "$st_schedule" = 0 ]; then docker exec "$host" rm -f /etc/qhost/schedule.json; fi
	docker exec "$host" sh -ec "systemctl stop qhost; cd /var/lib/qhost; rm -rf $st_vault_parts
		for p in $st_vault_parts; do [ ! -e $st_keep/\$p ] || mv $st_keep/\$p .; done
		rm -rf ${ov_key%/*} $st_units/qhost.service.d/20-vault-machine-key.conf; rmdir $st_units/qhost.service.d 2>/dev/null || true
		systemctl daemon-reload; systemctl start qhost" || fail 'cannot take the vault away'
	wait_for 'the host service without the vault' 60 host_serving
	ov_state none || fail "the first host still has a vault: $(qd_stdout --output json vault status)"
	docker exec "$host" sh -c "systemctl disable --now e2e-st-app.service e2e-st-tick.timer e2e-st-gone.service >/dev/null 2>&1
		rm -rf $st_units/e2e-st-* $st_dir $st_opt $st_tick $st_cap $st_gone $st_crontab /etc/cron.d/e2e-st-cron /etc/sudoers.d/e2e-st-app /etc/sysctl.d/90-e2e-st.conf /etc/modprobe.d/e2e-st.conf
		systemctl daemon-reload; systemctl reset-failed; true"
	docker exec "$host" sh -ec "if [ -e $st_keep/fstab ]; then mv $st_keep/fstab /etc/fstab; else rm -f /etc/fstab; fi
		rm -f /etc/localtime; mv $st_keep/localtime /etc/localtime
		grep -vxF '$st_host_line' /etc/hosts >/tmp/hosts.e2e; cat /tmp/hosts.e2e >/etc/hosts; rm -f /tmp/hosts.e2e
		# A job of cron leaves the service manager of its account running for some seconds, and userdel refuses then.
		for u in e2e-st-app e2e-st-peer; do
			loginctl terminate-user \$u >/dev/null 2>&1 || true
			i=0; while pkill -KILL -u \$u && [ \$i -lt 20 ]; do i=\$((i + 1)); sleep 0.5; done
			userdel -r \$u >/dev/null 2>&1; ! getent group \$u >/dev/null || groupdel \$u
		done
		rm -r $st_keep" || fail 'cannot put the files of the first host back'
	for st_d in $br_fx_dirs; do docker exec "$host" rmdir "$st_d" 2>/dev/null || true; done
	f2b_purge || fail 'cannot purge the packages of the section'
	sm_remove_stack
}

# st_own_hosts makes /etc/hosts and /etc/hostname, which Docker mounts, files of $host until its next restart.
st_own_hosts() {
	docker exec "$host" sh -ec 'for f in /etc/hosts /etc/hostname; do cp $f /tmp/mounted; umount $f; cat /tmp/mounted >$f; chmod 644 $f; done; rm /tmp/mounted' ||
		fail 'cannot make /etc/hosts and /etc/hostname files of the second host'
}

# st_second_host starts the second host with an administrator and a channel of its own, accounts that hold the numbers of
# the old ones, cron, fail2ban as its package made it, and what the runs of its deploy service need of the environment.
st_second_host() {
	sm_second_host
	st_own_hosts
	rs_second_admin 4201
	rs_account e2e-st-holder 4202
	rs_attach
	bt_source || fail 'cannot refresh the local package source'
	f2b_by_hand >/dev/null || fail 'cannot install fail2ban on the second host'
	case $host_os in
	rocky*) st_cron=crond ;;
	*)
		st_cron=cron
		docker exec "$host" env DEBIAN_FRONTEND=noninteractive apt-get install -y -q --no-install-recommends cron >/dev/null || fail 'cannot install cron'
		;;
	esac
	bt_source_reset || fail 'cannot reset the package source'
	docker exec "$host" systemctl enable --now "$st_cron" >/dev/null 2>&1 || fail 'cannot start cron on the second host'
	out=$(qd_in "$hook_url
$hook_signing_value
" notify add $st_own_channel --type webhook --events backup-failed) || fail "notify add $st_own_channel failed: $out"

	load_backup_helper
	docker exec "$rs_first" cat $st_units/qhost-deploy.service.d/e2e.conf | docker exec -i "$host" sh -ec "umask 022; mkdir -p $st_units/qhost-deploy.service.d
		cat >$st_units/qhost-deploy.service.d/e2e.conf" || fail 'cannot name the image of the backup helper on the second host'
	docker exec "$host" docker network create "$sm_net" >/dev/null || fail 'cannot create the external network'
}

# st_locked prints a checksum or link of every file in the parts of /etc that belong to the old server, those of the
# accounts aside, with owner and mode.
st_locked() {
	st_list=$(sed -n '/^var foreignLocks/,/^}/p' "$root/internal/host/hostchange/backup_origin.go" | grep -oE '"/etc/[^"]+"' | tr -d '"' |
		grep -vxE '/etc/(passwd|group|shadow|gshadow|subuid|subgid)')
	[ "$(printf '%s\n' "$st_list" | wc -l)" -gt 15 ] || fail "the parts that never come back are not read from their list: $st_list"
	# The names go unquoted on purpose: one argument per part.
	docker exec "$host" sh -c 'for p in "$@"; do [ ! -e "$p" ] || find "$p" \( -type f -o -type l -o -type d \) -printf "%p %l %U %G %m\n" -type f -exec sha256sum {} +; done | LC_ALL=C sort' sh $st_list /etc/apt
}

# st_newer succeeds when the time in the file $1 on the second host is not before $st_since.
st_newer() { [ "$(docker exec "$host" cat "$1" 2>/dev/null || echo 0)" -ge "$st_since" ]; }

# st_jobs waits until the own service, the timer, the cron file and the crontab have worked after now.
st_jobs() {
	st_since=$(docker exec "$host" date +%s)
	st_try wait_for "the own service to write $1" 30 st_newer $st_dir/heartbeat
	st_try wait_for "the own timer to run $1" 60 st_newer $st_dir/tick-timer
	st_try wait_for "the file in /etc/cron.d to run $1" 150 st_newer $st_dir/tick-cron
	st_try wait_for "the crontab to run $1" 90 st_newer $st_dir/tick-crontab
}

st_accounts() {
	rs_preview restore-accounts "$rs_target" "$rs_snap"
	rs_apply restore-accounts "$rs_target" "$rs_snap"
	rs_entry user:e2e-st-app '.status == "applied"'
	rs_entry user:e2e-st-peer '.status == "applied"'
	st_skipped restore-accounts
	st_twice restore-accounts "$rs_target" "$rs_snap"
	st_app=$(docker exec "$host" id -u e2e-st-app)
	st_peer=$(docker exec "$host" id -u e2e-st-peer)
	[ "$st_app" != 4201 ] && [ "$st_peer" != 4202 ] || fail "an account has the number of another one: $st_app $st_peer"
}

st_data() {
	rs_preview restore-data "$rs_target" "$rs_snap"
	st_try rs_entry $st_dir '.state == "new" and .selected == "yes"'
	st_try rs_entry "$sm_source" '.state == "new" and .selected == "yes" and (.reason | contains("holds stacks"))'
	st_try rs_entry "/home/$admin" '.state == "unusable"'
	docker exec "$host" test ! -e $st_dir || fail 'the preview brought files'
	st_skip=$(st_only)
	rs_apply restore-data "$rs_target" "$rs_snap" $st_skip
	st_skipped restore-data
	for st_p in $st_dir $st_opt ${st_tick%/*} "$sm_source" /home/e2e-st-app; do st_try rs_entry "$st_p" '.status == "applied"'; done
	st_twice restore-data "$rs_target" "$rs_snap" $st_skip

	st_try st_is 'the owner of the folder' "$st_app:$st_app:755" stat -c %u:%g:%a $st_dir
	st_try st_is 'the owner of the program' e2e-st-app:e2e-st-app:755 stat -c %U:%G:%a $st_opt/bin/serve
	st_try st_is 'the owner of the shared file' "$st_app:$st_app:640" stat -c %u:%g:%a $st_dir/shared.txt
	st_try st_is 'the ACL of the shared file' "user:$st_peer:r--" sh -c "getfacl -npc $st_dir/shared.txt | grep '^user:[0-9]'"
	st_try st_is 'the default ACL of the folder' "default:user:$st_peer:rwx" sh -c "getfacl -npc $st_dir/inbox | grep '^default:user:[0-9]'"
	st_try st_is 'the owner without an account' 54321:54322 stat -c %u:%g $st_dir/container.txt
	st_try st_is 'the capability' yes sh -c "getcap $st_cap | grep -q cap_net_bind_service && echo yes"
	st_try st_is 'the file of the home' e2e-st-app:600:notes sh -c 'echo "$(stat -c %U:%a /home/e2e-st-app/notes.txt):$(cat /home/e2e-st-app/notes.txt)"'
	st_try st_is 'the last line of .bashrc' '# changed on the first host' tail -n 1 /home/e2e-st-app/.bashrc
	docker exec -u e2e-st-peer "$host" cat $st_dir/shared.txt >/dev/null || fail 'the account of the ACL cannot read the file'
}

st_services() {
	st_add="--add /etc/sudoers.d/e2e-st-app --add /etc/fail2ban --add /etc/hostname"
	rs_preview restore-services "$rs_target" "$rs_snap"
	for st_p in $st_units/e2e-st-app.service $st_units/e2e-st-tick.timer $st_units/e2e-st-gone.service /etc/cron.d/e2e-st-cron $st_crontab /etc/sysctl.d/90-e2e-st.conf /etc/localtime /etc/hosts; do
		st_try rs_entry "$st_p" '.state == "new" and .selected == "yes"'
	done
	for st_p in /etc/sudoers.d/e2e-st-app /etc/fail2ban /etc/hostname; do st_try rs_entry "$st_p" '.state == "new" and .selected == "no"'; done
	st_try rs_entry never-taken-over '.reason | contains("/etc/fstab") and contains("/etc/modprobe.d")'
	docker exec "$host" test ! -e $st_units/e2e-st-app.service || fail 'the preview wrote a unit'

	rs_apply restore-services "$rs_target" "$rs_snap" $st_add
	st_skipped restore-services
	for st_p in $st_units/e2e-st-app.service $st_units/e2e-st-tick.service $st_units/e2e-st-tick.timer $st_units/e2e-st-gone.service /etc/cron.d/e2e-st-cron $st_crontab \
		/etc/sysctl.d/90-e2e-st.conf /etc/localtime /etc/hosts /etc/sudoers.d/e2e-st-app /etc/fail2ban /etc/hostname; do
		st_try rs_entry "$st_p" '.status == "applied"'
	done
	st_try rs_entry $st_units/e2e-st-gone.service '.reason | contains("'$st_gone/serve' is not here")'
	st_twice restore-services "$rs_target" "$rs_snap" $st_add

	st_try st_is 'the own service' active systemctl is-active e2e-st-app.service
	st_try st_is 'the own timer' active systemctl is-active e2e-st-tick.timer
	st_try st_is 'the start of the own service at boot' enabled systemctl is-enabled e2e-st-app.service
	st_try st_is 'the unit without its program' disabled systemctl is-enabled e2e-st-gone.service
	st_try st_is 'the drop-in of the own service' yes sh -c 'systemctl show -p Environment e2e-st-app.service | grep -q E2E_ST_DROPIN=here && echo yes'
	st_try st_is 'sudo of the account' 0 su -s /bin/sh -c 'sudo -n /usr/bin/id -u' e2e-st-app
	st_try st_is 'the sudo rules' yes sh -c 'visudo -c >/dev/null 2>&1 && echo yes'
	st_try st_is 'the time zone' /usr/share/zoneinfo/Europe/Berlin readlink /etc/localtime
	st_try st_is 'the own line in /etc/hosts' 1 sh -c "grep -c '192.0.2.15.*db.e2e-st.example.test' /etc/hosts"
	st_try st_is 'the line of the old server in /etc/hosts' 0 sh -c "grep -c '[[:space:]]$hostname_\$' /etc/hosts"
	st_try st_is 'the host name' "$hostname_ $hostname_" sh -c 'echo "$(uname -n) $(cat /etc/hostname)"'
	docker exec "$host" systemctl restart fail2ban || fail "fail2ban does not start with the old settings: $(docker exec "$host" journalctl -u fail2ban -n 20 --no-pager 2>&1)"
	st_try wait_for 'fail2ban to answer' 30 docker exec "$host" fail2ban-client ping
	st_try st_is 'the log level of fail2ban' yes sh -c 'fail2ban-client get loglevel | grep -q NOTICE && echo yes'
	st_try st_is 'the owner of the crontab' e2e-st-app:600 stat -c %U:%a $st_crontab
	st_jobs 'after the restore'
}

# st_qhost_sum prints what a wrong passphrase must leave: channels, credentials, vault, configuration and the process.
st_qhost_sum() {
	docker exec "$host" sh -c 'find /var/lib/qhost/notify-channels.json /var/lib/qhost/credentials /var/lib/qhost/vault /var/lib/qhost-host/vault /etc/qhost /etc/qhost-deploy -type f -exec sha256sum {} + 2>/dev/null | sort
		ls -d /var/lib/qhost-host/replaced/*/var/lib/qhost /var/lib/qhost-host/qhost-next 2>/dev/null; systemctl show -p MainPID --value qhost'
}

# st_send fails unless the channel of the first host sends, which takes its signing value out of the vault; $1 says when.
st_send() {
	st_tests=$(or_test_count)
	out=$(qd notify test $st_channel) || fail "the channel $st_channel cannot send $1: $out"
	wait_for "the test message $1" 30 or_test_more "$st_tests"
}

st_qhost() {
	rs_preview restore-qhost "$rs_target" "$rs_snap"
	for st_p in /var/lib/qhost /var/lib/qhost/vault /etc/qhost/schedule.json /var/lib/qhost-host/journal; do st_try rs_entry "$st_p" '.state == "new" and .selected == "yes"'; done

	st_before=$(st_qhost_sum)
	st_tty "backup restore-qhost $rs_target $rs_snap --confirm" 'Passphrase of the vault of the old server' "$st_wrong_passphrase"
	st_log_output
	[ "$rs_rc" != 0 ] || fail "restore-qhost took a wrong passphrase: $rs_json"
	log "scenario: restore-qhost with a wrong passphrase: $(printf '%s\n' "$rs_err" | grep -v '^$' | tail -n 6)"
	[ "$(st_qhost_sum)" = "$st_before" ] || fail "a wrong passphrase changed something: before $st_before, now $(st_qhost_sum)"

	st_tty "backup restore-qhost $rs_target $rs_snap --confirm" 'Passphrase of the vault of the old server' "$st_passphrase"
	st_log_output
	[ "$rs_rc" = 0 ] || fail "restore-qhost failed with the code $rs_rc: $rs_json $rs_err"
	st_skipped restore-qhost
	for st_p in /var/lib/qhost /var/lib/qhost/vault /etc/qhost/schedule.json /var/lib/qhost-host/journal; do st_try rs_entry "$st_p" '.status == "applied"'; done
	st_twice restore-qhost "$rs_target" "$rs_snap"

	host_serving || fail "the host service does not answer after restore-qhost: $(docker exec "$host" systemctl status --no-pager qhost 2>&1)"
	st_try st_vault_open 'after the restore'
	docker exec "$host" systemctl restart qhost || fail 'cannot restart the host service'
	wait_for 'the host service after its restart' 60 host_serving
	st_try st_vault_open 'after a restart of the service'
	st_try st_is 'the state folder' qhost:qhost:700 stat -c %U:%G:%a /var/lib/qhost
	st_try st_is 'the channel of the second host that was replaced' yes sh -c "grep -q $st_own_channel /var/lib/qhost-host/replaced/*/var/lib/qhost/notify-channels.json && echo yes"
	[ "$(docker exec "$host" sha256sum "$ov_key" | cut -d ' ' -f 1)" != "$st_first_key" ] || fail 'the second host has the machine key of the first'
	[ "$(st_anchor_now)" = "$st_anchor" ] || fail "the schedule starts at $(st_anchor_now), want $st_anchor"
	st_journal
}

# st_vault_open fails unless the vault is open without a person and the old channel sends with its value; $1 says when.
st_vault_open() {
	wait_for "the vault to be open $1" 30 ov_state open
	qd_stdout notify list | grep -q "^$st_channel " || fail "the channel $st_channel is missing $1: $(qd_stdout notify list)"
	if qd_stdout notify list | grep -q "^$st_own_channel "; then fail "the channel $st_own_channel is still there $1"; fi
	st_send "$1"
}

# st_journal fails when a change of the first host is in the journal of the second one or the archive of it is missing.
st_journal() {
	st_changes=$(as_admin 'sudo qhost --output json host journal 2>/dev/null')
	printf '%s' "$st_changes" | jq -e '[.. | objects | select(.action? == "backup.restore-qhost" and .result? == "applied")] | length > 0' >/dev/null || fail 'the journal does not hold the restore of qhost'
	for st_id in $st_first_changes; do
		if printf '%s' "$st_changes" | grep -qF "\"$st_id\""; then fail "the journal shows the change $st_id of the first host"; fi
	done
	st_try st_is 'the archive of the old journal' yes sh -c '[ "$(find /var/lib/qhost-host/old-journal -name "*.json" | wc -l)" -gt 0 ] && [ -z "$(find /var/lib/qhost-host/old-journal ! -user root -o -perm /077)" ] && echo yes'
}

st_stack() {
	st_source="source:system:$sm_source"
	rs_preview restore-deploy "$rs_target" "$rs_snap"
	rs_entry engine:system '.state == "new" and .selected == "yes"'
	rs_entry "$st_source" '.state == "new" and .selected == "yes"'
	docker exec "$host" test ! -e /usr/local/lib/systemd/system/qhost-deploy.service || fail 'the preview set the deploy service up'
	rs_apply restore-deploy "$rs_target" "$rs_snap"
	st_skipped restore-deploy
	rs_entry engine:system '.status == "applied"'
	rs_entry "$st_source" '.status == "applied"'
	[ -z "$(docker exec "$host" docker ps -aq --filter "label=com.docker.compose.project=$sm_stack")" ] || fail 'binding the source started the stack'
	st_twice restore-deploy "$rs_target" "$rs_snap"

	rs_preview restore-stacks "$rs_target" "$rs_snap"
	rs_entry "stack:system/$sm_stack" '.state == "new" and .selected == "yes"'
	rs_apply restore-stacks "$rs_target" "$rs_snap"
	rs_entry "stack:system/$sm_stack" '.status == "applied"'
	wait_for 'the database of the second host to answer' 60 sm_sql 'select 1'
	sm_data "$sm_source/$sm_stack"
	st_containers=$(docker exec "$host" docker ps -q --filter "label=com.docker.compose.project=$sm_stack" | sort)
	st_twice restore-stacks "$rs_target" "$rs_snap"
	[ "$(docker exec "$host" docker ps -q --filter "label=com.docker.compose.project=$sm_stack" | sort)" = "$st_containers" ] || fail 'the second run of restore-stacks changed the containers'
}

# st_backup_off fails unless the regular backup of the second host is off; $1 says when.
st_backup_off() {
	br_status | jq -e '.enabled != true' >/dev/null || fail "the regular backup is not off $1: $(br_status)"
	if docker exec "$host" systemctl is-enabled --quiet qhost-backup.timer 2>/dev/null; then fail "the timer of the regular backup is enabled $1"; fi
}

# st_restart restarts the second host, whose /run is a tmpfs, and requires that everything runs again without a person.
st_restart() {
	docker restart -t 60 "$host" >/dev/null || fail 'cannot restart the second host'
	wait_for 'the second host to boot' 90 host_booted
	wait_docker_boot 'the engine of the second host after its restart'
	wait_for 'the services after the restart' 90 service_serving
	case $host_os in rocky*) docker exec "$host" sysctl --system >/dev/null 2>&1 || true ;; esac
	st_try st_is 'the kernel value' 61 cat /proc/sys/net/ipv4/ip_default_ttl
	st_try st_is 'the own service after the restart' active systemctl is-active e2e-st-app.service
	st_try st_vault_open 'after the restart of the host'
	st_try wait_for 'the stack to be healthy after the restart' 180 stack_healthy "$sm_stack"
	st_try sm_data "$sm_source/$sm_stack"
	st_try st_backup_off 'after the restart'
	st_jobs 'after the restart'
}

# st_diagnose logs what shows why the second host did not behave.
st_diagnose() {
	log 'scenario: the restore of the state did not behave as expected; its diagnosis follows'
	log "scenario: failed units: $(docker exec "$host" systemctl list-units --failed --no-legend --no-pager 2>&1)"
	for st_u in qhost qhost-deploy e2e-st-app e2e-st-tick "${st_cron:-cron}" fail2ban; do
		log "scenario: journal of $st_u: $(docker exec "$host" journalctl -u "$st_u" -n 25 --no-pager -o short 2>&1)"
	done
	log "scenario: own files: $(docker exec "$host" sh -c "ls -lan $st_dir $st_crontab /etc/cron.d; date +%s; head $st_dir/tick-* $st_dir/heartbeat" 2>&1)"
	log "scenario: containers: $(docker exec "$host" docker ps -a --format '{{.Names}} {{.Image}} {{.Status}}' 2>&1)"
}

scenario_restore_state() {
	rs_first=$host
	st_wrong=0
	: >"$work/restore-host-output.log"
	f2b_known >"$work/fail2ban-packages"
	sm_secret=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
	sm_row=row-$(date +%s)
	st_passphrase=e2e-$(od -An -N12 -tx1 /dev/urandom | tr -d ' \n')
	st_wrong_passphrase=e2e-$(od -An -N12 -tx1 /dev/urandom | tr -d ' \n')
	st_signing=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
	st_anchor=$(date -u -d '+12 hours' +%H:%M)
	case $host_os in rocky*) st_crontab=/var/spool/cron/e2e-st-app ;; *) st_crontab=/var/spool/cron/crontabs/e2e-st-app ;; esac

	step 'the first host gets accounts, files, services, jobs, changed settings of a package and a stack with a database'
	br_fx_dirs=
	for st_p in "${st_crontab%/*}" /etc/cron.d /etc/sysctl.d /etc/modprobe.d /etc/sudoers.d; do br_fx_mkdir "$st_p"; done
	rs_account e2e-st-app 4201
	rs_account e2e-st-peer 4202
	rs_password e2e-st-app
	rs_password e2e-st-peer
	st_fail2ban
	sm_make_stack
	st_files
	step 'the host service of the first host gets a vault with a channel and a schedule, and all of it is saved to an SFTP target'
	st_vault
	rs_hashes="$st_passphrase $st_wrong_passphrase $st_recovery $st_signing $sm_secret $(rs_hash e2e-st-app) $(rs_hash e2e-st-peer)"
	rs_backup

	step 'the first host is put back as it was'
	st_first_reset
	rs_backup_reset

	step 'a second host with an administrator and a channel of its own attaches the target'
	st_second_host
	trap 'st_diagnose' EXIT
	rs_hashes="$rs_hashes $(rs_hash "$admin")"
	rs_admin_before=$(rs_admin)
	st_locked >"$work/restore-state-locked"

	step 'restore-accounts gives the accounts new numbers'
	st_accounts
	step 'restore-data brings the files with the owners, ACLs and capabilities they have here'
	st_data
	step 'restore-services brings the service, the timer, the jobs and the settings, which work, and names the unit without its program'
	st_services
	step 'restore-qhost refuses a wrong passphrase without a change, then brings the channel, the open vault and the schedule'
	st_qhost
	step 'restore-deploy binds the source with the stack stopped, restore-stacks brings its data back and starts it'
	st_stack

	step 'the administrator and the parts of the old server are as before, the regular backup is off, no secret is in an output or journal'
	[ "$(rs_admin)" = "$rs_admin_before" ] || fail 'the restore changed the administrator of the first setup'
	st_locked >"$work/restore-state-locked-after"
	cmp -s "$work/restore-state-locked" "$work/restore-state-locked-after" ||
		fail "a part of the old server changed: $(diff "$work/restore-state-locked" "$work/restore-state-locked-after")"
	st_try st_backup_off 'after the restore'
	rs_hashes="$rs_hashes $(docker exec "$host" cat "$ov_key" | tail -n 1)"
	st_try rs_no_secrets
	st_try bt_secret_absent "$st_passphrase" 'the passphrase of the vault'
	st_try bt_secret_absent "$st_signing" 'the signing value of the channel'

	step 'after a restart of the second host the services, the jobs, the vault and the stack run again'
	st_restart
	st_try rs_no_secrets

	[ "$st_wrong" = 0 ] || fail "$st_wrong checks failed, each is named above"
	step 'the second host goes'
	trap - EXIT
	docker rm -f -v "$host" >/dev/null
	docker volume rm "$host-docker" "$host-containerd" >/dev/null
	host=$rs_first
	bt_sftp_key_drop
	rm -f "$work/restore-host-journals.log" "$work/restore-host-output.log" "$work/restore-state-locked" "$work/restore-state-locked-after"
	log 'scenario: the files, services, jobs, qhost with its vault and the stack of the first host run on a second one, also after a restart'
}
