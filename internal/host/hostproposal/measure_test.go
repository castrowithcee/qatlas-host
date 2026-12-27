package hostproposal

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

func TestTheMeasuresOfASuspicionAreProposableAndTheSessionEndsLast(t *testing.T) {
	list := []Measure{EndSession("demo", "42", time.Unix(1_700_000_000, 123_000).UTC()), BlockAddress("2001:db8::7"), LockUser("demo"), RemoveKey("demo", "SHA256:"+strings.Repeat("A", 43))}
	for _, m := range list {
		if _, err := Default().Check(m.Action, m.Args, nil); err != nil {
			t.Errorf("%+v: %v", m, err)
		}
	}
	slices.SortStableFunc(list, func(a, b Measure) int { return ApplyOrder(a.Action) - ApplyOrder(b.Action) })
	if list[2].Action != BlockAddressAction || list[3].Action != EndSessionAction {
		t.Fatalf("order = %+v", list)
	}
	if blockTime != "24h" || hostchange.DefaultBlockTime != 24*time.Hour {
		t.Fatal("the block of a suspicion is not the default one")
	}
}
