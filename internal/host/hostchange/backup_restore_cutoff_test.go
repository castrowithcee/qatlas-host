package hostchange

import (
	"context"
	"slices"
	"strings"
	"testing"
)

const stopCutOff = "systemctl stop qhost-backup-disk-restore.service"

// recordSource keeps what the steps run to read a snapshot and answers through the source that was set before.
func recordSource(t *testing.T) *[]string {
	t.Helper()
	calls, old := new([]string), sourceOutput
	t.Cleanup(func() { sourceOutput = old })
	sourceOutput = func(ctx context.Context, argv []string) ([]byte, error) {
		*calls = append(*calls, strings.Join(argv, " "))
		if argv[0] == "systemctl" {
			return nil, nil
		}
		return old(ctx, argv)
	}
	return calls
}

// A login that dies leaves the extract running in its unit: the next run ends it before it empties the private folder
// and starts its own under the same name.
func TestTheNextRunEndsAnExtractThatWasCutOff(t *testing.T) {
	w := newDataWorld(t)
	w.restored(t)
	w.snapshot = map[string]string{"/srv/app/new": "new"}
	calls := recordSource(t)
	if got := w.data(t, "/srv/app"); got["/srv/app"].Status != RestoreApplied {
		t.Fatalf("%+v", got)
	}
	stop := slices.Index(*calls, stopCutOff)
	extract := slices.IndexFunc(*calls, func(c string) bool { return strings.Contains(c, "--unit=qhost-backup-disk-restore ") })
	if stop < 0 || extract < stop {
		t.Errorf("stop at %d, extract at %d: %q", stop, extract, *calls)
	}
}
