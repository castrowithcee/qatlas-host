#!/usr/bin/env bash
# Installs a control station for one user from a test release served on 127.0.0.1, starts it, updates it and
# removes it, on Linux and macOS (bash 3.2, BSD tools). No root, no Docker, no network besides the Go module cache.
# Everything, HOME included, lies in a temporary folder of its own.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd -P)
cd "$root"

fail() {
	printf 'user-install: %s\n' "$*" >&2
	exit 1
}
step() { printf '== %s\n' "$*"; }

# release_trust and signature_asset; the file only defines functions and constants.
# shellcheck source=e2e/lib/host.sh
. "$root/e2e/lib/host.sh"

[ "$(id -u)" != 0 ] || fail 'run this as a user without root'

work=$(mktemp -d "${TMPDIR:-/tmp}/qhost-user-install.XXXXXX")
work=$(cd "$work" && pwd -P)
server_pid=
cleanup() {
	if [ -n "$server_pid" ]; then
		kill "$server_pid" 2>/dev/null || true
		wait "$server_pid" 2>/dev/null || true
	fi
	rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

export GOPROXY=off GOTOOLCHAIN=local
export NO_PROXY=127.0.0.1 no_proxy=127.0.0.1
old=v0.1.0 new=v0.2.0
os=$(go env GOHOSTOS)
arch=$(go env GOHOSTARCH)
mkdir -p "$work/keys" "$work/releases" "$work/build"

step 'start the release server'
go build -tags e2efakes -o "$work/build/fakes" ./e2e/fakes
"$work/build/fakes" releases-local "$work/releases" >"$work/address" &
server_pid=$!
tries=0
until [ -s "$work/address" ]; do
	kill -0 "$server_pid" 2>/dev/null || fail 'the release server ended'
	tries=$((tries + 1))
	[ "$tries" -lt 100 ] || fail 'the release server did not start'
	sleep 0.1
done
server=http://$(cat "$work/address")
base=$server/releases

step 'build and sign two test releases'
# The test build trusts the test key and asks the local server; only the overlay of this build says so.
release_trust "$root" "$work/build"
api=$server/repos/castrowithcee/qatlas-host
sed "s|ReleaseAPI = \"https://api.github.com/repos/castrowithcee/qatlas-host\"|ReleaseAPI = \"$api\"|" \
	internal/userinstall/install.go >"$work/build/install.go"
grep -qF "ReleaseAPI = \"$api\"" "$work/build/install.go" || fail 'cannot set the release server in the build'
printf '{"Replace":{"%s":"%s","%s":"%s"}}' "$root/internal/release/release.go" "$work/build/release.go" \
	"$root/internal/userinstall/install.go" "$work/build/install.go" >"$work/build/overlay.json"
targets="\"linux/$arch\""
[ "$os" = linux ] || targets="$targets, \"$os/$arch\""
sed "s|\"targets\": .*|\"targets\": [$targets],|" release.json >"$work/build/release.json"
if [ "$os" != linux ]; then
	# The program for this system has no command 'manpage'; releases are built on Linux. Stand-in pages here.
	sed "s|\"manpageCommand\": .*|\"manpageCommand\": [\"sh\", \"-c\", \"echo .TH QHOST 1 >\$1/qhost.1; echo .TH QHOST-UPDATE 1 >\$1/qhost-update.1\", \"sh\", \"{dir}\"],|" \
		"$work/build/release.json" >"$work/build/release.stub.json"
	mv "$work/build/release.stub.json" "$work/build/release.json"
fi
# releasebuild takes this path relative to the module; 'realpath --relative-to' is not on macOS.
signers=$(printf '%s' "$root" | sed 's|/[^/]*|../|g')${work#/}/keys/release-allowed-signers
for tag in "$old" "$new"; do
	SOURCE_DATE_EPOCH=1700000000 GOFLAGS="${GOFLAGS:+$GOFLAGS }-overlay=$work/build/overlay.json" \
		go run github.com/castrowithcee/qatlas-kit/cmd/releasebuild -config "$work/build/release.json" -program qhost \
		-namespace qhost-release -signature-asset "${signature_asset:?}" \
		-allowed-signers "$signers" \
		-releases-url https://github.com/castrowithcee/qatlas-host/releases -version "$tag" \
		-out "$work/releases/$tag" >/dev/null || fail "cannot build the test release $tag"
	ssh-keygen -q -Y sign -f "$work/keys/release" -n qhost-release "$work/releases/$tag/checksums.txt" ||
		fail "cannot sign the test release $tag"
done

# From here on nothing sees the real home. A sudo in PATH proves that nothing asks for one.
export HOME="$work/home" SHELL=/bin/bash
unset XDG_CONFIG_HOME XDG_DATA_HOME XDG_STATE_HOME XDG_CACHE_HOME
mkdir -p "$HOME" "$work/stub"
printf '#!/bin/sh\necho called >>"%s"\nexit 1\n' "$work/sudo-called" >"$work/stub/sudo"
chmod 755 "$work/stub/sudo"
export PATH="$work/stub:$PATH"

bin=$HOME/.local/bin/qhost
man=$HOME/.local/share/man/man1
vault=$HOME/.qatlas/qhost/control
units() { ls /etc/systemd/system/qhost* /usr/local/lib/systemd/system/qhost* /Library/LaunchDaemons/*qhost* 2>/dev/null || true; }
units_before=$(units)
sum() { cksum <"$bin"; }
has_version() { "$bin" version | grep -qF "$1" || fail "qhost version does not show $1"; }

install_old() {
	curl -fsSL "$base/download/$old/install-user.sh" | QHOST_INSTALL_BASE_URL="$base" sh -s -- "$old"
}

step "install $old"
install_old
[ -x "$bin" ] || fail "no program at $bin"
has_version "$old"
"$bin" control --help >/dev/null || fail 'qhost control --help fails'
[ -f "$man/qhost.1" ] && [ -f "$man/qhost-update.1" ] || fail 'the manpages are missing'
grep -qF '# added by the Qatlas Host installer' "$HOME/.profile" || fail 'no PATH line in .profile'
[ -z "$(find "$HOME" -name '*.service' -o -name '*.plist')" ] || fail 'a unit was installed below HOME'
[ "$(units)" = "$units_before" ] || fail 'a system unit was installed'

step 'update status and update without --confirm'
status=$("$bin" update status)
printf '%s\n' "$status" | grep -qF "$new" || fail "update status does not name $new: $status"
before=$(sum)
rc=0
"$bin" update </dev/null >/dev/null 2>&1 || rc=$?
[ "$rc" = 2 ] || fail "update without --confirm ended with $rc, not 2"
[ "$(sum)" = "$before" ] || fail 'update without --confirm changed the program'

step 'bad releases are refused'
mv "$work/releases/$new" "$work/good"
refused() {
	if out=$("$bin" update --confirm --yes 2>&1); then fail "update accepted a release with $1"; fi
	printf '%s\n' "$out" | grep -qF 'verify release' || fail "update failed for another reason than verification with $1: $out"
	[ "$(sum)" = "$before" ] || fail "a release with $1 changed the program"
	rm -rf "$work/releases/$new"
}
cp -R "$work/good" "$work/releases/$new"
printf '# tampered\n' >>"$work/releases/$new/checksums.txt"
refused 'changed checksums'
cp -R "$work/good" "$work/releases/$new"
printf x >>"$work/releases/$new/qhost_${new}_${os}_${arch}.tar.gz"
refused 'a changed archive'
cp -R "$work/good" "$work/releases/$new"
ssh-keygen -q -t ed25519 -N '' -C unknown-test-key -f "$work/keys/unknown"
rm -f "$work/releases/$new/$signature_asset"
ssh-keygen -q -Y sign -f "$work/keys/unknown" -n qhost-release "$work/releases/$new/checksums.txt"
refused 'a signature of an unknown key'
mv "$work/good" "$work/releases/$new"

step "update to $new"
"$bin" update --confirm --yes
has_version "$new"

step 'uninstall keeps the vault'
mkdir -p "$vault"
echo invented >"$vault/document"
"$bin" uninstall --confirm --yes
[ ! -e "$bin" ] || fail 'the program is still there'
[ -z "$(find "$man" -name 'qhost*')" ] || fail 'manpages are still there'
[ ! -e "$HOME/.local/share/doc/qhost" ] || fail 'the documents are still there'
if grep -qF 'Qatlas Host installer' "$HOME/.profile"; then fail 'the PATH line is still there'; fi
[ -f "$vault/document" ] || fail 'the vault is gone'

step 'uninstall --delete-vault'
install_old
"$bin" uninstall --delete-vault --confirm --yes
[ ! -e "$bin" ] || fail 'the program is still there'
[ ! -e "$vault" ] || fail 'the vault is still there'

[ ! -e "$work/sudo-called" ] || fail 'sudo was called'
echo 'user-install: passed'
