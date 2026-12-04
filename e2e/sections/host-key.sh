#!/bin/sh
# Section host-key: a changed host key of the git server is refused, and replaced only with both fingerprints, there
# and back.
# Needs deploy: url and the host key bind_source pinned.
# Sourced by run.sh; defines only functions and constants.

# scanned_git_key prints the ed25519 host key the git server offers now.
scanned_git_key() {
	docker exec -u "$admin" "$host" ssh-keyscan -t ed25519 "git.$domain" 2>/dev/null | grep -v "^#" | cut -d ' ' -f 2,3
}

# scenario_host_key proves that qhost refuses a changed host key of the git server, that rekey replaces it only
# with the pinned and the presented fingerprint and takes it back with them swapped, and that the original keys work
# again.
scenario_host_key() {
	step 'a changed host key of the git server aborts qhost'
	original_key=$(scanned_git_key)
	old_fp=$(git_ed25519_fingerprint)
	pinned=$(known_hosts_sum)
	docker exec "$prefix-git" sh -ec 'mkdir -p /root/hostkeys-orig && mv /etc/ssh/ssh_host_* /root/hostkeys-orig/ && ssh-keygen -A >/dev/null && kill -HUP 1'
	rotated=
	rotate_failure=
	i=0
	while [ "$(scanned_git_key)" = "$original_key" ]; do
		i=$((i + 1))
		if [ "$i" -ge 20 ]; then rotate_failure=1; break; fi
		sleep 1
	done
	fetch_rc=0 set_rc=0 fetch_out= set_out= new_fp= probe_out= bad_rc=0 bad_out= yes_rc=0 rekey_rc=0 rekey_out= fetch_new_rc=0
	if [ -z "$rotate_failure" ]; then
		new_fp=$(git_ed25519_fingerprint)
		fetch_out=$(qd repo fetch) || fetch_rc=$?
		set_out=$(qd repo set "$url" --dir /opt/stacks --fingerprint "$new_fp") || set_rc=$?
		probe_out=$(qd_stdout repo probe "$url" --output json) || probe_out="failed: $probe_out"
	fi
	after=$(known_hosts_sum)
	if [ -z "$rotate_failure" ]; then
		bad_out=$(qd repo rekey "$url" --from "$new_fp" --to "$old_fp") || bad_rc=$?
		qd repo rekey "$url" --yes >/dev/null || yes_rc=$?
		unchanged=$(known_hosts_sum)
		rekey_out=$(qd repo rekey "$url" --from "$old_fp" --to "$new_fp") || rekey_rc=$?
		qd repo fetch >/dev/null || fetch_new_rc=$?
	fi
	# Restore the original keys first, so a failed assertion below leaves the environment as it was.
	docker exec "$prefix-git" sh -ec 'rm -f /etc/ssh/ssh_host_* && mv /root/hostkeys-orig/ssh_host_* /etc/ssh/ && rmdir /root/hostkeys-orig && kill -HUP 1'
	i=0
	while [ "$(scanned_git_key)" != "$original_key" ]; do
		i=$((i + 1))
		[ "$i" -lt 20 ] || fail 'the original host keys of the git server are not served again'
		sleep 1
	done
	[ -z "$rotate_failure" ] || fail 'the git server did not serve the rotated host key'
	[ "$fetch_rc" -ne 0 ] || fail "repo fetch succeeded against a changed host key: $fetch_out"
	[ "$set_rc" -ne 0 ] || fail "repo set succeeded against a changed host key: $set_out"
	printf '%s' "$fetch_out" | grep -qi 'host key' || fail "repo fetch does not name the host key: $fetch_out"
	printf '%s' "$set_out" | grep -qi 'host key' || fail "repo set does not name the host key: $set_out"
	[ "$after" = "$pinned" ] || fail 'the pinned host key changed'
	log "scenario: changed host key refused: fetch: $fetch_out | set: $set_out"
	printf '%s' "$probe_out" | grep -Eq '"changed": *true' || fail "repo probe does not report the changed key: $probe_out"
	printf '%s' "$probe_out" | grep -qF "$old_fp" || fail "repo probe does not show the pinned fingerprint: $probe_out"
	printf '%s' "$probe_out" | grep -qF "$new_fp" || fail "repo probe does not show the presented fingerprint: $probe_out"
	[ "$bad_rc" -ne 0 ] || fail "repo rekey accepted a wrong old fingerprint: $bad_out"
	[ "$yes_rc" -ne 0 ] || fail 'repo rekey accepted --yes without the fingerprints'
	[ "$unchanged" = "$pinned" ] || fail 'a refused repo rekey changed the pinned host key'
	[ "$rekey_rc" -eq 0 ] || fail "repo rekey with both fingerprints failed: $rekey_out"
	[ "$fetch_new_rc" -eq 0 ] || fail 'repo fetch fails after repo rekey'

	step 'rekey back with the fingerprints swapped restores the original host key'
	back_out=$(qd repo rekey "$url" --from "$new_fp" --to "$old_fp") || fail "repo rekey back failed: $back_out"
	[ "$(known_hosts_sum)" = "$pinned" ] || fail 'repo rekey back did not restore the pinned host key'

	step 'the original host key works again'
	qd repo fetch >/dev/null || fail 'repo fetch fails after the host keys were restored'
}
