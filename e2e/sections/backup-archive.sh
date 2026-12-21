#!/bin/sh
# Section backup-archive: a snapshot as a tar or zip file, and the way back from such a file. The regular backup of the
# section backups saves a folder with known files, one owned by the administrator. The administrator exports that folder
# with sudo as tar and as zip: each file is new, mode 0600, owned by the administrator and holds the folder under its
# full path (restic names an entry by its path in the snapshot, also when only a folder is dumped). A second export to
# the same name is refused and leaves the first file as it was; without --confirm nothing is written. The command line
# lists both archives without sudo. An import of the tar file puts the changed and the removed file back to their old
# place with their content and owner; an import of the zip file puts the folder below another folder, owned by root, as
# a zip file has no owners. A tar file with a name that leads out of its folder is refused by the check and by the
# import, and nothing outside is created. It puts the host back as it found it.
# Needs backups: the target e2e-regular in a folder, its key $br_key and the regular backup that works.
# Sourced by run.sh; defines only functions and constants.

# ba_dir is the folder that is saved and exported, ba_out the folder of the archive files, ba_back the folder the zip
# file is restored into, ba_evil the files of the hostile archive.
ba_dir=/srv/e2e-archive
ba_out=/srv/e2e-archive-out
ba_back=/srv/e2e-archive-back
ba_evil=/srv/e2e-archive-evil
# ba_origin holds the trees of the archives of the origin check, ba_locked is the file in a locked part of /etc that they carry.
ba_origin=/srv/e2e-archive-origin
ba_locked=/etc/modprobe.d/e2e-origin.conf

# ba_listed succeeds when the archive $1 lists the path $2, as qhost backup archive shows it to the administrator.
ba_listed() {
	as_admin "qhost --output json backup archive '$1' 2>/dev/null" | jq -e --arg p "$2" '[.. | objects | select(.path == $p)] | length == 1' >/dev/null
}

# ba_export exports the folder of the snapshot $1 as the file $2 with sudo.
ba_export() {
	as_admin "sudo qhost backup export e2e-regular '$1' '$2' --path $ba_dir --confirm 2>&1"
}

