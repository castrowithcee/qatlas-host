#!/bin/sh
# Helpers of the e2e scenario for the host, the installed services and the signed test release.
# Sourced by run.sh; defines only functions and constants.

# signature_asset is the name of the release file with the signature; it must match release.SignatureAsset.
signature_asset=checksums.txt.sig
# instance_service names the deploy service instances, and release_template is their template unit in packaging/.
instance_service=qhost-deploy
release_template=$instance_service@.service
# test_recipe_package is the package of the test recipe in the local package source (see base.Dockerfile). The test
# release carries the recipe for it; no other build does.
test_recipe_package=qhost-e2e-recipe
# test_stack_image is the image of the container test recipe: a small one from the registry of the environment.
# selinux-vm.sh and restore-vm.sh source this file without $domain and never run a test recipe, so there both images name no
# reachable registry.
test_stack_image=registry.${domain:-}/demo/app:1.0.0
# test_traefik_image is the real Traefik image in the registry of the environment (run.sh pushes it, traefik_test_path).
test_traefik_image=registry.${domain:-}/e2e/traefik:test
# test_caddy_image is the real Caddy image there (run.sh pushes it, caddy_test_path).
test_caddy_image=registry.${domain:-}/e2e/caddy:test
# test_netbird_image is the client image of the NetBird recipe in a test release: the sections never run the client.
test_netbird_image=$test_stack_image
# test_postgres_image is the real PostgreSQL image in the registry of the environment (run.sh pushes it, postgres_test_path).
test_postgres_image=registry.${domain:-}/${postgres_test_path:-}

# docker_restart restarts Docker on the host and clears its start counter first: the unit allows three starts in a
# minute, which sections that follow each other and the restarts of qhost itself exceed.
docker_restart() {
	docker exec "${host:-}" sh -c 'systemctl reset-failed docker && systemctl restart docker'
}

known_hosts_sum() {
	docker exec "${host:-}" sh -c 'sha256sum /var/lib/qhost-deploy/known_hosts 2>/dev/null || echo none'
}

git_ed25519_fingerprint() {
	docker exec "${prefix:-}-git" ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub | cut -d ' ' -f 2
}

# release_build builds the fake release $1 (a tag) of the sources for the architecture of the host into
# $work/releases/$1 and signs its checksums with the test key. The binary trusts that key through a source overlay
# of the key list, so release.json and the sources stay as they are. With changed-template as $2 the binary also
# carries a template unit of the deploy service instances with one more comment line,
# $work/releasebuild/$release_template, and the transition e2e-marker of transition_source, the same way.
release_build() {
	tag=$1
	dir=${work:-}/releasebuild
	overlay=$dir/overlay.json
	if [ ! -f "$overlay" ]; then
		mkdir -p "$dir"
		release_trust "${root:-}" "$dir"
		release_test_recipe "${root:-}" "$dir"
		sed "s|\"targets\": .*|\"targets\": [\"linux/$(host_arch)\"],|" "${root:-}/release.json" >"$dir/release.json"
	fi
	if [ "${2:-}" = changed-template ]; then
		overlay=$dir/overlay-template.json
		{ cat "${root:-}/packaging/$release_template" && printf '# Changed by the self-update test of the template.\n'; } >"$dir/$release_template"
		transition_source >"$dir/transitions.go"
		printf '{"Replace":{"%s":"%s","%s":"%s","%s":"%s","%s":"%s"}}' "${root:-}/internal/release/release.go" "$dir/release.go" \
			"${root:-}/packaging/$release_template" "$dir/$release_template" \
			"${root:-}/internal/cli/selfmigrate_transitions.go" "$dir/transitions.go" \
			"${root:-}/internal/software/recipes/recipes.go" "$dir/recipes.go" >"$overlay"
	fi
	release_make "${root:-}" "$dir/release.json" "$overlay" "$tag"
}

