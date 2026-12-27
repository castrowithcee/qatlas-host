#!/bin/sh
# Section host-tui: the terminal interface, started without sudo, creates a group and a user with an initial password
# in it through the real sudo, and qhost host users shows the user with the group. An administrator without sudo
# proposes a user with a group and an SSH key with qhost proposal; the interface approves it, asks for the initial
# password and creates the user, the journal shows the change, the undo removes the user, and a process of
# a user outside the group qhost is not shown the proposal. The file browser shows a file the administrator may read directly and a
# file only root may read after the password prompt of the real sudo. A script as the editor changes a file of /etc,
# Changes undoes it, and a file is created, renamed and removed in the browser. A user with a running process is deleted
# from the interface without sudo through the chain lock, end the processes, delete, which the journal holds as
# three changes. Host > Services stops, starts and switches off and on at boot a test service of systemd through
# sudo qhost host apply, shows its view with the log, refuses a service of qhost, and Changes undoes the last switch;
# qhost host services lists the service. The access list of a folder gives a test user read through a form, Changes
# undoes it, and getfacl and the access of the user show both. Host > Updates installs the security update of a
# dummy package and then the rest from the local package source through sudo qhost host apply, and the action log
# names the administrator. Host > Updates also sets up the automatic updates of the system through sudo qhost host
# apply: systemd then reports the days and the time of the place Updates of the host, and Changes undoes the setup,
# which restores the files and the timers as they were. A restart marker of the host shows on the Overview and on
# Host > Updates, and the question of B is cancelled. A test service of systemd that fails is reported to a channel
# of the host at once and named on the Overview, and its recovery is reported too. A transient unit that ends with
# exit 1 shows on Monitoring > Logs, read through sudo qhost logs, grouped with the explanation of a failed service,
# and enter on it shows only its entries. Monitoring > Usage draws the load and opens by a click on the usage line.
# The recipe tailscale installs a stand-in
# for the client from the local package source and the main point Network shows it unsigned and signed in, and no more after
# the removal. The tab Addresses of Network shows a domain whose DNS record in the test network points to this host and
# one whose record points to another host, from the list entered by hand, and the public address as not asked. The
# recipe netbird runs a stand-in client from the test registry as a stack and the same area shows it
# unconnected, with the key kept in secrets.env, and connected. The main point Software installs and removes the test
# recipe through its form and the question of the interface, and the list shows the state each time.
# sudo qhost host apply ssh.harden
# with a deadline leaves the SSH server with keys only, a key still logs in, and the root helper takes the hardening back
# at the deadline when nobody confirms. With ufw turned on, ssh.port moves SSH to the port host ssh suggests: without a
# confirmation the root helper takes it back at the deadline, a confirmation from a new login on the new port keeps it,
# ssh.port-finish there leaves only the new port, and firewall.close closes port 22 in ufw.
# The assessment of Security > Assessment lists SSH with a password as critical after the question with the exact sudo command,
# ssh.harden removes the finding, security.accept moves it to the accepted ones with its reason, and the undos bring it back.
# On the Rocky Linux hosts Host > Updates first names the package source whose list was never loaded; the stand-in for
# Tailscale and the move of the SSH port are left out there.
# Needs install: the host service and the group qhost of the installation. No other section needs this one.
# Sourced by run.sh; defines only functions and constants.

# tui_browse_mark marks the entry $1 of the folder the file browser shows: / filters by the name, enter keeps the
# filter, and the marked row must then be the entry. A filter the browser kept across a reload is cleared first, since
# / would add to it.
tui_browse_mark() {
	if tui_screen | grep -q '^/ '; then
		tui_send Escape
		i=0
		while tui_screen | grep -q '^/ '; do
			i=$((i + 1))
			[ "$i" -lt 40 ] || fail "esc does not clear the filter of the file browser: $(tui_screen)"
			sleep 0.25
		done
	fi
	tui_send /
	tui_type "$1"
	tui_send Enter
	i=0
	until tui_screen | grep -qE "^> $1(/| |\$)"; do
		i=$((i + 1))
		[ "$i" -lt 40 ] || fail "the file browser does not mark $1: $(tui_screen)"
		sleep 0.25
	done
}

# tui_browse_to opens the path $1, given without the leading /, from the folder the file browser shows, part by part.
tui_browse_to() {
	for tui_browse_part in $(printf '%s' "$1" | tr '/' ' '); do
		tui_browse_mark "$tui_browse_part"
		tui_send Enter
		sleep 0.3
	done
}

# tui_system_user_create_count prints how many changes user.create of the administrator the action log holds.
tui_system_user_create_count() {
	host_audit_rows | grep -o "\"client_uid\":$admin_uid,\"action\":\"host.change\",\"result\":\"success\"[^}]*\"change\":\"user\.create[0-9]" | wc -l
}

# scenario_tui_system proves the Host area of the interface started without sudo. On Groups the administrator
# creates a group; on Users a user with an initial password in that group. Each change hands the terminal to the
# real sudo: the group through sudo qhost host apply, the user first through sudo -v and then sudo -n with the
# initial password on standard input. qhost host users then shows the user with the group, the password is set and
# must be changed at the first login, and the password shows on no captured screen, in no state of qhost and in no
# system log.
scenario_tui_system() {
	tui_log=$work/tui-system-screens.log
	: >"$tui_log"
	ts_user=e2e-tuiuser
	ts_group=e2e-tuigroup
	ts_start=E2e-tui-Start-4417
	# sudo -v asks for the password of the administrator although the rule of $admin needs none, because the
	# account is also in the group sudo; the scenario answers it as a person would.
	ts_login=E2e-admin-Login-2093
	printf '%s:%s\n' "$admin" "$ts_login" | docker exec -i "$host" chpasswd || fail "cannot give $admin a password"
	admin_uid=$(docker exec "$host" id -u "$admin")
	docker exec "$host" sh -c "id $ts_user >/dev/null 2>&1 && userdel -r $ts_user; getent group $ts_group >/dev/null && groupdel $ts_group; rm -rf /home/$ts_user; true"
	creates_before=$(tui_system_user_create_count)

	step 'the interface without sudo creates a group on Host > Groups through sudo qhost host apply'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area host/groups
	tui_wait 'MEMBERS' 10
	tui_send n
	tui_wait 'The system gives the group a regular group number.' 10
	tui_type "$ts_group"
	tui_send C-s
	tui_wait "Create the group $ts_group." 10
	tui_has 'groupadd' || fail "the question does not show the command: $(tui_screen)"
	tui_send y
	tui_wait "Done: Create the group $ts_group." 60
	tui_send Enter

	step 'a right click on the group opens its context menu, esc closes it, and a resting pointer shows a tooltip'
	tui_wait "$ts_group" 10
	tui_pointer 2 "$ts_group"
	i=0
	until tui_screen | grep -q '│.* delete .*│'; do
		i=$((i + 1))
		[ "$i" -lt 40 ] || fail "the right click opened no context menu: $(tui_screen)"
		sleep 0.25
	done
	tui_send Escape
	i=0
	while tui_screen | grep -q '│.* delete .*│'; do
		i=$((i + 1))
		[ "$i" -lt 40 ] || fail "esc did not close the context menu: $(tui_screen)"
		sleep 0.25
	done
	tui_pointer 35 'help'
	tui_wait 'Opens the help with topics' 10
	tui_pointer 35 "$ts_group"
	docker exec "$host" getent group "$ts_group" >/dev/null || fail "the group $ts_group does not exist after the interface created it"

	step 'the interface without sudo creates a user with an initial password in that group, through sudo -v and sudo -n'
	tui_page Users
	tui_wait 'DOCKER' 10
	tui_send n
	tui_wait 'The user must change the initial password at the first login.' 10
	tui_type "$ts_user"
	tui_send Down
	tui_type "$ts_start"
	tui_send Down
	tui_type "$ts_start"
	tui_wait "$ts_group" 10
	tui_click "$ts_group"
	sleep 0.3
	tui_send C-s
	tui_wait "Create the user $ts_user" 10
	tui_has "$ts_group" || fail "the commands of the question do not put the user in $ts_group: $(tui_screen)"
	tui_send y
	tui_wait "[sudo] password for $admin" 30
	tui_type "$ts_login"
	tui_send Enter
	tui_wait 'Done: Create the user' 60
	tui_send Enter
	i=0
	until tui_screen | grep "$ts_user" | grep -q "$ts_group"; do
		i=$((i + 1))
		[ "$i" -lt 40 ] || fail "the users list does not show $ts_user with $ts_group: $(tui_screen)"
		sleep 0.25
	done
	tui_send Escape
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true

	step 'qhost host users shows the user with the group; the initial password is set and must be changed'
	out=$(as_admin 'qhost host users 2>&1') || fail "qhost host users failed: $out"
	printf '%s\n' "$out" | grep -F -- "$ts_user" | grep -qF -- "$ts_group" || fail "qhost host users does not show $ts_user with $ts_group: $out"
	out=$(as_admin 'qhost --output json host users 2>&1') || fail "qhost --output json host users failed: $out"
	printf '%s' "$out" | jq -e --arg u "$ts_user" --arg g "$ts_group" '[.. | objects | select(.name? == $u)][0].groups | index($g) != null' >/dev/null ||
		fail "the JSON of qhost host users does not show $ts_user with $ts_group: $out"
	printf '%s' "$ts_start" | docker exec -i "$host" perl -e 'my $p = <STDIN>; open(my $f, "<", "/etc/shadow") or exit 2;
		while (<$f>) { my @r = split /:/; exit(crypt($p, $r[1]) eq $r[1] && $r[2] eq "0" ? 0 : 1) if $r[0] eq $ARGV[0] } exit 3' "$ts_user" ||
		fail "the initial password of $ts_user did not arrive over standard input, or it need not be changed at the first login"
	[ "$(tui_system_user_create_count)" -eq $((creates_before + 1)) ] ||
		fail "the action log does not hold one more user.create of uid $admin_uid behind sudo: $(host_audit_rows)"

	step 'the initial password shows on no captured screen, in no state of qhost and in no system log'
	[ "$(wc -l <"$tui_log")" -gt 40 ] || fail 'too few screens were captured to check'
	if grep -qF -- "$ts_start" "$tui_log"; then fail 'the initial password shows on a captured screen'; fi
	if grep -qF -- "$ts_login" "$tui_log"; then fail 'the password typed for sudo shows on a captured screen'; fi
	docker exec "$host" usermod -p '!' "$admin" || fail "cannot lock the password of $admin again"
	if docker exec "$host" grep -rqF -- "$ts_start" /var/lib/qhost-host /var/lib/qhost; then fail 'the initial password reached the state of qhost'; fi
	if docker exec "$host" sh -c 'journalctl --no-pager -q 2>/dev/null' | grep -qF -- "$ts_start"; then fail 'the initial password reached the system log'; fi

	docker exec "$host" sh -c "userdel -r $ts_user; groupdel $ts_group; rm -rf /home/$ts_user; true"
	log "scenario: the interface without sudo created $ts_group and $ts_user in it through sudo; qhost host users shows both"
}

# scenario_tui_changes proves Host > Folders, Changes and Log of the interface started without sudo. The
# administrator takes the permissions of everyone else from a test folder through sudo qhost host apply; Changes reads
# the journal through sudo qhost host journal on R and lists the change; its undo through sudo qhost host undo brings
# back owner, group and mode, as stat shows; Log shows the change of the host under an intact chain of hashes. The
# rule of $admin lets sudo run a command without the password, so none is asked here.
scenario_tui_changes() {
	tui_log=$work/tui-changes-screens.log
	: >"$tui_log"
	tc_dir=/home/$admin/e2e-tui-folder
	as_admin "rm -rf '$tc_dir' && mkdir '$tc_dir' && chmod 0755 '$tc_dir' && touch '$tc_dir/note.txt'" || fail 'cannot make the test folder'
	tc_before=$(as_admin "stat -c %U:%G:%a '$tc_dir'")
	[ "${tc_before##*:}" = 755 ] || fail "the test folder starts as $tc_before, want the mode 755"

	step 'the interface without sudo takes the permissions of everyone else from a folder on Host > Folders'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area host/folders
	tui_wait 'etc/' 10
	tui_browse_to "home/$admin"
	tui_browse_mark "${tc_dir##*/}"
	tui_send i
	tui_wait "Owner $admin may: read and write" 10
	tui_has 'Everyone else may: read' || fail "the folder does not show that everyone else may read: $(tui_screen)"
	tui_send e
	tui_wait 'Everyone else may' 10
	tui_send Down Down Down Down
	sleep 0.2
	tui_prev_choice
	sleep 0.2
	tui_send C-s
	tui_wait 'everyone else nothing.' 10
	tui_has 'chmod' || fail "the question does not show the command: $(tui_screen)"
	tui_send y
	tui_wait "Done: Change $tc_dir" 60
	tui_send Enter
	[ "$(as_admin "stat -c %a '$tc_dir'")" = 750 ] || fail "the folder has the mode $(as_admin "stat -c %a '$tc_dir'") after the change, want 750"

	step 'Host > Changes reads the journal through sudo on R and lists the change of the folder'
	tui_page Changes
	tui_wait 'only root can read' 10
	tui_send R
	tui_wait "Change $tc_dir" 60
	i=0
	until tui_screen | grep "^> " | grep -q "Change $tc_dir"; do
		i=$((i + 1))
		[ "$i" -lt 20 ] || fail "the newest change is not the change of $tc_dir under the cursor: $(tui_screen)"
		sleep 0.25
	done
	tui_screen | grep "^> " | grep -q possible || fail "the change of $tc_dir offers no undo: $(tui_screen)"
	tui_has 'Undo: Restore the previous owner, group and permissions' || fail "the undo of the change is not shown: $(tui_screen)"

	step 'the undo through sudo qhost host undo restores owner, group and mode of the folder'
	tui_send Enter
	tui_wait 'Undo the change: Change' 10
	# The dialog wraps its text, so the sentence may stand on two lines.
	{ tui_has 'The undo itself' && tui_has 'cannot be undone.'; } || fail "the question does not say that the undo cannot be undone: $(tui_screen)"
	tui_has 'chown -h --' || fail "the question does not show the commands of the undo: $(tui_screen)"
	tui_send y
	tui_wait 'Done: Undo the change' 60
	tui_send Enter
	tc_after=$(as_admin "stat -c %U:%G:%a '$tc_dir'")
	[ "$tc_after" = "$tc_before" ] || fail "the undo left the folder as $tc_after, want $tc_before"
	i=0
	until tui_screen | grep "Change $tc_dir" | grep -q undone; do
		i=$((i + 1))
		[ "$i" -lt 20 ] || fail "the undone change is not shown as undone: $(tui_screen)"
		sleep 0.25
	done
	journal=$(as_admin 'sudo qhost --output json host journal 2>&1') || fail "sudo qhost host journal failed: $journal"
	printf '%s' "$journal" | tr -d ' \n' | grep -q '"result":"undone"' || fail "the journal does not mark the change undone: $journal"

	step 'Host > Log shows the change of the host under an intact chain of hashes'
	tui_page Log
	tui_wait 'Chain of hashes intact' 30
	tui_has 'host.change' || fail "the log does not show the change of the host: $(tui_screen)"
	tui_has 'folder.set-permissions' || fail "the log does not name the action of the change: $(tui_screen)"
	tui_send Escape
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true
	out=$(as_admin 'qhost audit verify 2>&1') || fail "qhost audit verify failed after the changes from the interface: $out"
	as_admin "rm -rf '$tc_dir'"
	log "scenario: the interface without sudo changed $tc_dir to 750, listed the change on Changes and undid it back to $tc_before"
}

