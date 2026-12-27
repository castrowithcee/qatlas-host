# Base images of the e2e environment: everything that needs the internet to build. e2e/run.sh deps builds one
# image per target, tagged by the hash of this file; up builds on them without network.

# Release of the Rocky Linux host target; a global argument must precede the first FROM.
ARG ROCKY=9
# Options of every curl call below: a timeout or a transient HTTP error (408, 429, 500, 502, 503, 504) is retried for
# about five minutes, any other error fails at once. Not a .curlrc, which would stay on the simulated host.
ARG CURL_RETRY="--retry 8 --retry-max-time 300 --connect-timeout 15 --max-time 120"

# A copy of what installing CrowdSec fetches from the internet, for the section crowdsec, which serves it on the
# simulated host under the real names. The package source of CrowdSec on packagecloud.io keeps its index as packagecloud
# signed it, so that the key of the recipe verifies it, with the newest crowdsec and crowdsec-firewall-bouncer-nftables;
# apt reads the copy once here, which checks the signature and every file. Of the CrowdSec Hub there are the latest
# version, by which cscli chooses the branch of the hub, the index of that branch with the content of every item, so
# that cscli downloads no item file, and the data files of the items that 'cscli setup unattended' installs on the
# simulated host: the collection crowdsecurity/linux, which holds crowdsecurity/sshd, and the parser
# crowdsecurity/whitelists.
FROM debian:12 AS crowdsec-mirror

ARG CURL_RETRY

RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl jq
RUN set -eu; \
	arch=$(dpkg --print-architecture); m=/srv/e2e-crowdsec; repo=crowdsec/crowdsec/debian; dist=$repo/dists/bookworm; \
	mkdir -p "$m/$dist"; cd "$m"; \
	curl $CURL_RETRY -fsSL -o crowdsec/crowdsec/gpgkey https://packagecloud.io/crowdsec/crowdsec/gpgkey; \
	curl $CURL_RETRY -fsSL -o "$dist/InRelease" "https://packagecloud.io/$dist/InRelease"; \
	sed -n '/^SHA256:/,/^[^ ]/p' "$dist/InRelease" | awk -v d="main/binary-$arch/" 'index($3, d) == 1 { print $1, $3 }' | \
	while read -r sum file; do \
		curl $CURL_RETRY -fsSL --create-dirs -o "$dist/$file" "https://packagecloud.io/$dist/$file"; \
		echo "$sum  $dist/$file" | sha256sum -c --quiet; \
		mkdir -p "$dist/${file%/*}/by-hash/SHA256"; cp "$dist/$file" "$dist/${file%/*}/by-hash/SHA256/$sum"; \
	done; \
	# curl --create-dirs makes folders 0750, which the sandbox user of apt cannot enter.
	chmod -R a+rX "$m"; \
	cp crowdsec/crowdsec/gpgkey /tmp/crowdsec.asc; \
	rm -f /etc/apt/sources.list /etc/apt/sources.list.d/*; \
	echo "deb [signed-by=/tmp/crowdsec.asc] file:$m/$repo bookworm main" >/etc/apt/sources.list.d/crowdsec.list; \
	apt-get update -qq; \
	for pkg in crowdsec crowdsec-firewall-bouncer-nftables; do \
		file=$(apt-cache show --no-all-versions "$pkg" | sed -n 's/^Filename: //p'); \
		curl $CURL_RETRY -fsSL --create-dirs -o "$repo/$file" "https://packagecloud.io/$repo/$file"; \
	done; \
	(cd /tmp && apt-get download -qq crowdsec crowdsec-firewall-bouncer-nftables && rm -f ./*.deb); \
	ver=$(apt-cache show --no-all-versions crowdsec | sed -n 's/^Version: //p'); \
	curl $CURL_RETRY -fsSL -o latest https://version.crowdsec.net/latest; \
	branch=master; \
	[ "$(printf '%s\n' "$(jq -r .name latest)" "v$ver" | sort -V | tail -n 1)" = "v$ver" ] || branch=v$ver; \
	index=crowdsecurity/$branch/.index.json; \
	curl $CURL_RETRY -fsSL --create-dirs -o "$index" "https://cdn-hub.crowdsec.net/$index?with_content=true"; \
	jq -r '. as $idx | def items($t; $n): [$t, $n], ($idx[$t][$n] as $i | ("parsers", "postoverflows", "scenarios", "contexts", "appsec-configs", "appsec-rules", "collections") as $k | ($i[$k] // [])[] as $s | items($k; $s)); [items("collections"; "crowdsecurity/linux"), items("parsers"; "crowdsecurity/whitelists")] | unique[] as [$t, $n] | $idx[$t][$n].content' "$index" >/tmp/hub-items; \
	sed -n 's/^[[:space:]-]*source_url:[[:space:]]*//p' /tmp/hub-items | sort -u | while read -r url; do \
		case $url in https://hub-data.crowdsec.net/*) ;; *) echo "a data file outside hub-data.crowdsec.net: $url" >&2; exit 1 ;; esac; \
		curl $CURL_RETRY -fsSL --create-dirs -o "${url#https://hub-data.crowdsec.net/}" "$url"; \
	done; \
	chmod -R a+rX "$m"

