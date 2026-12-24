# scenario_profile_export is part of the section profiles; it uses the helpers of profiles.sh.
# Needs install. It proves sudo qhost profile export: two exports of the unchanged host are the same, the file belongs to
# the administrator who ran sudo with mode 0600, it holds no password or private key, and assigned to this host it shows
# no difference. The section sets the host without a profile folder as it started, with what it found put back.
# Sourced by run.sh; defines only functions and constants.

pfe_file=e2e-profile-export.yaml

# scenario_profile_export proves the profile of this host.
scenario_profile_export() {
	pf_restore
	pf_prepare
	trap pf_restore EXIT

	step 'sudo qhost profile export saves the host for the caller, the same every time and without a secret'
	out=$(as_admin "sudo qhost profile export --out ~/$pfe_file 2>&1") || fail "profile export failed: $out"
	out=$(as_admin "sudo qhost profile export --out ~/e2e-profile-export-again.yaml 2>&1") || fail "the second export failed: $out"
	as_admin "cmp ~/$pfe_file ~/e2e-profile-export-again.yaml" || fail 'two exports of the unchanged host differ'
	[ "$(as_admin "stat -c '%U %a' ~/$pfe_file")" = "$admin 600" ] ||
		fail "the file is not the caller's with mode 0600: $(as_admin "stat -c '%U %a' ~/$pfe_file")"
	pfe_text=$(as_admin "cat ~/$pfe_file")
	printf '%s' "$pfe_text" | grep -q '^format: 1$' || fail "the export is no profile: $pfe_text"
	if printf '%s' "$pfe_text" | grep -q -e 'PRIVATE KEY' -e 'password:'; then fail 'the export holds a secret'; fi
	pfe_hash=$(docker exec "$host" getent shadow "$admin" | cut -d : -f 2)
	case $pfe_hash in
	'$'*) if printf '%s' "$pfe_text" | grep -qF -- "$pfe_hash"; then fail 'the export holds the password hash'; fi ;;
	esac

	step 'the exported profile assigned to this host shows no difference'
	out=$(as_admin "sudo qhost profile assign base ~/$pfe_file --confirm 2>&1") || fail "profile assign of the export failed: $out"
	out=$(as_admin 'sudo qhost --output json profile compare 2>/dev/null') || fail "profile compare failed: $out"
	printf '%s' "$out" | jq -e 'length > 0 and all(.[]; .status == "fits")' >/dev/null ||
		fail "the host differs from its own profile: $out"
	out=$(as_admin 'sudo qhost profile unassign base --confirm 2>&1') || fail "profile unassign base failed: $out"

	trap - EXIT
	pf_restore
	log 'scenario: the host was exported as a profile that matches it'
}
