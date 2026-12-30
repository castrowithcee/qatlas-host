#!/bin/sh
# Helpers of the e2e scenario for the terminal interface driven in a tmux pane.
# Sourced by run.sh; defines only functions and constants.

# The terminal interface is driven in a tmux pane of the administrator, whose content has 120 columns by 40 rows beside
# the sidebar. The command keeps the pane after qhost ends, so the exit code can be read from the screen.
# The icons of the main points in the default setting (unicode), which the pane's UTF-8 locale draws; an icon
# stands before the name.
tui_icon_overview='⊞'
tui_icon_deployment='➤'

# tui_side_columns are the columns of the sidebar with its names and of the line beside it, in the default width.
tui_side_columns=27

# tui_awk is the awk code that parts a line of the screen, for LC_ALL=C and one line after the other: part() sets left
# to the cells of the sidebar, right to the content beside it and off to the columns before right. The rule under the
# header tells where the sidebar ends, also for the strip it collapses to. The lines up to that rule, those that a
# window lies over up to the sidebar, and a screen without a sidebar are right as a whole.
tui_awk='
	function part(    i, n) {
		left = ""; right = $0; off = 0
		if (!side) {
			if (NR <= 4 && match($0, /^(─)+┬/)) side = RLENGTH / 3
			return
		}
		if (match($0, /^(─)+┴/)) { side = 0; return }
		for (i = 1; i <= length($0); i++) if (substr($0, i, 1) !~ /[\200-\277]/ && ++n == side) break
		if (substr($0, i, 3) !~ /│|║/ || substr($0, 1, i - 1) ~ /│|║|╭|╮|╰|╯|╔|╗|╚|╝/) return
		left = substr($0, 1, i - 1); right = substr($0, i + 3); off = side
	}
	function cells(s) { gsub(/[\200-\277]/, "", s); return length(s) }'

# tui_side prints the lines of the sidebar, nothing where none stands.
tui_side() {
	tui_full | LC_ALL=C awk "$tui_awk"' { part() } off { print left }'
}

# tui_side_has tells whether the sidebar shows the text $1.
tui_side_has() {
	tui_side | grep -qF -- "$1"
}

# tui_side_focused tells whether the sidebar has the focus, which draws its mark '>' before a row.
tui_side_focused() {
	tui_side | grep -q '^>'
}

# tui_side_marked tells whether the marked row of the sidebar on the input is the main point $1.
tui_side_marked() {
	grep -qE "^> (▾|▸| ) [^ ]+ $1 *(▐|▕)?\$"
}