# scenario_backup_archive proves the export and the import of an archive file; see the head of the section.
scenario_backup_archive() {
	step 'a folder with known files is saved by the regular backup'
	docker exec "$host" restic version >/dev/null 2>&1 || fail 'restic is not installed; scenario_backup_target_tui installs it'
	docker exec "$host" sh -ec "rm -rf $ba_dir $ba_out $ba_back $ba_evil; mkdir -p $ba_dir/sub $ba_out; printf 'alpha\n' >$ba_dir/a.txt; printf 'beta\n' >$ba_dir/sub/b.txt;
		chmod 640 $ba_dir/a.txt; chown $admin $ba_dir/sub/b.txt" || fail 'cannot make the files of the scenario'
	br_run ok 240
	ba_snap=$(as_admin 'qhost --output json backup snapshots 2>/dev/null' | jq -r '[.. | objects | select(has("id"))][0].id // empty')
	[ -n "$ba_snap" ] || fail 'backup snapshots shows no snapshot'
	br_in_snapshot "$ba_dir/a.txt" || fail "the snapshot does not hold $ba_dir/a.txt"

	step 'without --confirm the export writes nothing, with it the file is new, 0600 and the administrator is its owner'
	out=$(as_admin "sudo qhost backup export e2e-regular '$ba_snap' $ba_out/a.tar --path $ba_dir 2>&1") && fail "backup export without --confirm succeeded: $out"
	docker exec "$host" test ! -e "$ba_out/a.tar" || fail 'an export without --confirm wrote the file'
	out=$(ba_export "$ba_snap" "$ba_out/a.tar") || fail "backup export as tar failed: $out"
	out=$(ba_export "$ba_snap" "$ba_out/a.zip") || fail "backup export as zip failed: $out"
	for f in a.tar a.zip; do
		[ "$(docker exec "$host" stat -c %U:%a "$ba_out/$f")" = "$admin:600" ] || fail "the export $f is not $admin:600: $(docker exec "$host" stat -c %U:%a "$ba_out/$f")"
	done
	[ "$(docker exec "$host" sh -c "ls -A $ba_out | wc -l")" = 2 ] || fail "the export left more than the two files: $(docker exec "$host" ls -A $ba_out)"
	[ "$(docker exec "$host" head -c2 "$ba_out/a.zip")" = PK ] || fail 'the zip export is no zip file'
	docker exec "$host" tar -tf "$ba_out/a.tar" >/dev/null || fail 'tar cannot read the tar export'
	docker exec "$host" unzip -tq "$ba_out/a.zip" >/dev/null 2>&1 || log 'unzip is not on the host or cannot read the zip export; qhost reads it below'

	step 'a second export to the same name is refused and leaves the first file as it was'
	ba_sum=$(docker exec "$host" sha256sum "$ba_out/a.tar")
	out=$(ba_export "$ba_snap" "$ba_out/a.tar") && fail "a second export to the same name succeeded: $out"
	[ "$(docker exec "$host" sha256sum "$ba_out/a.tar")" = "$ba_sum" ] || fail 'a refused export changed the first file'
	docker exec "$host" ln -s "$ba_out/nowhere" "$ba_out/link.tar"
	out=$(ba_export "$ba_snap" "$ba_out/link.tar") && fail "an export through a dangling link succeeded: $out"
	docker exec "$host" test ! -e "$ba_out/nowhere" || fail 'an export followed a link and created its target'
	docker exec "$host" rm -f "$ba_out/link.tar"
	out=$(as_admin "sudo qhost backup export e2e-regular '$ba_snap' $ba_out/file.tar --path $ba_dir/a.txt --confirm 2>&1") && fail "the export of a single file as an archive succeeded: $out"
	[ "$(docker exec "$host" sh -c "ls -A $ba_out | wc -l")" = 2 ] || fail "a refused export left a file: $(docker exec "$host" ls -A $ba_out)"

	step 'the command line lists both archives with the full paths of the snapshot'
	for f in a.tar a.zip; do
		ba_listed "$ba_out/$f" "$ba_dir/a.txt" || fail "$f does not list $ba_dir/a.txt as the snapshot names it: $(as_admin "qhost backup archive '$ba_out/$f' 2>&1")"
		ba_listed "$ba_out/$f" "$ba_dir/sub/b.txt" || fail "$f does not list $ba_dir/sub/b.txt"
	done
	as_admin "qhost backup archive '$ba_out/a.tar' /nowhere >/dev/null 2>&1" && fail 'the list accepted a path the archive does not hold'

	step 'an import of the tar file puts the changed and the removed file back to their old place with content and owner'
	docker exec "$host" sh -ec "rm -f $ba_dir/a.txt; printf 'changed\n' >$ba_dir/sub/b.txt; chown root $ba_dir/sub/b.txt"
	out=$(as_admin "sudo qhost backup import '$ba_out/a.tar' $ba_dir 2>&1") && fail "backup import without --confirm succeeded: $out"
	docker exec "$host" test ! -e "$ba_dir/a.txt" || fail 'an import without --confirm restored the file'
	out=$(as_admin "sudo qhost backup import '$ba_out/a.tar' $ba_dir --confirm 2>&1") || fail "backup import of the tar file failed: $out"
	[ "$(docker exec "$host" cat "$ba_dir/a.txt")" = alpha ] || fail 'the import did not bring a.txt back'
	[ "$(docker exec "$host" stat -c %a "$ba_dir/a.txt")" = 640 ] || fail 'the import did not keep the mode of a.txt'
	[ "$(docker exec "$host" cat "$ba_dir/sub/b.txt")" = beta ] || fail 'the import did not replace the changed b.txt'
	[ "$(docker exec "$host" stat -c %U "$ba_dir/sub/b.txt")" = "$admin" ] || fail 'the import did not give b.txt its owner back'
	docker exec "$host" test ! -e /var/lib/qhost-host/restore || fail 'the import left the private folder behind'

	step 'an import of the zip file puts the folder below another folder, owned by root'
	out=$(as_admin "sudo qhost backup import '$ba_out/a.zip' $ba_dir --to $ba_back --confirm 2>&1") || fail "backup import of the zip file failed: $out"
	[ "$(docker exec "$host" cat "$ba_back$ba_dir/sub/b.txt")" = beta ] || fail "the zip import did not restore $ba_back$ba_dir/sub/b.txt"
	[ "$(docker exec "$host" stat -c %U "$ba_back$ba_dir/sub/b.txt")" = root ] || fail 'a file restored from zip is not owned by root'
	docker exec "$host" test ! -e /var/lib/qhost-host/restore || fail 'the zip import left the private folder behind'

	step 'a tar file with a name that leads out of its folder is refused by the list and by the import, and nothing outside is made'
	docker exec "$host" sh -ec "mkdir -p $ba_evil/x; printf 'evil\n' >$ba_evil/x/f; tar -cPf $ba_evil/evil.tar --transform 's,.*,../e2e-archive-escape/f,' $ba_evil/x/f; chown $admin $ba_evil/evil.tar" ||
		fail 'cannot make the hostile archive'
	as_admin "qhost backup archive '$ba_evil/evil.tar' >/dev/null 2>&1" && fail 'the list accepted an archive with a name that leads out'
	out=$(as_admin "sudo qhost backup import '$ba_evil/evil.tar' / --to $ba_evil/out --confirm 2>&1") && fail "the import accepted an archive with a name that leads out: $out"
	docker exec "$host" test ! -e "$ba_evil/out" || fail 'a refused import made its place'
	docker exec "$host" test ! -e /var/lib/qhost-host/restore || fail 'a refused import left the private folder behind'
	docker exec "$host" sh -c 'test ! -e /var/lib/qhost-host/e2e-archive-escape && test ! -e /srv/e2e-archive-escape' || fail 'an entry of the hostile archive was written outside the private folder'

	step 'an archive of this server brings /etc back whole, an archive of another server brings it back without the locked parts'
	docker exec "$host" test -d /etc/modprobe.d && ba_modprobe=yes || ba_modprobe=no
	docker exec "$host" sh -ec "mkdir -p $ba_origin/same/etc/modprobe.d $ba_origin/other/etc/modprobe.d &&
		cp /etc/machine-id $ba_origin/same/etc/machine-id && printf 'same\n' >$ba_origin/same/etc/e2e-origin-keep && printf 'same\n' >$ba_origin/same$ba_locked &&
		printf 'ffffffffffffffffffffffffffffffff\n' >$ba_origin/other/etc/machine-id && printf 'other\n' >$ba_origin/other/etc/e2e-origin-keep &&
		printf 'other\n' >$ba_origin/other$ba_locked && printf 'e2e-foreign\n' >$ba_origin/other/etc/fstab &&
		tar -C $ba_origin/same -cf $ba_origin/same.tar etc && tar -C $ba_origin/other -cf $ba_origin/other.tar etc" || fail 'cannot make the archives of the origin check'
	out=$(as_admin "sudo qhost backup import '$ba_origin/same.tar' /etc --confirm 2>&1") || fail "the import of /etc of this server failed: $out"
	[ "$(docker exec "$host" cat $ba_locked)" = same ] || fail 'the import of /etc of this server did not bring the locked part back'
	docker exec "$host" rm -f $ba_locked
	out=$(as_admin "sudo qhost backup import '$ba_origin/other.tar' /etc/fstab --confirm 2>&1") && fail "a locked part of another server was imported by itself: $out"
	printf '%s' "$out" | grep -q 'is not restored to its old place.*another folder' || fail "the refusal does not name the way into another folder: $out"
	docker exec "$host" test ! -e /var/lib/qhost-host/restore || fail 'the refused import of a locked part left the private folder behind'
	out=$(as_admin "sudo qhost backup import '$ba_origin/other.tar' /etc --confirm 2>&1") || fail "the import of /etc of another server failed: $out"
	[ "$(docker exec "$host" cat /etc/e2e-origin-keep)" = other ] || fail 'the import of /etc of another server did not bring the other files back'
	docker exec "$host" test ! -e $ba_locked || fail 'the import of /etc of another server brought a locked part back'
	docker exec "$host" sh -c 'grep -qs e2e-foreign /etc/fstab' && fail 'the import of /etc of another server overwrote fstab'
	printf '%s' "$out" | grep -q 'left out /etc/fstab' || fail "the output does not name the part that was left out: $out"
	out=$(as_admin "sudo qhost backup import '$ba_origin/other.tar' /etc/fstab --to $ba_back --confirm 2>&1") || fail "the import of a locked part into a folder failed: $out"
	[ "$(docker exec "$host" cat $ba_back/etc/fstab)" = e2e-foreign ] || fail 'a locked part did not come back into another folder'

	step 'the host is put back as it was found'
	docker exec "$host" rm -f /etc/e2e-origin-keep "$ba_locked"
	[ "$ba_modprobe" = yes ] || docker exec "$host" rmdir /etc/modprobe.d 2>/dev/null || true
	docker exec "$host" rm -rf "$ba_dir" "$ba_out" "$ba_back" "$ba_evil" "$ba_origin"
	log 'scenario: a folder of the snapshot was exported as tar and as zip, 0600 and owned by the administrator, never over a file, and both imports brought it back; a name that leads out was refused'
}
