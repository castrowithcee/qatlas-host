package control

import (
	"strings"
	"testing"
	"time"
)

func TestObserveNoticeNamesEndAndConsequenceOfEveryAction(t *testing.T) {
	o := &ObserveInfo{Commit: "abc", Until: time.Date(2026, 5, 4, 3, 2, 1, 0, time.FixedZone("x", 3600))}
	for _, action := range []string{ObserveActionStop, ObserveActionStart, ObserveActionRestart, ObserveActionDeploy,
		ObserveActionRollback, ObserveActionBackupRestore, ObserveActionSettingsSet} {
		got := ObserveNotice(action, o)
		if !strings.Contains(got, "until 2026-05-04T02:02:01Z.") || !strings.HasSuffix(got, ObserveConsequence(action)) || ObserveConsequence(action) == "" {
			t.Errorf("%s: %q", action, got)
		}
		if ObserveNotice(action, nil) != "" {
			t.Errorf("%s: a notice without an observation", action)
		}
	}
	if ObserveNotice("unknown", o) != "" {
		t.Error("a notice for an unknown action")
	}
}
