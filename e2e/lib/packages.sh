#!/bin/sh
# Helpers of the e2e scenario for the package source of the simulated host (built into the base image, see
# base.Dockerfile): updates that the package manager sees without the internet, on Debian (apt) and on the Rocky
# Linux hosts (dnf).
# Sourced by run.sh; defines only functions and constants.

# repos_off is where a Rocky host keeps its own .repo files while the local source is on.
repos_off=/var/lib/qhost-e2e/repos-off

# packages_provide_updates makes the new versions of qhost-e2e-security (a security update) and qhost-e2e-regular
# available. Only the local source is refreshed: the other sources cannot be reached. On Debian the list cleanup
# would delete their lists; on Rocky the other .repo files are put aside, since dnf --cacheonly, which reads the
# updates, fails for a repository without a cache. The cache is built as root with the command of the refresh action.
packages_provide_updates() {
	case ${host_os:-} in
	rocky*)
		docker exec "${host:-}" sh -ec '
			mkdir -p '"$repos_off"'
			for f in /etc/yum.repos.d/*.repo; do
				[ "$f" = /etc/yum.repos.d/qhost-e2e.repo ] || mv "$f" '"$repos_off"'/
			done
			printf "[qhost-e2e]\nname=qhost e2e\nbaseurl=file:///srv/e2e-rpm\nenabled=1\ngpgcheck=0\nrepo_gpgcheck=0\n" \
				>/etc/yum.repos.d/qhost-e2e.repo
			dnf -y --refresh makecache >/dev/null'
		;;
	*)
		docker exec "${host:-}" sh -ec '
			for suite in security updates; do
				echo "deb [trusted=yes] file:/srv/e2e-apt bookworm-$suite main"
			done >/etc/apt/sources.list.d/qhost-e2e.list
			apt-get update -qq -o Dir::Etc::sourcelist=/etc/apt/sources.list.d/qhost-e2e.list \
				-o Dir::Etc::sourceparts=- -o APT::Get::List-Cleanup=0'
		;;
	esac
}

# packages_reset_updates removes the local source and puts the old versions of the dummy packages back.
packages_reset_updates() {
	case ${host_os:-} in
	rocky*)
		docker exec "${host:-}" sh -ec '
			rm -f /etc/yum.repos.d/qhost-e2e.repo
			rm -rf /var/cache/dnf/qhost-e2e-* /var/cache/libdnf5/qhost-e2e-*
			if [ -d '"$repos_off"' ]; then
				mv '"$repos_off"'/*.repo /etc/yum.repos.d/
				rmdir '"$repos_off"'
			fi
			rpm -Uvh --replacepkgs --oldpackage /var/lib/qhost-e2e/old/*.rpm >/dev/null'
		;;
	*)
		docker exec "${host:-}" sh -ec '
			rm -f /etc/apt/sources.list.d/qhost-e2e.list /var/lib/apt/lists/*_srv_e2e-apt_*
			dpkg -i --force-downgrade /var/lib/qhost-e2e/old/*.deb >/dev/null'
		;;
	esac
}

# package_tool prints the command that installs packages on the host: apt-get or dnf.
package_tool() {
	case ${host_os:-} in rocky*) echo dnf ;; *) echo apt-get ;; esac
}

# package_version prints the installed version of the package $1, empty when it is not installed.
package_version() {
	case ${host_os:-} in
	rocky*) docker exec "${host:-}" rpm -q --queryformat '%{VERSION}' "$1" 2>/dev/null | grep -v ' ' || true ;;
	*) docker exec "${host:-}" dpkg-query -W -f '${Status}|${Version}\n' "$1" 2>/dev/null | sed -n 's/^install ok installed|//p' ;;
	esac
}

# package_install_by_hand installs the dummy package of the test recipe, version 1.0, without qhost.
package_install_by_hand() {
	case ${host_os:-} in
	rocky*) docker exec "${host:-}" rpm -i "/srv/e2e-rpm/${test_recipe_package}-1.0-1.noarch.rpm" ;;
	*) docker exec "${host:-}" dpkg -i "/srv/e2e-apt/pool/updates/${test_recipe_package}_1.0_all.deb" >/dev/null ;;
	esac
}

# package_remove_by_hand removes the dummy package of the test recipe without qhost.
package_remove_by_hand() {
	case ${host_os:-} in
	rocky*) docker exec "${host:-}" rpm -e "$test_recipe_package" ;;
	*) docker exec "${host:-}" dpkg -r "$test_recipe_package" >/dev/null ;;
	esac
}