# tui_side_click clicks the entry $2 of the sidebar, whose kind $1 is main, page or section; a page and a section stand
# below the main point that is open. The count of open proposals after a name is left out, and a name that is too long
# for the sidebar ends with an ellipsis.
tui_side_click() {
	cell=$(tui_full | LC_ALL=C awk -v kind="$1" -v name="$2" "$tui_awk"'
		{ part() }
		!off { next }
		{
			s = substr(left, 2)
			sub(/ *(▐|▕)? *$/, "", s)
			match(s, /^ */)
			at = 1 + RLENGTH
			# Without colour the current entry stands in brackets, the first one in place of a blank.
			if (sub(/\]$/, "", s) && sub(/\[/, " ", s) && at > 4) at++
			depth = at == 8 ? "page" : at == 10 ? "section" : "main"
			if (depth == "main") {
				if (s !~ /^ (▾|▸| ) [^ ]+ /) next
				match(s, /^ (▾|▸| ) [^ ]+ /)
				at = 1 + cells(substr(s, 1, RLENGTH)); s = substr(s, RLENGTH + 1)
			} else s = substr(s, at)
			sub(/ \([0-9]+\)$/, "", s)
			same = s == name
			if (sub(/…$/, "", s)) same = index(name, s) == 1
			if (depth == kind && same) { print at + 1, NR; exit }
		}')
	[ -n "$cell" ] || fail "cannot click the $1 '$2', it is not in the sidebar: $(tui_full)"
	tui_press $cell
	sleep 0.4
}

# tui_press presses and releases the left mouse button in the column $1 of the row $2, as a terminal reports it (SGR,
# 1-based).
tui_press() {
	tui_send -l "$(printf '\033[<0;%d;%dM\033[<0;%d;%dm' "$1" "$2" "$1" "$2")"
}

# tui_started waits until the interface stands with its sidebar.
tui_started() {
	tui_wait "$tui_icon_overview Overview" 30 tui_side_has
}

# tui_into_list leads the focus from the sidebar to the first row of the list beside it, and changes nothing while the
# list has the focus: a step that closed a view or left a search may leave it in either.
tui_into_list() {
	tui_side_focused || return 0
	tui_send Tab
	sleep 0.3
	tui_send Home
	sleep 0.3
}

# tui_area_marked tells whether the marked row of the open menu holds the area title matched by the pattern $1; the
# menu draws in a frame (│, or ║ in other charsets), a marked row starts with '>' and an area with pages shows a
# triangle before its title.
tui_area_marked() {
	grep -qE "[│║] > *(▾ |▸ )?($1) *(▐|▕)?[│║]"
}

# tui_area_folded tells whether the marked row of the open menu is the area title matched by the pattern $1 with a
# triangle, that is with pages.
tui_area_folded() {
	grep -qE "[│║] > *(▾|▸) ($1) *(▐|▕)?[│║]"
}

# tui_menu_open tells whether the menu of all areas is on the screen, by its title in either language.
tui_menu_open() {
	tui_screen | grep -qE 'All areas|Alle Bereiche'
}

# tui_place sets the title of the main point and of the page of the place $1, which is overview, overview/proposals, security,
# security/anomalies, software, network, network/addresses or main/page: backups/ targets or regular; host/ users,
# groups, folders, proposals, changes, log, updates, stations, services or profiles; monitoring/ usage, logs or
# resources; deployment/ stacks, changes, runs, containers, proposals, creds, window, notify, hooks, backups or limits;
# platform/ appearance, general, host, schedule, hostnotify, storage or areas, the sections of the window of the
# settings. The titles are those of the language on the screen: the sidebar shows Übersicht in German.
tui_place() {
	tp_de=
	tui_side_has Übersicht && tp_de=1
	tp_page=${1#*/}
	case $1 in
	overview | overview/*) tp_title='Overview|Übersicht' ;;
	security) tp_title='Security|Sicherheit' tp_page= ;;
	security/anomalies) tp_title='Security|Sicherheit' ;;
	backups/*) tp_title=Backups ;;
	software) tp_title=Software tp_page= ;;
	network) tp_title='Network|Netzwerk' tp_page= ;;
	network/addresses) tp_title='Network|Netzwerk' ;;
	host/*) tp_title=Host ;;
	monitoring/*) tp_title='Monitoring|Überwachung' ;;
	deployment/*) tp_title=Deployment ;;
	platform/*) tp_title='Settings|Einstellungen' ;;
	*) fail "tui_place: unknown place '$1'" ;;
	esac
	case $1 in
	host/users) tp_sub='Users|Benutzer' ;;
	host/groups) tp_sub='Groups|Gruppen' ;;
	host/folders) tp_sub='Folders|Ordner' ;;
	host/proposals | deployment/proposals) tp_sub='Proposals|Vorschläge' ;;
	host/changes | deployment/changes) tp_sub='Changes|Änderungen' ;;
	host/log) tp_sub='Log|Protokoll' ;;
	host/updates) tp_sub=Updates ;;
	host/stations) tp_sub='Control stations|Leitstellen' ;;
	host/services) tp_sub='Services|Dienste' ;;
	host/profiles) tp_sub='Profiles|Profile' ;;
	monitoring/usage) tp_sub='Usage|Auslastung' ;;
	monitoring/logs) tp_sub=Logs ;;
	monitoring/resources) tp_sub='Alerts|Alarme' ;;
	deployment/stacks) tp_sub=Stacks ;;
	deployment/runs) tp_sub='Runs|Läufe' ;;
	deployment/containers) tp_sub='Containers|Container' ;;
	deployment/creds) tp_sub='Credentials|Zugangsdaten' ;;
	deployment/window) tp_sub='Maintenance window|Wartungsfenster' ;;
	deployment/notify) tp_sub='Notifications|Benachrichtigungen' ;;
	deployment/hooks) tp_sub=Webhooks ;;
	deployment/backups) tp_sub=Backups ;;
	deployment/limits) tp_sub=Limits ;;
	backups/targets) tp_sub='Targets|Ziele' ;;
	backups/regular) tp_sub='Regular backup|Regelmäßiges Backup' ;;
	network/addresses) tp_sub='Addresses|Adressen' ;;
	platform/appearance) tp_sub='Appearance|Aussehen' ;;
	platform/general) tp_sub='General|Allgemein' ;;
	platform/host) tp_sub=Host ;;
	platform/schedule) tp_sub='Schedule|Zeitplan' ;;
	platform/hostnotify) tp_sub='Host channels|Host-Kanäle' ;;
	platform/storage) tp_sub='Storage|Speicher' ;;
	platform/areas) tp_sub='Areas|Bereiche' ;;
	security/anomalies) tp_sub='Unusual activity|Auffälligkeiten' ;;
	overview) tp_sub='Overview|Übersicht' ;;
	overview/proposals) tp_sub='Proposals|Vorschläge' ;;
	security | software | network) tp_sub= ;;
	*) fail "tui_place: unknown place '$1'" ;;
	esac
	# The text to click: the title of the language on the screen.
	tp_click_title=${tp_title%%|*} tp_click_sub=${tp_sub%%|*}
	if [ -n "$tp_de" ]; then
		tp_click_title=${tp_title##*|} tp_click_sub=${tp_sub##*|}
	fi
}

# tui_area opens the place $1, see tui_place, by clicks on the main point and on the page in the sidebar and leads the
# focus into the content. A main point opens on the page it showed last, so the click on the page follows at once. In
# the stack detail the click leaves the detail. The settings open over the page shown, see tui_settings_section.
tui_area() {
	tui_place "$1"
	case $1 in platform/*)
		tui_settings_open || tui_side_click main "$tp_click_title"
		tui_settings_section "$tp_click_sub"
		return
		;;
	esac
	tui_side_click main "$tp_click_title"
	# The entries below are those of the old main point until the click has drawn the new one.
	tui_wait "$tp_click_title" 10 tui_main_shown
	[ -z "$tp_page" ] || tui_side_click page "$tp_click_sub"
	tui_send Tab
	sleep 0.3
}

# tui_settings_open tells whether the window of the settings is on the screen, by its title in either language and the
# cross that closes it.
tui_settings_open() {
	tui_screen | grep -qE '(─|═) (Settings|Einstellungen) .*× (─|═)'
}

# tui_settings_section waits for the window of the settings, clicks the section $1 in its list and leads the focus to
# the first field. The section Host comes in once the host service has answered and moves the ones below it, so a click
# that missed is repeated.
tui_settings_section() {
	tui_wait 'the settings' 10 tui_settings_open
	i=0
	while :; do
		cell=$(tui_full | LC_ALL=C awk -v name="$1" "$tui_awk"'
			match($0, "(│|║) [> ] " name " *(● *)?(│|║)") { print cells(substr($0, 1, RSTART - 1)) + 5, NR; exit }')
		[ -n "$cell" ] || fail "cannot click '$1', the settings have no such section: $(tui_full)"
		tui_press $cell
		sleep 0.4
		tui_settings_at "$1" && break
		i=$((i + 1))
		[ "$i" -lt 20 ] || fail "the click did not show the section $1 of the settings: $(tui_screen)"
	done
	tui_send Tab
	sleep 0.3
}

# tui_settings_at tells whether the settings show the section $1; a change that waits marks it with a dot.
tui_settings_at() {
	tui_screen | grep -qE "(│|║) > $1 *(● *)?(│|║)"
}

# tui_settings_close closes the settings with Escape, which asks nothing: no change waits any more.
tui_settings_close() {
	tui_send Escape
	i=0
	while tui_settings_open; do
		i=$((i + 1))
		[ "$i" -lt 40 ] || fail "the settings stay open: $(tui_screen)"
		sleep 0.25
	done
}

# tui_page_shown tells whether the page $1 (containers, stacks or the changes of Deployment) is shown, by the head row
# of its list in either language: the sidebar marks the page by its style alone. Without a change the page of the
# changes has no list but a sentence.
tui_page_shown() {
	case $1 in
	containers) tui_screen | grep -qE 'NAME .*(UPTIME|LAUFZEIT)' ;;
	stacks) tui_screen | grep -qE 'STACK .*(CURRENT|VERSION)' ;;
	changes) tui_screen | grep -qE 'STACK .*(FILES|DATEIEN)|No uncommitted changes|Keine nicht committeten Änderungen' ;;
	*) fail "tui_page_shown: unknown page '$1'" ;;
	esac
}

# tui_main_shown tells whether the main point $1 is shown: it alone has its pages open below it in the sidebar.
tui_main_shown() {
	tui_side | grep -qE "^[> ] ▾ [^ ]+[ [](${1})[] ]"
}

# tui_area_menu opens the place $1, see tui_place, from the menu: m opens it, Home goes to its first row and Down
# walks to the title of the main point and then to the title of the page below it, both unfolded in the menu.
# Enter chooses it. The menu must be gone afterwards, and the focus ends in the content. The detail of a stack
# shows its sections for the Stacks entry, so the detail is left with Escape before. The settings are the last row and
# have no pages below them: Enter opens their window, see tui_settings_section.
tui_area_menu() {
	tui_place "$1"
	tui_send m
	tui_wait 'the menu' 10 tui_menu_open
	if [ "$tp_page" = stacks ] && tui_screen | grep -qE 'Stacks > '; then
		tui_send Escape
		sleep 0.5
		tui_send Escape
		sleep 0.5
		tui_send m
		tui_wait 'the menu' 10 tui_menu_open
	fi
	case $1 in platform/*)
		tui_send End
		sleep 0.3
		tui_walk_down 'the settings in the menu' tui_area_marked "$tp_title"
		tui_send Enter
		tui_settings_section "$tp_click_sub"
		return
		;;
	esac
	tui_send Home
	sleep 0.3
	tui_walk_down "the main point $1 in the menu" tui_area_marked "$tp_title"
	if [ -n "$tp_page" ]; then
		tui_send Down
		sleep 0.3
		tui_walk_down "the page $1 in the menu" tui_area_marked "$tp_sub"
	fi
	tui_send Enter
	i=0
	while tui_menu_open; do
		i=$((i + 1))
		[ "$i" -lt 20 ] || fail "the menu stays open after the choice of $1: $(tui_screen)"
		sleep 0.25
	done
	# The choice leaves the focus on the sidebar.
	tui_send Tab
	sleep 0.3
}

# tui_page clicks the page $1 of the main point that is open and leads the focus into its content.
tui_page() {
	tui_side_click page "$1"
	tui_send Tab
	sleep 0.3
}

# tui_tmux runs tmux as the user of the interface. A session is started as 'new-session -d -s qdtui -x <columns> -y <rows>'
# and gets the columns of the sidebar on top, so the columns are those of the content. tmux 3.2 of Rocky Linux 9 gives a
# detached session 80 columns whatever new-session asks for, so it is sized again.
tui_tmux() {
	if [ "$1" != new-session ]; then
		docker exec -u "${tui_user:-${admin:-}}" "${host:-}" tmux -L qdtui "$@"
		return
	fi
	tui_x=$(($6 + tui_side_columns)) tui_y=$8
	shift 8
	docker exec -u "${tui_user:-${admin:-}}" "${host:-}" tmux -L qdtui new-session -d -s qdtui -x "$tui_x" -y "$tui_y" "$@" || return
	docker exec -u "${tui_user:-${admin:-}}" "${host:-}" tmux -L qdtui resize-window -t qdtui -x "$tui_x" -y "$tui_y"
}

# tui_full prints the whole screen and appends it to the capture log, which the first-setup section searches for
# masked values at its end.
tui_full() {
	tui_tmux capture-pane -p -t qdtui | tee -a "${tui_log:-/dev/null}" 2>/dev/null
}

# tui_screen prints the screen without the sidebar: the header and beside the sidebar the content, line by line.
tui_screen() {
	tui_full | LC_ALL=C awk "$tui_awk"' { part(); print right }'
}

# tui_send sends Escape as its CSI u sequence: a lone ESC byte waits for a following key and merges with it into
# Alt+key, which the interface ignores, while the full sequence reads as Escape at once. A question that comes after
# y takes y only after the key was quiet for 0.8 seconds, so a y after a y waits before it answers.
# Enter may go to the password prompt of sudo, which the interface does not see, and so does not end that wait.
tui_send() {
	case "$*" in
	y*)
		[ -z "${tui_sent_yes:-}" ] || sleep 1
		tui_sent_yes=1
		;;
	Enter | Down | Up | PageDown | PageUp | Home | End) ;;
	*) tui_sent_yes= ;;
	esac
	tui_send_esc=
	case "${1-}" in -*) ;; *)
		for tui_send_key in "$@"; do
			[ "$tui_send_key" != Escape ] || tui_send_esc=1
		done
	esac
	if [ -z "$tui_send_esc" ]; then
		tui_tmux send-keys -t qdtui "$@"
		return
	fi
	for tui_send_key in "$@"; do
		if [ "$tui_send_key" = Escape ]; then
			tui_tmux send-keys -t qdtui -l "$(printf '\033[27u')"
		else
			tui_tmux send-keys -t qdtui "$tui_send_key"
		fi
	done
}

# tui_toast prints the text of the toast at the lower right as one line, nothing where none stands: a toast wraps
# at about 40 columns, so a longer sentence never stands on one line of the screen. It finds the card by its bar
# and takes, line by line above it, the cells between the columns of the card's borders. It reads the whole screen: over
# a window that covers the edge of the sidebar the lines of the content alone would not line up.
tui_toast() {
	tui_full | LC_ALL=C awk '
		function cells(s, c,    n) {
			while (match(s, /^([\001-\177]|[\300-\367][\200-\277]*)/)) {
				c[++n] = substr(s, 1, RLENGTH)
				s = substr(s, RLENGTH + 1)
			}
			return n
		}
		{ line[NR] = $0 }
		# The line under a focused form field is made of the same sign, but stands between no borders of a card.
		/│ *━(━|─| )*│/ { bar = NR }
		END {
			if (!bar) exit
			n = cells(line[bar], c)
			for (i = n; i > 0 && c[i] != "━"; i--);
			for (right = i; right <= n && c[right] != "│"; right++);
			for (left = i; left > 0 && c[left] != "│"; left--);
			for (l = bar - 1; l > 0; l--) {
				split("", c)
				cells(line[l], c)
				if (c[left] != "│" || c[right] != "│") break
				part = ""
				for (i = left + 1; i < right; i++) part = part c[i]
				text = part " " text
			}
			print text
		}' | sed 's/  */ /g'
}

# tui_has tells whether the text $1 is on the screen, in one line or in the toast. A wrapped toast is compared
# without spaces, as its line breaks may fall anywhere.
tui_has() {
	tui_screen | grep -qF -- "$1" && return
	tui_toast | tr -d ' ' | grep -qF -- "$(printf '%s' "$1" | tr -d ' ')"
}

# tui_has_action checks that the interface offers the action $1, a name or a pattern of names such as
# 'Release|Deploy', in the action bar or as a button of a dialog or form. The first row of the bar ends with the action
# overview and the help, and up to two rows below it hold what did not fit. Buttons are parted by two blanks, with an
# icon, a sign, a plus or a question mark, before most names.
tui_has_action() {
	tui_screen | awk '
		/(Actions|Aktionen) +([^ ]+ )?(Help|Hilfe) *$/ { bar = 3 }
		bar > 0 { bar--; print; next }
		/\[[ !]|> / { print }' |
		grep -qE -- "(^ |  |\[[ !]|> )([^ -~]+ |\+ |\? )?($1)(  | \]| <|\$)"
}

# tui_setting_focused tells whether the field $1 in the window of the settings has the focus: its value, which stands
# on the line of the name, starts with '>'.
tui_setting_focused() {
	tui_screen | grep -qE "(│|║) *(● *)?$1 +> "
}

# tui_setting_is tells whether a field in the window of the settings holds a value; $1 is both, as in 'mouse: on'. The
# former value stands behind that of a changed field.
tui_setting_is() {
	tui_screen | grep -qE "(│|║) *(● *)?${1%%: *} +(> )?${1#*: } *(▾|was: |▐|▕|│|║)"
}

# tui_field prints the value of the form field with the label $1, which stands on the line below its label.
# A changed field has a mark before its label and its former value behind the new one.
tui_field() {
	tui_screen | awk -v label="$1" '
		{
			n = split($0, part, /│|║/)
			for (i = 1; i <= n; i++) {
				sub(/^ *(●)? */, "", part[i])
				sub(/(  |▾|▐|▕).*$/, "", part[i])
				sub(/ +$/, "", part[i])
			}
			if (at) { print part[at]; exit }
			for (i = 1; i <= n; i++) if (part[i] == label) at = i
		}'
}

# tui_field_is tells whether the form field with the label $1 holds the value $2.
tui_field_is() {
	[ "$(tui_field "$1")" = "$2" ]
}

# tui_next_choice and tui_prev_choice take the next or the previous value of the focused choice field from its list,
# which opens on the value in force and does not wrap. The arrows left and right change no choice.
tui_next_choice() {
	tui_send Enter Down Enter
}

tui_prev_choice() {
	tui_send Enter Up Enter
}

# tui_keep_engine waits up to $1 seconds for the choice of the engine, which follows the inspection of a folder
# while more than one deploy service is set up, checks that system is preselected and keeps it.
tui_keep_engine() {
	i=0
	until tui_screen | grep -qE 'whose deploy service runs the stacks|preselected is the engine where containers'; do
		i=$((i + 1))
		if [ "$i" -ge $(($1 * 4)) ]; then
			printf '%s\n' "$(tui_screen)" >&2
			fail 'timeout waiting for the choice of the engine on the screen of the terminal interface'
		fi
		sleep 0.25
	done
	tui_field Engine | grep -q '^system' || fail "the choice of the engine does not preselect system: $(tui_screen)"
	tui_send C-s
}

# tui_cursor_on_screen tells whether a list draws its cursor row; a list draws none while the sidebar has the focus.
tui_cursor_on_screen() {
	tui_screen | grep -qE '(^|[│║] )> '
}

# tui_cursor_shown waits up to ten seconds for the cursor row of a list.
tui_cursor_shown() {
	tui_wait 'the cursor row of the list' 10 tui_cursor_on_screen
}

# tui_cursor_gone waits up to ten seconds until no list draws its cursor row.
tui_cursor_gone() {
	i=0
	while tui_cursor_on_screen; do
		i=$((i + 1))
		[ "$i" -lt 40 ] || fail "a list still draws its cursor row, so the focus did not leave it: $(tui_screen)"
		sleep 0.25
	done
}

# tui_wait waits up to $2 seconds for the text $1 on the screen and shows the screen when it does not appear.
# With $3 set to a function name, that function replaces tui_has as the test.
tui_wait() {
	i=0
	until "${3:-tui_has}" "$1"; do
		i=$((i + 1))
		if [ "$i" -ge $(($2 * 4)) ]; then
			printf '%s\n' "$(tui_screen)" >&2
			fail "timeout waiting for '$1' on the screen of the terminal interface"
		fi
		sleep 0.25
	done
}

# tui_wait_action waits up to $2 seconds until the interface offers the action $1, see tui_has_action.
tui_wait_action() {
	tui_wait "$1" "$2" tui_has_action
}

# tui_walk_down presses Down until the command $2..., which reads the screen on its input, succeeds; $1 names the
# target in the failure. The screen is that of the function in tui_walk_on, by default the content. The cursor rows
# count with their screen lines, so rows of the same text stay apart. After each key it waits up to two seconds for
# them to change, as a pending redraw cannot be told from the end of the list otherwise. The end of the list ends the
# walk with a failure, and so do cursor rows seen twice: a list that wraps.
tui_walk_down() {
	tw_target=$1
	shift
	tw_sep=$(printf '\037')
	tw_seen=$tw_sep
	tw_screen=$("${tui_walk_on:-tui_screen}")
	while ! printf '%s\n' "$tw_screen" | "$@"; do
		tw_cursor=$(printf '%s\n' "$tw_screen" | grep -nE '(^|^ |^●|[│║] )> ' || true)
		tui_send Down
		tw_n=0
		while :; do
			sleep 0.1
			tw_screen=$("${tui_walk_on:-tui_screen}")
			tw_now=$(printf '%s\n' "$tw_screen" | grep -nE '(^|^ |^●|[│║] )> ' || true)
			[ "$tw_now" != "$tw_cursor" ] && break
			tw_n=$((tw_n + 1))
			[ "$tw_n" -lt 20 ] || fail "the cursor does not reach $tw_target, it stops at '${tw_cursor:-no cursor row}': $tw_screen"
		done
		case $tw_seen in
		*"$tw_sep$tw_now$tw_sep"*) fail "the cursor does not reach $tw_target, the list wraps around at '$tw_now': $tw_screen" ;;
		esac
		tw_seen=$tw_seen$tw_now$tw_sep
	done
}

# tui_adopt_own answers the first question of a takeover, which the interface always asks: the project becomes a
# source of its own.
tui_adopt_own() {
	tui_wait 'Take over as' 30
	tui_wait 'a source of its own' 10
	tui_send C-s
}

# tui_cursor_to moves the cursor of the Stacks list to the stack $1. The list draws no cursor without the focus, so
# the focus goes into it first.
tui_cursor_to() {
	tui_into_list
	tui_walk_down "$1" grep -Eq "^(│ |║ )?> .*\[.\] $1 "
}

# tui_folder_to moves the cursor of the Stacks list to the group row of the stack folder $1. The mark before the path
# is a symbol in a terminal.
tui_folder_to() {
	tui_into_list
	tui_send Home
	tui_walk_down "the folder $1" grep -Eq "^(│ |║ )?> .*\[.\] [^ ]* $1 \("
}

# tui_cell prints the column and the row of the first cell of the text $1 in the content, 1-based, and nothing where it
# does not stand. awk counts bytes in the C locale, so the continuation bytes of the icons before the text are taken
# off; an icon is one cell wide.
tui_cell() {
	tui_full | LC_ALL=C awk -v t="$1" "$tui_awk"' { part() } i = index(right, t) { print off + cells(substr(right, 1, i - 1)) + 1, NR; exit }'
}

# tui_click clicks the first cell of the text $1 in the content and fails when the text is not there.
tui_click() {
	cell=$(tui_cell "$1")
	[ -n "$cell" ] || fail "cannot click '$1', it is not on the screen: $(tui_screen)"
	tui_press $cell
}

# tui_pointer reports the mouse event $1 (SGR button code, 2 is the right button, 35 a motion without a button) at
# the first cell of the text $2 in the content.
tui_pointer() {
	cell=$(tui_cell "$2")
	[ -n "$cell" ] || fail "cannot point at '$2', it is not on the screen: $(tui_screen)"
	set -- "$1" $cell
	tui_send -l "$(printf '\033[<%d;%d;%dM' "$1" "$2" "$3")"
}

# tui_click_last clicks the word $1 at the end of the lowest line that ends with it, such as the main button of the
# save bar. A button with a colour has no brackets.
tui_click_last() {
	cell=$(tui_full | LC_ALL=C awk -v t="$1" "$tui_awk"'
		{ part(); sub(/ *$/, "", right); sub(/ \]$/, "", right); n = length(right) - length(t) }
		n > 0 && substr(right, n) == " " t { c = off + cells(substr(right, 1, n)) + 1; r = NR }
		END { if (r) print c, r }')
	[ -n "$cell" ] || fail "cannot click '$1', no line of the screen ends with it: $(tui_screen)"
	tui_press $cell
}

# tui_click_row clicks the stack $1 in the Stacks list and waits until the cursor marks it.
tui_click_row() {
	tui_click "$1"
	i=0
	until tui_screen | grep -q "^\(│ \|║ \)\{0,1\}> .*\[.\] $1 "; do
		i=$((i + 1))
		[ "$i" -lt 20 ] || fail "the click did not mark $1: $(tui_screen)"
		sleep 0.25
	done
}

# tui_excerpt logs the lines of the screen from the first one containing $1, at most $2 lines.
tui_excerpt() {
	tui_screen | TUI_EXCERPT_TEXT=$1 awk 'f || index($0, ENVIRON["TUI_EXCERPT_TEXT"]) { f = 1; print }' |
		head -n "$2" | sed 's/ *$//; s/^/e2e:   | /'
}

# tui_ct_cursor_on tells whether the cursor of the Containers list is on the container $1. With engine sections
# the row sits inside the frame of its section, so it starts with that frame.
tui_ct_cursor_on() {
	tui_screen | grep -Eq "^(│ |║ )?> .*$1 "
}

# tui_ct_cursor_to moves the cursor of the Containers list to the container $1.
tui_ct_cursor_to() {
	tui_into_list
	tui_walk_down "$1" grep -Eq "^(│ |║ )?> *$1 "
}

# prop_state prints the state of the proposal $1 as the administrator without sudo reads it.
prop_state() {
	as_admin "qhost --output json proposal show $1" | sed -n 's/.*"state": *"\([a-z]*\)".*/\1/p' | head -n 1
}

# prop_admin_submit prints the id of the proposal of kind $1 with the content $2 that the administrator without sudo submits;
# further arguments, such as --engine <id>, go to proposal submit and must hold no space.
prop_admin_submit() {
	ps_kind=$1 ps_content=$2
	shift 2
	ps_out=$(printf '%s' "$ps_content" | as_admin "qhost --output json proposal submit --kind $ps_kind $*" 2>&1) || {
		printf '%s\n' "$ps_out"
		return 1
	}
	printf '%s' "$ps_out" | sed -n 's/.*"id": *"\([ph]-[0-9a-f]*\)".*/\1/p' | head -n 1
}

# prop_approve approves the open proposal $1 as root at a pseudo terminal for the fingerprint the administrator reads
# with proposal show, and prints the result as JSON. The command must not hold a single quote.
prop_approve() {
	pa_fp=$(as_admin "qhost --output json proposal show $1" | jq -er .fingerprint) || return 1
	pa_dir=$(as_admin 'mktemp -d') || return 1
	as_admin "script -qec 'sudo qhost --output json proposal approve $1 --fingerprint $pa_fp --confirm >$pa_dir/out 2>/dev/null' /dev/null" >/dev/null || {
		as_admin "rm -rf $pa_dir"
		return 1
	}
	as_admin "cat $pa_dir/out; rm -rf $pa_dir"
}

# prop_is succeeds when the proposal $1 is in the state $2.
prop_is() {
	[ "$(prop_state "$1")" = "$2" ]
}

# prop_tui starts the interface under sudo in a fresh tmux session and waits for the notice of the open proposals.
prop_tui() {
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'sudo qhost; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_started
	tui_wait '1 open proposal waits for you' 30
}

# prop_submit_kind submits the JSON $2 as a proposal of the kind $1 as the administrator without sudo and prints its
# id.
prop_submit_kind() {
	out=$(printf '%s' "$2" | as_admin "qhost --output json proposal submit --kind $1" 2>&1) ||
		fail "qhost proposal submit --kind $1 without sudo failed: $out"
	printf '%s' "$out" | sed -n 's/.*"id": *"\(p-[0-9a-f]*\)".*/\1/p' | head -n 1
}

# tui_type types text into the interface.
tui_type() {
	tui_tmux send-keys -t qdtui -l -- "$1"
}

# tui_clear empties the text field that has the focus.
tui_clear() {
	tui_send BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace
	tui_send BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace BSpace
}

# tui_detail_tab clicks the page $1 of the stack detail, which stands below Stacks in the sidebar. The focus stays in the
# sidebar, outside the form of the page.
tui_detail_tab() {
	tui_side_click section "$1"
}

# tui_key_generate runs the form of the deploy key view and chooses to generate; the question is answered with y,
# the result dialog is closed and the focus leaves the form, so that one esc closes the view.
tui_key_generate() {
	tui_send e
	tui_wait 'store an existing key' 10
	tui_next_choice
	sleep 0.3
	tui_send C-s
	tui_wait 'Generate the deploy key for' 15
	tui_send y
	tui_wait 'The deploy key is generated' 30
	tui_send Enter Escape
}
