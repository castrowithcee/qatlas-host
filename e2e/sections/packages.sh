#!/bin/sh
# Section packages: the updates of the host through the package manager of its family, with the dummy packages of the
# local package source (see base.Dockerfile and lib/packages.sh): qhost host updates without root lists qhost-e2e-security
# as a security update and qhost-e2e-regular as an ordinary one; sudo qhost host apply packages.upgrade-security installs
# only the named security update and refuses a package that is no security update; packages.upgrade installs the rest;
# no update is listed afterwards, and the journal and the action log name both changes and the person behind sudo. It runs
# on Debian (apt) and on the Rocky Linux hosts (dnf).
# Needs install: the host service, the release and the journal of the host changes.
# Sourced by run.sh; defines only functions and constants.

# packages_listed prints the updates that qhost host updates reads without root, as JSON with every space and line break
# removed.
packages_listed() {
	out=$(as_admin 'qhost --output json host updates 2>&1') || fail "qhost host updates failed: $out"
	printf '%s' "$out" | tr -d ' \n'
}

# scenario_package_updates runs the section; see its head.
scenario_package_updates() {
	packages_provide_updates || fail 'cannot refresh the local package source'
	admin_uid=$(docker exec "$host" id -u "$admin")

	step 'host updates without root lists the security update as such and the regular one'
	flat=$(packages_listed)
	printf '%s' "$flat" | grep -q '"supported":true' || fail "host updates does not support this host: $flat"
	printf '%s' "$flat" | grep -q '"package":"qhost-e2e-security","installed":"[^"]*","available":"[^"]*","security":true' ||
		fail "host updates does not list qhost-e2e-security as a security update: $flat"
	printf '%s' "$flat" | grep -q '"package":"qhost-e2e-regular","installed":"[^"]*","available":"[^"]*","security":false' ||
		fail "host updates does not list qhost-e2e-regular as an ordinary update: $flat"

	step 'packages.upgrade-security installs only the named security update and refuses a package that is none'
	if out=$(as_admin 'sudo qhost host apply packages.upgrade-security qhost-e2e-regular --confirm 2>&1'); then
		fail "packages.upgrade-security took a package that is no security update: $out"
	fi
	[ "$(package_version qhost-e2e-regular)" = 1.0 ] || fail 'the refused security update changed qhost-e2e-regular'
	out=$(as_admin 'sudo qhost --output json host apply packages.upgrade-security qhost-e2e-security --confirm 2>&1') ||
		fail "packages.upgrade-security failed: $out"
	[ "$(package_version qhost-e2e-security)" = 1.1 ] || fail 'qhost-e2e-security was not updated'
	[ "$(package_version qhost-e2e-regular)" = 1.0 ] || fail 'the security update installed qhost-e2e-regular'
	flat=$(packages_listed)
	if printf '%s' "$flat" | grep -q 'qhost-e2e-security'; then fail "host updates still lists qhost-e2e-security: $flat"; fi
	printf '%s' "$flat" | grep -q 'qhost-e2e-regular' || fail "host updates lost qhost-e2e-regular: $flat"

	step 'packages.upgrade installs the rest and no update is listed afterwards'
	out=$(as_admin 'sudo qhost --output json host apply packages.upgrade --confirm 2>&1') || fail "packages.upgrade failed: $out"
	[ "$(package_version qhost-e2e-regular)" = 1.1 ] || fail 'qhost-e2e-regular was not updated'
	flat=$(packages_listed)
	if printf '%s' "$flat" | grep -q '"package":'; then fail "host updates still lists updates: $flat"; fi

	step 'the journal and the action log name both changes and the person behind sudo'
	out=$(as_admin 'sudo qhost --output json host journal 2>&1') || fail "sudo qhost host journal failed: $out"
	flat=$(printf '%s' "$out" | tr -d ' \n')
	for action in packages.upgrade-security packages.upgrade; do
		printf '%s' "$flat" | grep -q "\"action\":\"$action\"" || fail "the journal does not list $action: $out"
	done
	rows=$(host_audit_rows)
	for action in packages\\.upgrade-security packages\\.upgrade; do
		printf '%s' "$rows" | grep -q "\"client_uid\":$admin_uid,\"action\":\"host.change\",\"result\":\"success\"[^}]*\"change\":\"$action[0-9][^}]*\"sudo_uid\":$admin_uid" ||
			fail "the action log does not record $action for uid $admin_uid: $rows"
	done
	packages_reset_updates || fail 'cannot reset the package source'
	log 'scenario: the updates were listed, the security update and then the rest installed through sudo, and the log names the administrator'
}
