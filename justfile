# Test and final-check entry points; every test recipe runs through scripts/test-run, which applies the host test budget.
set positional-arguments

run := "scripts/test-run"

# Downloads the Go modules and builds the e2e base images; with test-ext, test-selinux and test-restore-vm the only recipes with internet.
deps:
    @go mod download
    @e2e/run.sh deps

# Formatting, vet and the Go tests; stops at the first failure. Optional package filter.
test-fast *args:
    @if [ $# -eq 0 ]; then set -- ./...; fi; {{run}} sh -ec 'f=$(gofmt -l .); [ -z "$f" ] || { echo "gofmt: $f" >&2; exit 1; }; go vet "$@"; go test -count=1 -failfast "$@"' sh "$@"

# Formatting, vet and all Go tests. Optional package filter.
test *args:
    @if [ $# -eq 0 ]; then set -- ./...; fi; {{run}} sh -ec 'f=$(gofmt -l .); [ -z "$f" ] || { echo "gofmt: $f" >&2; exit 1; }; go vet "$@"; go test -count=1 "$@"' sh "$@"

# One part of the tests as CI runs them side by side: tui, stationtui or rest (scripts/test-part).
test-part part:
    @{{run}} scripts/test-part "$@"

# Runs the test functions that differ from a base (commit or branch) several times each, at most 40 functions
# with a 3 min limit per package, to catch unstable new tests. Nothing changed: success.
test-repeat base count="5":
    @{{run}} sh -ec 'l=$(go run ./scripts/changedtests "$1"); [ -n "$l" ] || { echo "test-repeat: no changed test functions"; exit 0; }; printf "%s\n" "$l" | while IFS="$(printf "\t")" read -r pkg names; do go test -count="$2" -timeout 3m -run "^($names)\$" "$pkg"; done' sh "$@"

# The e2e scenario on a fresh simulated host, without the internet. Optional section filter; a section brings the
# sections it needs.
test-e2e *args:
    @TEST_KIND=e2e {{run}} e2e/run.sh check scenario "$@"

# The acceptance scenario with real third-party images; copies them from the internet.
test-ext:
    @TEST_KIND=e2e TEST_NET=1 {{run}} e2e/run.sh check acceptance

# The SELinux check in a virtual machine of Rocky Linux 9 or 10 under KVM (e2e/selinux-vm.sh); downloads the cloud image.
test-selinux *args:
    @TEST_KIND=e2e TEST_NET=1 {{run}} e2e/selinux-vm.sh "$@"

# The restore of a whole server from one virtual machine to another under KVM (e2e/restore-vm.sh) on debian, ubuntu, rocky9
# or rocky10; downloads the cloud image.
test-restore-vm *args:
    @TEST_KIND=e2e TEST_NET=1 {{run}} e2e/restore-vm.sh "$@"

# Installation, start, update and uninstall of a control station for one user from a local test release; no root,
# no Docker. scripts/test-run does not run on macOS, where CI calls the script directly.
test-user-install:
    @TEST_KIND=e2e {{run}} bash e2e/user-install.sh

# Rewrites the golden files of the terminal interface and the HTML of emails; review the diff like code.
snap-update:
    @{{run}} go test -count=1 ./internal/tui/ ./internal/notifier/ -update

# Lowers the frozen size list to the current values and drops resolved entries; never adds one.
size-update:
    @{{run}} go test -count=1 -run '^TestSizeLimits$' . -update