# scenario_tui_acl proves the access list of Host > Folders of the interface started without sudo. A test user outside
# every group of a test folder cannot open it. The interface gives that user read through the form, after a question
# that shows the entry as it is now and as it becomes and the exact command; as the user, the folder opens, and
# getfacl shows the entry. Changes undoes it, and the user cannot open the folder again. The rule of $admin lets sudo
# run a command without the password, so none is asked here.
scenario_tui_acl() {
	tui_log=$work/tui-acl-screens.log
	: >"$tui_log"
	ta_user=e2e-acl-guest
	ta_dir=/var/tmp/e2e-tui-acl
	ensure_user "$ta_user"
	docker exec "$host" sh -ec "rm -rf '$ta_dir' && mkdir '$ta_dir' && touch '$ta_dir/note.txt' && chown -R '$admin:$admin' '$ta_dir' && chmod 0750 '$ta_dir'" ||
		fail 'cannot make the test folder'
	if as_user "$ta_user" "ls '$ta_dir'" >/dev/null 2>&1; then fail "$ta_user opens $ta_dir before any ACL"; fi

	step 'the interface without sudo gives the test user read through the access list after a question with old and new'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area host/folders
	tui_wait 'etc/' 10
	tui_browse_to "var/tmp"
	tui_browse_mark "${ta_dir##*/}"
	tui_send i
	tui_wait "Owner $admin may: read and write" 10
	tui_send a
	tui_wait 'User or group' 10
	# Down moves to the field of the user or group; its list steps through the accounts until the test user shows.
	tui_send Down
	i=0
	until tui_screen | grep -q "user $ta_user"; do
		i=$((i + 1))
		[ "$i" -lt 100 ] || fail "the form does not offer $ta_user: $(tui_screen)"
		tui_next_choice
		sleep 0.1
	done
	tui_send C-s
	tui_wait 'Now: no entry' 10
	tui_has 'folder-acl-edit' || fail "the question does not show the command: $(tui_screen)"
	tui_has "user $ta_user" || fail "the question does not name $ta_user: $(tui_screen)"
	tui_send y
	tui_wait "Done: Change who may use $ta_dir" 60
	tui_send Enter
	as_user "$ta_user" "ls '$ta_dir'" >/dev/null 2>&1 || fail "$ta_user cannot open $ta_dir after the ACL"
	docker exec "$host" getfacl -p "$ta_dir" | grep -q "^user:$ta_user:r-x" || fail "getfacl does not show the entry of $ta_user: $(docker exec "$host" getfacl -p "$ta_dir")"

	step 'Host > Folders shows the entry, and Changes undoes it'
	tui_wait "User $ta_user may: read, execute (r-x)" 10
	tui_page Changes
	tui_wait 'only root can read' 10
	tui_send R
	tui_wait "Change the ACLs of $ta_dir" 60
	i=0
	until tui_screen | grep "^> " | grep -q "Change the ACLs of $ta_dir"; do
		i=$((i + 1))
		[ "$i" -lt 20 ] || fail "the newest change is not the ACL change under the cursor: $(tui_screen)"
		sleep 0.25
	done
	tui_send Enter
	tui_wait 'Undo the change: Change the ACLs' 10
	tui_send y
	tui_wait 'Done: Undo the change' 60
	tui_send Enter
	if as_user "$ta_user" "ls '$ta_dir'" >/dev/null 2>&1; then fail "$ta_user still opens $ta_dir after the undo"; fi
	if docker exec "$host" getfacl -p "$ta_dir" | grep -q "^user:$ta_user:"; then fail "the entry of $ta_user is still there after the undo"; fi
	tui_send Escape
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true
	docker exec "$host" sh -c "rm -rf '$ta_dir'; userdel -r '$ta_user' >/dev/null 2>&1; true"
	log "scenario: the interface without sudo gave $ta_user read on $ta_dir through the access list and Changes took it back"
}

# scenario_tui_end_processes proves the delete of a user with a running process from the interface started without
# sudo. The question names the process and shows the three commands; y runs lock, end-processes and delete as three
# changes through sudo, the rule of $admin lets sudo run them without the password. Afterwards the user is gone, no
# process of its UID runs, and the journal holds each of the three changes.
scenario_tui_end_processes() {
	tui_log=$work/tui-end-processes-screens.log
	: >"$tui_log"
	te_user=e2e-tuiproc
	docker exec "$host" sh -c "id $te_user >/dev/null 2>&1 && userdel -r $te_user; rm -rf /home/$te_user; useradd -m -s /bin/bash $te_user" ||
		fail "cannot make the user $te_user"
	printf '%s:%s\n' "$te_user" 'E2e-proc-Pass-5521' | docker exec -i "$host" chpasswd || fail "cannot give $te_user a password"
	te_uid=$(docker exec "$host" id -u "$te_user")
	docker exec -d "$host" runuser -u "$te_user" -- sleep 600 || fail "cannot start a process of $te_user"
	i=0
	until docker exec "$host" pgrep -u "$te_uid" sleep >/dev/null 2>&1; do
		i=$((i + 1))
		[ "$i" -lt 40 ] || fail "no process of $te_user runs"
		sleep 0.25
	done

	step 'the interface without sudo asks to lock the user, end its process and delete it, and shows the process'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area host/users
	tui_wait 'DOCKER' 15
	tui_click "$te_user"
	i=0
	until tui_screen | grep -qE "^> +$te_user "; do
		i=$((i + 1))
		[ "$i" -lt 20 ] || fail "the click did not mark $te_user: $(tui_screen)"
		sleep 0.25
	done
	tui_send d
	tui_wait 'Delete user' 10
	tui_send C-s
	tui_wait 'Processes to end (1)' 10
	tui_has 'sleep 600' || fail "the question does not show the process: $(tui_screen)"
	tui_has 'usermod -L' || fail "the question does not show the lock: $(tui_screen)"
	tui_has "end-processes $te_user" || fail "the question does not show the end of the processes: $(tui_screen)"
	tui_has "userdel $te_user" || fail "the question does not show the delete: $(tui_screen)"

	step 'y runs the three changes: the user is gone, no process of its UID runs, the journal holds each change'
	tui_send y
	tui_wait 'Done: Lock' 90
	tui_send Enter
	docker exec "$host" id "$te_user" >/dev/null 2>&1 && fail "the user $te_user exists after the delete"
	if docker exec "$host" pgrep -u "$te_uid" >/dev/null 2>&1; then fail "a process of UID $te_uid still runs"; fi
	journal=$(as_admin 'sudo qhost --output json host journal 2>&1') || fail "sudo qhost host journal failed: $journal"
	for te_action in user.lock user.end-processes user.delete; do
		printf '%s' "$journal" | jq -e --arg a "$te_action" --arg u "$te_user" \
			'[.. | objects | select(.action? == $a and .result? == "applied" and (.sentence? // "" | contains($u)))] | length == 1' >/dev/null ||
			fail "the journal does not hold exactly one applied $te_action of $te_user: $journal"
	done
	tui_send Escape
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true
	docker exec "$host" sh -c "rm -rf /home/$te_user; true"
	log "scenario: the interface without sudo deleted $te_user with a running process through lock, end-processes and delete"
}

# scenario_tui_files proves the file browser of Host > Folders started without sudo. A file the administrator may
# read shows directly, without a question; a file only root may read asks first with the exact command sudo qhost
# host file, the real sudo asks for the password, and the file shows. The rule of $admin is put aside, so that sudo
# asks, and put back at the end with the password locked again; the password shows on no captured screen.
scenario_tui_files() {
	tui_log=$work/tui-files-screens.log
	: >"$tui_log"
	tf_login=E2e-admin-Login-3307
	tf_dir=/home/$admin/e2e-tui-files
	tf_root=/var/tmp/e2e-tui-root-only.conf
	as_admin "rm -rf '$tf_dir' && mkdir '$tf_dir' && printf 'name: e2e-readable-7702\n' >'$tf_dir/readable.yaml'" ||
		fail 'cannot make the readable test file'
	docker exec "$host" sh -ec "printf 'e2e_root_only=4471\n' >'$tf_root' && chmod 0600 '$tf_root'" || fail 'cannot make the root-only test file'
	if as_admin "cat '$tf_root'" >/dev/null 2>&1; then fail "$admin reads $tf_root without root"; fi
	printf '%s:%s\n' "$admin" "$tf_login" | docker exec -i "$host" chpasswd || fail "cannot give $admin a password"
	docker exec "$host" sh -ec "mv /etc/sudoers.d/e2e-admin /etc/sudoers.d/e2e-admin.off &&
		printf 'Defaults:%s timestamp_timeout=0\n' '$admin' >/etc/sudoers.d/e2e-ask && chmod 0440 /etc/sudoers.d/e2e-ask && visudo -c >/dev/null" ||
		fail 'cannot put the sudo rule of the administrator aside'

	step 'the file browser without sudo shows a file the administrator may read directly'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area host/folders
	tui_wait 'etc/' 10
	tui_browse_to "${tf_dir#/}/readable.yaml"
	tui_wait 'e2e-readable-7702' 10
	if tui_has 'Only root may read' || tui_has '[sudo] password'; then fail "a readable file asked for sudo: $(tui_screen)"; fi

	step 'a file only root may read asks with the exact command, sudo asks for the password, and the file shows'
	# The preview, the filter, then up to the root.
	for _ in 1 2 3 4 5; do
		tui_send Escape
		sleep 0.3
	done
	tui_wait 'etc/' 10
	tui_browse_to "${tf_root#/}"
	tui_wait 'Only root may read' 10
	tui_has 'sudo qhost host file --output json --' || fail "the question does not show the command: $(tui_screen)"
	tui_send y
	tui_wait "[sudo] password for $admin" 30
	tui_type "$tf_login"
	tui_send Enter
	tui_wait 'e2e_root_only=4471' 30
	tui_send Escape
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true

	step 'the password shows on no captured screen; the rule of the administrator is put back'
	if grep -qF -- "$tf_login" "$tui_log"; then fail 'the password typed for sudo shows on a captured screen'; fi
	docker exec "$host" sh -ec 'rm -f /etc/sudoers.d/e2e-ask && mv /etc/sudoers.d/e2e-admin.off /etc/sudoers.d/e2e-admin && visudo -c >/dev/null' ||
		fail 'cannot put the sudo rule of the administrator back'
	docker exec "$host" usermod -p '!' "$admin" || fail "cannot lock the password of $admin again"
	docker exec "$host" rm -f "$tf_root"
	as_admin "rm -rf '$tf_dir'"
	log "scenario: the interface without sudo showed a readable file directly and $tf_root after the password prompt of sudo"
}

# scenario_tui_services proves Host > Services of the interface started without sudo with a test service the
# scenario makes itself and removes at the end. qhost host services lists it as running. The interface opens its view
# with the log (read through sudo after a question if the administrator may not read the journal), stops it, starts it,
# switches it off and on at boot, each after a question with the exact systemctl command and through sudo, as
# systemctl shows; a service of qhost is refused with a note and no question. Changes undoes the last switch, which
# the state at boot shows. The rule of $admin lets sudo run a command without the password, so none is asked here.
scenario_tui_services() {
	tui_log=$work/tui-services-screens.log
	: >"$tui_log"
	tv_unit=e2e-tui-svc.service
	docker exec "$host" sh -ec "{ systemctl disable --now '$tv_unit' >/dev/null 2>&1 || true; }; rm -f '/etc/systemd/system/$tv_unit'
		printf '[Unit]\nDescription=E2e test service\n[Service]\nExecStart=/bin/sleep 3600\n[Install]\nWantedBy=multi-user.target\n' >'/etc/systemd/system/$tv_unit'
		systemctl daemon-reload && systemctl enable --now '$tv_unit'" || fail "cannot make the test service $tv_unit"
	[ "$(docker exec "$host" systemctl is-active "$tv_unit")" = active ] || fail "the test service $tv_unit does not run"

	step 'qhost host services lists the test service as running and starting at boot'
	tv_list=$(as_admin 'qhost --output json host services 2>&1') || fail "qhost host services failed: $tv_list"
	printf '%s' "$tv_list" | jq -e --arg u "$tv_unit" '[.. | objects | select(.unit? == $u and .state? == "running" and .at_boot? == true)] | length == 1' >/dev/null ||
		fail "qhost host services does not list $tv_unit as running at boot: $tv_list"

	step 'the interface without sudo shows the service with its description and a log that is read or says why not'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area host/services
	tui_wait 'AT BOOT' 15
	tui_services_mark "$tv_unit"
	tui_send Enter
	tui_wait 'Description: E2e test service' 15
	if tui_has 'Only root may read the log'; then
		tui_has "sudo qhost host service --output json --lines 20 --" || fail "the question does not show the command: $(tui_screen)"
		tui_send y
	fi
	tui_wait 'Last log lines' 15
	tui_send Escape
	tui_wait 'AT BOOT' 10

	step 'S stops the service after a question with the command, through sudo'
	tui_send S
	tui_wait "Stop $tv_unit now?" 10
	tui_has "systemctl stop -- $tv_unit" || fail "the question does not show the command: $(tui_screen)"
	tui_send y
	tui_wait "Done: Stop $tv_unit now?" 60
	tui_send Enter
	[ "$(docker exec "$host" systemctl is-active "$tv_unit")" != active ] || fail "$tv_unit still runs after the stop"
	tui_wait 'stopped' 15

	step 's starts it again'
	tui_send s
	tui_wait "Start $tv_unit now?" 10
	tui_send y
	tui_wait "Done: Start $tv_unit now?" 60
	tui_send Enter
	[ "$(docker exec "$host" systemctl is-active "$tv_unit")" = active ] || fail "$tv_unit does not run after the start"

	step 'D switches it off at boot and E on again'
	tui_send D
	tui_wait "Stop starting $tv_unit at boot?" 10
	tui_send y
	tui_wait "Done: Stop starting $tv_unit at boot?" 60
	tui_send Enter
	[ "$(docker exec "$host" systemctl is-enabled "$tv_unit")" = disabled ] || fail "$tv_unit starts at boot after D"
	tui_send E
	tui_wait "Start $tv_unit at every boot?" 10
	tui_send y
	tui_wait "Done: Start $tv_unit at every boot?" 60
	tui_send Enter
	[ "$(docker exec "$host" systemctl is-enabled "$tv_unit")" = enabled ] || fail "$tv_unit does not start at boot after E"

	step 'a service of qhost is refused with a note and no question'
	tui_services_mark qhost.service
	tui_send S
	tui_wait 'which manages it itself' 10
	if tui_has "Stop qhost.service"; then fail "a service of qhost was offered a stop: $(tui_screen)"; fi

	step 'Host > Changes undoes the last switch: the service does not start at boot any more'
	tui_page Changes
	tui_wait 'only root can read' 10
	tui_send R
	tui_wait "Start $tv_unit at every boot" 60
	tui_send Enter
	tui_wait 'Undo the change:' 10
	tui_send y
	tui_wait 'Done: Undo the change' 60
	tui_send Enter
	[ "$(docker exec "$host" systemctl is-enabled "$tv_unit")" = disabled ] || fail "the undo left $tv_unit as $(docker exec "$host" systemctl is-enabled "$tv_unit")"
	tui_send Escape
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true
	docker exec "$host" sh -ec "{ systemctl disable --now '$tv_unit' >/dev/null 2>&1 || true; }; rm -f '/etc/systemd/system/$tv_unit'; systemctl daemon-reload"
	log "scenario: the interface without sudo stopped, started and switched $tv_unit at boot through sudo and undid the last switch"
}

