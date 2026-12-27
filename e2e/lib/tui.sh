#!/bin/sh
# Helpers of the e2e scenario for the terminal interface driven in a tmux pane.
# Sourced by run.sh; defines only functions and constants.

# The terminal interface is driven in a tmux pane of the administrator, 120 columns by 40 rows. The command
# keeps the pane after qhost ends, so the exit code can be read from the screen.
# The icons of the tab line in the default setting (unicode), which the pane's UTF-8 locale draws; an icon
# stands before the name.
tui_icon_overview='◉'
tui_icon_host='◎'
tui_icon_security='▣'
tui_icon_backups='◈'
tui_icon_monitoring='◷'
tui_icon_software='▦'
tui_icon_network='◌'
tui_icon_deployment='▤'
tui_icon_platform='⚙'

# tui_line_click clicks the text $2 on the line $1 rows under the main point line (0 is that line, 1 the sub-tab
# line, 2 the section line of the stack detail); the usage line may stand between the header and the main point
# line. $3 names the line in the failure. Columns count as in tui_click.
tui_line_click() {
	cell=$(tui_screen | LC_ALL=C awk -v t="$2" -v d="$1" '
		!n && /Overview|Übersicht/ { n = NR }
		n && NR == n + d { if (i = index($0, t)) { p = substr($0, 1, i - 1); gsub(/[\200-\277]/, "", p); print length(p) + 1, NR }; exit }')
	[ -n "$cell" ] || fail "cannot click the $3 '$2', it is not on its line: $(tui_screen)"
	set -- $cell
	tui_send -l "$(printf '\033[<0;%d;%dM\033[<0;%d;%dm' "$1" "$2" "$1" "$2")"
	sleep 0.4
}

# tui_subtab_click clicks the text $1 on the sub-tab line, the line under the main point line. $2 names it.
tui_subtab_click() {
	tui_line_click 1 "$1" "$2"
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

# tui_place sets the icon, the title and the sub-tab title of the place $1, which is overview, overview/proposals, security,
# security/anomalies, software, network, network/addresses or main/page: backups/ targets or regular; host/ users,
# groups, folders, proposals, changes, log, updates, stations or services; monitoring/ usage, logs or resources; deployment/
# stacks, changes, runs, containers, proposals, creds, window, notify, hooks, backups or limits; platform/ general, schedule,
# hostnotify, storage, areas or profiles. The titles are those of the language on the screen: the main point line shows
# Übersicht in German.
tui_place() {
	tp_de=
	tui_has Übersicht && tp_de=1
	tp_page=${1#*/}
	case $1 in
	overview | overview/*) tp_icon=$tui_icon_overview tp_title='Overview|Übersicht' ;;
	security) tp_icon=$tui_icon_security tp_title='Security|Sicherheit' tp_page= ;;
	security/anomalies) tp_icon=$tui_icon_security tp_title='Security|Sicherheit' ;;
	backups/*) tp_icon=$tui_icon_backups tp_title=Backups ;;
	software) tp_icon=$tui_icon_software tp_title=Software tp_page= ;;
	network) tp_icon=$tui_icon_network tp_title='Network|Netzwerk' tp_page= ;;
	network/addresses) tp_icon=$tui_icon_network tp_title='Network|Netzwerk' ;;
	host/*) tp_icon=$tui_icon_host tp_title=Host ;;
	monitoring/*) tp_icon=$tui_icon_monitoring tp_title='Monitoring|Überwachung' ;;
	deployment/*) tp_icon=$tui_icon_deployment tp_title=Deployment ;;
	platform/*) tp_icon=$tui_icon_platform tp_title='Settings|Einstellungen' ;;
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
	platform/general) tp_sub='General|Allgemein' ;;
	platform/schedule) tp_sub='Schedule|Zeitplan' ;;
	platform/hostnotify) tp_sub='Host channels|Host-Kanäle' ;;
	platform/storage) tp_sub='Storage|Speicher' ;;
	platform/areas) tp_sub='Areas|Bereiche' ;;
	platform/profiles) tp_sub='Profiles|Profile' ;;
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

# tui_area opens the place $1, see tui_place, by clicks on the main point line and the sub-tab line and leads the
# focus into the content. A main point opens on the sub-tab it showed last, so the click on the sub-tab follows
# at once. In the stack detail the click leaves the detail.
tui_area() {
	tui_place "$1"
	tui_tab_click "$tp_click_title"
	# The sub-tab line below is that of the old main point until the click has drawn the new one. The active tab
	# is marked by its style alone, so the line under the main point line tells which main point is shown.
	tui_wait "${1%%/*}" 10 tui_main_shown
	[ -z "$tp_page" ] || tui_subtab_click "$tp_click_sub" sub-tab
	tui_send Down
	sleep 0.3
}

# tui_page_shown tells whether the page $1 (containers, stacks or the changes of Deployment) is shown, by the head row
# of its list in either language: the selected sub-tab is marked by its style alone. Without a change the page of the
# changes has no list but a sentence.
tui_page_shown() {
	case $1 in
	containers) tui_screen | grep -qE 'NAME .*(UPTIME|LAUFZEIT)' ;;
	stacks) tui_screen | grep -qE 'STACK .*(CURRENT|VERSION)' ;;
	changes) tui_screen | grep -qE 'STACK .*(FILES|DATEIEN)|No uncommitted changes|Keine nicht committeten Änderungen' ;;
	*) fail "tui_page_shown: unknown page '$1'" ;;
	esac
}

# tui_main_shown tells whether the main point $1 (overview, host, security, monitoring, deployment, backups or platform; any
# other has no sub-tab line) is shown, by the line under the main point line: the sub-tab line of that main point,
# which names its first two pages, or the rule under the main point line where the main point has no sub-tabs.
tui_main_shown() {
	case $1 in
	overview) tm_want='(Overview|Übersicht) .*(Proposals|Vorschläge)' ;;
	host) tm_want='(Users|Benutzer) .*(Groups|Gruppen)' ;;
	security) tm_want='SSH .*Firewall' ;;
	monitoring) tm_want='Logs .*(Alerts|Alarme)' ;;
	deployment) tm_want='Stacks.*(Runs|Läufe)' ;;
	backups) tm_want='(Targets|Ziele) .*(Regular backup|Regelmäßiges Backup)' ;;
	platform) tm_want='(General|Allgemein) .*(Schedule|Zeitplan)' ;;
	software) tm_want='(Recipes|Rezepte) .*(Routes|Routen)' ;;
	network) tm_want='VPN .*(Addresses|Adressen)' ;;
	*) tm_want='^─' ;;
	esac
	tui_screen | awk '!n && /Overview|Übersicht/ { n = NR; next } n { print; exit }' |
		sed 's/^ *//' | grep -qE "$tm_want"
}

# tui_tab_click clicks the main point whose title is $1, on its first letter. The main point line is found by the
# title of the overview, not its icon, here and in tui_line_click and tui_main_shown, as a main point line that is
# too wide drops its icons, which the German one does with Network shown at 120 columns.
tui_tab_click() {
	cell=$(tui_screen | LC_ALL=C awk -v t="$1" '
		!n && /Overview|Übersicht/ { n = NR }
		n && NR == n { if (i = index($0, t)) { p = substr($0, 1, i - 1); gsub(/[\200-\277]/, "", p); print length(p) + 1, NR }; exit }')
	[ -n "$cell" ] || fail "cannot click the main point '$1', it is not on the main point line: $(tui_screen)"
	set -- $cell
	tui_send -l "$(printf '\033[<0;%d;%dM\033[<0;%d;%dm' "$1" "$2" "$1" "$2")"
	sleep 0.4
}

# tui_area_menu opens the place $1, see tui_place, from the menu: m opens it, Home goes to its first row and Down
# walks to the title of the main point and then to the title of the sub-tab below it, both unfolded in the menu.
# Enter chooses it. The menu must be gone afterwards, and the focus ends in the content. The detail of a stack
# shows its sections for the Stacks entry, so the detail is left with Escape before.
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
	tui_send Home
	sleep 0.3
	tui_walk_down "the main point $1 in the menu" tui_area_marked "$tp_title"
	if [ -n "$tp_page" ]; then
		tui_send Down
		sleep 0.3
		tui_walk_down "the sub-tab $1 in the menu" tui_area_marked "$tp_sub"
	fi
	tui_send Enter
	i=0
	while tui_menu_open; do
		i=$((i + 1))
		[ "$i" -lt 20 ] || fail "the menu stays open after the choice of $1: $(tui_screen)"
		sleep 0.25
	done
	# The choice leaves the focus on the main point line or the sub-tab line; down leads it into the content.
	tui_send Down
	sleep 0.3
}

# tui_page clicks the sub-tab $1 of the main point that is open and leads the focus into its content.
tui_page() {
	tui_subtab_click "$1" sub-tab
	tui_send Down
	sleep 0.3
}

# tui_tmux runs tmux as the user of the interface. tmux 3.2 of Rocky Linux 9 gives a detached session 80 columns
# whatever new-session asks for, so a session started as 'new-session -d -s qdtui -x <columns> -y <rows>' is sized again.
tui_tmux() {
	docker exec -u "${tui_user:-${admin:-}}" "${host:-}" tmux -L qdtui "$@" || return
	[ "$1" != new-session ] || docker exec -u "${tui_user:-${admin:-}}" "${host:-}" tmux -L qdtui resize-window -t qdtui -x "$6" -y "$8"
}

# tui_screen prints the screen and appends it to the capture log, which the first-setup section searches for
# masked values at its end.
tui_screen() {
	tui_tmux capture-pane -p -t qdtui | tee -a "${tui_log:-/dev/null}" 2>/dev/null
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
# and takes, line by line above it, the cells between the columns of the card's borders.
tui_toast() {
	tui_screen | LC_ALL=C awk '
		function cells(s, c,    n) {
			while (match(s, /^([\001-\177]|[\300-\367][\200-\277]*)/)) {
				c[++n] = substr(s, 1, RLENGTH)
				s = substr(s, RLENGTH + 1)
			}
			return n
		}
		{ line[NR] = $0 }
		index($0, "━") { bar = NR }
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
# 'release|deploy', in the action bar or as a button of a dialog or form. The bar ends with the action overview
# and the help.
tui_has_action() {
	tui_screen | grep -E '(actions • help|Aktionen • Hilfe) *$|\[[ !]|> ' |
		grep -qE -- "(^ |• |\[[ !]|> )($1)( •|  | \]| <|\$)"
}

# tui_tabs_focused tells whether the main point line has the focus, which marks its start with '>'.
tui_tabs_focused() {
	tui_screen | grep -m 1 -E 'Overview|Übersicht' | grep -q '^>'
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
	tui_screen | grep -qE '> Engine +[│║] system' || fail "the choice of the engine does not preselect system: $(tui_screen)"
	tui_send C-s
}

# tui_cursor_on_screen tells whether a list draws its cursor row; a list draws none while a line above it has the
# focus. Only the rows under the rule below the navigation lines count: a navigation line with the focus starts
# with the same mark.
tui_cursor_on_screen() {
	tui_screen | awk '!r && /^─/ { r = 1; next } r' | grep -qE '(^|[│║] )> '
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
# target in the failure. The cursor rows count with their screen lines, so rows of the same text stay apart. After
# each key it waits up to two seconds for them to change, as a pending redraw cannot be told from the end of the list
# otherwise. The end of the list ends the walk with a failure, and so do cursor rows seen twice: a list that wraps.
tui_walk_down() {
	tw_target=$1
	shift
	tw_sep=$(printf '\037')
	tw_seen=$tw_sep
	tw_screen=$(tui_screen)
	while ! printf '%s\n' "$tw_screen" | "$@"; do
		tw_cursor=$(printf '%s\n' "$tw_screen" | grep -nE '(^|^ |^●|[│║] )> ' || true)
		tui_send Down
		tw_n=0
		while :; do
			sleep 0.1
			tw_screen=$(tui_screen)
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
# the focus must be in the list.
tui_cursor_to() {
	tui_walk_down "$1" grep -Eq "^(│ |║ )?> .*\[.\] $1 "
}

# tui_folder_to moves the cursor of the Stacks list to the group row of the stack folder $1. The mark before the path
# is a symbol in a terminal.
tui_folder_to() {
	tui_send Home
	tui_walk_down "the folder $1" grep -Eq "^(│ |║ )?> .*\[.\] [^ ]* $1 \("
}

# tui_click presses and releases the left mouse button at the first cell of the text $1 on the screen, as a
# terminal reports it (SGR, 1-based), and fails when the text is not on the screen. awk counts bytes in the C
# locale, so the continuation bytes of the icons before the text are taken off; an icon is one cell wide.
tui_click() {
	cell=$(tui_screen | LC_ALL=C awk -v t="$1" 'i = index($0, t) { p = substr($0, 1, i - 1); gsub(/[\200-\277]/, "", p); print length(p) + 1, NR; exit }')
	[ -n "$cell" ] || fail "cannot click '$1', it is not on the screen: $(tui_screen)"
	set -- $cell
	tui_send -l "$(printf '\033[<0;%d;%dM\033[<0;%d;%dm' "$1" "$2" "$1" "$2")"
}

# tui_pointer reports the mouse event $1 (SGR button code, 2 is the right button, 35 a motion without a button) at
# the first cell of the text $2 on the screen.
tui_pointer() {
	cell=$(tui_screen | LC_ALL=C awk -v t="$2" 'i = index($0, t) { p = substr($0, 1, i - 1); gsub(/[\200-\277]/, "", p); print length(p) + 1, NR; exit }')
	[ -n "$cell" ] || fail "cannot point at '$2', it is not on the screen: $(tui_screen)"
	set -- "$1" $cell
	tui_send -l "$(printf '\033[<%d;%d;%dM' "$1" "$2" "$3")"
}

# tui_click_last clicks the word $1 at the end of the lowest line that ends with it, such as the main button of the
# save bar. A button with a colour has no brackets.
tui_click_last() {
	cell=$(tui_screen | LC_ALL=C awk -v t="$1" '
		{ sub(/ *$/, ""); sub(/ \]$/, "") }
		substr($0, length($0) - length(t)) == " " t { p = substr($0, 1, length($0) - length(t)); gsub(/[\200-\277]/, "", p); c = length(p) + 1; r = NR }
		END { if (r) print c, r }')
	[ -n "$cell" ] || fail "cannot click '$1', no line of the screen ends with it: $(tui_screen)"
	set -- $cell
	tui_send -l "$(printf '\033[<0;%d;%dM\033[<0;%d;%dm' "$1" "$2" "$1" "$2")"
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
	tui_wait "$tui_icon_overview Overview" 30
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

# tui_detail_tab clicks the page $1 of the stack detail on its section line, the third line under the main point
# line. The focus stays on that line, outside the form of the page.
tui_detail_tab() {
	tui_line_click 2 "$1" page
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
