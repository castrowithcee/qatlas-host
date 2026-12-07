#!/bin/sh
# Helpers of the e2e scenario for the package source of the simulated host (built into the base image, see
# base.Dockerfile): updates that apt sees without the internet.
# Sourced by run.sh; defines only functions and constants.

# packages_provide_updates makes the new versions of qhost-e2e-security (suite bookworm-security) and
# qhost-e2e-regular (suite bookworm-updates) available. Only the local source is refreshed: the Debian sources
# cannot be reached, and the list cleanup would delete their lists.
packages_provide_updates() {
	docker exec "$host" sh -ec '
		for suite in security updates; do
			echo "deb [trusted=yes] file:/srv/e2e-apt bookworm-$suite main"
		done >/etc/apt/sources.list.d/qhost-e2e.list
		apt-get update -qq -o Dir::Etc::sourcelist=/etc/apt/sources.list.d/qhost-e2e.list \
			-o Dir::Etc::sourceparts=- -o APT::Get::List-Cleanup=0'
}

# packages_reset_updates removes the local source and puts the old versions of the dummy packages back.
packages_reset_updates() {
	docker exec "$host" sh -ec '
		rm -f /etc/apt/sources.list.d/qhost-e2e.list /var/lib/apt/lists/*_srv_e2e-apt_*
		dpkg -i --force-downgrade /var/lib/qhost-e2e/old/*.deb >/dev/null'
}