# scenario_tui_updates proves Host > Updates of the interface started without sudo with the two dummy packages of the
# local package source (packages_provide_updates; the host has no internet, so the refresh against the Debian sources
# is not tried here). The page lists both. l asks to refresh the list and n drops the question. s installs only the
# security update after a question that names it, through sudo qhost host apply, and the regular one stays upgradable.
# I installs the rest. After each run the page reads again and no longer lists what was installed, apt does not list
# it as upgradable, and the action log names the administrator behind sudo. The rule of $admin lets sudo run a command
# without the password, so none is asked here. The package source is reset at the end.
scenario_tui_updates() {
	tui_log=$work/tui-updates-screens.log
	: >"$tui_log"
	case $host_os in rocky*) tui_updates_no_list ;; esac
	packages_provide_updates || fail 'cannot refresh the local package source'

	step 'the interface without sudo lists the security update and the regular one'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area host/updates
	tui_wait 'qhost-e2e-security' 30
	tui_has 'qhost-e2e-regular' || fail "the page does not list qhost-e2e-regular: $(tui_screen)"

	step 'l asks to refresh the package list with the command, and n drops the question'
	tui_send l
	tui_wait 'Refresh the list of available packages?' 10
	tui_has "$(package_tool)" || fail "the question does not show the command: $(tui_screen)"
	tui_send n
	tui_wait 'qhost-e2e-security' 10

	step 's installs only the security update after a question that names it'
	tui_send s
	tui_wait 'security updates listed below?' 10
	tui_has '- qhost-e2e-security' || fail "the question does not name qhost-e2e-security: $(tui_screen)"
	if tui_has '- qhost-e2e-regular'; then fail "the security question names qhost-e2e-regular: $(tui_screen)"; fi
	tui_send y
	tui_wait 'Done: Install the' 180
	tui_send Enter
	[ "$(package_version qhost-e2e-security)" = 1.1 ] || fail 'qhost-e2e-security was not updated'
	[ "$(package_version qhost-e2e-regular)" = 1.0 ] || fail 'the security update installed qhost-e2e-regular'
	tui_updates_gone qhost-e2e-security
	tui_has 'qhost-e2e-regular' || fail "the page lost qhost-e2e-regular: $(tui_screen)"

	step 'I installs the remaining updates, and the dummy packages are no longer upgradable'
	tui_send I
	tui_wait 'available updates, as listed below?' 10
	tui_has '- qhost-e2e-regular' || fail "the question does not name qhost-e2e-regular: $(tui_screen)"
	tui_send y
	tui_wait 'Done: Install all' 180
	tui_send Enter
	[ "$(package_version qhost-e2e-regular)" = 1.1 ] || fail 'qhost-e2e-regular was not updated'
	[ -z "$(tui_upgradable | grep '^qhost-e2e')" ] || fail 'a dummy package is still upgradable'
	tui_updates_gone qhost-e2e-regular

	step 'the action log names the administrator behind sudo for both runs'
	rows=$(host_audit_rows)
	for ta_action in packages\\.upgrade-security packages\\.upgrade; do
		printf '%s' "$rows" | grep -q "\"client_uid\":$admin_uid,\"action\":\"host.change\",\"result\":\"success\"[^}]*\"change\":\"$ta_action[0-9][^}]*\"sudo_uid\":$admin_uid" ||
			fail "the action log does not record $ta_action for uid $admin_uid: $rows"
	done
	tui_send Escape
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true
	packages_reset_updates || fail 'cannot reset the package source'
	log 'scenario: the interface without sudo installed the security update and then the rest through sudo, and the action log names the administrator'
}

# tui_upgradable prints the packages the package manager itself lists as upgradable, one per line.
tui_upgradable() {
	case $host_os in
	rocky*) docker exec "$host" dnf --cacheonly -q repoquery --upgrades --queryformat '%{name}\n' 2>/dev/null ;;
	*) docker exec "$host" apt list --upgradable 2>/dev/null ;;
	esac
}

# tui_updates_no_list proves Host > Updates and qhost host updates on a host of the RHEL family whose package lists were
# never loaded, as the simulated host has them outside packages_provide_updates: both name the source and the refresh,
# and neither shows the message of dnf or says that there are no updates. The automatic updates stay on the page.
tui_updates_no_list() {
	step 'without a package list Host > Updates and qhost host updates name the source and the refresh'
	out=$(as_admin 'dnf --cacheonly -q repoquery --upgrades 2>&1') && fail "the host has a package list already: $out"
	nl_source=$(printf '%s' "$out" | sed -n "s/.*no cache for '\([^']*\)'.*/\1/p")
	[ -n "$nl_source" ] || fail "dnf does not name the source without a cache: $out"
	out=$(as_admin 'qhost --output json host updates 2>&1') || fail "qhost host updates without a package list failed: $out"
	printf '%s' "$out" | jq -e --arg s "$nl_source" '.list_missing == $s and has("updates") == false and (.note | contains("packages.refresh"))' >/dev/null ||
		fail "qhost host updates does not name the source $nl_source and the refresh: $out"
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area host/updates
	tui_wait "The package list of the source $nl_source is not loaded yet" 30
	tui_has 'refresh list' || fail "the page does not offer the refresh: $(tui_screen)"
	tui_has 'Automatic updates' || fail "the page does not show the automatic updates: $(tui_screen)"
	tui_has 'Cache-only' && fail "the page shows the message of dnf: $(tui_screen)"
	tui_has 'No updates are available' && fail "the page says that there are no updates: $(tui_screen)"
	tui_send l
	tui_wait 'Refresh the list of available packages?' 10
	tui_send n
	tui_tmux kill-server >/dev/null 2>&1 || true
}

# tui_updates_gone waits up to 30 seconds until the package $1 is no longer on the screen of Host > Updates, which
# reads again after a run.
tui_updates_gone() {
	i=0
	while tui_has "$1"; do
		i=$((i + 1))
		[ "$i" -lt 120 ] || fail "the updates page still lists $1 after the run: $(tui_screen)"
		sleep 0.25
	done
}

# scenario_tui_auto_updates sets up the automatic updates on Host > Updates of the interface without sudo. The host
# has unattended-upgrades, on Rocky dnf-automatic, installed with its timers off, so the setup installs nothing. systemd must report the days and
# the time of the place Updates of the host for the timer of the run; Changes then undoes the setup, which removes
# the three files of qhost and puts the timers back to off.
scenario_tui_auto_updates() {
	tui_log=$work/tui-auto-updates-screens.log
	: >"$tui_log"
	case $host_os in
	rocky*) au_timer=dnf-automatic.timer au_conf=/etc/dnf/qhost-automatic.conf ;;
	*) au_timer=apt-daily-upgrade.timer au_conf=/etc/apt/apt.conf.d/52qhost-unattended-upgrades ;;
	esac
	au_dropin=/etc/systemd/system/$au_timer.d/50-qhost.conf
	au_service_dropin=/etc/systemd/system/${au_timer%.timer}.service.d/50-qhost.conf
	au_place=$(as_admin 'qhost --output json schedule show 2>&1') || fail "qhost schedule show failed: $au_place"
	au_start=$(printf '%s' "$au_place" | jq -r '[.. | objects | select(.place? == "host-updates")][0].start')
	au_days=$(printf '%s' "$au_place" | jq -r '[.. | objects | select(.place? == "host-updates")][0].days')
	[ -n "$au_start" ] && [ "$au_start" != null ] && [ -n "$au_days" ] && [ "$au_days" != null ] ||
		fail "the schedule has no place for the updates of the host: $au_place"
	docker exec "$host" test ! -e "$au_dropin" || fail "$au_dropin exists before the setup"
	au_before=$(docker exec "$host" systemctl is-enabled "$au_timer" 2>&1 || true)

	step 'Host > Updates shows what was found, and the form starts with security updates and no restart'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area host/updates
	tui_wait 'Automatic updates' 30
	tui_send e
	tui_wait 'Restart the host by itself' 10

	step 'saving asks in plain words with the files and the time, and passes no install for the installed package'
	tui_send C-s
	tui_wait 'Set up automatic updates: security updates only,' 10
	tui_has 'security updates only, no' && tui_has 'restart?' || fail "the question does not say that the host is not restarted: $(tui_screen)"
	tui_has "$au_start" || fail "the question does not show the time $au_start of the place: $(tui_screen)"
	tui_has 'Qatlas Host writes three files of its own' || fail "the question does not name the files of qhost: $(tui_screen)"
	if tui_has 'installed now'; then fail "the question offers an installation: $(tui_screen)"; fi
	tui_send y
	tui_wait 'Done: Set up automatic updates' 120
	tui_send Enter
	docker exec "$host" test -f "$au_conf" || fail "the setup wrote no $au_conf"
	docker exec "$host" test -f "$au_dropin" || fail "the setup wrote no $au_dropin"
	docker exec "$host" test -f "$au_service_dropin" || fail "the setup wrote no $au_service_dropin"

	step 'systemd reports the time of the place for the timer of the run, and the page says set up by Qatlas Host'
	au_cal=$(docker exec "$host" systemctl show -p TimersCalendar "$au_timer") || fail "systemctl show failed: $au_cal"
	printf '%s' "$au_cal" | grep -qF "$au_start:00" || fail "the timer does not run at $au_start: $au_cal"
	# days lists the weekdays Monday first (mon,tue,...); systemd leaves the weekday out for all seven and else
	# names the first one first, Mon..Fri for a run of days.
	if [ "$(printf '%s\n' "$au_days" | tr ',' '\n' | grep -c .)" -eq 7 ]; then
		printf '%s' "$au_cal" | grep -qF "OnCalendar=*-*-* $au_start:00" || fail "the timer does not run every day: $au_cal"
	else
		au_day=$(printf '%s' "$au_days" | cut -d, -f1)
		au_day=$(printf '%s' "$au_day" | cut -c1 | tr a-z A-Z)$(printf '%s' "$au_day" | cut -c2-)
		printf '%s' "$au_cal" | grep -qF "OnCalendar=$au_day" || fail "the timer does not run on $au_day: $au_cal"
	fi
	[ "$(docker exec "$host" systemctl is-active "$au_timer")" = active ] || fail "$au_timer does not run after the setup"
	tui_wait 'set up by Qatlas Host' 30

	step 'Host > Changes undoes the setup: the files are gone and the timers are as before'
	tui_page Changes
	tui_wait 'only root can read' 10
	tui_send R
	tui_wait 'Set up automatic updates' 60
	tui_send Enter
	tui_wait 'Undo the change:' 10
	tui_send y
	tui_wait 'Done: Undo the change' 120
	tui_send Enter
	for au_file in "$au_conf" "$au_dropin" "$au_service_dropin"; do
		docker exec "$host" test ! -e "$au_file" || fail "the undo left $au_file"
	done
	au_after=$(docker exec "$host" systemctl is-enabled "$au_timer" 2>&1 || true)
	[ "$au_after" = "$au_before" ] || fail "the undo left $au_timer as $au_after, not $au_before"
	[ "$(docker exec "$host" systemctl is-active "$au_timer" 2>&1 || true)" != active ] || fail "$au_timer still runs after the undo"
	tui_send Escape
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true
	log "scenario: the interface without sudo set up the automatic updates at $au_start, systemd reported the time, and the undo restored the files and timers"
}

# tui_services_mark marks the service $1 on Host > Services: / filters by the name, enter keeps the filter, and the
# marked row must then be the service.
tui_services_mark() {
	tui_send /
	tui_clear
	tui_type "$1"
	tui_send Enter
	i=0
	until tui_screen | grep -qE "^> $1 "; do
		i=$((i + 1))
		[ "$i" -lt 40 ] || fail "the services page does not mark $1: $(tui_screen)"
		sleep 0.25
	done
}

# tui_sudo_password answers the password prompt of the real sudo for $admin with $1 and keeps it off the screen log.
tui_sudo_password() {
	tui_wait "[sudo] password for $admin" 30
	tui_type "$1"
	tui_send Enter
}

