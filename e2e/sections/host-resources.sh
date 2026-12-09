#!/bin/sh
# Section host-resources: a small ext4 file system is made in the simulated host from an image on a loop device and
# mounted, because the measurement skips pseudo file systems such as tmpfs. A channel of the host with the webhook
# receiver selects the resource events, and the thresholds of the disk get a hold time of 0 seconds with the forecast
# off. Filling the file system above the warning threshold sends resource-warning with the mount and the value, filling
# it above the critical threshold sends resource-critical and qhost host resource-alerts lists the situation as
# critical, and emptying it sends resource-resolved and ends the list. The page Monitoring > Alerts of the interface
# shows the thresholds that were set. The section removes the file system, the image, the channel and the settings.
# Needs install: the host service and the group qhost of the installation. No other section needs this one.
# Sourced by run.sh; defines only functions and constants.

rs_mnt=/mnt/e2e-small rs_img=/var/tmp/e2e-small.img rs_channel=resources

# rs_prepare makes the image with an ext4 file system without reserved blocks and mounts it at $rs_mnt through a
# loop device. A container has the device nodes of its start only, so a node that is missing is made.
rs_prepare() {
	docker exec "$host" sh -ec "
		command -v mkfs.ext4 >/dev/null || { echo 'mkfs.ext4 is missing' >&2; exit 1; }
		mkdir -p '$rs_mnt'
		truncate -s 64M '$rs_img'
		mkfs.ext4 -q -F -m 0 '$rs_img'
		dev=\$(losetup -f --show '$rs_img' 2>/dev/null) || {
			[ -b /dev/loop250 ] || mknod /dev/loop250 b 7 250
			dev=\$(losetup --show /dev/loop250 '$rs_img')
		}
		echo \"\$dev\" >/run/e2e-small.loop
		mount \"\$dev\" '$rs_mnt'" || fail 'cannot make and mount a small file system in the simulated host'
}

# rs_clean unmounts and removes the file system and the image; it is safe to run twice.
rs_clean() {
	docker exec "$host" sh -c "
		umount '$rs_mnt' 2>/dev/null
		[ ! -f /run/e2e-small.loop ] || losetup -d \"\$(cat /run/e2e-small.loop)\" 2>/dev/null
		rm -rf /run/e2e-small.loop '$rs_img' '$rs_mnt'" || true
}

# rs_fill fills the file system up to $1 percent, at the lowest, with one file. ext4 reuses the blocks of a removed
# file only after the journal committed, so sync runs before the free blocks are counted.
rs_fill() {
	docker exec "$host" sh -ec "
		rm -f '$rs_mnt/fill'
		sync
		set -- \$(stat -f -c '%b %f %S' '$rs_mnt')
		want=\$((\$1 * $1 + 99))
		want=\$((want / 100))
		fallocate -l \$(((want - (\$1 - \$2)) * \$3)) '$rs_mnt/fill'" || fail "cannot fill the small file system to $1 percent"
}

# rs_alert_level prints the level of the disk situation of $rs_mnt that qhost host resource-alerts lists, empty for none.
rs_alert_level() {
	qd_stdout --output json host resource-alerts | jq -r --arg m "$rs_mnt" '.[] | select(.kind == "disk" and .mount == $m) | .level'
}

# rs_level_is succeeds when the level of the situation is $1; none is the empty level.
rs_level_is() {
	[ "$(rs_alert_level)" = "$1" ]
}

# rs_alerts_clear succeeds when no situation of the small file system is listed.
rs_alerts_clear() {
	[ -z "$(rs_alert_level)" ]
}

# rs_page_shown succeeds when the page Alerts shows the disk threshold that was set.
rs_page_shown() {
	tui_has 'Disk space' && tui_has ' 80 %'
}

# scenario_host_resources proves the report of a scarce file system and its end.
scenario_host_resources() {
	tui_log=$work/tui-resources-screens.log
	: >"$tui_log"
	rs_clean
	rs_prepare

	step 'a channel of the host selects the resource events, and the disk gets a warning at 80 percent, critical at 95, hold time 0'
	out=$(qd_in "$hook_url
$hook_signing_value
" notify add "$rs_channel" --type webhook --events resource-warning,resource-critical,resource-resolved) || fail "notify add $rs_channel failed: $out"
	out=$(qd host resource-alert-settings set --disk-warning=80 --disk-critical=95 --disk-duration=0s --forecast=false) ||
		fail "resource-alert-settings set failed: $out"
	rs_alerts_clear || fail "the small file system is listed before it is filled: $(qd host resource-alerts)"

	step 'above the warning threshold the channel hears resource-warning with the mount and the value'
	rs_fill 90
	wait_for 'the webhook for the warning' 60 hook_has /notify resource-warning "\\\"mount\\\":\\\"$rs_mnt\\\"" '\"value\":90'
	wait_for 'the warning level in the list' 30 rs_level_is warning

	step 'above the critical threshold the channel hears resource-critical and the list shows the critical level'
	# ext4 keeps about 2 percent of the free blocks for itself, so 98 percent cannot be allocated.
	rs_fill 96
	wait_for 'the webhook for the critical level' 60 hook_has /notify resource-critical "\\\"mount\\\":\\\"$rs_mnt\\\"" '\"value\":96'
	wait_for 'the critical level in the list' 30 rs_level_is critical

	step 'emptying the file system sends resource-resolved and ends the situation'
	docker exec "$host" rm -f "$rs_mnt/fill" || fail 'cannot empty the small file system'
	wait_for 'the webhook for the end of the situation' 60 hook_has /notify resource-resolved "\\\"mount\\\":\\\"$rs_mnt\\\""
	wait_for 'the empty list' 30 rs_alerts_clear

	step 'Monitoring > Alerts shows the thresholds that were set'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area monitoring/resources
	tui_wait 'the thresholds of the disk' 10 rs_page_shown
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true

	rs_clean
	out=$(qd notify remove "$rs_channel" --yes) || fail "notify remove $rs_channel failed: $out"
	out=$(qd host resource-alert-settings set --disk-warning=85 --disk-critical=95 --disk-duration=5m --forecast=true) ||
		fail "resource-alert-settings reset failed: $out"
	log "scenario: the channel heard of a small file system that filled up, at warning and at critical level, and of its end"
}
