# Test and final-check entry points; every test recipe runs through scripts/test-run, which applies the host test budget.
set positional-arguments

run := "scripts/test-run"

# Downloads the Go modules and builds the e2e base images; the only test recipe besides test-ext that needs the internet.
deps:
    @go mod download
    @e2e/run.sh deps

# Formatting, vet and the Go tests; stops at the first failure. Optional package filter.
test-fast *args:
    @if [ $# -eq 0 ]; then set -- ./...; fi; {{run}} sh -ec 'f=$(gofmt -l .); [ -z "$f" ] || { echo "gofmt: $f" >&2; exit 1; }; go vet "$@"; go test -count=1 -failfast "$@"' sh "$@"

# Formatting, vet and all Go tests. Optional package filter.
test *args:
    @if [ $# -eq 0 ]; then set -- ./...; fi; {{run}} sh -ec 'f=$(gofmt -l .); [ -z "$f" ] || { echo "gofmt: $f" >&2; exit 1; }; go vet "$@"; go test -count=1 "$@"' sh "$@"

# The e2e scenario on a fresh simulated host, without the internet. Optional section filter; a section brings the
# sections it needs. A passed run without filter on a clean tree is the first half of the final check.
test-e2e *args:
    @TEST_KIND=e2e {{run}} e2e/run.sh check scenario "$@"
    @if [ $# -eq 0 ]; then go run ./internal/releasegate record scenario; fi

# The acceptance scenario with real third-party images; copies them from the internet. A pass on a clean tree whose
# unfiltered scenario passed is the second half of the final check.
test-ext:
    @TEST_KIND=e2e TEST_NET=1 {{run}} e2e/run.sh check acceptance
    @go run ./internal/releasegate record acceptance

# Rewrites the golden files of the terminal interface; review the diff like code.
snap-update:
    @{{run}} go test -count=1 ./internal/tui/ -update

# Lowers the frozen size list to the current values and drops resolved entries; never adds one.
size-update:
    @{{run}} go test -count=1 -run '^TestSizeLimits$' . -update

# Sets the final-check status on a commit (HEAD by default) that is pushed to main and whose tree passed the full
# final check on this machine. Needs QHOST_STATUS_TOKEN, a token that may only write commit statuses. Releases are
# made by starting the Release workflow by hand; no recipe sets a tag.
final-status *commit:
    @go run ./internal/releasegate attest "$@"

# Drops the entries of the help list whose screen got a page or is gone; never adds one.
help-update:
    @{{run}} go test -count=1 -run '^TestHelpCoverage$' ./internal/tui/ -update