# scenario_tui_file_edit proves the writing actions of the file browser of Host > Folders started without sudo. A
# script stands in for the editor, set through VISUAL; qhost does not know it, so it asks about backup and swap files
# first. The editor changes a file of /etc, which the administrator may read: the question is red, shows the exact
# command of file.write and asks for the password of sudo -v; owner, group and mode stay. Changes
# lists the write and its undo brings the old text back. In a folder of the administrator a file is created, renamed
# and removed, each after its question and through sudo. The rule of $admin stays, so only the password prompts of
# sudo -v show; timestamp_timeout=0 makes each of them ask. The rule and the locked password are put back at the end,
# and the password shows on no captured screen.
scenario_tui_file_edit() {
	tui_log=$work/tui-file-edit-screens.log
	: >"$tui_log"
	fe_login=E2e-admin-Login-5513
	fe_etc=/etc/e2e-tui-edit.conf
	fe_dir=/var/tmp/e2e-tui-fe
	fe_editor=/home/$admin/e2e-fake-editor.sh
	fe_old=e2e_edit_original=1001
	fe_new=e2e_edit_changed=6619
	docker exec "$host" sh -ec "printf '%s\n' '$fe_old' >'$fe_etc' && chmod 0644 '$fe_etc' && chown root:root '$fe_etc'" ||
		fail "cannot make $fe_etc"
	fe_stat=$(docker exec "$host" stat -c %U:%G:%a "$fe_etc")
	[ "$fe_stat" = root:root:644 ] || fail "$fe_etc starts as $fe_stat, want root:root:644"
	printf '%s\n' '#!/bin/sh' "printf '%s\\n' '$fe_new' >\"\$1\"" | as_admin "cat >'$fe_editor' && chmod 0755 '$fe_editor'" ||
		fail 'cannot make the script that stands in for the editor'
	as_admin "rm -rf '$fe_dir' && mkdir '$fe_dir' && touch '$fe_dir/keep.txt' && head -c 2097152 /dev/urandom >'$fe_dir/e2e-blob.bin' &&
		head -c 4096 /dev/urandom >'$fe_dir/e2e-source.bin'" || fail "cannot make $fe_dir"
	fe_blob_sum=$(as_admin "cksum <'$fe_dir/e2e-blob.bin'")
	fe_source_sum=$(as_admin "cksum <'$fe_dir/e2e-source.bin'")
	[ "$fe_blob_sum" != "$fe_source_sum" ] || fail 'the binary file and its replacement are the same'
	printf '%s:%s\n' "$admin" "$fe_login" | docker exec -i "$host" chpasswd || fail "cannot give $admin a password"
	docker exec "$host" sh -ec "printf 'Defaults:%s timestamp_timeout=0\n' '$admin' >/etc/sudoers.d/e2e-ask && chmod 0440 /etc/sudoers.d/e2e-ask &&
		visudo -c >/dev/null" || fail 'cannot make sudo ask for the password each time'

	step 'the editor changes a file of /etc: red question with the exact command, password of sudo, owner and mode stay'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 VISUAL=$fe_editor sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area host/folders
	tui_wait 'etc/' 10
	tui_browse_to etc
	tui_browse_mark "${fe_etc##*/}"
	tui_send e
	tui_wait 'Unknown editor' 15
	tui_has 'backup or swap files' || fail "the question about the unknown editor does not name backup or swap files: $(tui_screen)"
	tui_send y
	tui_wait "Write the edited file $fe_etc" 30
	tui_has "file-write $fe_etc" || fail "the question does not show the command: $(tui_screen)"
	tui_has 'yes, with sudo' || fail "the question does not offer sudo: $(tui_screen)"
	tui_has 'This is a system path' || fail "the question of the system path does not say so: $(tui_screen)"
	tui_send y
	tui_sudo_password "$fe_login"
	tui_wait 'Done: Write the edited file' 60
	tui_send Enter
	[ "$(docker exec "$host" cat "$fe_etc")" = "$fe_new" ] || fail "$fe_etc holds $(docker exec "$host" cat "$fe_etc"), want $fe_new"
	[ "$(docker exec "$host" stat -c %U:%G:%a "$fe_etc")" = "$fe_stat" ] ||
		fail "$fe_etc is $(docker exec "$host" stat -c %U:%G:%a "$fe_etc") after the write, want $fe_stat"

	step 'Host > Changes lists the write and the undo brings the old text back'
	tui_page Changes
	tui_wait 'only root can read' 10
	tui_send R
	tui_wait "Write the given content to $fe_etc" 60
	i=0
	until tui_screen | grep "^> " | grep -q "Write the given content to $fe_etc"; do
		i=$((i + 1))
		[ "$i" -lt 20 ] || fail "the newest change is not the write of $fe_etc under the cursor: $(tui_screen)"
		sleep 0.25
	done
	tui_screen | grep "^> " | grep -q possible || fail "the write of $fe_etc offers no undo: $(tui_screen)"
	tui_send Enter
	tui_wait 'Undo the change: Write the given content' 10
	tui_send y
	tui_wait 'Done: Undo the change' 60
	tui_send Enter
	[ "$(docker exec "$host" cat "$fe_etc")" = "$fe_old" ] || fail "the undo left $fe_etc as $(docker exec "$host" cat "$fe_etc"), want $fe_old"
	[ "$(docker exec "$host" stat -c %U:%G:%a "$fe_etc")" = "$fe_stat" ] ||
		fail "$fe_etc is $(docker exec "$host" stat -c %U:%G:%a "$fe_etc") after the undo, want $fe_stat"
	journal=$(as_admin 'sudo qhost --output json host journal 2>&1') || fail "sudo qhost host journal failed: $journal"
	printf '%s' "$journal" | grep -qF 'file.write' || fail "the journal does not hold the action file.write: $journal"
	printf '%s' "$journal" | tr -d ' \n' | grep -q '"result":"undone"' || fail "the journal does not mark the write undone: $journal"
	tui_send Escape
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true

	step 'in a folder of the administrator a file is created, renamed and removed, each after its question'
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 VISUAL=$fe_editor sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area host/folders
	tui_wait 'etc/' 10
	tui_browse_to "${fe_dir#/}"
	tui_wait 'keep.txt' 10
	tui_send n
	tui_wait 'Creates an empty file or a folder.' 10
	tui_send Down
	tui_type e2e-new.txt
	tui_send C-s
	tui_wait "Create the empty file $fe_dir/e2e-new.txt" 10
	tui_has 'file-write' || fail "the question does not show the command: $(tui_screen)"
	tui_send y
	tui_sudo_password "$fe_login"
	tui_wait 'Done: Create the empty file' 60
	tui_send Enter
	docker exec "$host" sh -c "[ -f '$fe_dir/e2e-new.txt' ] && [ ! -s '$fe_dir/e2e-new.txt' ]" || fail "$fe_dir/e2e-new.txt is not an empty file"
	[ "$(docker exec "$host" stat -c %U "$fe_dir/e2e-new.txt")" = "$admin" ] ||
		fail "the new file does not belong to the owner of its folder"
	tui_browse_mark e2e-new.txt
	tui_send r
	tui_wait 'The entry stays in its folder.' 10
	tui_clear
	tui_type e2e-renamed.txt
	tui_send C-s
	tui_wait "Rename $fe_dir/e2e-new.txt" 10
	tui_has 'file-rename' || fail "the question does not show the command: $(tui_screen)"
	tui_send y
	tui_wait 'Done: Rename' 60
	tui_send Enter
	docker exec "$host" sh -c "[ ! -e '$fe_dir/e2e-new.txt' ] && [ -f '$fe_dir/e2e-renamed.txt' ]" || fail "the file was not renamed to e2e-renamed.txt in $fe_dir"
	tui_browse_mark e2e-renamed.txt
	tui_send d
	tui_wait "Remove $fe_dir/e2e-renamed.txt" 10
	tui_send y
	tui_wait 'Done: Remove' 60
	tui_send Enter
	docker exec "$host" sh -c "[ ! -e '$fe_dir/e2e-renamed.txt' ] && [ -f '$fe_dir/keep.txt' ]" || fail "the renamed file was not removed, or keep.txt went with it"
	tui_browse_mark e2e-blob.bin
	tui_send e
	tui_wait 'Replace with file' 15
	tui_send y
	tui_wait 'Choose the file that replaces' 10
	tui_send Escape
	tui_browse_mark e2e-source.bin
	tui_send Enter
	tui_wait "Replace the content of $fe_dir/e2e-blob.bin" 10
	tui_has 'file-replace' || fail "the question does not show the command: $(tui_screen)"
	tui_send y
	tui_wait 'Done: Replace the content of' 60
	tui_send Enter
	[ "$(as_admin "cksum <'$fe_dir/e2e-blob.bin'")" = "$fe_source_sum" ] || fail "$fe_dir/e2e-blob.bin does not hold the source after the replace"
	[ "$(as_admin "cksum <'$fe_dir/e2e-source.bin'")" = "$fe_source_sum" ] || fail "the replace changed the source file"
	tui_page Changes
	tui_wait 'only root can read' 10
	tui_send R
	tui_wait "Replace the content of $fe_dir/e2e-blob.bin" 60
	i=0
	until tui_screen | grep "^> " | grep -q "Replace the content of $fe_dir/e2e-blob.bin"; do
		i=$((i + 1))
		[ "$i" -lt 20 ] || fail "the newest change is not the replace of $fe_dir/e2e-blob.bin under the cursor: $(tui_screen)"
		sleep 0.25
	done
	tui_screen | grep "^> " | grep -q possible || fail "the replace of $fe_dir/e2e-blob.bin offers no undo: $(tui_screen)"
	tui_send Enter
	tui_wait 'Undo the change: Replace the content of' 10
	tui_send y
	tui_wait 'Done: Undo the change' 60
	tui_send Enter
	[ "$(as_admin "cksum <'$fe_dir/e2e-blob.bin'")" = "$fe_blob_sum" ] || fail "the undo did not bring the binary content of $fe_dir/e2e-blob.bin back"
	tui_send Escape
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true

	step 'the password shows on no captured screen; the rule of the administrator is back as it was'
	if grep -qF -- "$fe_login" "$tui_log"; then fail 'the password typed for sudo shows on a captured screen'; fi
	docker exec "$host" sh -ec 'rm -f /etc/sudoers.d/e2e-ask && visudo -c >/dev/null' || fail 'cannot remove the sudo setting of the scenario'
	docker exec "$host" usermod -p '!' "$admin" || fail "cannot lock the password of $admin again"
	docker exec "$host" rm -f "$fe_etc"
	as_admin "rm -rf '$fe_dir' '$fe_editor'"
	log "scenario: the interface without sudo edited $fe_etc in a stand-in editor, undid it on Changes, and created, renamed and removed a file in $fe_dir, and replaced a binary file with another file and undid it"
}

# scenario_tui_host_proposal proves a proposal of the host from submission to undo. An administrator without sudo
# proposes a user in a group with a public SSH key through qhost proposal; the proposal is listed and shown with its
# sentence and the key fingerprint, and a process of a user outside the group qhost is turned away from the proposals of the host.
# The interface without sudo approves it on Host > Proposals: the form asks for the initial password, sudo -v asks
# for the password of the administrator, and sudo qhost host apply --proposal creates the user. The user, the group and
# authorized_keys are checked, the journal lists the change, the proposal stands as applied, and the undo on
# Host > Changes removes the user again. The initial password shows in no output, no captured screen, no state of
# qhost and no system log.
scenario_tui_host_proposal() {
	tui_log=$work/tui-host-proposal-screens.log
	: >"$tui_log"
	leaks=$work/host-proposal-outputs.log
	: >"$leaks"
	hp_user=e2e-propuser
	hp_group=e2e-propgroup
	hp_start=E2e-prop-Start-5529
	hp_login=E2e-admin-Login-4471
	hp_keydir=/home/$admin/e2e-propkey
	printf '%s:%s\n' "$admin" "$hp_login" | docker exec -i "$host" chpasswd || fail "cannot give $admin a password"
	admin_uid=$(docker exec "$host" id -u "$admin")
	docker exec "$host" sh -c "id $hp_user >/dev/null 2>&1 && userdel -r $hp_user; getent group $hp_group >/dev/null && groupdel $hp_group; rm -rf /home/$hp_user; true"
	as_admin "rm -rf '$hp_keydir' && mkdir '$hp_keydir' && ssh-keygen -q -t ed25519 -N '' -C e2e-propkey@example.test -f '$hp_keydir/key'" ||
		fail 'cannot generate the test key'
	hp_key=$(as_admin "cat '$hp_keydir/key.pub'")
	hp_blob=$(printf '%s' "$hp_key" | cut -d ' ' -f 2)
	hp_fp=$(as_admin "ssh-keygen -lf '$hp_keydir/key.pub'" | cut -d ' ' -f 2)
	[ -n "$hp_blob" ] && [ -n "$hp_fp" ] || fail "the test key is not usable: $hp_key"
	out=$(as_admin "sudo qhost --output json host apply group.create $hp_group --confirm 2>&1") || fail "host apply group.create failed: $out"
	creates_before=$(tui_system_user_create_count)

	step 'an administrator without sudo proposes a user with a group and an SSH key, and it is listed and shown'
	content=$(jq -nc --arg u "$hp_user" --arg g "group=$hp_group" --arg k "$hp_key" '{action: "user.create", args: [$u, $g], keys: [$k]}')
	out=$(printf '%s' "$content" | as_admin 'qhost --output json proposal submit --kind host-change 2>&1') ||
		fail "qhost proposal submit --kind host-change without sudo failed: $out"
	printf '%s\n' "$out" >>"$leaks"
	hp_id=$(printf '%s' "$out" | sed -n 's/.*"id": *"\(h-[0-9a-f]*\)".*/\1/p' | head -n 1)
	[ -n "$hp_id" ] || fail "qhost proposal submit printed no id of the host service: $out"
	printf '%s' "$out" | grep -q '"state": *"open"' || fail "the new proposal is not open: $out"
	out=$(as_admin 'qhost proposal list 2>&1') || fail "qhost proposal list without sudo failed: $out"
	printf '%s\n' "$out" >>"$leaks"
	printf '%s\n' "$out" | grep -F -- "$hp_id" | grep -q 'host-change' || fail "qhost proposal list does not show $hp_id as host-change: $out"
	out=$(as_admin "qhost proposal show $hp_id 2>&1") || fail "qhost proposal show without sudo failed: $out"
	printf '%s\n' "$out" >>"$leaks"
	printf '%s' "$out" | grep -qF -- "Create the user $hp_user" || fail "qhost proposal show does not give the sentence of the change: $out"
	printf '%s' "$out" | grep -qF -- "$hp_fp" || fail "qhost proposal show does not show the key fingerprint $hp_fp: $out"
	[ "$(prop_state "$hp_id")" = open ] || fail "the proposal $hp_id is not open"
	if docker exec "$host" id "$hp_user" >/dev/null 2>&1; then fail 'submitting the proposal created the user'; fi

	step 'a process of a user outside the group qhost is turned away from the proposals of the host'
	ensure_user e2e-outsider
	if out=$(docker exec -u e2e-outsider "$host" qhost proposal list 2>&1 </dev/null); then
		fail "e2e-outsider listed proposals while the host service holds one: $out"
	fi
	if printf '%s' "$out" | grep -qF -e "$hp_id" -e "$hp_user" -e "$hp_blob" -e e2e-propkey; then fail "the refusal for e2e-outsider shows data of the proposal: $out"; fi
	if out=$(docker exec -u e2e-outsider "$host" qhost proposal show "$hp_id" 2>&1 </dev/null); then
		fail "e2e-outsider shows the proposal of the host: $out"
	fi
	if printf '%s' "$out" | grep -qF -e "$hp_user" -e "$hp_blob" -e e2e-propkey; then fail "the refusal for e2e-outsider shows data of the proposal: $out"; fi

	step 'the interface without sudo approves the proposal on Host > Proposals, asks for the initial password and creates the user'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area host/proposals
	tui_wait "$hp_id" 15
	tui_send Enter
	tui_wait "Proposal $hp_id from $admin" 10
	tui_has 'The change' || fail "the view does not show the change: $(tui_screen)"
	tui_has "Create the user $hp_user" || fail "the view does not show the sentence: $(tui_screen)"
	tui_has 'Commands, as typed by hand' || fail "the view does not show the commands: $(tui_screen)"
	tui_has 'Proposed SSH keys' || fail "the view does not show the proposed keys: $(tui_screen)"
	tui_has 'e2e-propkey@example.test' || fail "the view does not show the comment of the key: $(tui_screen)"
	tui_send y
	tui_wait 'The user must change the initial password at the first login.' 10
	tui_type "$hp_start"
	tui_send Down
	tui_type "$hp_start"
	tui_send C-s
	tui_wait "Apply proposal $hp_id to the host" 10
	tui_has 'useradd' || fail "the question does not show the command: $(tui_screen)"
	tui_send y
	# sudo -v asks for the password of the administrator; a still valid ticket would skip the prompt.
	i=0
	while :; do
		screen=$(tui_screen)
		case $screen in
		*"[sudo] password for $admin"*)
			tui_type "$hp_login"
			tui_send Enter
			break
			;;
		*"Done: Apply proposal $hp_id"*) break ;;
		esac
		i=$((i + 1))
		[ "$i" -lt 120 ] || fail "neither the password prompt of sudo nor the result appears: $screen"
		sleep 0.25
	done
	tui_wait "Done: Apply proposal $hp_id" 60
	tui_has 'Journal entry' || fail "the result does not name the journal entry: $(tui_screen)"
	tui_send Enter

	step 'the user, the group and authorized_keys are in place, the journal shows the change and the proposal stands as applied'
	docker exec "$host" id "$hp_user" >/dev/null || fail "the user $hp_user does not exist after the approval"
	docker exec "$host" id -nG "$hp_user" | tr ' ' '\n' | grep -qx "$hp_group" || fail "$hp_user is not in $hp_group: $(docker exec "$host" id -nG "$hp_user")"
	[ "$(docker exec "$host" cat "/home/$hp_user/.ssh/authorized_keys" | cut -d ' ' -f 2 | grep -cxF -- "$hp_blob")" = 1 ] ||
		fail "authorized_keys of $hp_user does not hold the proposed key once: $(docker exec "$host" cat "/home/$hp_user/.ssh/authorized_keys" 2>&1)"
	[ "$(docker exec "$host" stat -c %U "/home/$hp_user/.ssh/authorized_keys")" = "$hp_user" ] || fail "authorized_keys of $hp_user is not owned by the user"
	printf '%s' "$hp_start" | docker exec -i "$host" perl -e 'my $p = <STDIN>; open(my $f, "<", "/etc/shadow") or exit 2;
		while (<$f>) { my @r = split /:/; exit(crypt($p, $r[1]) eq $r[1] && $r[2] eq "0" ? 0 : 1) if $r[0] eq $ARGV[0] } exit 3' "$hp_user" ||
		fail "the initial password of $hp_user did not arrive, or it need not be changed at the first login"
	journal=$(as_admin 'sudo qhost --output json host journal 2>&1') || fail "sudo qhost host journal failed: $journal"
	printf '%s\n' "$journal" >>"$leaks"
	hp_change=$(printf '%s' "$journal" | jq -r --arg u "$hp_user" '[.. | objects | select(.action? == "user.create" and .result? == "applied" and (.sentence? // "" | contains($u)))][0].id // empty')
	[ -n "$hp_change" ] || fail "the journal has no entry of user.create for $hp_user: $journal"
	printf '%s' "$journal" | jq -e --arg id "$hp_change" --argjson uid "$admin_uid" \
		'[.. | objects | select(.id? == $id)][0] | .result == "applied" and .reversible == true and .sudo_uid == $uid' >/dev/null ||
		fail "the journal entry $hp_change is not applied, reversible and attributed to uid $admin_uid: $journal"
	[ "$(tui_system_user_create_count)" -eq $((creates_before + 1)) ] ||
		fail "the action log does not hold one more user.create of uid $admin_uid behind sudo: $(host_audit_rows)"
	[ "$(prop_state "$hp_id")" = applied ] || fail "the proposal $hp_id is $(prop_state "$hp_id"), want applied"
	out=$(as_admin 'qhost proposal list 2>&1') || fail "qhost proposal list failed after the approval: $out"
	printf '%s\n' "$out" >>"$leaks"
	printf '%s\n' "$out" | grep -F -- "$hp_id" | grep -q 'applied' || fail "qhost proposal list does not show $hp_id as applied: $out"

	step 'the undo on Host > Changes removes the user again'
	tui_page Changes
	tui_wait 'only root can read' 10
	tui_send R
	tui_wait "Create the user $hp_user" 60
	i=0
	until tui_screen | grep "^> " | grep -q "Create the user $hp_user"; do
		i=$((i + 1))
		[ "$i" -lt 20 ] || fail "the newest change is not the creation of $hp_user under the cursor: $(tui_screen)"
		sleep 0.25
	done
	tui_screen | grep "^> " | grep -q possible || fail "the creation of $hp_user offers no undo: $(tui_screen)"
	tui_send Enter
	tui_wait 'Undo the change: ' 10
	tui_send y
	tui_wait 'Done: Undo the change' 60
	tui_send Enter
	if docker exec "$host" id "$hp_user" >/dev/null 2>&1; then fail "the user $hp_user exists after the undo"; fi
	if docker exec "$host" test -e "/home/$hp_user"; then fail "the home of $hp_user exists after the undo"; fi
	journal=$(as_admin 'sudo qhost --output json host journal 2>&1') || fail "sudo qhost host journal failed: $journal"
	printf '%s\n' "$journal" >>"$leaks"
	printf '%s' "$journal" | jq -e --arg id "$hp_change" '[.. | objects | select(.id? == $id)][0] | .result == "undone" and .reversible == false' >/dev/null ||
		fail "the journal does not close the undone entry $hp_change: $journal"
	[ "$(prop_state "$hp_id")" = applied ] || fail "the undo changed the state of the proposal $hp_id to $(prop_state "$hp_id")"
	tui_send Escape
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true
	out=$(as_admin 'qhost audit verify 2>&1') || fail "qhost audit verify failed after the proposal: $out"

	step 'the initial password shows in no output, no captured screen, no state of qhost and no system log'
	[ "$(wc -l <"$tui_log")" -gt 40 ] || fail 'too few screens were captured to check'
	if grep -qF -- "$hp_start" "$tui_log" "$leaks"; then fail 'the initial password shows on a captured screen or in an output'; fi
	if grep -qF -- "$hp_login" "$tui_log" "$leaks"; then fail 'the password typed for sudo shows on a captured screen or in an output'; fi
	docker exec "$host" usermod -p '!' "$admin" || fail "cannot lock the password of $admin again"
	if docker exec "$host" grep -rqF -- "$hp_start" /var/lib/qhost-host /var/lib/qhost; then fail 'the initial password reached the state of qhost'; fi
	if docker exec "$host" sh -c 'journalctl --no-pager -q 2>/dev/null' | grep -qF -- "$hp_start"; then fail 'the initial password reached the system log'; fi

	docker exec "$host" sh -c "id $hp_user >/dev/null 2>&1 && userdel -r $hp_user; getent group $hp_group >/dev/null && groupdel $hp_group; rm -rf /home/$hp_user; true"
	as_admin "rm -rf '$hp_keydir'"
	log "scenario: $hp_id proposed $hp_user in $hp_group with a key, the interface approved it as $hp_change and the undo removed the user"
}