# release_trust makes the test release key and its allowed signers file once, and writes into the directory $2 the
# key list of the source tree $1 with that key added, release.go, and overlay.json, which puts it in place of the
# key list of the tree.
release_trust() {
	if [ ! -f "${work:-}/keys/release" ]; then
		ssh-keygen -q -t ed25519 -N '' -C "${prefix:-}-release-test-key" -f "${work:-}/keys/release"
		printf 'qhost-release %s\n' "$(cut -d ' ' -f 1,2 "${work:-}/keys/release.pub")" >"${work:-}/keys/release-allowed-signers"
	fi
	sed "s|^var extraKeyLines string\$|var extraKeyLines = \"$(cut -d ' ' -f 1,2 "${work:-}/keys/release.pub")\"|" \
		"$1/internal/release/release.go" >"$2/release.go"
	grep -q '^var extraKeyLines = "ssh-ed25519 ' "$2/release.go" || fail "cannot add the test key to the release key list of $1"
	printf '{"Replace":{"%s":"%s"}}' "$1/internal/release/release.go" "$2/release.go" >"$2/overlay.json"
}

# release_test_recipe adds the test recipes to the release build of the source tree $1: recipes.go with the package
# of test_recipe_package and the image of test_stack_image, also as the client image of the NetBird recipe, in the directory $2, and the overlay.json of
# release_trust extended by it, traefik.go and caddy.go with the images of the proxy recipes in the registry of the
# environment, and argus.go with the key of the test releases of Qatlas Argus, $work/keys/argus, made once.
# Only the test releases of the end-to-end tests carry them, never a real release.
release_test_recipe() {
	if [ ! -f "${work:-}/keys/argus" ]; then
		ssh-keygen -q -t ed25519 -N '' -C "${prefix:-}-argus-test-key" -f "${work:-}/keys/argus"
	fi
	sed "s|^var extraArgusKey string\$|var extraArgusKey = \"$(cut -d ' ' -f 1,2 "${work:-}/keys/argus.pub")\"|" \
		"$1/internal/software/recipes/argus.go" >"$2/argus.go"
	grep -q '^var extraArgusKey = "ssh-ed25519 ' "$2/argus.go" || fail "cannot add the test key to the key list of Argus of $1"
	sed -e "s|^var testPackage string\$|var testPackage = \"$test_recipe_package\"|" \
		-e "s|^var testImage string\$|var testImage = \"$test_stack_image\"|" \
		-e "s|^var netbirdImage = .*\$|var netbirdImage = \"$test_netbird_image\"|" \
		"$1/internal/software/recipes/recipes.go" >"$2/recipes.go"
	grep -q "^var testPackage = \"$test_recipe_package\"\$" "$2/recipes.go" || fail "cannot add the test recipe to the build of $1"
	grep -q "^var testImage = \"$test_stack_image\"\$" "$2/recipes.go" || fail "cannot add the container test recipe to the build of $1"
	grep -q "^var netbirdImage = \"$test_netbird_image\"\$" "$2/recipes.go" || fail "cannot set the image of the NetBird recipe in the build of $1"
	# The ACME server of the test build is a closed port, so that no certificate is asked of a real one.
	sed -e "s|^var traefikImage = .*\$|var traefikImage = \"$test_traefik_image\"|" \
		-e 's|^var traefikACMEServer = .*$|var traefikACMEServer = "https://127.0.0.1:1/directory"|' \
		"$1/internal/software/recipes/traefik.go" >"$2/traefik.go"
	grep -q "^var traefikImage = \"$test_traefik_image\"\$" "$2/traefik.go" || fail "cannot set the image of the Traefik recipe in the build of $1"
	sed "s|^var caddyImage = .*\$|var caddyImage = \"$test_caddy_image\"|" "$1/internal/software/recipes/caddy.go" >"$2/caddy.go"
	grep -q "^var caddyImage = \"$test_caddy_image\"\$" "$2/caddy.go" || fail "cannot set the image of the Caddy recipe in the build of $1"
	printf '{"Replace":{"%s":"%s","%s":"%s","%s":"%s","%s":"%s","%s":"%s"}}' "$1/internal/release/release.go" "$2/release.go" \
		"$1/internal/software/recipes/recipes.go" "$2/recipes.go" "$1/internal/software/recipes/traefik.go" "$2/traefik.go" \
		"$1/internal/software/recipes/caddy.go" "$2/caddy.go" "$1/internal/software/recipes/argus.go" "$2/argus.go" >"$2/overlay.json"
}

