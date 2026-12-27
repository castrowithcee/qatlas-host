package releasehint

import (
	"context"
	"errors"
	"testing"
)

func TestLookupNamesOnlyANewerStableRelease(t *testing.T) {
	for name, tc := range map[string]struct {
		latest    string
		available bool
		err       error
		want      string
	}{
		"newer":      {"v1.3.0", true, nil, "v1.3.0"},
		"same":       {"v1.2.3", false, nil, ""},
		"error":      {"v1.3.0", true, errors.New("no network"), ""},
		"prerelease": {"v1.3.0-rc.1", true, nil, ""},
		"hostile":    {"v1.3.0\x1b[2J", true, nil, ""},
	} {
		got, err := Lookup(context.Background(), func(ctx context.Context) (string, bool, error) {
			if _, ok := ctx.Deadline(); !ok {
				t.Errorf("%s: no time limit", name)
			}
			return tc.latest, tc.available, tc.err
		})
		if got != tc.want || (err == nil) != (tc.err == nil) {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

func TestWantedFollowsTheSwitches(t *testing.T) {
	if !Wanted("v1.2.3", false, true) || Wanted("v1.2.3", true, true) || Wanted("v1.2.3", false, false) ||
		Wanted("dev", false, true) || Wanted("", false, true) {
		t.Fatal("Wanted does not follow the version, the environment and the preference")
	}
}