# scenario_free_command_proposal proves a proposal of free commands. It is refused while the switch is off. After
# sudo qhost proposal commands enable, the administrator without sudo submits a harmless command, proposal show marks it
# as text of the submitter, qhost proposal approve and host apply point to proposal run, and sudo qhost proposal run
# with the fingerprint and --confirm creates the file as root. The journal holds the commands and cannot be undone, the
# action log names the proposal and the human behind sudo without the command, and with the switch off again the
# next run is refused.
scenario_free_command_proposal() {
	fc_dir=/var/tmp/e2e-free-command
	fc_text="touch $fc_dir/ready"
	docker exec "$host" sh -c "rm -rf '$fc_dir' && mkdir '$fc_dir'" || fail 'cannot prepare the folder of the free command'
	admin_uid=$(docker exec "$host" id -u "$admin")
	# The commands that apply a proposal need a person at a terminal, so they run under a pseudo terminal; -e passes
	# the exit code of the command on. The command must not hold a single quote.
	fc_tty() { as_admin "script -qec '$1' /dev/null"; }
	# The pseudo terminal may echo characters before the output, so a report read with jq goes to a file instead;
	# standard input stays the terminal.
	fc_out=$(as_admin 'mktemp -d') || fail 'cannot create the folder for the report of proposal run'

	step 'a proposal of free commands is refused while the switch is off'
	content=$(jq -nc --arg c "$fc_text" '{commands: [$c], reason: "e2e: leave a marker file"}')
	if out=$(printf '%s' "$content" | as_admin 'qhost --output json proposal submit --kind command 2>&1'); then
		fail "a proposal of free commands was accepted while the switch is off: $out"
	fi
	printf '%s' "$out" | grep -q 'sudo qhost proposal commands enable' || fail "the refusal does not name the switch: $out"
	out=$(as_admin 'qhost --output json proposal commands status 2>&1') || fail "proposal commands status failed: $out"
	printf '%s' "$out" | grep -q '"enabled": *false' || fail "the switch is not off by default: $out"
	if out=$(as_admin 'qhost proposal commands enable 2>&1'); then fail "proposal commands enable worked without sudo: $out"; fi

	step 'sudo qhost proposal commands enable turns the switch on, and the administrator without sudo submits the command'
	out=$(as_admin 'sudo qhost --output json proposal commands enable 2>&1') || fail "sudo qhost proposal commands enable failed: $out"
	out=$(printf '%s' "$content" | as_admin 'qhost --output json proposal submit --kind command 2>&1') || fail "submit --kind command failed: $out"
	fc_id=$(printf '%s' "$out" | sed -n 's/.*"id": *"\(h-[0-9a-f]*\)".*/\1/p' | head -n 1)
	[ -n "$fc_id" ] || fail "proposal submit printed no id: $out"
	out=$(as_admin "qhost proposal show $fc_id 2>&1") || fail "proposal show failed: $out"
	printf '%s' "$out" | grep -qF 'unchecked, no computed effect, no undo' || fail "proposal show lacks the notice: $out"
	printf '%s' "$out" | grep -qF -- "$fc_text" || fail "proposal show lacks the command: $out"
	fc_fp=$(as_admin "qhost --output json proposal show $fc_id" | jq -r .fingerprint)
	[ -n "$fc_fp" ] && [ "$fc_fp" != null ] || fail 'proposal show gave no fingerprint'
	docker exec "$host" test ! -e "$fc_dir/ready" || fail 'submitting the proposal ran the command'

	step 'approve and host apply do not take the proposal, and run runs nothing after a no'
	if out=$(fc_tty "sudo qhost host apply --proposal $fc_id --fingerprint $fc_fp --confirm 2>&1"); then fail "host apply took a proposal of free commands: $out"; fi
	printf '%s' "$out" | grep -qF 'proposal run' || fail "host apply does not point to proposal run: $out"
	if out=$(as_admin "qhost proposal run $fc_id --fingerprint $fc_fp --confirm 2>&1"); then fail "proposal run worked without sudo: $out"; fi
	printf '%s' "$out" | grep -q 'must run as root' || fail "proposal run without sudo gives the wrong refusal: $out"
	if out=$(as_admin "sudo qhost proposal run $fc_id --fingerprint $fc_fp --confirm 2>&1"); then fail "proposal run worked without a terminal: $out"; fi
	printf '%s' "$out" | grep -q 'needs a terminal' || fail "proposal run without a terminal gives the wrong refusal: $out"
	docker exec "$host" test ! -e "$fc_dir/ready" || fail 'proposal run without a terminal created the file'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'sudo qhost proposal run $fc_id --fingerprint $fc_fp; echo run-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for proposal run'
	tui_wait '[y/N]' 60
	tui_type n
	tui_send Enter
	tui_wait 'run-exit=2' 60
	tui_tmux kill-server >/dev/null 2>&1 || true
	if out=$(fc_tty "sudo qhost proposal run $fc_id --fingerprint wrong --confirm 2>&1"); then fail "proposal run took a wrong fingerprint: $out"; fi
	docker exec "$host" test ! -e "$fc_dir/ready" || fail 'a refused run created the file'

	step 'sudo qhost proposal run with the fingerprint and --confirm runs the command as root'
	fc_status=0
	fc_tty "sudo qhost --output json proposal run $fc_id --fingerprint $fc_fp --confirm >$fc_out/run.json 2>/dev/null" || fc_status=$?
	out=$(docker exec "$host" cat "$fc_out/run.json" 2>&1) || fail "the report of proposal run cannot be read: $out"
	[ "$fc_status" -eq 0 ] || fail "proposal run failed with exit code $fc_status: $out"
	docker exec "$host" test -e "$fc_dir/ready" || fail "the file was not created: $out"
	[ "$(docker exec "$host" stat -c %U "$fc_dir/ready")" = root ] || fail 'the command did not run as root'
	fc_journal=$(printf '%s' "$out" | jq -r '.journal_id // empty')
	[ -n "$fc_journal" ] || fail "the report names no journal entry: $out"
	[ "$(prop_state "$fc_id")" = applied ] || fail "the proposal is $(prop_state "$fc_id"), want applied"

	step 'the journal holds the command and refuses the undo, and the action log names the proposal without the command'
	journal=$(as_admin 'sudo qhost --output json host journal 2>&1') || fail "sudo qhost host journal failed: $journal"
	printf '%s' "$journal" | jq -e --arg id "$fc_journal" --argjson uid "$admin_uid" \
		'[.. | objects | select(.id? == $id)][0] | .action == "proposal.run" and .reversible == false and .sudo_uid == $uid' >/dev/null ||
		fail "the journal entry $fc_journal is not the unreversible run of uid $admin_uid: $journal"
	docker exec "$host" cat "/var/lib/qhost-host/journal/$fc_journal.json" | jq -e --argjson uid "$admin_uid" --arg name "$admin" \
		'.submitter_uid == $uid and .submitter_name == $name and (.exits | length) == 1 and .commands[0] == "touch /var/tmp/e2e-free-command/ready"' >/dev/null ||
		fail "the journal file of $fc_journal does not name $admin (uid $admin_uid) as the submitter with the command and its exit code"
	if out=$(as_admin "sudo qhost host undo $fc_journal --confirm 2>&1"); then fail "host undo took the run of free commands: $out"; fi
	printf '%s' "$out" | grep -q 'cannot be undone' || fail "host undo gives the wrong refusal: $out"
	out=$(as_admin 'qhost --output json audit --action host.change --limit 100 2>&1') || fail "qhost audit failed: $out"
	printf '%s' "$out" | grep -qF "proposal.run $fc_journal proposal $fc_id" || fail "qhost audit does not show the run of $fc_id: $out"
	if printf '%s' "$out" | grep -qF -e "$fc_dir" -e touch; then fail "qhost audit shows the command: $out"; fi
	printf '%s' "$out" | tr -d ' \n' | grep -q "\"client_uid\":$admin_uid,\"action\":\"host.change\"" || fail "qhost audit does not name the human behind sudo: $out"

	step 'with the switch off again a new proposal is refused and an open one does not run'
	out=$(printf '%s' "$content" | as_admin 'qhost --output json proposal submit --kind command 2>&1') || fail "submit failed with the switch on: $out"
	fc_id2=$(printf '%s' "$out" | sed -n 's/.*"id": *"\(h-[0-9a-f]*\)".*/\1/p' | head -n 1)
	fc_fp2=$(as_admin "qhost --output json proposal show $fc_id2" | jq -r .fingerprint)
	out=$(as_admin 'sudo qhost --output json proposal commands disable 2>&1') || fail "sudo qhost proposal commands disable failed: $out"
	if out=$(fc_tty "sudo qhost proposal run $fc_id2 --fingerprint $fc_fp2 --confirm 2>&1"); then fail "proposal run worked with the switch off: $out"; fi
	printf '%s' "$out" | grep -qF 'proposal commands enable' || fail "the refusal does not name the switch: $out"
	if printf '%s' "$content" | as_admin 'qhost proposal submit --kind command >/dev/null 2>&1'; then fail 'a proposal was accepted with the switch off'; fi
	as_admin "qhost proposal withdraw $fc_id2 >/dev/null 2>&1" || true
	docker exec "$host" rm -rf "$fc_dir" "$fc_out"
	log "scenario: $fc_id ran as $fc_journal behind the switch and cannot be undone"
}