# Simulated Linux host: systemd as init, Docker CE, and the tools an administrator expects.
FROM debian:12 AS host

ARG CURL_RETRY

ENV container=docker DEBIAN_FRONTEND=noninteractive

RUN apt-get update \
	&& apt-get install -y --no-install-recommends systemd systemd-sysv dbus ca-certificates curl tmux git \
		openssh-client openssh-server sudo acl unattended-upgrades apt-utils ufw \
	&& install -m 0755 -d /etc/apt/keyrings \
	&& curl $CURL_RETRY -fsSL https://download.docker.com/linux/debian/gpg -o /etc/apt/keyrings/docker.asc \
	&& echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/debian bookworm stable" \
		>/etc/apt/sources.list.d/docker.list \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends docker-ce docker-ce-cli containerd.io docker-compose-plugin \
		docker-ce-rootless-extras uidmap dbus-user-session slirp4netns iproute2 iputils-ping \
	&& rm -rf /var/lib/apt/lists/* \
	&& systemctl enable docker containerd ssh \
	&& systemctl disable unattended-upgrades apt-daily.timer apt-daily-upgrade.timer \
	&& rm -f /etc/apt/apt.conf.d/20auto-upgrades

# A package source on disk for the update tests, since the host has no internet when they run: dummy packages in
# two versions. The old versions are installed; the new ones sit in a security suite and a regular one, labelled
# like the Debian archive so that apt and unattended-upgrades treat bookworm-security as security updates. e2e/lib
# adds the source to apt and resets it. The files are trusted by the source entry, so no key is needed. A third
# dummy package, qhost-e2e-recipe, is not installed in the image: it is the package of the test recipe and sits in
# the regular suite only, as does a dummy make for the recipe make in the section argus. So are the real packages restic and borgbackup of Debian, downloaded here with what borg needs
# beyond the image, for the recipes of restic and borg and the backup targets, which run them, and so are
# wireguard-tools for the recipe wireguard and cron for the section restore-state. For restic and wireguard-tools the
# build checks that their dependencies are in the image
# already, as the source offers no other package; the recommended kernel module of wireguard-tools is not there, the
# kernel of the machine brings it. The Rocky source below has none of them.
# Another, tailscale, stands in for the client of Tailscale, whose package source cannot be reached: a script that
# answers 'status --json' from a state file (NeedsLogin unless the file says Running) with made-up values, and a unit
# that only sleeps. It is not installed either; the recipe tailscale installs it.
# The packages of the recipes fail2ban and aide and those of Debian that the firewall bouncer of CrowdSec depends on sit there
# too, not installed: only those the image lacks are downloaded, so no installed package gets an update, and with
# the recommendations, as apt installs them.
RUN set -eu; \
	arch=$(dpkg --print-architecture); \
	repo=/srv/e2e-apt; old=/var/lib/qhost-e2e/old; \
	mkdir -p "$repo/pool/security" "$repo/pool/updates" "$old"; \
	cache=/tmp/qhost-e2e-debs; mkdir -p "$cache/partial"; chown _apt "$cache/partial"; \
	apt-get update -qq; \
	apt-get install -qq -y --download-only -o "Dir::Cache::archives=$cache" fail2ban python3-systemd nftables gettext-base >/dev/null; \
	mv "$cache"/*.deb "$repo/pool/updates/"; \
	apt-get install -qq -y --no-install-recommends --download-only -o "Dir::Cache::archives=$cache" aide >/dev/null; \
	mv "$cache"/*.deb "$repo/pool/updates/"; \
	apt-get install -qq -y --no-install-recommends --download-only -o "Dir::Cache::archives=$cache" borgbackup cron >/dev/null; \
	mv "$cache"/*.deb "$repo/pool/updates/"; \
	(cd "$repo/pool/updates" && apt-get download restic wireguard-tools); \
	for pkg in restic wireguard-tools; do \
		[ "$(apt-get install -s --no-install-recommends "$pkg" | grep -c '^Inst ')" = 1 ] || \
			{ echo "$pkg needs packages that are not in the image" >&2; exit 1; }; \
	done; \
	rm -rf "$cache" /var/lib/apt/lists/*; \
	for spec in "qhost-e2e-security 1.0 $old" "qhost-e2e-security 1.1 $repo/pool/security" \
		"qhost-e2e-regular 1.0 $old" "qhost-e2e-regular 1.1 $repo/pool/updates" "qhost-e2e-recipe 1.0 $repo/pool/updates" \
		"fzf 1.0 $repo/pool/updates" "micro 1.0 $repo/pool/updates" "make 1.0 $repo/pool/updates"; do \
		set -- $spec; \
		pkg=$(mktemp -d); mkdir "$pkg/DEBIAN"; \
		printf 'Package: %s\nVersion: %s\nArchitecture: all\nMaintainer: qhost e2e\nDescription: e2e dummy package\n' "$1" "$2" >"$pkg/DEBIAN/control"; \
		dpkg-deb --build "$pkg" "$3/$1_$2_all.deb" >/dev/null; rm -rf "$pkg"; \
	done; \
	pkg=$(mktemp -d); mkdir -p "$pkg/DEBIAN" "$pkg/usr/bin" "$pkg/lib/systemd/system"; \
	printf 'Package: tailscale\nVersion: 1.0\nArchitecture: all\nMaintainer: qhost e2e\nDescription: e2e stand-in for the Tailscale client\n' >"$pkg/DEBIAN/control"; \
	printf '%s\n' '#!/bin/sh' '[ "$1 $2" = "status --json" ] || exit 1' \
		'case $(cat /var/lib/qhost-e2e/tailscale-state 2>/dev/null) in' \
		'Running) printf "%s\n" '"'"'{"Version":"1.0.0-e2e","BackendState":"Running","TailscaleIPs":["100.64.0.1"],"Self":{"DNSName":"e2e-host.example.ts.net.","TailscaleIPs":["100.64.0.1"]},"CurrentTailnet":{"Name":"example.ts.net"}}'"'"' ;;' \
		'*) printf "%s\n" '"'"'{"Version":"1.0.0-e2e","BackendState":"NeedsLogin","TailscaleIPs":null,"Self":null,"CurrentTailnet":null}'"'"' ;;' \
		'esac' >"$pkg/usr/bin/tailscale"; \
	chmod 0755 "$pkg/usr/bin/tailscale"; \
	printf '[Unit]\nDescription=e2e stand-in for tailscaled\n[Service]\nExecStart=/bin/sleep infinity\n[Install]\nWantedBy=multi-user.target\n' >"$pkg/lib/systemd/system/tailscaled.service"; \
	dpkg-deb --build "$pkg" "$repo/pool/updates/tailscale_1.0_all.deb" >/dev/null; rm -rf "$pkg"; \
	dpkg -i "$old"/*.deb >/dev/null; \
	pkg=$(mktemp -d); mkdir -p "$pkg/DEBIAN" "$pkg/lib/systemd/system" "$pkg/etc/cron.d" /var/lib/qhost-e2e/traces; \
	printf 'Package: e2e-packaged\nVersion: 1.0\nArchitecture: all\nMaintainer: qhost e2e\nDescription: e2e package with a unit and a cron job\n' >"$pkg/DEBIAN/control"; \
	printf '[Unit]\nDescription=e2e packaged\n[Service]\nType=oneshot\nExecStart=/bin/true\n' >"$pkg/lib/systemd/system/e2e-packaged.service"; \
	printf '17 4 * * * root /bin/true\n' >"$pkg/etc/cron.d/e2e-packaged"; \
	dpkg-deb --build "$pkg" /var/lib/qhost-e2e/traces/e2e-packaged.deb >/dev/null; rm -rf "$pkg"; \
	for v in 1.0 2.0; do \
		pkg=$(mktemp -d); mkdir -p "$pkg/DEBIAN" "$pkg/usr/bin"; \
		printf 'Package: e2e-program\nVersion: %s\nArchitecture: all\nMaintainer: qhost e2e\nDescription: e2e package with a program\n' "$v" >"$pkg/DEBIAN/control"; \
		printf '#!/bin/sh\necho %s\n' "$v" >"$pkg/usr/bin/e2e-program"; chmod 0755 "$pkg/usr/bin/e2e-program"; \
		(cd "$pkg" && md5sum usr/bin/e2e-program >DEBIAN/md5sums); \
		dpkg-deb --build "$pkg" "/var/lib/qhost-e2e/traces/e2e-program_$v.deb" >/dev/null; rm -rf "$pkg"; \
	done; \
	cd "$repo"; \
	for suite in security updates; do \
		dist=dists/bookworm-$suite; \
		mkdir -p "$dist/main/binary-$arch"; \
		apt-ftparchive packages "pool/$suite" >"$dist/main/binary-$arch/Packages"; \
		label=Debian; [ $suite = security ] && label=Debian-Security; \
		apt-ftparchive -o APT::FTPArchive::Release::Origin=Debian -o "APT::FTPArchive::Release::Label=$label" \
			-o "APT::FTPArchive::Release::Suite=bookworm-$suite" -o "APT::FTPArchive::Release::Codename=bookworm-$suite" \
			-o "APT::FTPArchive::Release::Architectures=$arch" -o APT::FTPArchive::Release::Components=main \
			release "$dist" >"$dist/Release"; \
	done

# The copy of the package source of CrowdSec and of the CrowdSec Hub (stage crowdsec-mirror), which the section
# crowdsec serves on this host.
COPY --from=crowdsec-mirror /srv/e2e-crowdsec /srv/e2e-crowdsec

# The test registry mirrors Docker Hub for the images the stacks and qhost pull by their Hub names (the backup
# helper busybox by digest); the host has no other way to reach Docker Hub.
RUN mkdir -p /etc/docker \
	&& echo '{"registry-mirrors": ["https://registry.qhoste2e.test"]}' >/etc/docker/daemon.json

# An administrator account the way a real host has one.
RUN useradd --create-home --shell /bin/bash --groups sudo e2e-admin \
	&& echo 'e2e-admin ALL=(ALL) NOPASSWD:ALL' >/etc/sudoers.d/e2e-admin \
	&& chmod 0440 /etc/sudoers.d/e2e-admin

# A user with a rootless Docker engine of its own, which e2e/run.sh up starts; not in sudo or docker. Its sub-IDs
# lie below 65536 because a rootless Docker on the machine gives the simulated host only that many IDs. The
# engine keeps its data on a volume mounted at its data folder, which takes over the owner of the folder here.
RUN useradd --create-home --uid 1001 --shell /bin/bash e2e-rootless \
	&& touch /etc/subuid /etc/subgid && sed -i '/^e2e-rootless:/d' /etc/subuid /etc/subgid \
	&& echo 'e2e-rootless:10000:55000' | tee -a /etc/subuid >>/etc/subgid \
	&& install -d -o e2e-rootless -g e2e-rootless /home/e2e-rootless/.local /home/e2e-rootless/.local/share \
		/home/e2e-rootless/.local/share/docker

# systemd leaves mount propagation to the container manager, and Docker makes every mount private. A real host
# has shared mounts, which systemd needs to pass credentials to a service (LoadCredentialEncrypted).
STOPSIGNAL SIGRTMIN+3
CMD ["/bin/sh", "-c", "mount --make-rshared / && exec /sbin/init"]

# Simulated host without Docker, for the recipe Docker: the host above with Docker CE taken out again and the group
# docker gone. The five packages of the recipe stay on disk, as the package source of Docker that the recipe writes:
# /srv/e2e-docker/linux/debian, served for download.docker.com by the section docker. Their dependencies are in
# the image already. The source is not signed, so this image lets apt use it; the recipe still writes the real key.
FROM host AS host-nodocker

RUN set -eu; \
	arch=$(dpkg --print-architecture); \
	repo=/srv/e2e-docker/linux/debian; \
	mkdir -p "$repo/pool" "$repo/dists/bookworm/stable/binary-$arch"; \
	apt-get update -qq; \
	(cd "$repo/pool" && apt-get download docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin); \
	cd "$repo"; \
	apt-ftparchive packages pool >"dists/bookworm/stable/binary-$arch/Packages"; \
	apt-ftparchive -o APT::FTPArchive::Release::Codename=bookworm -o APT::FTPArchive::Release::Suite=bookworm \
		-o "APT::FTPArchive::Release::Architectures=$arch" -o APT::FTPArchive::Release::Components=stable \
		release dists/bookworm >dists/bookworm/Release; \
	apt-get purge -y docker-ce docker-ce-cli containerd.io docker-compose-plugin docker-ce-rootless-extras; \
	rm -rf /var/lib/docker /var/lib/containerd /etc/docker /var/lib/apt/lists/* /etc/apt/sources.list /etc/apt/sources.list.d/* \
		/etc/apt/keyrings/docker.asc; \
	(getent group docker >/dev/null && groupdel docker || true); \
	printf 'Acquire::AllowInsecureRepositories "true";\nAPT::Get::AllowUnauthenticated "true";\n' >/etc/apt/apt.conf.d/99e2e-unsigned

# Simulated host of the RHEL family, built per release with --build-arg ROCKY=9 or 10: the same as the target host
# on Rocky Linux. The administrator is in the group wheel, which RHEL grants sudo.
FROM rockylinux/rockylinux:${ROCKY} AS host-rocky

ENV container=docker

# curl-minimal of the image already serves curl; the Docker repository of RHEL serves Rocky as well.
RUN dnf install -y systemd dbus-daemon ca-certificates tmux git openssh-clients openssh-server sudo dnf-plugins-core \
	&& dnf config-manager --add-repo https://download.docker.com/linux/rhel/docker-ce.repo \
	&& dnf install -y docker-ce docker-ce-cli containerd.io docker-compose-plugin docker-ce-rootless-extras \
		shadow-utils iproute iptables-nft procps-ng slirp4netns which hostname cronie acl perl-interpreter \
		jq e2fsprogs iputils \
	&& dnf clean all \
	&& systemctl enable docker containerd sshd

# A package source on disk for the update tests, since the host has no internet when they run: the counterpart of the
# Debian one above. Dummy packages in two versions: the old ones are installed, the new ones sit in the repository
# /srv/e2e-rpm, where an advisory (updateinfo.xml) names qhost-e2e-security 1.1 as a security update. A third dummy
# package, qhost-e2e-recipe, is not installed: it is the package of the test recipe, and neither is mc, a stand-in for the
# package of the distribution, nor make, another stand-in, for the section argus, nor wireguard-tools and aide with what it
# lacks of the image, the real ones; systemd-resolved, which it needs, is in the image. restic,
# borgbackup, fzf, micro and fail2ban-server are real packages of EPEL, kept for the sections epel and fail2ban (see
# below). e2e/lib writes the .repo file, so the source is off until a
# test needs it; it needs no key. rpm-build and createrepo_c stay in the image.
RUN dnf install -y rpm-build createrepo_c systemd-resolved && dnf clean all

# The service of the automatic updates, installed with its timer off like unattended-upgrades on Debian: the host
# reaches no package source of the internet when the tests run.
RUN dnf install -y dnf-automatic && dnf clean all

# A container has no kernel of its own and lacks what a Rocky Linux server has for its modules, the folder
# /etc/modules-load.d and modprobe: the recipe netbird writes there and calls it on Rocky Linux 9. The stand-in only notes
# its call; the SELinux VM loads the real module.
RUN mkdir -p /etc/modules-load.d && test ! -e /usr/sbin/modprobe \
	&& printf '#!/bin/sh\necho "$*" >>/var/log/e2e-modprobe\n' >/usr/sbin/modprobe && chmod 755 /usr/sbin/modprobe

# firewalld with its default backend nftables, installed and stopped like ufw on Debian: only the section firewalld starts
# it, so that no other section runs behind a firewall, and puts it back stopped.
# The package enables it; at boot it would race with the first start of Docker, which asks it for a zone.
RUN dnf install -y firewalld && dnf clean all && systemctl disable firewalld
# ping and script, which the section vpn needs on its hosts and devices.
RUN dnf install -y iputils /usr/bin/script && dnf clean all
# The AppArmor profile of wg-quick on an Ubuntu machine holds inside a privileged container too and knows ip only as
# /usr/bin/ip, where Debian has it. wg-quick looks in /usr/bin first; a link would count as its target.
RUN cp /usr/sbin/ip /usr/bin/ip
# An installed host has this folder, the container image does not.
RUN mkdir -p /etc/sysctl.d
RUN set -eu; \
	repo=/srv/e2e-rpm; old=/var/lib/qhost-e2e/old; top=$(mktemp -d); \
	mkdir -p "$repo" "$old"; \
	for spec in "qhost-e2e-security 1.0 $old" "qhost-e2e-security 1.1 $repo" \
		"qhost-e2e-regular 1.0 $old" "qhost-e2e-regular 1.1 $repo" "qhost-e2e-recipe 1.0 $repo" "mc 1.0 $repo" "make 1.0 $repo"; do \
		set -- $spec; \
		printf 'Name: %s\nVersion: %s\nRelease: 1\nSummary: e2e dummy package\nLicense: MIT\nBuildArch: noarch\n%%description\ne2e dummy package\n%%files\n' \
			"$1" "$2" >"$top/p.spec"; \
		rpmbuild -bb --quiet --define "_topdir $top" --define "_rpmdir $top/out" "$top/p.spec"; \
		mv "$top/out/noarch/$1-$2-1.noarch.rpm" "$3/"; \
	done; \
	mkdir -p /var/lib/qhost-e2e/traces; \
	printf '%s\n' 'Name: e2e-packaged' 'Version: 1.0' 'Release: 1' 'Summary: e2e package with a unit and a cron job' 'License: MIT' 'BuildArch: noarch' \
		'%description' 'e2e package with a unit and a cron job' '%install' \
		'mkdir -p %{buildroot}/usr/lib/systemd/system %{buildroot}/etc/cron.d' \
		'printf "[Unit]\nDescription=e2e packaged\n[Service]\nType=oneshot\nExecStart=/bin/true\n" >%{buildroot}/usr/lib/systemd/system/e2e-packaged.service' \
		'echo "17 4 * * * root /bin/true" >%{buildroot}/etc/cron.d/e2e-packaged' \
		'%files' '/usr/lib/systemd/system/e2e-packaged.service' '/etc/cron.d/e2e-packaged' >"$top/p.spec"; \
	rpmbuild -bb --quiet --define "_topdir $top" --define "_rpmdir $top/out" "$top/p.spec"; \
	mv "$top"/out/noarch/e2e-packaged-*.rpm /var/lib/qhost-e2e/traces/e2e-packaged.rpm; \
	for v in 1.0 2.0; do \
		printf '%s\n' 'Name: e2e-program' "Version: $v" 'Release: 1' 'Summary: e2e package with a program' 'License: MIT' 'BuildArch: noarch' \
			'%description' 'e2e package with a program' '%install' 'mkdir -p %{buildroot}/usr/bin' \
			"printf '#!/bin/sh\\necho $v\\n' >%{buildroot}/usr/bin/e2e-program" \
			'%files' '%attr(0755,root,root) /usr/bin/e2e-program' >"$top/p.spec"; \
		rpmbuild -bb --quiet --define "_topdir $top" --define "_rpmdir $top/out" "$top/p.spec"; \
		mv "$top/out/noarch/e2e-program-$v-1.noarch.rpm" "/var/lib/qhost-e2e/traces/e2e-program_$v.rpm"; \
	done; \
	rm -rf "$top"; \
	rpm -i "$old"/*.rpm; \
	dnf download --destdir "$repo" wireguard-tools; \
	rpm -i --test "$repo"/wireguard-tools-*.rpm; \
	aide=$(mktemp -d); dnf download --resolve --destdir "$aide" aide; \
	rpm -i --test "$aide"/*.rpm; mv "$aide"/*.rpm "$repo"/; rmdir "$aide"; \
	createrepo_c -q "$repo"; \
	printf '%s\n' '<?xml version="1.0" encoding="UTF-8"?>' '<updates>' \
		'<update from="qhost-e2e" status="stable" type="security" version="1">' \
		'<id>QHOST-E2E-0001</id><title>qhost-e2e-security security update</title>' \
		'<issued date="2024-01-01 00:00:00"/><severity>Important</severity>' \
		'<description>Dummy advisory of the e2e tests.</description><references/>' \
		'<pkglist><collection short="qhost-e2e"><name>qhost-e2e</name>' \
		'<package name="qhost-e2e-security" version="1.1" release="1" epoch="0" arch="noarch" src="qhost-e2e-security-1.1-1.src.rpm">' \
		'<filename>qhost-e2e-security-1.1-1.noarch.rpm</filename></package>' \
		'</collection></pkglist></update>' '</updates>' >/tmp/updateinfo.xml; \
	modifyrepo_c /tmp/updateinfo.xml "$repo/repodata"; \
	rm -f /tmp/updateinfo.xml

# A copy of EPEL for the sections epel and fail2ban, which serve it on the simulated host for the metalink of the Fedora
# project and for a mirror: the real restic, borgbackup, fzf, micro and fail2ban-server packages with the signature of EPEL, which the
# key of the recipe checks, an index made here, and a metalink that names it, as mirrors.fedoraproject.org does for a
# mirror. With fail2ban-server comes fail2ban-selinux, which it needs where the targeted policy is installed. Everything the
# packages need is installed and stays in the image, as for the package source of Docker below; they and the EPEL key are
# taken out again, so that the host has no EPEL. What fail2ban needs of the distribution is installed by name, so that dnf
# does not take it away with fail2ban. /srv/e2e-crb is the empty repository of the stand-in for CRB, whose .repo file the
# section writes.
RUN set -eu; \
	major=$(rpm -E %rhel); arch=$(uname -m); mirror=epel-mirror.qhoste2e.test; top=/srv/e2e-epel; \
	repo=$top/pub/epel/$major/Everything/$arch; \
	dnf install -y epel-release; \
	dnf config-manager --set-enabled crb; \
	dnf install -y python3-systemd nftables policycoreutils-python-utils; \
	dnf install -y restic borgbackup fzf micro fail2ban-server; \
	mkdir -p "$repo"; \
	dnf download --destdir "$repo" restic borgbackup fzf micro fail2ban-server fail2ban-selinux; \
	rpm -e restic borgbackup fzf micro $(rpm -qa 'fail2ban*'); \
	rm -rf /etc/fail2ban /var/lib/fail2ban; \
	dnf remove -y epel-release; \
	for key in $(rpm -qa gpg-pubkey --queryformat '%{NAME}-%{VERSION}-%{RELEASE} %{SUMMARY}\n' | awk 'tolower($0) ~ /epel/ { print $1 }'); do rpm -e "$key"; done; \
	dnf config-manager --set-disabled crb; \
	dnf clean all; \
	createrepo_c -q "$repo"; \
	repomd=$repo/repodata/repomd.xml; \
	printf '%s\n' '<?xml version="1.0" encoding="utf-8"?>' \
		'<metalink version="3.0" xmlns="http://www.metalinker.org/" xmlns:mm0="http://fedorahosted.org/mirrormanager">' \
		'<files><file name="repomd.xml">' \
		"<mm0:timestamp>$(stat -c %Y "$repomd")</mm0:timestamp>" "<size>$(stat -c %s "$repomd")</size>" \
		"<verification><hash type=\"sha256\">$(sha256sum "$repomd" | cut -d ' ' -f 1)</hash></verification>" \
		'<resources maxconnections="1">' \
		"<url protocol=\"https\" type=\"https\" location=\"US\" preference=\"100\">https://$mirror/pub/epel/$major/Everything/$arch/repodata/repomd.xml</url>" \
		'</resources></file></files>' '</metalink>' >"$top/metalink"; \
	mkdir -p /srv/e2e-crb && createrepo_c -q /srv/e2e-crb; \
	chmod -R a+rX /srv/e2e-epel /srv/e2e-crb

# A copy of the package source of Tailscale for the section tailscale: the real package of this release with the signature
# of Tailscale, which the key of the recipe checks, and an index made here. What the package needs is installed and stays
# in the image; the package itself is not installed.
RUN set -eu; \
	repo=/srv/e2e-tailscale/stable/rhel/$(rpm -E %rhel)/$(uname -m); \
	mkdir -p "$repo"; \
	printf '[e2e-tailscale]\nname=tailscale\nbaseurl=https://pkgs.tailscale.com/stable/rhel/%s/$basearch\ngpgcheck=0\n' "$(rpm -E %rhel)" \
		>/etc/yum.repos.d/e2e-tailscale.repo; \
	dnf install -y iptables iproute; \
	dnf download --destdir "$repo" tailscale; \
	dnf install -y "$repo"/tailscale*.rpm; \
	rpm -e tailscale; \
	rm -rf /etc/yum.repos.d/e2e-tailscale.repo /etc/default/tailscaled* /var/lib/tailscale; \
	dnf clean all; \
	createrepo_c -q "$repo"; \
	chmod -R a+rX /srv/e2e-tailscale

# The copy of the CrowdSec Hub (stage crowdsec-mirror) and beside it a copy of the RPM package source of CrowdSec for the
# section crowdsec: the real packages with the signature of CrowdSec, which the key of the recipe checks, and an index made
# here. What the packages need is installed and stays in the image.
COPY --from=crowdsec-mirror /srv/e2e-crowdsec /srv/e2e-crowdsec
RUN set -eu; \
	path=crowdsec/crowdsec/rpm_any/rpm_any/$(uname -m); repo=/srv/e2e-crowdsec/$path; \
	mkdir -p "$repo"; \
	dnf install -y gettext nftables; \
	dnf download --repofrompath="e2e-crowdsec,https://packagecloud.io/$path" --disablerepo='*' --enablerepo=e2e-crowdsec \
		--destdir "$repo" crowdsec crowdsec-firewall-bouncer-nftables; \
	rpm -i --test --nosignature "$repo"/*.rpm; \
	dnf clean all; \
	createrepo_c -q "$repo"; \
	chmod -R a+rX /srv/e2e-crowdsec

# RHEL gives newuidmap and newgidmap file capabilities, which do not take effect in the simulated host; the setuid
# bit, as on Debian, lets the rootless engine map its sub-IDs. The capabilities go first: newer shadow-utils cannot
# open the map when a binary carries both.
RUN set -eu; for f in /usr/bin/newuidmap /usr/bin/newgidmap; do \
		if [ -n "$(getcap "$f")" ]; then setcap -r "$f"; fi; \
		chmod u+s "$f"; \
	done

RUN mkdir -p /etc/docker \
	&& echo '{"registry-mirrors": ["https://registry.qhoste2e.test"]}' >/etc/docker/daemon.json

RUN useradd --create-home --shell /bin/bash --groups wheel e2e-admin \
	&& echo 'e2e-admin ALL=(ALL) NOPASSWD:ALL' >/etc/sudoers.d/e2e-admin \
	&& chmod 0440 /etc/sudoers.d/e2e-admin

RUN useradd --create-home --uid 1001 --shell /bin/bash e2e-rootless \
	&& touch /etc/subuid /etc/subgid && sed -i '/^e2e-rootless:/d' /etc/subuid /etc/subgid \
	&& echo 'e2e-rootless:10000:55000' | tee -a /etc/subuid >>/etc/subgid \
	&& install -d -o e2e-rootless -g e2e-rootless /home/e2e-rootless/.local /home/e2e-rootless/.local/share \
		/home/e2e-rootless/.local/share/docker

STOPSIGNAL SIGRTMIN+3
CMD ["/bin/sh", "-c", "mount --make-rshared / && exec /sbin/init"]

# Simulated host of the RHEL family without Docker, for the recipe Docker: the host above with Docker CE taken out
# again and the group docker gone. The five packages of the recipe stay on disk as the package source of Docker that
# the recipe writes: /srv/e2e-docker/linux/rhel/<release>/<arch>/stable, served for download.docker.com by the
# section docker. Their dependencies are in the image already, so the repositories of the distribution go as on
# Debian: the host reaches no package source of the internet when the tests run. The packages keep the signature
# of Docker, which the RPM key of the recipe checks.
FROM host-rocky AS host-rocky-nodocker

RUN set -eu; \
	repo=/srv/e2e-docker/linux/rhel/$(rpm -E %rhel)/$(uname -m)/stable; \
	mkdir -p "$repo"; \
	dnf download --destdir "$repo" docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin; \
	createrepo_c -q "$repo"; \
	rpm -e $(rpm -qa 'docker-*' containerd.io); \
	rm -rf /var/lib/docker /var/lib/containerd /etc/docker \
		/etc/systemd/system/multi-user.target.wants/docker.service /etc/systemd/system/multi-user.target.wants/containerd.service; \
	(getent group docker >/dev/null && groupdel docker || true); \
	dnf clean all; \
	rm -f /etc/yum.repos.d/*.repo

# Git platform: SSH access limited to git-shell with a key (account git, and qhost as a second name for it so
# the service reaches the repository by a URL without a user part), bare repositories under /srv/git.
FROM debian:12-slim AS git

RUN apt-get update \
	&& apt-get install -y --no-install-recommends git openssh-server borgbackup \
	&& rm -rf /var/lib/apt/lists/* \
	&& mkdir -p /run/sshd /srv/git \
	&& useradd --home-dir /srv/git --shell /usr/bin/git-shell git \
	&& usermod -p '*' git \
	&& useradd -o -u "$(id -u git)" -g git --home-dir /srv/git --no-create-home --shell /usr/bin/git-shell qhost \
	&& usermod -p '*' qhost \
	&& mkdir -p /srv/git/.ssh \
	&& chown -R git:git /srv/git

# Copies real images from the internet into the test registry for the acceptance scenario (skopeo talks to
# registries directly, so the machine's Docker daemon never stores them).
FROM debian:12-slim AS skopeo

RUN apt-get update \
	&& apt-get install -y --no-install-recommends skopeo ca-certificates \
	&& rm -rf /var/lib/apt/lists/*
