#!/bin/sh
# Helpers of the e2e scenario for the terminal interface driven in a tmux pane.
# Sourced by run.sh; defines only functions and constants.

# The terminal interface is driven in a tmux pane of the administrator, 120 columns by 40 rows. The command
# keeps the pane after qhost ends, so the exit code can be read from the screen.
# The icons of the tab line in the default setting (unicode), which the pane's UTF-8 locale draws; an icon
# stands before the name.
tui_icon_overview='◉'
tui_icon_stacks='▤'
tui_icon_runs='▶'
tui_icon_settings='⚙'
tui_icon_containers='▦'

# tui_subtab_click clicks the text $1 on the sub-tab line, the line under the area tab line; the usage line may
# stand between the header and the tab line. $2 names the line in the failure. Columns count as in tui_click.
tui_subtab_click() {
	cell=$(tui_screen | LC_ALL=C awk -v t="$1" -v tab="$tui_icon_overview " '
		under { if (i = index($0, t)) { p = substr($0, 1, i - 1); gsub(/[\200-\277]/, "", p); print length(p) + 1, NR }; exit }
		index($0, tab) { under = 1 }')
	[ -n "$cell" ] || fail "cannot click the $2 '$1', it is not on the sub-tab line: $(tui_screen)"
	set -- $cell
	tui_send -l "$(printf '\033[<0;%d;%dM\033[<0;%d;%dm' "$1" "$2" "$1" "$2")"
	sleep 0.4
}

# tui_area_marked tells whether the marked row of the open menu holds the area title matched by the pattern $1; the
# menu draws in a frame (│, or ║ in other charsets), a marked row starts with '>' and an area with pages shows a
# triangle before its title.
tui_area_marked() {
	grep -qE "[│║] > *(▾ |▸ )?($1) *[│║]"
}

# tui_area_folded tells whether the marked row of the open menu is the area title matched by the pattern $1 with a
# triangle, that is with pages.
tui_area_folded() {
	grep -qE "[│║] > *(▾|▸) ($1) *[│║]"
}

# tui_menu_open tells whether the menu of all areas is on the screen, by its title in either language.
tui_menu_open() {
	tui_screen | grep -qE 'All areas|Alle Bereiche'
}

# tui_area opens the area $1 (overview, stacks, runs, settings, containers, proposals, network or system) from the menu: m
# opens it with the mark on the open area, Home goes to its first row and Down walks to the title, in English or
# German. Enter on an area with pages would only fold it, so there the mark moves on to its first page, which the
# menu shows unfolded, and Enter opens that page. In the stack detail the menu shows the area the detail was opened
# from with the pages of the detail, and choosing one of them stays in the detail. So an area without pages of its own
# that shows a triangle is reached by leaving the detail with Escape and walking to it again. The menu must be gone
# afterwards, and the focus ends in the content.
tui_area() {
	case $1 in
	overview) ta_title='Overview|Übersicht' ta_pages= ;;
	stacks) ta_title='Stacks' ta_pages= ;;
	runs) ta_title='Runs|Läufe' ta_pages= ;;
	settings) ta_title='Settings|Einstellungen' ta_pages=1 ;;
	containers) ta_title='Containers|Container' ta_pages= ;;
	proposals) ta_title='Proposals|Vorschläge' ta_pages= ;;
	network) ta_title='Network|Netzwerk' ta_pages= ;;
	system) ta_title='System' ta_pages=1 ;;
	*) fail "tui_area: unknown area '$1'" ;;
	esac
	tui_send m
	tui_wait 'the menu' 10 tui_menu_open
	tui_send Home
	sleep 0.3
	tui_walk_down "the area $1 in the menu" tui_area_marked "$ta_title"
	if [ -z "$ta_pages" ] && tui_screen | tui_area_folded "$ta_title"; then
		tui_send Escape
		sleep 0.5
		tui_send Escape
		sleep 0.5
		tui_send m
		tui_wait 'the menu' 10 tui_menu_open
		tui_send Home
		sleep 0.3
		tui_walk_down "the area $1 in the menu after leaving the detail" tui_area_marked "$ta_title"
	fi
	[ -z "$ta_pages" ] || {
		tui_send Down
		sleep 0.3
	}
	tui_send Enter
	i=0
	while tui_menu_open; do
		i=$((i + 1))
		[ "$i" -lt 20 ] || fail "the menu stays open after the choice of the area $1: $(tui_screen)"
		sleep 0.25
	done
	# The choice leaves the focus on the tab line or the sub-tab line; down leads it into the content.
	tui_send Down
	sleep 0.3
}

# tui_system_tab clicks the sub-tab $1 of the System area and leads the focus into its content.
tui_system_tab() {
	tui_subtab_click "$1" sub-tab
	tui_send Down
	sleep 0.3
}

tui_tmux() {
	docker exec -u "$admin" "$host" tmux -L qdtui "$@"
}

# tui_screen prints the screen and appends it to the capture log, which the first-setup section searches for
# masked values at its end.
tui_screen() {
	tui_tmux capture-pane -p -t qdtui | tee -a "${tui_log:-/dev/null}" 2>/dev/null
}

# tui_send sends Escape as its CSI u sequence: a lone ESC byte waits for a following key and merges with it into
# Alt+key, which the interface ignores, while the full sequence reads as Escape at once.
tui_send() {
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

tui_has() {
	tui_screen | grep -qF -- "$1"
}

# tui_has_action checks that the action bar offers the hint $1, a key and its label such as 'd release'. The bar
# pads the gap between key and label, so any run of spaces matches and the key must not end a longer word.
tui_has_action() {
	tui_screen | grep -qE -- "(^|[^[:alnum:]])$(printf '%s' "$1" | sed 's/  */ +/g')"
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
	tui_screen | grep -qE '> Engine +│ system' || fail "the choice of the engine does not preselect system: $(tui_screen)"
	tui_send F2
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

# tui_wait_action waits up to $2 seconds until the action bar offers the hint $1, see tui_has_action.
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
		tw_cursor=$(printf '%s\n' "$tw_screen" | grep -nE '(^|[│║] )> ' || true)
		tui_send Down
		tw_n=0
		while :; do
			sleep 0.1
			tw_screen=$(tui_screen)
			tw_now=$(printf '%s\n' "$tw_screen" | grep -nE '(^|[│║] )> ' || true)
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
	tui_send F2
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

# tui_detail_tab clicks the page $1 of the stack detail on its sub-tab line. The focus stays on that line, outside
# the form of the page.
tui_detail_tab() {
	tui_subtab_click "$1" page
}

# tui_subtab opens the sub-tab of the Settings area that is named $1, whatever page was open, and leads the focus
# into its content. Opening the area puts the focus in the content, so the sub-tab line is not focused and
# draws no mark before its first tab. The name is clicked, as the page stands where only spaces precede it.
tui_subtab() {
	tui_area settings
	sleep 0.4
	tui_subtab_click "$1" sub-tab
	tui_send Down
	sleep 0.3
}

# tui_key_generate runs the form of the deploy key view and chooses to generate; the question is answered with y,
# the result dialog is closed and the focus leaves the form, so that one esc closes the view.
tui_key_generate() {
	tui_send e
	tui_wait 'store an existing key' 10
	tui_send Right
	sleep 0.3
	tui_send F2
	tui_wait 'Generate the deploy key for' 15
	tui_send y
	tui_wait 'The deploy key is generated' 30
	tui_send Enter Escape
}