# release_make builds the release $4 from the source tree $1 with the configuration $2 and the overlay $3 into
# $work/releases/$4 and signs its checksums with the test key. The build stays offline: the modules come from the
# module cache, which just deps fills, and the local Go toolchain builds.
release_make() {
	rel_signers=$(realpath --relative-to="$1" "${work:-}/keys/release-allowed-signers")
	(cd "$1" && SOURCE_DATE_EPOCH=1700000000 GOPROXY=off GOTOOLCHAIN=local GOFLAGS="${GOFLAGS:+$GOFLAGS }-overlay=$3" \
		go run github.com/castrowithcee/qatlas-kit/cmd/releasebuild -config "$2" -program qhost \
		-namespace qhost-release -signature-asset "$signature_asset" -allowed-signers "$rel_signers" \
		-releases-url https://github.com/castrowithcee/qatlas-host/releases -version "$4" -out "${work:-}/releases/$4" >/dev/null) ||
		fail "cannot build the test release $4"
	(cd "${work:-}/releases/$4" && ssh-keygen -q -Y sign -f "${work:-}/keys/release" -n qhost-release checksums.txt) ||
		fail "cannot sign the test release $4"
}

# transition_marker is the file the transition of the release built with changed-template appends a line to.
transition_marker=/var/lib/qhost-e2e-transition

# transition_source prints the register of transitions for the release built with changed-template: the transitions
# of the sources that move the deploy service to root, install the unit of the heavy turn and set up the two accounts
# of the control stations, then one that is done once $transition_marker exists and otherwise appends a line to it, so a
# second run would show.
transition_source() {
	cat <<EOF
package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

var transitions = []transition{deployRootTransition, heavyTurnTransition, controlAccountTransition, controlProposeAccountTransition, {
	name: "e2e-marker",
	done: func(_ context.Context, root string) (bool, error) {
		_, err := os.Lstat(filepath.Join(root, "$transition_marker"))
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return err == nil, err
	},
	apply: func(_ context.Context, root string) error {
		f, err := os.OpenFile(filepath.Join(root, "$transition_marker"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
		if err != nil {
			return err
		}
		if _, err := f.WriteString("applied\\n"); err != nil {
			f.Close()
			return err
		}
		return f.Close()
	},
}}
EOF
}

# release_publish makes the directory $work/releases/$1 (or the directory $2) the release $1 of the releases fake.
release_publish() {
	docker exec "${prefix:-}-releases" rm -rf "/srv/releases/$1"
	docker cp "${2:-${work:-}/releases/$1}" "${prefix:-}-releases:/srv/releases/$1" || fail "cannot publish the test release $1"
}

# use_backup_image has the deploy service of $host, once it is set up, back up with the local helper image, which
# load_backup_helper brings. The default image is not reachable there. A drop-in, which an update keeps, names it. It
# also shortens the waits of the container monitor with the hidden flags (the product values are 30 s reading, unhealthy
# after 1 min, repair after 1, 5 and 15 min), so the heal scenarios wait seconds, not minutes. Every wait stays at least
# three readings, and a container needs about 120 s to turn unhealthy again after a restart (observe-demo). --run-gap
# shortens the wait between two runs (product: at least 10 s, at most 15 min on a busy host), since the load of the
# shared test machine says nothing about the simulated host.
use_backup_image() {
	docker exec "${host:-}" docker image inspect "${backup_image:-}" >/dev/null || fail "the host lacks the backup helper image ${backup_image:-}"
	docker exec "${host:-}" sh -ec '
		install -d /etc/systemd/system/qhost-deploy.service.d
		printf "[Service]\nExecStart=\nExecStart=/usr/local/bin/qhost deploy-service run --backup-image '"${backup_image:-}"' --monitor-interval 5s --unhealthy-after 15s --repair-delays 15s,45s,150s --run-gap 2s,20s\n" >/etc/systemd/system/qhost-deploy.service.d/e2e.conf
		systemctl daemon-reload' || fail 'cannot write the drop-in'
	docker exec "${host:-}" systemctl restart qhost-deploy || fail 'cannot restart the deploy service'
}

# setup_service installs qhost from the fake release, checks the host service the installer started and the state
# without a deploy service, then sets the deploy service up the way an administrator does. With the argument
# default-backup-image the deploy service keeps the unit as installed and backs up with its default helper image;
# otherwise a drop-in names the local helper image, and the second release for the self-update section is built too,
# with a changed template of the instances.
setup_service() {
	step 'install qhost from a signed test release with the published installer'
	release_build v0.1.0
	[ "${1:-}" = default-backup-image ] || release_build v0.2.0 changed-template
	release_publish v0.1.0
	as_admin 'curl -fsSL -o /tmp/install.sh https://github.com/castrowithcee/qatlas-host/releases/latest/download/install.sh &&
		sudo sh /tmp/install.sh && rm -f /tmp/install.sh' || fail 'the installer failed'
	wait_for 'the host service channel' 20 docker exec "${host:-}" sh -c 'ls /run/qhost | grep -q sock'
	log 'scenario: host service running'

	step 'the installer set up the root helper and the accounts of the control stations without a further step'
	wait_for 'the socket of the root helper' 20 docker exec "${host:-}" sh -c '[ "$(systemctl is-active qhost-helper.socket)" = active ] && test -S /run/qhost-helper.sock'
	wait_for 'the socket of the station runner' 20 docker exec "${host:-}" sh -c '[ "$(systemctl is-active qhost-station-runner.socket)" = active ] && test -S /run/qhost-station-runner.sock'
	wait_for 'the socket of the station runner with network' 20 docker exec "${host:-}" sh -c '[ "$(systemctl is-active qhost-station-runner-net.socket)" = active ] && test -S /run/qhost-station-runner-net.sock'
	wait_for 'the socket of the reaction to a break-in' 20 docker exec "${host:-}" sh -c '[ "$(systemctl is-active qhost-break-in-reaction.socket)" = active ] && test -S /run/qhost-break-in-reaction.sock'
	docker exec "${host:-}" id qhost-control >/dev/null 2>&1 || fail 'the installer did not create the account qhost-control'
	wait_for 'the channel of the control stations' 20 docker exec "${host:-}" sh -c 'ls /run/qhost-control | grep -q sock'
	docker exec "${host:-}" id qhost-control-propose >/dev/null 2>&1 || fail 'the installer did not create the account qhost-control-propose'
	wait_for 'the channel of the control stations that propose' 20 docker exec "${host:-}" sh -c 'ls /run/qhost-control-propose | grep -q sock'

	step 'after the installation only the host service runs, as qhost without the group docker, and keeps its directories closed'
	[ "$(docker exec "${host:-}" systemctl is-active qhost)" = active ] || fail 'the host service is not active'
	pid=$(docker exec "${host:-}" systemctl show -p MainPID --value qhost)
	[ -n "$pid" ] && [ "$pid" != 0 ] || fail 'the host service has no process'
	[ "$(docker exec "${host:-}" stat -c %U "/proc/$pid")" = qhost ] || fail "the host service does not run as qhost: $(docker exec "${host:-}" stat -c %U "/proc/$pid")"
	if docker exec "${host:-}" grep '^Uid:' "/proc/$pid/status" | grep -qw 0; then fail 'the host service has a root user ID'; fi
	if docker exec "${host:-}" id -nG qhost | tr ' ' '\n' | grep -qx docker; then fail 'the user qhost is in the group docker'; fi
	if docker exec "${host:-}" grep '^Groups:' "/proc/$pid/status" | grep -qw "$(docker exec "${host:-}" getent group docker | cut -d : -f 3)"; then
		fail 'the host service process holds the group docker'
	fi
	[ "$(docker exec "${host:-}" stat -c %U:%G:%a /run/qhost)" = qhost:qhost:750 ] ||
		fail "/run/qhost is $(docker exec "${host:-}" stat -c %U:%G:%a /run/qhost), want qhost:qhost:750"
	[ "$(docker exec "${host:-}" stat -c %a /var/lib/qhost)" = 700 ] || fail "/var/lib/qhost has the mode $(docker exec "${host:-}" stat -c %a /var/lib/qhost), want 700"
	ensure_user e2e-outsider
	if as_user e2e-outsider 'ls /run/qhost' >/dev/null 2>&1; then fail 'a user outside the group qhost can list /run/qhost'; fi
	[ "$(docker exec "${host:-}" systemctl is-enabled qhost-deploy 2>&1 || true)" != enabled ] || fail 'the installer enabled the deploy service'
	[ "$(docker exec "${host:-}" systemctl is-active qhost-deploy 2>&1 || true)" != active ] || fail 'the deploy service runs after the installation'
	if docker exec "${host:-}" test -e /usr/local/lib/systemd/system/qhost-deploy.service; then fail 'the installer installed the unit of the deploy service'; fi
	if docker exec "${host:-}" id qhost-deploy >/dev/null 2>&1; then fail 'the installer created the user qhost-deploy'; fi
	log "scenario: qhost runs as pid $pid, user qhost, without docker; /run/qhost qhost:qhost 750, /var/lib/qhost 700; no deploy service"

	step 'the installing admin is in the group qhost and sees the deploy service as not set up, with and without sudo'
	docker exec "${host:-}" id -nG "${admin:-}" | tr ' ' '\n' | grep -qx qhost || fail "the installer did not add ${admin:-} to the group qhost: $(docker exec "${host:-}" id -nG "${admin:-}")"
	as_admin 'id -nG' | tr ' ' '\n' | grep -qx qhost || fail "${admin:-} has no group qhost in a new session: $(as_admin 'id -nG')"
	out=$(as_admin 'sudo qhost --output json status 2>&1') || fail "sudo qhost status failed before the setup: $out"
	printf '%s' "$out" | grep -q '"deploy_service": *"not set up"' || fail "sudo qhost status does not name the deploy service as not set up: $out"
	printf '%s' "$out" | grep -q '"host_service": *"running"' || fail "sudo qhost status does not show the host service: $out"
	out_plain=$(as_admin 'qhost --output json status 2>&1') || fail "qhost status without sudo failed for an administrator of the group qhost: $out_plain"
	printf '%s' "$out_plain" | grep -q '"deploy_service": *"not set up"' || fail "qhost status without sudo does not name the deploy service as not set up: $out_plain"
	printf '%s' "$out_plain" | grep -q '"host_service": *"running' || fail "qhost status without sudo does not show the host service: $out_plain"
	log "scenario: qhost status before the setup, with sudo: $(printf '%s' "$out" | tr -d '\n ')"
	log "scenario: qhost status before the setup, without sudo: $(printf '%s' "$out_plain" | tr -d '\n ')"

	step 'a command of the deploy service before the setup ends with a clear message and exit code 3'
	for cmd in 'qhost stack list' 'qhost window show' 'qhost stack runs'; do
		out=$(docker exec "${host:-}" sh -c "$cmd 2>&1 </dev/null; echo exit=\$?")
		printf '%s\n' "$out" | grep -qx 'exit=3' || fail "'$cmd' before the setup did not end with exit code 3: $out"
		printf '%s' "$out" | grep -q 'the deploy service is not set up; run sudo qhost deploy-service setup' || fail "'$cmd' before the setup does not say that the deploy service is not set up: $out"
		if printf '%s' "$out" | grep -qi 'cannot talk\|connect\|no such file\|refused\|dial'; then fail "'$cmd' before the setup shows a raw connection error: $out"; fi
	done
	out=$(as_admin 'qhost stack list 2>&1 || true')
	printf '%s' "$out" | grep -q 'not set up' || fail "'qhost stack list' without sudo does not say that the deploy service is not set up: $out"

	step 'the setup of the deploy service needs --confirm and root, then runs as root and changes nothing when repeated'
	if out=$(as_admin 'qhost deploy-service setup --confirm --yes 2>&1'); then fail "the setup without root succeeded: $out"; fi
	printf '%s' "$out" | grep -qi 'needs root' || fail "the setup without root does not say that it needs root: $out"
	if out=$(as_admin 'sudo qhost deploy-service setup --yes 2>&1'); then fail "the setup without --confirm succeeded: $out"; fi
	printf '%s' "$out" | grep -q 'Set up the deploy service' || fail "the setup without --confirm does not show its plan: $out"
	printf '%s' "$out" | grep -q 'systemctl enable --now qhost-deploy' || fail "the setup without --confirm does not show its commands: $out"
	if docker exec "${host:-}" test -e /usr/local/lib/systemd/system/qhost-deploy.service; then fail 'a refused setup installed the unit'; fi
	out=$(as_admin 'sudo qhost --output json deploy-service setup --confirm --yes 2>&1') || fail "the setup failed: $out"
	printf '%s' "$out" | grep -q '"changed": *true' || fail "the first setup did not report a change: $out"
	[ "${1:-}" = default-backup-image ] || use_backup_image
	wait_for 'the deploy service channel' 20 docker exec "${host:-}" sh -c 'ls /run/qhost-deploy | grep -q sock'
	wait_for 'the deploy service to answer' 20 qd status
	out=$(as_admin 'sudo qhost --output json deploy-service setup --confirm --yes 2>&1') || fail "the repeated setup failed: $out"
	printf '%s' "$out" | grep -q '"changed": *false' || fail "the repeated setup reported a change: $out"
	log "scenario: deploy service set up; repeated setup: $(printf '%s' "$out" | tr -d '\n ')"

	step 'the deploy service runs as root in its sandbox and keeps its directories closed'
	[ "$(docker exec "${host:-}" systemctl is-active qhost-deploy)" = active ] || fail 'the deploy service is not active'
	[ "$(docker exec "${host:-}" systemctl is-enabled qhost-deploy)" = enabled ] || fail 'the deploy service is not enabled'
	[ "$(docker exec "${host:-}" systemctl is-active qhost)" = active ] || fail 'the host service stopped with the setup'
	[ "$(docker exec "${host:-}" systemctl show -p MainPID --value qhost)" = "$pid" ] || fail 'the setup restarted the host service'
	dpid=$(docker exec "${host:-}" systemctl show -p MainPID --value qhost-deploy)
	[ -n "$dpid" ] && [ "$dpid" != 0 ] || fail 'the deploy service has no process'
	[ "$(docker exec "${host:-}" stat -c %U "/proc/$dpid")" = root ] || fail "the deploy service does not run as root: $(docker exec "${host:-}" stat -c %U "/proc/$dpid")"
	if docker exec "${host:-}" id qhost-deploy >/dev/null 2>&1; then fail 'the setup created the user qhost-deploy'; fi
	if docker exec "${host:-}" getent group qhost-deploy >/dev/null; then fail 'the setup created the group qhost-deploy'; fi
	[ "$(docker exec "${host:-}" stat -c %U:%G:%a /run/qhost-deploy)" = root:qhost:2750 ] ||
		fail "/run/qhost-deploy is $(docker exec "${host:-}" stat -c %U:%G:%a /run/qhost-deploy), want root:qhost:2750"
	[ "$(docker exec "${host:-}" stat -c %G "$(docker exec "${host:-}" sh -c 'ls /run/qhost-deploy/*.sock | head -n 1')")" = qhost ] ||
		fail 'the socket of the deploy service does not have the group qhost'
	[ "$(docker exec "${host:-}" stat -c %U:%a /var/lib/qhost-deploy)" = root:700 ] || fail "/var/lib/qhost-deploy is $(docker exec "${host:-}" stat -c %U:%a /var/lib/qhost-deploy), want root:700"
	[ "$(docker exec "${host:-}" stat -c %U:%G:%a /etc/qhost-deploy)" = root:root:755 ] ||
		fail "/etc/qhost-deploy is $(docker exec "${host:-}" stat -c %U:%G:%a /etc/qhost-deploy), want root:root:755"
	if as_user e2e-outsider 'ls /run/qhost-deploy' >/dev/null 2>&1; then fail 'a user outside the group qhost can list /run/qhost-deploy'; fi
	log "scenario: the deploy service runs as pid $dpid, user root; /run/qhost-deploy root:qhost 2750, /var/lib/qhost-deploy root 700"

	step 'the two services stay apart: the sandbox of the deploy service hides the state and the channel of the host service and qhost cannot read the state of the deploy service'
	# InaccessiblePaths leaves an empty folder in place, so the proof is that nothing of the host service shows.
	for p in /var/lib/qhost /run/qhost; do
		[ -n "$(docker exec "${host:-}" ls -A "$p")" ] || fail "$p is empty on the host, so hiding it proves nothing"
		out=$(docker exec "${host:-}" nsenter --target "$dpid" --mount ls -A "$p" 2>&1) || true
		[ -z "$out" ] || printf '%s' "$out" | grep -qi 'permission denied' || fail "the deploy service sees $p: $out"
	done
	if out=$(docker exec -u qhost "${host:-}" ls /var/lib/qhost-deploy 2>&1); then fail "qhost lists /var/lib/qhost-deploy: $out"; fi
	printf '%s' "$out" | grep -qi 'permission denied' || fail "qhost was refused /var/lib/qhost-deploy for another reason: $out"

	step 'the admin, with and without sudo, reads the status of both services'
	out=$(as_admin 'sudo qhost status 2>&1') || fail "sudo qhost status failed: $out"
	printf '%s' "$out" | grep -qi 'running\|started\|uptime\|version' || fail "sudo qhost status does not show the services: $out"
	out_plain=$(as_admin 'qhost --output json status 2>&1') || fail "qhost status without sudo failed for an administrator of the group qhost: $out_plain"
	printf '%s' "$out_plain" | grep -q '"deploy_service": *"running"' || fail "qhost status without sudo does not show the deploy service: $out_plain"
	printf '%s' "$out_plain" | grep -q '"host_service": *"running' || fail "qhost status without sudo does not show the host service: $out_plain"
	log "scenario: qhost status answers with and without sudo: $(printf '%s' "$out_plain" | tr -d '\n ')"
}

# host_audit_rows prints the host changes of the action log as JSON with every space and line break removed.
host_audit_rows() {
	as_admin 'qhost --output json audit --action host.change --limit 100' | tr -d ' \n'
}

# restart_service restarts the deploy service, which makes the engine poll at once.
restart_service() {
	docker exec "${host:-}" systemctl restart qhost-deploy || fail 'cannot restart the deploy service'
	wait_service
}

# wait_service waits for the channel of the deploy service and its answer after a start.
wait_service() {
	wait_for 'the deploy service channel' 20 docker exec "${host:-}" sh -c 'ls /run/qhost-deploy | grep -q sock'
	wait_for 'the deploy service to answer' 20 qd status
}

# service_pid prints the main process ID of the unit $1; without an argument that of the deploy service.
service_pid() {
	docker exec "${host:-}" systemctl show -p MainPID --value "${1:-qhost-deploy}"
}

# installed_sum identifies the installed program and the units systemd uses, with their drop-ins.
installed_sum() {
	docker exec "${host:-}" sh -c 'sha256sum /usr/local/bin/qhost; systemctl cat qhost 2>&1 | sha256sum; systemctl cat qhost-deploy 2>&1 | sha256sum'
}

# host_serving succeeds when the host service is active and answers root.
host_serving() {
	[ "$(docker exec "${host:-}" systemctl is-active qhost)" = active ] &&
		docker exec "${host:-}" qhost --output json status 2>&1 </dev/null | grep -q '"host_service": *"running"'
}

# service_serving succeeds when both services are active and the deploy service answers.
service_serving() {
	host_serving && [ "$(docker exec "${host:-}" systemctl is-active qhost-deploy)" = active ] && qd status >/dev/null
}
