package stationquery

import (
	"fmt"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

func queryKeys(t *testing.T, answer string) Result {
	t.Helper()
	base := byQuestion(statusOK, usageOK)
	r := newFixture(t, func(q string) string {
		if q == "keys" {
			return answer
		}
		return base(q)
	}).query()
	// Whatever the host answers to this question, it is reachable and its other readings stand.
	if r.State != StateReachable || !r.Version.Available || !r.Usage.Available || !r.Alerts.Available || !r.LastBackup.Available || !r.OpenUpdates.Available {
		t.Fatalf("%.80q: result = %+v", answer, r)
	}
	return r
}

func resultAnswer(result string) string { return `{"v":1,"ok":true,"result":` + result + `}` + "\n" }

func TestQueryReadsTheBackupKeys(t *testing.T) {
	r := queryKeys(t, resultAnswer(`{"kept":true,"later":1,"targets":[{"target":"disk","sealed":"AAAA","since":"x"},{"target":"nas"}]}`))
	k := r.BackupKeys
	if !k.Available || !k.Value.Kept || len(k.Value.Targets) != 2 || k.Value.Targets[0] != (control.StationBackupKey{Target: "disk", Sealed: "AAAA"}) || k.Value.Targets[1].Sealed != "" {
		t.Fatalf("backup keys = %+v", k)
	}
	if k := queryKeys(t, resultAnswer(`{"kept":false}`)).BackupKeys; !k.Available || k.Value.Kept {
		t.Fatalf("not kept: %+v", k)
	}
}

func TestABadAnswerAboutTheBackupKeysLeavesOnlyThatReadingOut(t *testing.T) {
	var many []string
	for i := range control.MaxBackupKeyTargets + 1 {
		many = append(many, fmt.Sprintf(`{"target":"t%d"}`, i))
	}
	for name, answer := range map[string]string{
		"refused":        refused,
		"wrong type":     resultAnswer(`{"kept":"yes"}`),
		"no json":        "nonsense\n",
		"two lines":      resultAnswer(`{"kept":false}`) + resultAnswer(`{"kept":false}`),
		"no name":        resultAnswer(`{"kept":true,"targets":[{"target":""}]}`),
		"a path":         resultAnswer(`{"kept":true,"targets":[{"target":"../x"}]}`),
		"control":        resultAnswer(`{"kept":true,"targets":[{"target":"a\u001b[31m"}]}`),
		"twice":          resultAnswer(`{"kept":true,"targets":[{"target":"a"},{"target":"a"}]}`),
		"too many":       resultAnswer(`{"kept":true,"targets":[` + strings.Join(many, ",") + `]}`),
		"too large":      resultAnswer(`{"kept":true,"targets":[{"target":"a","sealed":"` + strings.Repeat("A", keyescrow.MaxSealed+1) + `"}]}`),
		"off with a key": resultAnswer(`{"kept":false,"targets":[{"target":"a","sealed":"AAAA"}]}`),
		"beyond a line":  resultAnswer(`"` + strings.Repeat("A", maxAnswer) + `"`),
	} {
		if k := queryKeys(t, answer).BackupKeys; k.Available || k.Value.Targets != nil {
			t.Errorf("%s: %.80v", name, k)
		}
	}
}