# scenario_tui_reboot_needed proves the hint of a restart the host needs. With /run/reboot-required and a package
# list in place the Overview names the package and Host > Updates shows it with the button B; B asks with the
# command and the answer n ends it without a restart. The files are removed at the end, so no later step differs. On
# Rocky dnf needs-restarting reports the restart, without a package, once linux-firmware is newer than the boot; a dummy
# package of that name stands in for it.
scenario_tui_reboot_needed() {
	tui_log=$work/tui-reboot-needed-screens.log
	: >"$tui_log"
	case $host_os in
	rocky*)
		rn_pkg=linux-firmware rn_overview='Host restart' rn_updates='Restart needed'
		[ -z "$(package_version "$rn_pkg")" ] || fail "the simulated host has $rn_pkg already"
		docker exec "$host" sh -ec 'd=$(mktemp -d); printf "Name: linux-firmware\nVersion: 1.0\nRelease: 1\nSummary: e2e dummy package\nLicense: MIT\nBuildArch: noarch\n%%description\ne2e dummy package\n%%files\n" >"$d/p.spec"
			rpmbuild -bb --quiet --define "_topdir $d" "$d/p.spec" >/dev/null 2>&1; rpm -i "$d"/RPMS/noarch/*.rpm; rm -rf "$d"' ||
			fail 'cannot install the package that needs a restart'
		;;
	*)
		rn_pkg=e2e-demo-kernel rn_overview=$rn_pkg rn_updates='Restart needed for 1 package'
		docker exec "$host" sh -ec "printf '*** System restart required ***\n' >/run/reboot-required; printf '%s\n' '$rn_pkg' >/run/reboot-required.pkgs" ||
			fail 'cannot make the restart marker'
		;;
	esac

	step 'the Overview names the restart and its package, Host > Updates shows the package and the button'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_wait "Host restart" 15
	tui_has "$rn_overview" || fail "the Overview does not show $rn_overview: $(tui_screen)"
	tui_area host/updates
	tui_wait "$rn_updates" 15
	tui_wait_action 'restart host' 10
	case $host_os in
	rocky*) ;;
	*)
		tui_send p
		tui_wait "- $rn_pkg" 10
		tui_send Enter
		tui_wait_action 'restart host' 10
		;;
	esac

	step 'B asks with the command and n ends it without a restart'
	tui_send B
	tui_wait 'Restart the host?' 10
	tui_has 'shutdown' || fail "the question does not show the command: $(tui_screen)"
	tui_send n
	tui_wait_action 'restart host' 10
	docker exec "$host" test ! -e /run/systemd/shutdown/scheduled || fail 'a restart was scheduled'

	tui_send Escape
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true
	case $host_os in
	rocky*) docker exec "$host" rpm -e "$rn_pkg" || fail "cannot remove $rn_pkg" ;;
	*) docker exec "$host" rm -f /run/reboot-required /run/reboot-required.pkgs ;;
	esac
	log "scenario: the interface showed the restart of $rn_pkg on the Overview and on Updates and cancelled the question of B"
}

# fs_hook_count prints how many signed requests the webhook receiver recorded for the event $1 about the test service
# $2.
fs_hook_count() {
	docker exec "$prefix-hooks" cat /data/requests.jsonl 2>/dev/null | grep -F '"path":"/notify"' |
		grep -F "\"X-Qhost-Event\":\"$1\"" | grep -F '"X-Qhost-Signature":"' | grep -cF -- "\\\"unit\\\":\\\"$2\\\"" || true
}

# fs_overview_clear succeeds when the screen of the interface no longer names the service $1.
fs_overview_clear() {
	! tui_has "$1"
}

# scenario_tui_service_failed proves the report of a failed system service. A channel of the host that selected the
# events of the host hears service-failed at once, once for the failure, and the Overview names the service without
# any deployment. After the service starts again and runs, the channel hears service-recovered and the line leaves
# the Overview. A process ended for lack of memory is not made here: the simulated host is a container whose
# kernel log the root helper cannot read, and the section runs before the root helper is set up, so that case is proven
# by the unit tests with test data.
scenario_tui_service_failed() {
	tui_log=$work/tui-service-failed-screens.log
	: >"$tui_log"
	fs_unit=e2e-failing.service fs_channel=alerts
	docker exec "$host" sh -ec "{ systemctl stop '$fs_unit' >/dev/null 2>&1 || true; }; rm -f '/etc/systemd/system/$fs_unit'
		printf '[Unit]\nDescription=E2e failing test service\n[Service]\nType=oneshot\nExecStart=/bin/false\n' >'/etc/systemd/system/$fs_unit'
		systemctl daemon-reload" || fail "cannot make the test service $fs_unit"

	step 'a channel of the host selects the events of the host, and the host service does not report anything yet'
	out=$(qd_in "$hook_url
$hook_signing_value
" notify add "$fs_channel" --type webhook --events oom-killed,service-failed,service-recovered) || fail "notify add $fs_channel failed: $out"
	qd notify list | grep -q "^$fs_channel .*service-failed" || fail "notify list does not show the events: $(qd notify list)"
	[ "$(fs_hook_count service-failed "$fs_unit")" = 0 ] || fail 'the failure was reported before it happened'

	step 'a service that fails is reported at once and named on the Overview'
	docker exec "$host" systemctl start "$fs_unit" >/dev/null 2>&1 || true
	[ "$(docker exec "$host" systemctl is-failed "$fs_unit")" = failed ] || fail "the test service $fs_unit is not failed"
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	wait_for 'the webhook for the failed service' 90 hook_has /notify service-failed "\\\"unit\\\":\\\"$fs_unit\\\""
	tui_wait 'Failed services' 45
	tui_has "$fs_unit" || fail "the Overview does not name $fs_unit: $(tui_screen)"

	step 'the service runs again: the channel hears the recovery and the Overview drops the line'
	docker exec "$host" sh -ec "sed -i 's|/bin/false|/bin/true|' '/etc/systemd/system/$fs_unit' && systemctl daemon-reload && systemctl start '$fs_unit'" ||
		fail "cannot start $fs_unit again"
	[ "$(docker exec "$host" systemctl is-failed "$fs_unit" || true)" != failed ] || fail "$fs_unit is still failed"
	wait_for 'the webhook for the recovered service' 90 hook_has /notify service-recovered "\\\"unit\\\":\\\"$fs_unit\\\""
	# Other services of the simulated host may stay failed, so only the line of the test service must go.
	tui_wait "$fs_unit" 60 fs_overview_clear
	# Each failure is reported once, however often the host service looked.
	[ "$(fs_hook_count service-failed "$fs_unit")" = 1 ] || fail "the failure was reported $(fs_hook_count service-failed "$fs_unit") times"
	[ "$(fs_hook_count service-recovered "$fs_unit")" = 1 ] || fail "the recovery was reported $(fs_hook_count service-recovered "$fs_unit") times"

	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true
	docker exec "$host" sh -ec "{ systemctl stop '$fs_unit' >/dev/null 2>&1 || true; }; rm -f '/etc/systemd/system/$fs_unit'; systemctl daemon-reload; systemctl reset-failed '$fs_unit' >/dev/null 2>&1 || true"
	out=$(qd notify remove "$fs_channel" --yes) || fail "notify remove $fs_channel failed: $out"
	log "scenario: $fs_unit failed and the channel of the host and the Overview heard of it once, then of its recovery"
}

# tl_failed succeeds when the journal holds the failure of the transient unit $tl_unit.
tl_failed() {
	docker exec "$host" journalctl --no-pager -q -u "$tl_unit" | grep -q 'Failed with result'
}

# tl_only_unit succeeds when every entry row of the full view, a row with a time to the second, names $tl_unit,
# and there is at least one.
tl_only_unit() {
	tl_rows=$(tui_screen | grep -E '20[0-9]{2}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2}:[0-9]{2}')
	[ -n "$tl_rows" ] && ! printf '%s\n' "$tl_rows" | grep -vqF -- "$tl_unit"
}

# scenario_tui_logs proves the page Logs of Monitoring. A transient unit with an invented name ends with exit 1 at
# once, so the journal holds its failure. The interface without sudo shows nothing of the journal before R, which
# reads it through sudo qhost logs. The summary groups the failure under the unit with the explanation of a failed
# service, and enter on its row shows the full view filtered to the unit, whose rows all name it.
scenario_tui_logs() {
	tui_log=$work/tui-logs-screens.log
	: >"$tui_log"
	tl_unit=e2e-logs-failing.service
	docker exec "$host" sh -c "systemctl reset-failed '$tl_unit' >/dev/null 2>&1; systemd-run -q --unit='$tl_unit' /bin/false" || true
	wait_for "the failure of $tl_unit in the journal" 30 tl_failed

	step 'Monitoring > Logs reads the system log only on R, through sudo qhost logs, and explains the failed unit'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area monitoring/logs
	tui_wait 'reads it with sudo' 10
	tui_has "$tl_unit" && fail "the page shows the journal before R: $(tui_screen)"
	tui_send R
	tui_wait "$tl_unit" 60
	tui_send /
	tui_type "$tl_unit"
	tui_send Enter
	tui_wait 'A service failed' 10
	tui_has 'systemd started or ran a service' || fail "the page does not explain the failed service: $(tui_screen)"

	step 'enter shows the full view filtered to the unit, and every entry names it'
	tui_send Enter
	tui_wait "--service=$tl_unit" 60
	tui_wait 'the entries of the unit only' 10 tl_only_unit
	tui_send Escape
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true
	docker exec "$host" systemctl reset-failed "$tl_unit" >/dev/null 2>&1 || true
	log "scenario: the failure of $tl_unit showed on Monitoring > Logs with its explanation, and its filter showed only it"
}

# scenario_tui_usage proves the page Usage of Monitoring: it opens on the CPU chart, and a click on the memory
# value of the usage line under the header opens it with the memory chart, also from another page.
scenario_tui_usage() {
	tui_log=$work/tui-usage-screens.log
	: >"$tui_log"
	step 'Monitoring > Usage draws the load, and a click on a value of the usage line opens it with that value'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area monitoring/usage
	tui_wait '[CPU]' 10
	tui_area monitoring/logs
	tui_wait 'R ' 30
	cell=$(tui_screen | LC_ALL=C awk 'NR == 2 { if (i = index($0, "R ")) { p = substr($0, 1, i - 1); gsub(/[\200-\277]/, "", p); print length(p) + 1, NR } }')
	[ -n "$cell" ] || fail "the usage line shows no memory value: $(tui_screen)"
	set -- $cell
	tui_send -l "$(printf '\033[<0;%d;%dM\033[<0;%d;%dm' "$1" "$2" "$1" "$2")"
	tui_wait '[Memory]' 10
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true
	log 'scenario: Monitoring > Usage opened, and the memory value of the usage line led to its chart'
}

# tn_tab_has_network succeeds when the tab line of the interface offers the Network area.
tn_tab_has_network() {
	tui_screen | grep -F -- "$tui_icon_overview Overview" | grep -qF -- Network
}

# tn_network_without opens the Network area, which every host offers with the panel of the hub of the own VPN, waits
# until that panel is read (no hub on this host) and succeeds when the page does not show the text $1.
tn_network_without() {
	tui_area network
	tui_wait 'not set up' 15
	! tui_has "$1"
}

# tn_start starts the interface in a terminal and waits for the Overview.
tn_start() {
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 140 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
}

# tn_stop leaves the interface.
tn_stop() {
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true
}

# scenario_tui_network proves the recipe tailscale and the Network area. The package source of Tailscale cannot be
# reached from the simulated host, so the package tailscale of the local source (see base.Dockerfile) stands in for the
# client: a script that answers 'status --json' from a state file with made-up values, and a unit that only sleeps. The
# recipe installs it without an auth key, as on a host that is signed in later. Before that the Network area, which every
# host has, shows no panel of Tailscale. After it the area says that the host is not signed in and names the command to
# sign in; with the state file at Running the same page shows the made-up name, network and address. Removing the recipe
# takes the panel away again. That
# the sign-in itself works is proven by the unit tests, since it needs a control server.
scenario_tui_network() {
	case $host_os in
	rocky*)
		log 'scenario: the stand-in for Tailscale is a package of the Debian host; the section tailscale covers the recipe on this host'
		return 0
		;;
	esac
	tui_log=$work/tui-network-screens.log
	: >"$tui_log"
	tn_state=/var/lib/qhost-e2e/tailscale-state
	docker exec "$host" sh -c "rm -f '$tn_state' /etc/qhost/recipes.json"

	step 'on a host without Tailscale the Network area is offered and shows no panel of Tailscale'
	tn_start
	tn_tab_has_network || fail "the tab line lacks Network, which every host offers: $(tui_screen)"
	tn_network_without Tailscale || fail "the Network area shows Tailscale on a host without it: $(tui_screen)"
	tn_stop

	step 'sudo qhost software install tailscale installs the client from the package source, the recipe stays unsigned'
	packages_provide_updates || fail 'cannot refresh the local package source'
	out=$(as_admin 'sudo qhost software install tailscale --confirm 2>&1') || fail "software install tailscale failed: $out"
	[ -n "$(package_version tailscale)" ] || fail "tailscale is not installed after software install: $out"
	[ "$(docker exec "$host" systemctl is-active tailscaled.service)" = active ] || fail 'tailscaled.service is not active after software install'
	docker exec "$host" test -e /etc/apt/sources.list.d/qhost-tailscale.sources || fail 'the package source of Tailscale was not written'

	step 'the Network area says that the host is not signed in and names where to sign it in'
	tn_start
	tui_area network
	tui_wait 'has not joined a network yet' 15
	tui_screen | sed 's/│//g' | tr '\n' ' ' | tr -s ' ' | grep -qF 'Software > Recipes' ||
		fail "the page does not name where to sign it in: $(tui_screen)"

	step 'with the client signed in the same page shows its name, network and address'
	docker exec "$host" sh -c "printf 'Running\n' >'$tn_state'" || fail 'cannot set the state of the stand-in client'
	tui_send R
	tui_wait 'e2e-host.example.ts.net' 15
	tui_has '100.64.0.1' || fail "the page does not show the address: $(tui_screen)"
	tui_has 'connected' || fail "the page does not say connected: $(tui_screen)"
	tn_stop

	step 'software remove takes the client away and with it its panel of the Network area'
	out=$(as_admin 'sudo qhost software remove tailscale --confirm 2>&1') || fail "software remove tailscale failed: $out"
	[ -z "$(package_version tailscale)" ] || fail 'tailscale is still installed after software remove'
	tn_start
	tn_network_without Tailscale || fail "the Network area still shows Tailscale after the removal: $(tui_screen)"
	tn_stop

	docker exec "$host" sh -c "rm -f '$tn_state' /etc/qhost/recipes.json"
	packages_reset_updates || fail 'cannot reset the package source'
	log 'scenario: the recipe tailscale installed the stand-in client and the Network area showed it unsigned and signed in'
}

# ta_row_has succeeds when the row of the domain $1 in the list of the tab Addresses shows the text $2.
ta_row_has() {
	tui_screen | grep -F -- "$1" | grep -qF -- "$2"
}

# ta_ready succeeds when the row of the domain ta_want_domain shows the text ta_want_text; tui_wait passes only one
# argument to its test, so the pair is kept in variables.
ta_ready() {
	ta_row_has "$ta_want_domain" "$ta_want_text"
}

# scenario_tui_addresses proves the tab Addresses of Network and qhost network show. The host has the alias
# self.qhoste2e.test in the DNS of the test network, which points to its own address; registry.qhoste2e.test points to
# another container. Both are entered by hand with sudo qhost network domain add (without --confirm nothing changes). The
# tab shows the first as pointing here and the second as pointing elsewhere, the public address as not asked, since the
# lookup of it is off until turned on, and qhost network show says the same as JSON. The Overview names the domain that
# points elsewhere. Removing the domains and the file leaves the host as it was: the section sets no DNS record, and
# qhost sets none either.
scenario_tui_addresses() {
	tui_log=$work/tui-addresses-screens.log
	: >"$tui_log"
	ta_self=self.$domain ta_other=registry.$domain
	docker exec "$host" rm -f /etc/qhost/network.json

	step 'sudo qhost network domain add without --confirm changes nothing, with --confirm the two domains are kept'
	if out=$(as_admin "sudo qhost network domain add $ta_self 2>&1"); then
		fail "network domain add without --confirm succeeded: $out"
	else
		rc=$?
		[ "$rc" -eq 2 ] || fail "network domain add without --confirm ended with the code $rc, want 2: $out"
	fi
	docker exec "$host" test ! -e /etc/qhost/network.json || fail 'network domain add without --confirm wrote the state file'
	for d in "$ta_self" "$ta_other"; do
		out=$(as_admin "sudo qhost network domain add $d --confirm 2>&1") || fail "network domain add $d failed: $out"
	done

	step 'qhost network show says that the first domain points here, the second elsewhere, and asks no public address'
	out=$(as_admin 'qhost --output json network show 2>&1') || fail "qhost network show failed: $out"
	printf '%s' "$out" | jq -e --arg s "$ta_self" --arg o "$ta_other" '
		.public_lookup == false and
		((.domains[] | select(.domain == $s) | .dns) == "here") and
		((.domains[] | select(.domain == $o) | .dns) == "elsewhere") and
		(.interfaces | map(.addresses | length) | add) > 0' >/dev/null || fail "qhost network show does not tell the domains apart: $out"

	step 'the tab Addresses shows both domains, the public address as not asked, and the Overview names the domain that points elsewhere'
	tn_start
	tui_area network/addresses
	ta_want_domain=$ta_self ta_want_text='points here'
	tui_wait "the row of $ta_self with '$ta_want_text'" 20 ta_ready
	ta_want_domain=$ta_other ta_want_text='points elsewhere'
	tui_wait "the row of $ta_other with '$ta_want_text'" 20 ta_ready
	tui_has 'does not ask for the public address' || fail "the page does not say that the public address is not asked: $(tui_screen)"
	tui_area overview
	ta_want_domain=$ta_other ta_want_text='DNS elsewhere'
	tui_wait "the line of $ta_other with '$ta_want_text' on the Overview" 10 ta_ready
	tui_screen | grep -F -- "$ta_self" | grep -qF -- 'DNS' && fail "the Overview names $ta_self, which points here: $(tui_screen)"
	tn_stop

	step 'removing the domains leaves the host as it was'
	for d in "$ta_self" "$ta_other"; do
		out=$(as_admin "sudo qhost network domain remove $d --confirm 2>&1") || fail "network domain remove $d failed: $out"
	done
	docker exec "$host" rm -f /etc/qhost/network.json
	log 'scenario: the tab Addresses showed the domain that points here and the one that points elsewhere, and the public address as not asked'
}

# tsw_row_has succeeds when the row of the test recipe in the list of Software shows the state $1.
tsw_row_has() {
	tui_screen | grep -F -- 'Test tool' | grep -qF -- "$1"
}

# tsw_offer_release puts an invented release $1 into the releases fake, enough to be listed and not to be installed.
tsw_offer_release() {
	docker exec "${prefix:-}-releases" sh -c "mkdir -p /srv/releases/$1 && cd /srv/releases/$1 &&
		touch qhost_$1_linux_$(host_arch).tar.gz checksums.txt $signature_asset" || fail "cannot offer the release $1"
}

# scenario_tui_software proves the main point Software with the test recipe: the list shows it as missing, I opens
# the form of its settings, ctrl+s the question with the settings and the commands, y runs the install through the root
# hook and the row then shows it as installed. d asks to remove it, and the row shows it as missing again.
# With a newer release both the command line and the interface name it before they install. The token,
# a secret, stays empty, since it needs the vault.
scenario_tui_software() {
	tui_log=$work/tui-software-screens.log
	: >"$tui_log"
	docker exec "$host" sh -c 'rm -f /etc/qhost/recipes.json /etc/default/qhost-test-tool'
	packages_provide_updates || fail 'cannot refresh the local package source'

	step 'the main point Software lists the test recipe as missing'
	tn_start
	tui_area software
	tui_wait 'Test tool' 15
	tui_walk_down 'the row of the test recipe' grep -Eq '(^|[│║] )> Test tool '
	tui_wait missing 10 tsw_row_has

	step 'I opens the settings, ctrl+s asks with the settings and the commands, y installs the package'
	tui_send I
	tui_wait 'Settings of Test tool' 10
	tui_has 'Greeting' || fail "the form lacks the greeting: $(tui_screen)"
	tui_send C-s
	tui_wait 'Install Test tool?' 10
	tui_has 'greeting=hello' || fail "the question does not show the greeting: $(tui_screen)"
	tui_has 'mode=quiet' || fail "the question does not show the mode: $(tui_screen)"
	tui_send y
	tui_wait 'Done: Install Test tool?' 60
	tui_send Enter
	tui_wait installed 15 tsw_row_has
	[ -n "$(package_version "$test_recipe_package")" ] || fail "$test_recipe_package is not installed after the install of the interface"
	docker exec "$host" grep -qx 'greeting = hello' /etc/default/qhost-test-tool || fail 'the settings file lacks the greeting of the form'
	[ "$(software_status)" = installed ] || fail "software list shows $(software_status) after the install of the interface, want installed"

	step 'd asks to remove the recipe, y removes the package and the row shows it as missing'
	tui_send d
	tui_wait 'Remove Test tool?' 10
	tui_send y
	tui_wait 'Done: Remove Test tool?' 60
	tui_send Enter
	tui_wait missing 15 tsw_row_has
	[ -z "$(package_version "$test_recipe_package")" ] || fail "$test_recipe_package is still installed after the removal of the interface"
	[ "$(software_status)" = missing ] || fail "software list shows $(software_status) after the removal of the interface, want missing"
	tn_stop

	step 'with a newer release the command line names it and the interface asks first; install anyway installs'
	tsw_offer_release v9.0.0
	out=$(as_admin 'sudo qhost software install test-tool 2>&1 || true')
	printf '%s' "$out" | grep -q 'hint: qhost v9.0.0 is available' || fail "software install does not name the newer release: $out"
	tn_start
	tui_area software
	tui_walk_down 'the row of the test recipe' grep -Eq '(^|[│║] )> Test tool '
	tui_send I
	tui_wait 'Settings of Test tool' 10
	tui_send C-s
	tui_wait 'Install Test tool?' 10
	tui_send y
	tui_wait 'Qatlas Host v9.0.0 is available' 15
	tui_send i
	tui_wait 'Done: Install Test tool?' 60
	tui_send Enter
	[ -n "$(package_version "$test_recipe_package")" ] || fail "$test_recipe_package is not installed after install anyway"
	tn_stop
	docker exec "${prefix:-}-releases" rm -rf /srv/releases/v9.0.0 || fail 'cannot take the invented release back'
	as_admin 'sudo qhost software remove test-tool --confirm 2>&1' >/dev/null || fail 'cannot remove the test recipe'

	docker exec "$host" sh -c 'rm -f /etc/qhost/recipes.json /etc/default/qhost-test-tool'
	packages_reset_updates || fail 'cannot reset the package source'
	log 'scenario: the main point Software installed and removed the test recipe through its form and the question'
}

# scenario_tui_netbird proves the recipe netbird and its panel of the Network area. The build of the test release has the
# image of the test stack in place of the NetBird client, so no real client is pulled and there is no management server:
# the container only runs. The recipe installs the stack without a setup key. The page then says in words that the host
# has no address in the NetBird network yet and names the command that gives the key, with the default management server.
# The key, made at run time, goes to secrets.env of the stack through configure and is neither in Git nor on the screen.
# A dummy interface wt0 with a made-up address stands in for the connection, and the page shows the address; a recipe that
# is installed again while the interface has an address is refused. Removing the stack and the interface takes the panel away.
scenario_tui_netbird() {
	tui_log=$work/tui-netbird-screens.log
	: >"$tui_log"
	nb_dir=/srv/qhost/stacks/netbird
	docker exec "$host" sh -c "rm -f /etc/qhost/recipes.json; ip link del wt0 2>/dev/null || true"
	# binding /srv/qhost/stacks writes the stack folders drop-in of the deploy service, and source remove keeps the
	# folder in it; the unit puts it back as it found it, so later sections see the host as before
	nb_dropin=/etc/systemd/system/qhost-deploy.service.d/10-stack-folders.conf
	nb_dropin_saved=$work/netbird-stack-folders.conf
	rm -f "$nb_dropin_saved"
	if docker exec "$host" test -e "$nb_dropin"; then docker exec "$host" cat "$nb_dropin" >"$nb_dropin_saved" || fail 'cannot keep the stack folders drop-in'; fi

	step 'on a host without NetBird the Network area shows no panel of NetBird'
	tn_start
	tn_network_without NetBird || fail "the Network area shows NetBird on a host without it: $(tui_screen)"
	tn_stop

	step 'software install netbird writes the stack without a key and the client container starts'
	out=$(as_admin 'sudo qhost software install netbird --confirm 2>&1') || fail "software install netbird failed: $out"
	docker exec "$host" grep -q '^MANAGEMENT_URL=https://api.netbird.io$' "$nb_dir/.env" || fail 'the default management server is not in the .env of the stack'
	docker exec "$host" grep -q 'network_mode: host' "$nb_dir/compose.yaml" || fail 'the stack does not use the network of the host'
	wait_for 'the NetBird client container to run' 180 nb_running
	nb_module=/etc/modules-load.d/qhost-wireguard.conf
	if [ "$host_os" = rocky9 ]; then
		docker exec "$host" grep -qx wireguard "$nb_module" || fail 'the recipe did not write the file that loads the WireGuard module'
		docker exec "$host" grep -qx -e '-- wireguard' /var/log/e2e-modprobe || fail 'the recipe did not load the WireGuard module'
	else
		docker exec "$host" test ! -e "$nb_module" || fail "the recipe wrote $nb_module on the host $host_os"
	fi

	step 'the Network area says that the host is not connected and names where to give the setup key'
	tn_start
	tui_area network
	tui_wait 'not connected' 15
	tui_screen | sed 's/│//g' | tr '\n' ' ' | tr -s ' ' | grep -qF 'Software > Recipes' ||
		fail "the page does not name where to give the key: $(tui_screen)"
	tui_has 'https://api.netbird.io' || fail "the page does not name the management server: $(tui_screen)"
	tn_stop

	step 'the setup key reaches secrets.env of the stack, never Git and never the screen'
	nb_key=e2e-setup-key-$(date +%s)
	out=$(as_admin "printf '{\"setup-key\":\"%s\"}' '$nb_key' | sudo qhost software configure netbird --secrets-stdin --confirm 2>&1") ||
		fail "software configure netbird failed: $out"
	printf '%s' "$out" | grep -q "$nb_key" && fail 'the setup key is in the output of configure'
	# the deploy service writes a value in single quotes, as Compose reads it verbatim
	docker exec "$host" grep -qx "SETUP_KEY='$nb_key'" "$nb_dir/secrets.env" || fail 'the setup key did not reach secrets.env of the stack'
	docker exec "$host" git -C /srv/qhost/stacks log -p | grep -q "$nb_key" && fail 'the setup key is in the history of the stack source'
	docker exec "$host" grep -rq "$nb_key" /var/log/qhost 2>/dev/null && fail 'the setup key is in a log of qhost'
	wait_for 'the NetBird client container to run again' 180 nb_running
	tn_start
	tui_area network
	tui_wait 'not connected' 15
	tui_has "$nb_key" && fail 'the setup key is on the screen'

	step 'with an address on the interface the page shows it and a second install is refused'
	docker exec "$host" sh -c 'ip link add wt0 type dummy && ip addr add 100.64.0.7/32 dev wt0 && ip link set wt0 up' || fail 'cannot make the stand-in interface'
	tui_send R
	tui_wait '100.64.0.7' 15
	tui_has 'connected' || fail "the page does not say connected: $(tui_screen)"
	tn_stop
	if out=$(as_admin 'sudo qhost software install netbird --confirm 2>&1'); then fail "a second install succeeded: $out"; fi

	step 'software remove stops the stack, and with the interface gone the panel of NetBird goes too'
	# the configure above rolled the stack out again, and a stop waits for no run
	wait_for 'the run of the stack netbird to end' 180 stack_free netbird
	out=$(as_admin 'sudo qhost software remove netbird --confirm 2>&1') || fail "software remove netbird failed: $out"
	docker exec "$host" sh -c 'ip link del wt0'
	docker exec "$host" test ! -e "$nb_module" || fail "the removal left $nb_module"
	wait_for 'no NetBird client container to run' 120 nb_stopped
	docker exec "$host" test -e "$nb_dir/secrets.env" || fail 'the removal deleted secrets.env, which is data of the stack'
	tn_start
	tn_network_without NetBird || fail "the Network area still shows NetBird after the removal: $(tui_screen)"
	tn_stop

	docker exec "$host" docker compose -p netbird down --remove-orphans -v >/dev/null 2>&1 || true
	out=$(qd --output json source remove /srv/qhost/stacks --yes) || fail "source remove of /srv/qhost/stacks failed: $out"
	docker exec "$host" sh -c "rm -rf /srv/qhost; rm -f /etc/qhost/recipes.json"
	if [ -e "$nb_dropin_saved" ]; then
		docker exec -i "$host" sh -c "cat >'$nb_dropin'" <"$nb_dropin_saved" || fail 'cannot put the stack folders drop-in back'
	else
		docker exec "$host" rm -f "$nb_dropin" || fail 'cannot remove the stack folders drop-in'
	fi
	docker exec "$host" systemctl daemon-reload || fail 'systemctl daemon-reload failed'
	log 'scenario: the recipe netbird ran the stand-in client, the Network area showed it unconnected and connected, and the key stayed in secrets.env'
}

# nb_running succeeds when a container of the stack netbird runs, nb_stopped when none does.
nb_running() { [ -n "$(docker exec "$host" docker ps -q --filter label=com.docker.compose.project=netbird)" ]; }
nb_stopped() { ! nb_running; }

# ssh_methods prints the login methods the SSH server offers the administrator, as the client sees them before it
# tries any: "none" is the one method that always fails and makes the server list what it accepts.
ssh_methods() {
	as_admin "ssh -o PreferredAuthentications=none -o BatchMode=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
		-o LogLevel=DEBUG1 $admin@127.0.0.1 true 2>&1 | sed -n 's/.*Authentications that can continue: //p' | head -n 1" | tr -d '\r '
}

# ssh_password_offered succeeds when the server offers the password.
ssh_password_offered() { ssh_methods | grep -q password; }

# ssh_dropin_gone succeeds when the drop-in of the hardening is not there.
ssh_dropin_gone() { ! docker exec "$host" test -e /etc/ssh/sshd_config.d/00-qhost-hardening.conf; }

# ssh_key_login succeeds when the key $1 logs the administrator in.
ssh_key_login() {
	docker exec -u "$admin" "$host" ssh -i "$1" -o IdentitiesOnly=yes -o BatchMode=yes -o StrictHostKeyChecking=no \
		-o UserKnownHostsFile=/dev/null -o LogLevel=ERROR "$admin@127.0.0.1" true </dev/null
}

# scenario_ssh_harden proves the hardening of SSH: sudo qhost host apply ssh.harden with a deadline of one minute
# writes the drop-in, after which the server offers keys only (no password, no keyboard-interactive login) and a
# key still logs in. Nobody confirms, so the root helper takes the hardening back at the deadline: the drop-in is
# gone, the password is offered again and the journal shows the change as undone. The same happens to a hardening whose
# process is killed after it wrote the drop-in and before it finished.
scenario_ssh_harden() {
	sh_dir=/home/$admin/.e2e-ssh-harden
	as_admin "rm -rf '$sh_dir' && mkdir '$sh_dir' && ssh-keygen -q -t ed25519 -N '' -C e2e-ssh-harden -f '$sh_dir/key' &&
		mkdir -p ~/.ssh && cat '$sh_dir/key.pub' >>~/.ssh/authorized_keys" || fail 'cannot make the login key'

	step 'before the hardening the server offers the password'
	out=$(ssh_methods)
	printf '%s' "$out" | grep -q 'password' || fail "the server does not offer the password before the hardening: $out"

	step 'ssh.harden with a deadline writes the drop-in and the server then offers keys only'
	out=$(as_admin 'sudo qhost --output json host apply ssh.harden --revert-after 1m --confirm 2>&1') || fail "host apply ssh.harden failed: $out"
	flat=$(printf '%s' "$out" | tr -d ' \n')
	sh_id=$(json_value "$flat" journal_id)
	[ -n "$sh_id" ] || fail "host apply reports no journal entry: $out"
	printf '%s' "$flat" | grep -q '"result":"applied"' || fail "ssh.harden was not applied: $out"
	printf '%s' "$flat" | grep -q '"revert_at":"20' || fail "ssh.harden reports no deadline: $out"
	docker exec "$host" grep -qx 'PasswordAuthentication no' /etc/ssh/sshd_config.d/00-qhost-hardening.conf || fail 'the drop-in lacks PasswordAuthentication no'
	# The SSH server of the RHEL family also offers the Kerberos logins of GSSAPI, which need no password of the host.
	out=$(ssh_methods | tr ',' '\n' | grep -v '^gssapi-' | paste -sd , -)
	[ "$out" = publickey ] || fail "the server offers $out after the hardening, not only publickey"
	docker exec "$host" sshd -T | grep -qx 'permitrootlogin no' || fail 'sshd -T does not report permitrootlogin no'

	step 'the key still logs in'
	ssh_key_login "$sh_dir/key" || fail 'the key does not log in after the hardening'

	step 'nobody confirms: the root helper takes the hardening back at the deadline'
	wait_for 'the hardening to be taken back' 150 ssh_dropin_gone
	wait_for 'the server to offer the password again' 30 ssh_password_offered
	wait_for "the journal to show $sh_id as undone" 30 journal_undone "$sh_id"

	# On Rocky Linux sleep is a script of coreutils, so only the end of its command line is the same everywhere.
	step 'ssh.harden is killed while it reloads SSH: the root helper takes it back at the deadline all the same'
	sh_hold=/run/systemd/system/$(ssh_unit).service.d/e2e-hold.conf
	docker exec "$host" sh -ec "mkdir -p '${sh_hold%/*}'; printf '[Service]\nExecReload=\nExecReload=/bin/sleep 613\n' >'$sh_hold'; systemctl daemon-reload" ||
		fail 'cannot make the reload of SSH wait'
	docker exec -d -u "$admin" "$host" sudo qhost host apply ssh.harden --revert-after 1m --confirm || fail 'cannot start ssh.harden'
	wait_for 'ssh.harden to reload SSH' 60 docker exec "$host" pgrep -f 'sleep 613'
	docker exec "$host" pkill -KILL -f '^(sudo )?(/usr/local/bin/)?qhost host apply ssh.harden' || fail 'cannot kill ssh.harden'
	docker exec "$host" sh -ec "rm '$sh_hold'; rmdir --ignore-fail-on-non-empty '${sh_hold%/*}'; systemctl daemon-reload; pkill -f 'slee[p] 613'" ||
		fail 'cannot let SSH reload again'
	if ssh_dropin_gone; then fail 'the drop-in is not there after ssh.harden was killed'; fi
	sh_cut=$(as_admin 'sudo qhost --output json host journal' | jq -r '[.. | objects | select(.action? == "ssh.harden" and .result? == "pending")][0].id // empty')
	[ -n "$sh_cut" ] || fail 'the journal does not show the killed ssh.harden as pending'
	wait_for 'the killed hardening to be taken back' 150 ssh_dropin_gone
	wait_for 'the server to offer the password again' 30 ssh_password_offered
	wait_for "the journal to show $sh_cut as undone" 30 journal_undone "$sh_cut"

	as_admin "sed -i '/e2e-ssh-harden/d' ~/.ssh/authorized_keys; [ -s ~/.ssh/authorized_keys ] || rm -f ~/.ssh/authorized_keys; rm -rf '$sh_dir'"
	log "scenario: ssh.harden left keys only, the key logged in, and $sh_id was taken back at its deadline without a confirmation, as was $sh_cut, which was killed"
}

# ssh_port_listens succeeds when something on the host listens on the TCP port $1, ssh_port_closed when nothing does.
ssh_port_listens() { docker exec "$host" ss -Hltn "sport = :$1" | grep -q .; }
ssh_port_closed() { ! ssh_port_listens "$1"; }

# ssh_port_ufw_has succeeds when ufw status lists a rule for the TCP port $1.
ssh_port_ufw_has() { docker exec "$host" ufw status | grep -Eq "^$1/tcp[[:space:]]"; }

# ssh_port_login runs the command $3 with a terminal in a new SSH login of the administrator with the key $1 on the
# port $2 and prints what it wrote.
ssh_port_login() {
	docker exec -u "$admin" "$host" ssh -tt -p "$2" -i "$1" -o IdentitiesOnly=yes -o BatchMode=yes -o StrictHostKeyChecking=no \
		-o UserKnownHostsFile=/dev/null -o LogLevel=ERROR "$admin@127.0.0.1" "$3" </dev/null 2>&1
}

# scenario_ssh_port proves the move of SSH to another port on Debian, where ssh.service runs SSH, with ufw turned on:
# qhost host ssh suggests a port, firewall.open lets it and port 22 in, and ssh.port with a deadline of one minute lets
# SSH listen on both. Nobody confirms, so the root helper takes the change back at the deadline: only port 22 listens
# and the drop-in is gone. A second ssh.port shows in host ssh as the change that waits; a new login on port 22 cannot
# confirm it, one on the new port confirms it and runs ssh.port-finish, after which only the new port listens, and
# firewall.close closes port 22 in ufw. The scenario drives the host with docker exec, so losing port 22 cuts off no
# step; it puts SSH back on port 22, closes the new port and turns ufw off again.
scenario_ssh_port() {
	case $host_os in
	rocky*)
		log 'scenario: the section firewalld covers ssh.port on this host'
		return 0
		;;
	esac
	sp_dir=/home/$admin/.e2e-ssh-port sp_conf=/etc/ssh/sshd_config.d/00-qhost-port.conf
	as_admin "rm -rf '$sp_dir' && mkdir '$sp_dir' && ssh-keygen -q -t ed25519 -N '' -C e2e-ssh-port -f '$sp_dir/key' &&
		mkdir -p ~/.ssh && cat '$sp_dir/key.pub' >>~/.ssh/authorized_keys" || fail 'cannot make the login key'
	sp_ufw_was=$(docker exec "$host" sh -c 'ufw status | head -n 1')
	docker exec "$host" ufw --force enable >/dev/null 2>&1 || fail 'ufw could not be turned on on the simulated host'

	step 'host ssh suggests a free port, and firewall.open lets it and port 22 in through ufw'
	out=$(as_admin 'sudo qhost --output json host ssh 2>&1') || fail "host ssh failed: $out"
	printf '%s' "$out" | jq -e '.ports == ["22"] and .ufw_leads == true and .port_trial == 0' >/dev/null ||
		fail "host ssh does not report SSH on port 22 alone, ufw leading and no change waiting: $out"
	sp_port=$(printf '%s' "$out" | jq -r .suggested_port)
	[ "$sp_port" -ge 10000 ] && [ "$sp_port" -le 32767 ] || fail "host ssh suggests no port between 10000 and 32767: $out"
	for p in 22 "$sp_port"; do
		out=$(as_admin "sudo qhost host apply firewall.open $p tcp 'SSH server' --confirm 2>&1") || fail "firewall.open $p failed: $out"
	done

	step "ssh.port $sp_port with a deadline of one minute lets SSH listen on port 22 and $sp_port"
	out=$(as_admin "sudo qhost --output json host apply ssh.port $sp_port --revert-after 1m --confirm 2>&1") || fail "host apply ssh.port failed: $out"
	flat=$(printf '%s' "$out" | tr -d ' \n')
	sp_id=$(json_value "$flat" journal_id)
	[ -n "$sp_id" ] || fail "host apply reports no journal entry: $out"
	printf '%s' "$flat" | grep -q '"revert_at":"20' || fail "ssh.port reports no deadline: $out"
	docker exec "$host" grep -qx "Port $sp_port" "$sp_conf" || fail "the drop-in lacks Port $sp_port"
	wait_for "SSH to listen on port $sp_port" 10 ssh_port_listens "$sp_port"
	ssh_port_listens 22 || fail 'SSH no longer listens on port 22 during the trial'

	step 'nobody confirms: the root helper takes the change back at the deadline, and only port 22 listens'
	wait_for 'the change of the port to be taken back' 150 ssh_port_closed "$sp_port"
	wait_for "the journal to show $sp_id as undone" 30 journal_undone "$sp_id"
	ssh_port_listens 22 || fail 'SSH does not listen on port 22 after the take-back'
	if docker exec "$host" test -e "$sp_conf"; then fail "the take-back left $sp_conf"; fi

	step 'a second ssh.port waits for its confirmation, which a new login on port 22 cannot give'
	out=$(as_admin "sudo qhost --output json host apply ssh.port $sp_port --revert-after 5m --confirm 2>&1") || fail "the second ssh.port failed: $out"
	sp_id=$(json_value "$(printf '%s' "$out" | tr -d ' \n')" journal_id)
	[ -n "$sp_id" ] || fail "host apply reports no journal entry: $out"
	wait_for "SSH to listen on port $sp_port" 10 ssh_port_listens "$sp_port"
	out=$(as_admin 'sudo qhost --output json host ssh 2>&1') || fail "host ssh failed: $out"
	printf '%s' "$out" | jq -e --arg id "$sp_id" --argjson p "$sp_port" '(.ports | length) == 2 and .port_trial == $p and .port_trial_id == $id' >/dev/null ||
		fail "host ssh does not report both ports and $sp_id as the change that waits: $out"
	# The confirmation needs a login that began after the change; the start of a login is known to the second.
	sleep 2
	if out=$(ssh_port_login "$sp_dir/key" 22 "sudo qhost host confirm $sp_id"); then fail "a login on port 22 confirmed the change of the port: $out"; fi
	printf '%s' "$out" | tr '\r\n' '  ' | tr -s ' ' | grep -q 'came in on port 22' || fail "the refusal does not name the port of the login: $out"

	step "a new login on port $sp_port confirms the change and finishes the move there"
	out=$(ssh_port_login "$sp_dir/key" "$sp_port" "sudo qhost --output json host confirm $sp_id && sudo qhost --output json host apply ssh.port-finish $sp_port --confirm") ||
		fail "the confirmation and ssh.port-finish in a login on port $sp_port failed: $out"
	printf '%s' "$out" | tr -d ' \r\n' | grep -q "\"journal_id\":\"$sp_id\"" || fail "the confirmation does not name $sp_id: $out"
	wait_for 'SSH to leave port 22' 10 ssh_port_closed 22
	ssh_port_listens "$sp_port" || fail "SSH does not listen on port $sp_port after ssh.port-finish"
	docker exec "$host" grep -qx "Port $sp_port" "$sp_conf" || fail "the drop-in lacks Port $sp_port after ssh.port-finish"
	if docker exec "$host" grep -qx 'Port 22' "$sp_conf"; then fail 'the drop-in still names port 22 after ssh.port-finish'; fi

	step "firewall.close closes port 22 in ufw, and the key still logs in on port $sp_port"
	out=$(as_admin 'sudo qhost host apply firewall.close 22 tcp --confirm 2>&1') || fail "firewall.close 22 failed: $out"
	if ssh_port_ufw_has 22; then fail "ufw still lets port 22 in: $(docker exec "$host" ufw status)"; fi
	ssh_port_ufw_has "$sp_port" || fail "ufw no longer lets port $sp_port in: $(docker exec "$host" ufw status)"
	out=$(ssh_port_login "$sp_dir/key" "$sp_port" true) || fail "the key does not log in on port $sp_port: $out"

	docker exec "$host" sh -c "rm -f '$sp_conf' && systemctl reload ssh" || fail 'cannot put SSH back on port 22'
	wait_for 'SSH to listen on port 22 again' 10 ssh_port_listens 22
	out=$(as_admin "sudo qhost host apply firewall.close $sp_port tcp --confirm 2>&1") || fail "firewall.close $sp_port failed: $out"
	if [ "$sp_ufw_was" != 'Status: active' ]; then docker exec "$host" ufw --force disable >/dev/null 2>&1 || fail 'ufw could not be turned off'; fi
	as_admin "sed -i '/e2e-ssh-port/d' ~/.ssh/authorized_keys; [ -s ~/.ssh/authorized_keys ] || rm -f ~/.ssh/authorized_keys; rm -rf '$sp_dir'"
	log "scenario: $sp_id moved SSH to port $sp_port after a login there confirmed it, the first change was taken back at its deadline, and ufw closed port 22"
}

# sa_report prints the assessment of the host read with root, as JSON.
sa_report() { as_admin 'sudo qhost --output json security assess 2>&1'; }

# sa_open succeeds when the finding $1 is among the open findings of the assessment.
sa_open() { sa_report | jq -e --arg id "$1" '[(.findings // [])[] | select(.id == $id)] | length == 1' >/dev/null; }

# sa_closed succeeds when the finding $1 is not among the open findings.
sa_closed() { ! sa_open "$1"; }

# scenario_security_assess proves the assessment of Security > Assessment. The administrator opens the page without
# root, presses R, and the question shows the exact sudo command; after y the page lists the finding about SSH with a
# password as critical and says it checked with root. ssh.harden then makes that finding go, and its undo brings it
# back. security.accept with a reason moves the finding to the accepted ones without counting it, the page lists it
# with the reason, and the undo of the acceptance counts it again. The host is left as it was found.
scenario_security_assess() {
	tui_log=$work/tui-security-assess-screens.log
	: >"$tui_log"
	step 'the assessment with root lists SSH with a password as critical, with a fix'
	out=$(sa_report) || fail "sudo qhost security assess failed: $out"
	printf '%s' "$out" | jq -e '.checked_with_root == true and .score < 100' >/dev/null || fail "the assessment was not made with root or scores 100: $out"
	printf '%s' "$out" | jq -e '[.findings[] | select(.id == "ssh.password")][0] | .urgency == "critical" and .fix.action == "ssh.harden" and (.why | length > 0)' >/dev/null ||
		fail "no critical finding ssh.password with its fix: $out"

	step 'the page opens without root, R asks with the exact command, and y lists the finding as checked with root'
	tn_start
	tui_area security
	tui_wait 'needs root' 15
	tui_send R
	tui_wait 'sudo qhost security assess --output json' 10
	tui_send y
	tui_wait 'SSH login with a password' 30
	tui_has 'with root' || fail "the page does not say it checked with root: $(tui_screen)"
	tui_has 'Critical' || fail "the page has no group of critical findings: $(tui_screen)"
	tn_stop

	step 'ssh.harden makes the finding go, and its undo brings it back'
	# the hardening refuses an administrator without a key, so one is made for the test and removed at the end
	sa_dir=/home/$admin/.e2e-security-assess
	as_admin "rm -rf '$sa_dir' && mkdir '$sa_dir' && ssh-keygen -q -t ed25519 -N '' -C e2e-security-assess -f '$sa_dir/key' &&
		mkdir -p ~/.ssh && cat '$sa_dir/key.pub' >>~/.ssh/authorized_keys" || fail 'cannot make the login key'
	out=$(as_admin 'sudo qhost --output json host apply ssh.harden --confirm 2>&1') || fail "host apply ssh.harden failed: $out"
	sa_id=$(json_value "$(printf '%s' "$out" | tr -d ' \n')" journal_id)
	[ -n "$sa_id" ] || fail "host apply reports no journal entry: $out"
	wait_for 'the finding about SSH to be gone after the hardening' 30 sa_closed ssh.password
	out=$(as_admin "sudo qhost --output json host undo $sa_id --confirm 2>&1") || fail "host undo of ssh.harden failed: $out"
	wait_for 'the finding about SSH to be back after the undo' 30 sa_open ssh.password
	wait_for 'the server to offer the password again' 30 ssh_password_offered
	as_admin "sed -i '/e2e-security-assess/d' ~/.ssh/authorized_keys; [ -s ~/.ssh/authorized_keys ] || rm -f ~/.ssh/authorized_keys; rm -rf '$sa_dir'"

	step 'security.accept needs a reason, then lists the finding as accepted and no longer counts it'
	if out=$(as_admin 'sudo qhost host apply security.accept ssh.password --confirm 2>&1'); then fail "security.accept without a reason succeeded: $out"; fi
	sa_reason='e2e demo host is only reached over the lab network'
	out=$(as_admin "sudo qhost --output json host apply security.accept ssh.password '$sa_reason' --confirm 2>&1") || fail "host apply security.accept failed: $out"
	sa_accept=$(json_value "$(printf '%s' "$out" | tr -d ' \n')" journal_id)
	[ -n "$sa_accept" ] || fail "host apply reports no journal entry: $out"
	out=$(sa_report) || fail "sudo qhost security assess failed: $out"
	printf '%s' "$out" | jq -e --arg r "$sa_reason" '(([(.findings // [])[] | select(.id == "ssh.password")] | length) == 0) and (([(.accepted // [])[] | select(.id == "ssh.password" and .accepted.reason == $r)] | length) == 1)' >/dev/null ||
		fail "the finding is not accepted with its reason: $out"
	tn_start
	tui_area security
	tui_send R
	tui_wait 'sudo qhost security assess --output json' 10
	tui_send y
	tui_wait 'Accepted' 30
	tui_has "$sa_reason" || fail "the page does not show the reason of the acceptance: $(tui_screen)"
	tn_stop

	step 'the undo of the acceptance counts the finding again'
	out=$(as_admin "sudo qhost --output json host undo $sa_accept --confirm 2>&1") || fail "host undo of security.accept failed: $out"
	wait_for 'the finding about SSH to count again' 30 sa_open ssh.password
	log "scenario: the assessment listed SSH with a password as critical, ssh.harden removed it, security.accept moved it to the accepted findings with its reason, and both undos put the host back"
}
